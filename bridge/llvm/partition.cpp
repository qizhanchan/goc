// Partitions of a program (partition.h), made from the IR text before LLVM
// parses it, so that an unchanged partition costs one hash.
//
//  1. The text is cut into its top-level entities: functions, globals,
//     declarations, named types and metadata nodes, with their references.
//  2. The compiler numbers types, closures, drop helpers, strings and so on
//     through the whole program, so one more closure renames most of it.
//     An entity with a numbered name is renamed after its content (a hash
//     in which its own references are already renamed): the same code gets
//     the same name in the next build. Equal functions and constants become
//     one. This is only about names: whatever it does, a partition's text
//     says all that its code depends on, and that text is the cache key.
//  3. What nothing reaches from main is dropped.
//  4. Functions are grouped by the source file (small directories: by
//     directory) their DISubprogram names; helpers without one go where they
//     are used, or into a few buckets.
//  5. As ThinLTO does, a partition also gets the bodies of the small
//     functions it calls (available_externally), so they still inline.
//
// The forms known here are the ones compiler/codegen.goc writes; anything
// else makes split return false.
#include "partition.h"

#include <algorithm>
#include <cstdint>
#include <cstdlib>
#include <cstring>
#include <deque>
#include <functional>
#include <map>
#include <memory>
#include <tuple>
#include <unordered_map>
#include <unordered_set>

#include "llvm/ADT/StringMap.h"
#include "llvm/Support/ErrorHandling.h"
#include "llvm/Support/ThreadPool.h"
#include "llvm/Support/Threading.h"
#include "llvm/Support/xxhash.h"

namespace goc_part {
namespace {

using llvm::StringRef;

enum Kind : uint8_t { kFunc, kGlobal, kDecl, kType, kMeta };

struct Ref {
  uint32_t off, len;  // in the entity's text, with the sigil
  uint32_t to;
  bool call;  // the callee of a call or invoke
};
constexpr uint32_t kCut = UINT32_MAX;  // Ref.to of text to leave out

struct Ent {
  Kind kind;
  bool numbered = false;   // renamed after its content
  bool local = false;      // internal or private linkage
  bool clone = false;      // a private constant without identity: copied to each user
  bool constant = false;   // an immutable global
  bool distinct = false;   // an identity of its own even with equal content
  bool coro = false;
  bool alwaysinline = false;
  bool noimport = false;
  bool declaration = false;  // a global defined elsewhere
  StringRef name;  // without the sigil
  StringRef text;
  uint32_t weight = 0;     // weigh()
  std::vector<Ref> refs;
  uint32_t rep = 0;    // the entity that stands for this one (itself, or an equal one)
  std::string hash;    // content hash, for numbered entities and metadata
  std::string canon;   // the name written, without the sigil
};

bool name_char(char c) {
  return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' ||
         c == '.' || c == '$' || c == '-';
}
bool digit(char c) { return c >= '0' && c <= '9'; }

// A number that the compiler gave out: digits after a separator, or after
// the letter of a type argument (goc_drop_12, .str.3, f__T13__R2, f__P14).
bool has_number(StringRef n) {
  for (size_t i = 0; i < n.size(); ++i) {
    if (n[i] != '.' && n[i] != '_') continue;
    size_t j = i + 1;
    if (j < n.size() && (n[j] == 'T' || n[j] == 'R' || n[j] == 'P')) ++j;
    if (j < n.size() && digit(n[j])) return true;
  }
  return false;
}

// The name up to those numbers (goc_drop_, .str.), to keep it readable.
std::string stem(StringRef n) {
  std::string out;
  for (size_t i = 0; i < n.size();) {
    if (n[i] == '.' || n[i] == '_') {
      size_t j = i + 1;
      if (j < n.size() && (n[j] == 'T' || n[j] == 'R' || n[j] == 'P')) ++j;
      if (j < n.size() && digit(n[j])) {
        out.push_back(n[i]);
        while (j < n.size() && digit(n[j])) ++j;
        i = j;
        continue;
      }
    }
    out.push_back(n[i++]);
  }
  return out;
}

std::string hex(llvm::XXH128_hash_t h) {
  static const char* d = "0123456789abcdef";
  std::string s;
  for (uint64_t v : {h.high64, h.low64}) {
    for (int i = 60; i >= 0; i -= 4) s.push_back(d[(v >> i) & 15]);
  }
  return s.substr(0, 20);
}

std::string content_hash(const std::string& s) {
  return hex(llvm::xxh3_128bits(llvm::ArrayRef<uint8_t>(reinterpret_cast<const uint8_t*>(s.data()), s.size())));
}

struct Split {
  std::vector<Ent> ents;
  llvm::StringMap<uint32_t> syms, types;
  std::unordered_map<uint64_t, uint32_t> metas;
  std::vector<StringRef> header;       // `; goc-link-bitcode:` lines
  std::vector<StringRef> named_meta;   // !llvm.module.flags = ...
  std::vector<std::vector<Ref>> named_refs;
  int64_t used = -1;                   // @llvm.used
  std::deque<std::string> texts;       // rewritten entities

  static size_t token_end(StringRef t, size_t i) {
    while (i < t.size() && name_char(t[i])) ++i;
    return i;
  }

  bool cut(StringRef ir) {
    size_t pos = 0;
    while (pos < ir.size()) {
      size_t eol = ir.find('\n', pos);
      if (eol == StringRef::npos) eol = ir.size();
      StringRef line = ir.slice(pos, eol);
      size_t next = eol + 1;
      if (line.empty()) {
        pos = next;
        continue;
      }
      Ent e;
      switch (line[0]) {
        case ';':
          if (line.starts_with("; goc-link-bitcode: ")) header.push_back(line);
          pos = next;
          continue;
        case 'd': {
          e.kind = line.starts_with("define ") ? kFunc : kDecl;
          if (e.kind == kDecl && !line.starts_with("declare ")) return false;
          size_t at = line.find('@');
          if (at == StringRef::npos || line[at + 1] == '"') return false;
          e.name = line.slice(at + 1, token_end(line, at + 1));
          if (e.kind == kFunc) {
            size_t end = ir.find("\n}", eol == 0 ? 0 : eol - 1);
            if (end == StringRef::npos) return false;
            eol = end + 2;
            if (eol < ir.size() && ir[eol] != '\n') return false;
            next = eol + 1;
            StringRef head = line;
            e.local = head.starts_with("define internal ");
            StringRef attrs = head.substr(head.rfind(')'));
            e.alwaysinline = attrs.contains("alwaysinline");
            e.coro = attrs.contains("presplitcoroutine");
            e.noimport = e.coro || attrs.contains("noinline") || attrs.contains(" cold") ||
                         attrs.contains(" section ") || attrs.contains("optnone");
          }
          break;
        }
        case '@': {
          e.kind = kGlobal;
          if (line[1] == '"') return false;
          e.name = line.slice(1, token_end(line, 1));
          StringRef rest = line.substr(1 + e.name.size());
          if (!rest.consume_front(" = ")) return false;
          e.local = rest.starts_with("internal ") || rest.starts_with("private ");
          size_t kw = global_keyword(rest);
          if (kw == StringRef::npos) return false;
          e.constant = rest.substr(kw).starts_with("constant ");
          e.clone = e.constant && rest.starts_with("private ") && rest.substr(0, kw).contains("unnamed_addr");
          e.declaration = rest.starts_with("external ") || rest.starts_with("extern_weak ");
          if (e.name == "llvm.used") used = static_cast<int64_t>(ents.size());
          else if (e.name.starts_with("llvm.")) return false;
          break;
        }
        case '%': {
          e.kind = kType;
          e.name = line.slice(1, token_end(line, 1));
          if (!line.substr(1 + e.name.size()).starts_with(" = type ")) return false;
          e.numbered = true;
          break;
        }
        case '!': {
          size_t end = token_end(line, 1);
          e.name = line.slice(1, end);
          if (!line.substr(end).starts_with(" = ")) return false;
          if (!digit(e.name[0])) {
            // The bridge reads the display paths from the whole text.
            if (e.name != "goc.pcln.files") named_meta.push_back(line);
            pos = next;
            continue;
          }
          e.kind = kMeta;
          e.numbered = true;
          e.distinct = line.substr(end + 3).starts_with("distinct ");
          break;
        }
        default:
          return false;
      }
      e.text = ir.slice(pos, eol);
      if ((e.kind == kFunc || e.kind == kGlobal) && e.local) e.numbered = has_number(e.name);
      if (e.kind == kGlobal && e.local && !e.constant) e.distinct = true;
      uint32_t id = static_cast<uint32_t>(ents.size());
      e.rep = id;
      if (e.kind == kMeta) {
        uint64_t n = 0;
        if (e.name.getAsInteger(10, n)) return false;
        metas[n] = id;
      } else {
        auto& table = e.kind == kType ? types : syms;
        auto [it, fresh] = table.try_emplace(e.name, id);
        if (!fresh) {
          // A declaration may repeat (or come with a definition).
          if (e.kind == kDecl) {
            pos = next;
            continue;
          }
          if (ents[it->second].kind != kDecl) return false;
          it->second = id;
        }
      }
      ents.push_back(std::move(e));
      pos = next;
    }
    return true;
  }

  // Gives each DIFile the path that is shown for it instead of the one on
  // this machine (compiler/codegen_debug.goc writes both, as the pairs of
  // !goc.pcln.files): the same code then has the same text in every checkout.
  void show_paths() {
    llvm::StringMap<StringRef> shown;
    for (const Ent& e : ents) {
      if (e.kind != kMeta) continue;
      StringRef t = e.text.substr(e.text.find(" = ") + 3);
      if (!t.consume_front("!{!\"") || !t.consume_back("\"}")) continue;
      auto [path, show] = t.split("\", !\"");
      if (!show.empty() && !show.contains('"')) shown[path] = show;
    }
    for (Ent& e : ents) {
      if (e.kind != kMeta) continue;
      // The compile unit names the main file; without it, programs share
      // the parts they have in common.
      if (size_t cu = e.text.find("!DICompileUnit("); cu != StringRef::npos) {
        size_t file = e.text.find("file: !", cu);
        if (file == StringRef::npos) continue;
        size_t end = token_end(e.text, file + 7);
        texts.push_back(e.text.substr(0, file).str() + "file: !DIFile(filename: \"goc\", directory: \"\")" +
                        e.text.substr(end).str());
        e.text = texts.back();
        continue;
      }
      if (!e.text.contains(" = !DIFile(")) continue;
      StringRef dir = field(e.text, "directory: \""), name = field(e.text, "filename: \"");
      auto it = shown.find(name);
      if (it == shown.end()) it = shown.find(dir.str() + "/" + name.str());
      if (it == shown.end()) continue;
      texts.push_back("!" + e.name.str() + " = !DIFile(filename: \"" + it->second.str() + "\", directory: \"\")");
      e.text = texts.back();
    }
  }

  // Where `global` or `constant` starts in what follows a global's name.
  static size_t global_keyword(StringRef rest) {
    size_t g = rest.find("global "), c = rest.find("constant ");
    return std::min(g, c);
  }

  // The references in t, from byte `from` on.
  void scan(StringRef t, size_t from, std::vector<Ref>* refs) const {
    for (size_t i = from; i < t.size();) {
      char c = t[i];
      if (c == 'l' && t.substr(i).starts_with("linkageName: \"")) {
        // It holds the numbered name, and no line table needs it.
        size_t end = t.find('"', i + 14);
        if (end == StringRef::npos) return;
        end = std::min(end + 3, t.size());  // `", `
        refs->push_back(Ref{static_cast<uint32_t>(i), static_cast<uint32_t>(end - i), kCut, false});
        i = end;
        continue;
      }
      if (c == '"') {
        size_t end = t.find('"', i + 1);
        if (end == StringRef::npos) return;
        i = end + 1;
        continue;
      }
      if (c != '@' && c != '%' && c != '!') {
        ++i;
        continue;
      }
      size_t end = token_end(t, i + 1);
      StringRef n = t.slice(i + 1, end);
      if (n.empty()) {
        ++i;
        continue;
      }
      int64_t to = -1;
      if (c == '@') {
        auto it = syms.find(n);
        if (it != syms.end()) to = it->second;
      } else if (c == '%') {
        auto it = types.find(n);
        if (it != types.end()) to = it->second;
      } else if (digit(n[0])) {
        uint64_t v = 0;
        if (!n.getAsInteger(10, v)) {
          auto it = metas.find(v);
          if (it != metas.end()) to = it->second;
        }
      }
      if (to >= 0) {
        refs->push_back(Ref{static_cast<uint32_t>(i), static_cast<uint32_t>(end - i),
                            static_cast<uint32_t>(to), c == '@' && end < t.size() && t[end] == '('});
      }
      i = end;
    }
  }

  static size_t own_name_end(const Ent& e) {
    if (e.kind == kFunc || e.kind == kDecl) return 0;  // the define line's types come before the name
    return e.name.size() + 1;
  }

  // Roughly how many instructions of function text t are left when LLVM asks
  // whether to inline it: not those that move values to and from locals and
  // in and out of structs, which are gone by then.
  static uint32_t weigh(StringRef t) {
    uint32_t n = 0;
    while (!t.empty()) {
      StringRef line;
      std::tie(line, t) = t.split('\n');
      if (!line.consume_front("  ")) continue;
      if (line.starts_with("%")) {
        size_t eq = line.find(" = ");
        if (eq == StringRef::npos) continue;
        line = line.substr(eq + 3);
        if (line.starts_with("alloca ") || line.starts_with("extractvalue ") || line.starts_with("insertvalue ") ||
            line.starts_with("freeze ") || (line.starts_with("load ") && line.contains(", ptr %l."))) {
          continue;
        }
      } else if (line.starts_with("br ") || line.starts_with("ret ") || line.starts_with("store ") ||
                 line.starts_with("unreachable")) {
        continue;
      }
      ++n;
    }
    return n;
  }

  void scan_all(llvm::ThreadPoolInterface& pool) {
    const size_t step = 2048;
    for (size_t a = 0; a < ents.size(); a += step) {
      pool.async([this, a] {
        size_t b = std::min(a + step, ents.size());
        for (size_t i = a; i < b; ++i) {
          Ent& e = ents[i];
          scan(e.text, own_name_end(e), &e.refs);
          if (e.kind == kFunc) e.weight = weigh(e.text);
        }
      });
    }
    pool.wait();
    for (StringRef m : named_meta) {
      named_refs.emplace_back();
      scan(m, m.find('=') + 1, &named_refs.back());
    }
  }

  // The text of e with every numbered reference written by `name`.
  template <typename F>
  static void rewrite(StringRef text, const std::vector<Ref>& refs, std::string* out, F name) {
    size_t at = 0;
    for (const Ref& r : refs) {
      out->append(text.data() + at, r.off + (r.to == kCut ? 0 : 1) - at);  // with the sigil
      if (r.to != kCut) name(r, out);
      at = r.off + r.len;
    }
    out->append(text.data() + at, text.size() - at);
  }

  // rename gives every numbered entity its content name, callees first
  // (Tarjan's strongly connected components over numbered entities).
  void rename() {
    size_t n = ents.size();
    std::vector<uint32_t> index(n, 0), low(n, 0);
    std::vector<uint8_t> on(n, 0);
    std::vector<uint32_t> stack;
    struct Frame {
      uint32_t v;
      size_t r;
    };
    std::vector<Frame> frames;
    uint32_t next = 1;
    std::unordered_map<std::string, uint32_t> first;  // kind + hash -> the entity merged into
    std::unordered_map<std::string, uint32_t> count;
    std::vector<uint32_t> scc;
    // The names that stay, first: the hashes below read them.
    for (Ent& e : ents) {
      if (!e.numbered) e.canon = e.name.str();
    }
    for (uint32_t root = 0; root < n; ++root) {
      if (!ents[root].numbered || index[root]) continue;
      frames.push_back({root, 0});
      index[root] = low[root] = next++;
      stack.push_back(root);
      on[root] = 1;
      while (!frames.empty()) {
        Frame& f = frames.back();
        Ent& e = ents[f.v];
        if (f.r < e.refs.size()) {
          uint32_t w = e.refs[f.r++].to;
          if (w == kCut || !ents[w].numbered) continue;
          if (!index[w]) {
            index[w] = low[w] = next++;
            stack.push_back(w);
            on[w] = 1;
            frames.push_back({w, 0});
          } else if (on[w]) {
            low[f.v] = std::min(low[f.v], index[w]);
          }
          continue;
        }
        uint32_t v = f.v;
        frames.pop_back();
        if (!frames.empty()) low[frames.back().v] = std::min(low[frames.back().v], low[v]);
        if (low[v] != index[v]) continue;
        scc.clear();
        for (;;) {
          uint32_t w = stack.back();
          stack.pop_back();
          on[w] = 0;
          scc.push_back(w);
          if (w == v) break;
        }
        name_component(scc, first, count);
      }
    }
  }

  void name_component(std::vector<uint32_t>& scc, std::unordered_map<std::string, uint32_t>& first,
                      std::unordered_map<std::string, uint32_t>& count) {
    std::sort(scc.begin(), scc.end());
    bool cyclic = scc.size() > 1;
    std::string buf;
    std::vector<std::string> cur(scc.size()), prev;
    auto member = [&](uint32_t id) -> int64_t {
      auto it = std::lower_bound(scc.begin(), scc.end(), id);
      return it != scc.end() && *it == id ? it - scc.begin() : -1;
    };
    // Members of a cycle start equal and are told apart by what they refer
    // to, a few steps deep; those still equal are numbered in text order.
    int rounds = cyclic ? 4 : 1;
    for (int round = 0; round < rounds; ++round) {
      for (size_t k = 0; k < scc.size(); ++k) {
        const Ent& e = ents[scc[k]];
        buf.clear();
        buf.push_back(static_cast<char>('0' + e.kind));
        buf += stem(e.kind == kMeta ? StringRef() : e.name);
        buf.push_back(' ');
        size_t skip = own_name_end(e);
        StringRef text = e.text.substr(skip);
        size_t at = 0;
        for (const Ref& r : e.refs) {
          buf.append(text.data() + at, r.off - skip + (r.to == kCut ? 0 : 1) - at);
          at = r.off - skip + r.len;
          if (r.to == kCut) continue;
          if (r.to == scc[k]) {
            buf += "self";
            cyclic = cyclic || e.kind != kFunc || r.off > e.text.find('\n');
            continue;
          }
          int64_t m = member(r.to);
          if (m >= 0) {
            buf += round == 0 ? std::string("cycle") : prev[m];
          } else {
            const Ent& t = ents[r.to];
            // Two functions may not share a DISubprogram, but equal ones
            // do not make their functions different.
            const std::string& s = t.kind == kMeta ? t.hash : t.canon;
            if (s.empty()) llvm::report_fatal_error("goc partitions: an entity used before it was named");
            buf += s;
          }
        }
        buf.append(text.data() + at, text.size() - at);
        cur[k] = content_hash(buf);
      }
      prev = cur;
    }
    for (size_t k = 0; k < scc.size(); ++k) {
      Ent& e = ents[scc[k]];
      e.hash = cur[k];
      std::string key = std::string(1, static_cast<char>('0' + e.kind)) + e.hash;
      // Metadata stays as it is: equal locations of two instances of a generic
      // function belong to different DISubprograms.
      if (!cyclic && !e.distinct && e.kind != kMeta) {
        auto [it, fresh] = first.try_emplace(key, scc[k]);
        if (!fresh) {
          e.rep = it->second;
          e.canon = ents[e.rep].canon;
          continue;
        }
      }
      std::string s = stem(e.kind == kMeta ? StringRef() : e.name);
      e.canon = s + "h" + e.hash;
      uint32_t c = count[key]++;
      if (c > 0) e.canon += "." + std::to_string(c);
    }
  }

  uint32_t rep(uint32_t id) const { return ents[id].rep; }

  // ---- Grouping ----

  std::vector<uint8_t> live;
  std::vector<int32_t> group;  // of functions and shared globals
  std::vector<std::string> groups;

  void reach() {
    live.assign(ents.size(), 0);
    std::vector<uint32_t> work;
    auto mark = [&](uint32_t id) {
      id = rep(id);
      if (!live[id]) {
        live[id] = 1;
        work.push_back(id);
      }
    };
    for (uint32_t i = 0; i < ents.size(); ++i) {
      const Ent& e = ents[i];
      if ((e.kind == kFunc || e.kind == kGlobal) && !e.local && !e.declaration) mark(i);
    }
    while (!work.empty()) {
      uint32_t id = work.back();
      work.pop_back();
      for (const Ref& r : ents[id].refs) {
        if (r.to != kCut) mark(r.to);
      }
    }
  }

  static StringRef field(StringRef text, StringRef key) {
    size_t i = text.find(key);
    if (i == StringRef::npos) return StringRef();
    i += key.size();
    size_t end = text.find('"', i);
    return end == StringRef::npos ? StringRef() : text.slice(i, end);
  }

  // The directory and name of the file f comes from ("" without debug info).
  std::pair<StringRef, StringRef> source(const Ent& f) const {
    size_t eol = f.text.find('\n');
    size_t at = f.text.substr(0, eol).find("!dbg !");
    if (at == StringRef::npos) return {};
    for (const Ref& r : f.refs) {
      if (r.off != at + 5) continue;
      const Ent& sp = ents[r.to];
      size_t file = sp.text.find("file: !");
      for (const Ref& q : sp.refs) {
        if (q.off == file + 6) {
          StringRef t = ents[q.to].text;
          StringRef dir = field(t, "directory: \""), name = field(t, "filename: \"");
          if (!dir.empty()) return {dir, name};
          auto [d, base] = name.rsplit('/');
          return base.empty() ? std::pair<StringRef, StringRef>{".", name} : std::pair<StringRef, StringRef>{d, base};
        }
      }
    }
    return {};
  }

  void assign(bool whole) {
    group.assign(ents.size(), -1);
    std::map<std::string, std::vector<uint32_t>> by;
    std::vector<uint32_t> helpers;
    if (whole) {
      for (uint32_t i = 0; i < ents.size(); ++i) {
        if (live[i] && ents[i].kind == kFunc) by["all"].push_back(i);
      }
    } else {
      std::map<std::string, size_t> dir_size;
      std::vector<std::pair<std::string, std::string>> src(ents.size());
      for (uint32_t i = 0; i < ents.size(); ++i) {
        if (!live[i] || ents[i].kind != kFunc) continue;
        auto [d, f] = source(ents[i]);
        if (f.empty()) {
          helpers.push_back(i);
          continue;
        }
        src[i] = {d.str(), f.str()};
        dir_size[src[i].first] += ents[i].text.size();
      }
      std::map<std::string, std::vector<uint32_t>> files;
      for (uint32_t i = 0; i < ents.size(); ++i) {
        if (src[i].second.empty()) continue;
        bool small = dir_size[src[i].first] <= kDirBytes;
        files[small ? src[i].first : src[i].first + "/" + src[i].second].push_back(i);
      }
      for (auto& [name, fns] : files) {
        size_t size = 0;
        for (uint32_t i : fns) size += ents[i].text.size();
        // A power of two, so that a growing file seldom moves its functions.
        unsigned k = 1;
        while (size / k > kFileBytes) k *= 2;
        for (uint32_t i : fns) {
          by[k == 1 ? name : name + "#" + std::to_string(name_bucket(ents[i], k))].push_back(i);
        }
      }
      join_coroutines(&by);
    }
    auto place = [&](const std::string& name) {
      auto it = std::lower_bound(groups.begin(), groups.end(), name);
      return static_cast<int32_t>(it - groups.begin());
    };
    for (uint32_t i : helpers) {
      const Ent& e = ents[i];
      const char* pre = e.name.starts_with("goc_global_init") ? "init/" : "helper/";
      by[pre + std::to_string(name_bucket(e, 16))];
    }
    for (auto& [name, fns] : by) groups.push_back(name);
    for (auto& [name, fns] : by) {
      for (uint32_t i : fns) group[i] = place(name);
    }
    // Helpers: with their only user, else in a bucket.
    std::vector<std::vector<uint32_t>> users(ents.size());
    for (uint32_t i = 0; i < ents.size(); ++i) {
      if (!live[i] || rep(i) != i) continue;
      for (const Ref& r : ents[i].refs) {
        if (r.to == kCut) continue;
        uint32_t t = rep(r.to);
        if (users[t].empty() || users[t].back() != i) users[t].push_back(i);
      }
    }
    std::unordered_set<uint32_t> pending(helpers.begin(), helpers.end());
    auto only_user = [&](uint32_t i) -> int32_t {
      int32_t g = -1;
      for (uint32_t u : users[i]) {
        if (u == i) continue;
        if (group[u] < 0 || (g >= 0 && g != group[u])) return -1;
        g = group[u];
      }
      return g;
    };
    if (!whole) {
      for (int round = 0; round < 4; ++round) {
        for (uint32_t i : helpers) {
          if (!pending.count(i) || !ents[i].local) continue;
          int32_t g = only_user(i);
          if (g >= 0) {
            group[i] = g;
            pending.erase(i);
          }
        }
      }
      for (uint32_t i : helpers) {
        if (!pending.count(i)) continue;
        const Ent& e = ents[i];
        const char* pre = e.name.starts_with("goc_global_init") ? "init/" : "helper/";
        group[i] = place(pre + std::to_string(name_bucket(e, 16)));
      }
    }
    // A global lives with its first user, by group name; constants that are
    // only reached through other globals follow those.
    for (int round = 0; round < 8; ++round) {
      bool more = false;
      for (uint32_t i = 0; i < ents.size(); ++i) {
        if (!live[i] || rep(i) != i || ents[i].kind != kGlobal || ents[i].clone || group[i] >= 0) continue;
        int32_t g = -1;
        bool unknown = false;
        for (uint32_t u : users[i]) {
          if (ents[u].kind != kFunc && ents[u].kind != kGlobal) continue;
          if (static_cast<int64_t>(u) == used) continue;
          if (ents[u].clone) continue;
          if (group[u] < 0) unknown = u != i;
          else if (g < 0 || group[u] < g) g = group[u];
        }
        if (g >= 0 && (!unknown || round == 7)) {
          group[i] = g;
          more = true;
        } else if (round == 7 || (g < 0 && !unknown)) {
          group[i] = 0;
          more = true;
        }
      }
      if (!more && round < 6) round = 6;
    }
  }

  static constexpr size_t kDirBytes = 256 << 10;
  static constexpr size_t kFileBytes = 640 << 10;

  static unsigned name_bucket(const Ent& e, unsigned k) {
    return static_cast<unsigned>(llvm::xxh3_64bits(e.canon) % k);
  }

  // Coroutines that await each other stay together: an awaited one's frame
  // goes into the caller's only when LLVM sees both (docs/spec 27 3.4).
  void join_coroutines(std::map<std::string, std::vector<uint32_t>>* by) {
    std::vector<uint32_t> up(ents.size());
    for (uint32_t i = 0; i < up.size(); ++i) up[i] = i;
    std::function<uint32_t(uint32_t)> find = [&](uint32_t x) {
      while (up[x] != x) x = up[x] = up[up[x]];
      return x;
    };
    bool any = false;
    for (uint32_t i = 0; i < ents.size(); ++i) {
      if (!live[i] || !ents[i].coro) continue;
      for (const Ref& r : ents[i].refs) {
        if (r.to == kCut) continue;
        uint32_t t = rep(r.to);
        if (t != i && ents[t].coro) {
          up[find(i)] = find(t);
          any = true;
        }
      }
    }
    if (!any) return;
    std::unordered_map<uint32_t, uint32_t> size;
    std::unordered_map<uint32_t, StringRef> least;
    for (uint32_t i = 0; i < ents.size(); ++i) {
      if (!live[i] || !ents[i].coro) continue;
      uint32_t r = find(i);
      ++size[r];
      StringRef n = ents[i].canon;
      auto [it, fresh] = least.try_emplace(r, n);
      if (!fresh && n < it->second) it->second = n;
    }
    for (auto& [name, fns] : *by) {
      (void)name;
      fns.erase(std::remove_if(fns.begin(), fns.end(),
                               [&](uint32_t i) { return ents[i].coro && size[find(i)] > 1; }),
                fns.end());
    }
    for (uint32_t i = 0; i < ents.size(); ++i) {
      if (live[i] && ents[i].coro && size[find(i)] > 1) {
        (*by)["async/" + least[find(i)].str()].push_back(i);
      }
    }
  }

  // ---- Emission ----

  std::vector<std::vector<uint32_t>> own, imported;
  std::vector<uint8_t> shared;  // seen from another partition

  void choose_imports(llvm::ThreadPoolInterface& pool) {
    own.resize(groups.size());
    imported.resize(groups.size());
    shared.assign(ents.size(), 0);
    for (uint32_t i = 0; i < ents.size(); ++i) {
      if (live[i] && rep(i) == i && group[i] >= 0) own[group[i]].push_back(i);
    }
    // Where each function is called: LLVM inlines the only call of one far
    // more readily.
    std::vector<uint32_t> sites(ents.size(), 0);
    for (uint32_t i = 0; i < ents.size(); ++i) {
      if (!live[i] || rep(i) != i) continue;
      for (const Ref& r : ents[i].refs) {
        if (r.to != kCut) sites[rep(r.to)] += r.call ? 1 : 2;
      }
    }
    for (size_t g = 0; g < groups.size(); ++g) {
      pool.async([this, g, &sites] {
        auto& mine = own[g];
        std::sort(mine.begin(), mine.end(),
                  [&](uint32_t a, uint32_t b) { return ents[a].canon < ents[b].canon; });
        std::unordered_set<uint32_t> have;
        std::vector<uint32_t> level = mine, next;
        // Callees that LLVM may inline (its threshold is worth 45 simple
        // instructions); the further from the partition, the smaller.
        for (uint32_t limit : {60u, 50u, 45u, 40u, 30u}) {
          next.clear();
          for (uint32_t i : level) {
            for (const Ref& r : ents[i].refs) {
              if (r.to == kCut) continue;
              uint32_t t = rep(r.to);
              const Ent& e = ents[t];
              if (!r.call || e.kind != kFunc || group[t] == static_cast<int32_t>(g) || !e.local || e.noimport) continue;
              if (e.weight > (sites[t] == 1 ? 3 * limit : limit) && !e.alwaysinline) continue;
              if (have.insert(t).second) next.push_back(t);
            }
          }
          level = next;
          if (level.empty()) break;
        }
        imported[g].assign(have.begin(), have.end());
        std::sort(imported[g].begin(), imported[g].end(),
                  [&](uint32_t a, uint32_t b) { return ents[a].canon < ents[b].canon; });
      });
    }
    pool.wait();
    auto look = [&](size_t g, uint32_t i, auto&& self) -> void {
      for (const Ref& r : ents[i].refs) {
        if (r.to == kCut) continue;
        uint32_t t = rep(r.to);
        const Ent& e = ents[t];
        if (e.clone) self(g, t, self);
        else if ((e.kind == kFunc || e.kind == kGlobal) && group[t] != static_cast<int32_t>(g)) {
          shared[t] = 1;
          if (e.kind == kGlobal && copied(e)) self(g, t, self);
        }
      }
    };
    for (size_t g = 0; g < groups.size(); ++g) {
      for (uint32_t i : own[g]) look(g, i, look);
      for (uint32_t i : imported[g]) look(g, i, look);
    }
  }

  // Whether other partitions get a copy of a shared constant's value (a
  // vtable, a small table), so that loads from it still fold.
  static bool copied(const Ent& e) { return e.constant && e.local && e.text.size() < 4096; }

  std::string emit(size_t g) const {
    std::string body, consts, decls, types_out, meta_out;
    std::unordered_map<uint32_t, uint32_t> meta_id;
    std::vector<uint32_t> metas_seen;
    std::unordered_set<uint32_t> seen;
    std::vector<uint32_t> types_seen, syms_seen;
    auto name = [&](const Ref& r, std::string* out) {
      uint32_t t = rep(r.to);
      const Ent& e = ents[t];
      if (e.kind == kMeta) {
        auto [it, fresh] = meta_id.try_emplace(t, static_cast<uint32_t>(metas_seen.size()));
        if (fresh) metas_seen.push_back(t);
        *out += std::to_string(it->second);
        return;
      }
      if (seen.insert(t).second) (e.kind == kType ? types_seen : syms_seen).push_back(t);
      *out += e.canon;
    };
    std::string line;
    auto function = [&](uint32_t i, const char* linkage) {
      line.clear();
      rewrite(ents[i].text, ents[i].refs, &line, name);
      if (ents[i].local) {
        body += "define ";
        body += linkage;
        body.append(line, strlen("define internal "));
      } else {
        body += line;
      }
      body += "\n\n";
    };
    auto global = [&](uint32_t i, StringRef linkage, bool value) {
      const Ent& e = ents[i];
      std::string t;
      if (value) {
        line.clear();
        rewrite(e.text, e.refs, &line, name);
        t = line.substr(e.name.size() + 1);  // " = internal global ..."
      } else {
        // The type alone: the references of the value are not needed here.
        StringRef text = e.text;
        size_t end = type_end(text);
        std::vector<Ref> refs;
        for (const Ref& r : e.refs) {
          if (r.off < end) refs.push_back(r);
        }
        line.clear();
        rewrite(text.substr(0, end), refs, &line, name);
        t = line.substr(e.name.size() + 1);
      }
      if (e.local && !linkage.empty()) {
        // " = internal " or " = private "
        size_t at = 3;
        size_t sp = t.find(' ', at);
        t.replace(at, sp - at, linkage.str());
      }
      consts += "@" + e.canon + t + "\n";
    };
    seen.insert(own[g].begin(), own[g].end());
    seen.insert(imported[g].begin(), imported[g].end());
    for (uint32_t i : own[g]) {
      if (ents[i].kind == kFunc) function(i, shared[i] ? "hidden " : "internal ");
      else if (static_cast<int64_t>(i) != used) global(i, shared[i] ? "hidden" : "", true);
    }
    for (uint32_t i : imported[g]) function(i, "available_externally hidden ");
    for (size_t k = 0; k < syms_seen.size(); ++k) {
      uint32_t t = syms_seen[k];
      const Ent& e = ents[t];
      if (e.kind == kDecl) {
        line.clear();
        rewrite(e.text, e.refs, &line, name);
        decls += line + "\n";
      } else if (e.kind == kFunc) {
        decls += declaration(e, name) + "\n";
      } else if (e.clone) {
        global(t, "", true);
      } else if (e.declaration) {
        global(t, "", true);
      } else if (copied(e)) {
        global(t, "available_externally hidden", true);
      } else if (e.local) {
        global(t, "external hidden", false);
      } else {
        // An external definition of another partition.
        std::string saved;
        std::swap(saved, consts);
        global(t, "", false);
        size_t at = consts.find(" = ") + 3;
        consts.insert(at, "external ");
        consts = saved + consts;
      }
    }
    if (used >= 0) {
      std::string list;
      size_t n = 0;
      for (const Ref& r : ents[used].refs) {
        uint32_t t = rep(r.to);
        if (group[t] != static_cast<int32_t>(g)) continue;
        list += (n++ ? ", ptr @" : "ptr @") + ents[t].canon;
      }
      if (n) consts += "@llvm.used = appending global [" + std::to_string(n) + " x ptr] [" + list + "], section \"llvm.metadata\"\n";
    }
    std::string named;
    for (size_t k = 0; k < named_meta.size(); ++k) {
      rewrite(named_meta[k], named_refs[k], &named, name);
      named += "\n";
    }
    for (size_t k = 0; k < metas_seen.size(); ++k) {
      const Ent& e = ents[metas_seen[k]];
      line.clear();
      rewrite(e.text, e.refs, &line, name);
      meta_out += "!" + std::to_string(k) + line.substr(1 + e.name.size()) + "\n";
    }
    for (size_t k = 0; k < types_seen.size(); ++k) {
      const Ent& e = ents[types_seen[k]];
      line.clear();
      rewrite(e.text, e.refs, &line, name);
      types_out += "%" + e.canon + line.substr(1 + e.name.size()) + "\n";
    }
    std::string out;
    out.reserve(types_out.size() + consts.size() + body.size() + decls.size() + meta_out.size() + 1024);
    if (decls.find("@gocw_") != std::string::npos) {
      for (StringRef h : header) out += h.str() + "\n";
    }
    out += types_out + consts + body + decls + named + meta_out;
    return out;
  }

  // Where a global's type ends: after `global` or `constant`.
  static size_t type_end(StringRef text) {
    size_t eq = text.find(" = ") + 3;
    size_t kw = eq + global_keyword(text.substr(eq));
    size_t i = text.find(' ', kw) + 1;
    int depth = 0;
    for (; i < text.size(); ++i) {
      char c = text[i];
      if (c == '{' || c == '[' || c == '<' || c == '(') ++depth;
      if (c == '}' || c == ']' || c == '>' || c == ')') --depth;
      if (depth == 0 && (c == ' ' || c == ',')) break;
    }
    return i;
  }

  template <typename F>
  static std::string declaration(const Ent& e, F name) {
    StringRef head = e.text.substr(0, e.text.find('\n'));
    size_t end = head.size();
    // After the parameters: keep the attributes, not what belongs to a body.
    for (StringRef cut : {" personality ", " !dbg ", " section ", " {"}) {
      size_t at = head.find(cut, std::min(head.rfind(')'), head.size()));
      if (at == StringRef::npos) at = head.rfind(cut);
      if (at != StringRef::npos) end = std::min(end, at);
    }
    std::vector<Ref> refs;
    for (const Ref& r : e.refs) {
      if (r.off < end) refs.push_back(r);
    }
    std::string line;
    rewrite(head.substr(0, end), refs, &line, name);
    std::string rest = line.substr(strlen(e.local ? "define internal " : "define "));
    size_t p = rest.find(" presplitcoroutine");
    if (p != std::string::npos) rest.erase(p, strlen(" presplitcoroutine"));
    return std::string(e.local ? "declare hidden " : "declare ") + rest;
  }
};

}  // namespace

bool split(StringRef ir, Mode mode, Plan* out) {
  auto made = std::make_shared<Split>();
  Split& s = *made;
  std::vector<size_t> ids;  // the groups that hold something
  {
    llvm::DefaultThreadPool pool(llvm::hardware_concurrency());
    if (!s.cut(ir)) return false;
    s.show_paths();
    s.scan_all(pool);
    s.rename();
    s.reach();
    size_t size = 0;
    for (uint32_t i = 0; i < s.ents.size(); ++i) {
      if (s.live[i] && s.ents[i].kind == kFunc) size += s.ents[i].text.size();
    }
    const bool whole = mode == Mode::kWhole || (mode == Mode::kAuto && size < (1 << 20));
    s.assign(whole);
    s.choose_imports(pool);
  }
  for (size_t g = 0; g < s.groups.size(); ++g) {
    if (s.own[g].empty()) continue;
    Partition p;
    p.name = s.groups[g];
    for (const auto* list : {&s.own[g], &s.imported[g]}) {
      for (uint32_t i : *list) p.size += s.ents[i].text.size();
    }
    out->parts.push_back(std::move(p));
    ids.push_back(g);
  }
  out->text = [made, ids](size_t i) { return made->emit(ids[i]); };
  return !ids.empty();
}

}  // namespace goc_part
