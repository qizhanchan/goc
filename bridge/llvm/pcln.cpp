// The location table goc.pcln (Spec34.2), built from the line tables
// of the object goc just compiled.
//
// The program's object carries DWARF line tables and inlining records
// (emission kind LineTablesOnly, or full DWARF for -debug). For every
// function with debug info this reads, from that object, the rows of its
// line table relative to the function's start and, for each row, the chain
// of inlined frames. Offsets within a function do not change when the
// linker places it, so the table names each function by a relocated
// pointer to it, in an object of its own (pcln.o) that goc links with the
// program's; no second link, no dSYM, and nothing for `strip` to remove.
//
// The runtime (runtime/cabi/rt_trace.cpp) reads it without allocating:
//
//   goc_pcln = { funcs: [nfuncs]ptr, data: bytes }
//   data:   "GOCPCL3\0"
//           u32 nfuncs, funcs_off, nfiles, files_off, sidx_off, blobs_off,
//               strs_off, len, pc_quantum (every row offset is a multiple
//               of it: 4 on arm64, 1 elsewhere)
//           funcs[i] = { u32 size, u32 blob, u32 blob_len, u32 name (string
//                        offset), u32 file (index in files) }
//           files[k] = u32 string offset
//           sidx[k]  = u32 string offset of string number k (blobs name
//                      strings by number, which stays a short varint)
//           blob, varints:
//             ninl, then ninl inline nodes {name (string number), file
//               (index in files), call_line, call_col,
//               parent}: a call inlined into this function, its callee's
//               name and file and the call's position in the frame it was
//               inlined into, the node parent-1 or the function itself (0);
//             then rows to the end {pc delta / pc_quantum, (line delta
//               (zigzag) << 1) | node changed, [node if changed], col}: from
//               this offset on, the innermost frame is node-1 (or the
//               function itself, 0) at line, col (0: not known).
//           strs: NUL-terminated strings
//
// Like Go's pclntab: the frames of the function itself cost a few bytes a
// row, and only inlined calls have nodes.
#include "pcln.h"

#include "llvm/TargetParser/Triple.h"
#include "llvm/MC/MCContext.h"
#include "llvm/MC/MCDisassembler/MCDisassembler.h"
#include "llvm/MC/MCInst.h"
#include "llvm/MC/MCInstrDesc.h"
#include "llvm/MC/MCInstrInfo.h"
#include "llvm/MC/MCSubtargetInfo.h"
#include "llvm/MC/TargetRegistry.h"
#include "llvm/Target/TargetMachine.h"

#include <algorithm>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <map>
#include <string>
#include <tuple>
#include <unordered_map>
#include <vector>

#include "llvm/ADT/SmallString.h"
#include "llvm/DebugInfo/DIContext.h"
#include "llvm/DebugInfo/DWARF/DWARFContext.h"
#include "llvm/IR/Constants.h"
#include "llvm/IR/DebugInfoMetadata.h"
#include "llvm/IR/DerivedTypes.h"
#include "llvm/IR/Function.h"
#include "llvm/IR/GlobalVariable.h"
#include "llvm/IR/Instructions.h"
#include "llvm/IR/LegacyPassManager.h"
#include "llvm/IR/Metadata.h"
#include "llvm/IR/Module.h"
#include "llvm/Object/ELFObjectFile.h"
#include "llvm/Object/ObjectFile.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/MemoryBuffer.h"
#include "llvm/Support/Path.h"
#include "llvm/Support/raw_ostream.h"
#include "llvm/Target/TargetMachine.h"

namespace goc_pcln {

namespace {

struct Strings {
  std::vector<std::string> list;
  std::unordered_map<std::string, uint32_t> ids;
  uint32_t id(const std::string& s) {
    auto it = ids.find(s);
    if (it != ids.end()) return it->second;
    uint32_t n = static_cast<uint32_t>(list.size());
    list.push_back(s);
    ids.emplace(s, n);
    return n;
  }
};

struct Inl {
  uint32_t name, file, line, col, parent;
  bool operator<(const Inl& o) const {
    return std::tie(name, file, line, col, parent) <
           std::tie(o.name, o.file, o.line, o.col, o.parent);
  }
};

void put_u32(std::string& b, uint32_t v) {
  for (int i = 0; i < 4; ++i) b.push_back(static_cast<char>((v >> (8 * i)) & 0xff));
}

void put_varint(std::string& b, uint64_t v) {
  while (v >= 0x80) {
    b.push_back(static_cast<char>((v & 0x7f) | 0x80));
    v >>= 7;
  }
  b.push_back(static_cast<char>(v));
}

struct FuncSym {
  std::string name;
  uint64_t addr;
  uint64_t size;
  uint64_t section;
};

// The function symbols the table covers, with their sizes (Mach-O symbols
// have none: up to the next symbol in the section, or the section's end).
std::vector<FuncSym> function_symbols(const llvm::object::ObjectFile& obj,
                                      const std::unordered_map<std::string, std::string>& want) {
  struct Raw {
    std::string name;
    uint64_t addr;
    uint64_t size;  // 0 = unknown
    uint64_t section;
    bool wanted;
  };
  std::vector<Raw> raw;
  std::unordered_map<uint64_t, uint64_t> sect_end;
  for (const llvm::object::SectionRef& sec : obj.sections()) {
    sect_end[sec.getIndex()] = sec.getAddress() + sec.getSize();
  }
  for (const llvm::object::SymbolRef& sym : obj.symbols()) {
    auto name = sym.getName();
    auto addr = sym.getAddress();
    auto sec = sym.getSection();
    if (!name || !addr || !sec || *sec == obj.section_end()) {
      if (!name) llvm::consumeError(name.takeError());
      if (!addr) llvm::consumeError(addr.takeError());
      if (!sec) llvm::consumeError(sec.takeError());
      continue;
    }
    if (!(*sec)->isText()) continue;
    uint64_t size = 0;
    if (llvm::isa<llvm::object::ELFObjectFileBase>(&obj)) {
      size = llvm::object::ELFSymbolRef(sym).getSize();
    }
    std::string n = name->str();
    // Mach-O C symbols carry a leading underscore.
    if (obj.isMachO() && !n.empty() && n[0] == '_') n.erase(0, 1);
    raw.push_back(Raw{n, *addr, size, (*sec)->getIndex(), want.count(n) != 0});
  }
  std::sort(raw.begin(), raw.end(), [](const Raw& a, const Raw& b) {
    return a.section != b.section ? a.section < b.section : a.addr < b.addr;
  });
  std::vector<FuncSym> out;
  for (size_t i = 0; i < raw.size(); ++i) {
    if (!raw[i].wanted) continue;
    uint64_t size = raw[i].size;
    if (size == 0) {
      uint64_t end = sect_end[raw[i].section];
      for (size_t j = i + 1; j < raw.size(); ++j) {
        if (raw[j].section != raw[i].section) break;
        if (raw[j].addr > raw[i].addr) {
          end = raw[j].addr;
          break;
        }
      }
      size = end - raw[i].addr;
    }
    if (size == 0) continue;
    out.push_back(FuncSym{raw[i].name, raw[i].addr, size, raw[i].section});
  }
  return out;
}

}  // namespace

std::vector<std::string> externalize_functions(llvm::Module& mod) {
  std::vector<std::string> names;
  // Each function's display name, from its DISubprogram: the fallback when
  // the object's DWARF lookup finds the line but not the subprogram (seen
  // on ELF objects), so a frame never shows a link name.
  llvm::NamedMDNode* disp = mod.getOrInsertNamedMetadata("goc.pcln.names");
  for (llvm::Function& f : mod) {
    if (f.isDeclarationForLinker() || !f.getSubprogram()) continue;
    if (f.hasLocalLinkage()) {
      // Hidden: never exported from the executable; only pcln.o's pointer
      // to it needs the symbol. Optimization is done, so internal linkage
      // has already bought what it could.
      f.setLinkage(llvm::GlobalValue::ExternalLinkage);
      f.setVisibility(llvm::GlobalValue::HiddenVisibility);
      f.setDSOLocal(true);
    }
    names.push_back(f.getName().str());
    llvm::LLVMContext& ctx = mod.getContext();
    disp->addOperand(llvm::MDNode::get(
        ctx, {llvm::MDString::get(ctx, f.getName()),
              llvm::MDString::get(ctx, f.getSubprogram()->getName())}));
  }
  return names;
}

// The offsets, from the function's start, of its call instructions: a
// frame's return address and a check's failure point at one. false when
// the function could not be decoded (its columns are then all kept).
class CallFinder {
 public:
  CallFinder(llvm::TargetMachine* tm, const llvm::object::ObjectFile& obj) : mii_(tm->getMCInstrInfo()) {
    const llvm::MCSubtargetInfo* sti = tm->getMCSubtargetInfo();
    ctx_ = std::make_unique<llvm::MCContext>(tm->getTargetTriple(), tm->getMCAsmInfo(),
                                             tm->getMCRegisterInfo(), sti);
    dis_.reset(tm->getTarget().createMCDisassembler(*sti, *ctx_));
    for (const llvm::object::SectionRef& sec : obj.sections()) {
      if (!sec.isText()) continue;
      auto data = sec.getContents();
      if (!data) {
        llvm::consumeError(data.takeError());
        continue;
      }
      text_[sec.getIndex()] = {sec.getAddress(), *data};
    }
  }

  bool calls(const FuncSym& f, std::vector<uint64_t>* out) const {
    out->clear();
    auto it = text_.find(f.section);
    if (!dis_ || !mii_ || it == text_.end()) return false;
    uint64_t base = it->second.first;
    llvm::StringRef data = it->second.second;
    if (f.addr < base || f.addr - base + f.size > data.size()) return false;
    llvm::ArrayRef<uint8_t> bytes(reinterpret_cast<const uint8_t*>(data.data()) + (f.addr - base), f.size);
    for (uint64_t off = 0; off < f.size;) {
      llvm::MCInst inst;
      uint64_t len = 0;
      if (dis_->getInstruction(inst, len, bytes.slice(off), f.addr + off, llvm::nulls()) !=
              llvm::MCDisassembler::Success ||
          len == 0) {
        return false;
      }
      if (mii_->get(inst.getOpcode()).isCall()) out->push_back(off);
      off += len;
    }
    return true;
  }

 private:
  const llvm::MCInstrInfo* mii_;
  std::unique_ptr<llvm::MCContext> ctx_;
  std::unique_ptr<llvm::MCDisassembler> dis_;
  std::unordered_map<uint64_t, std::pair<uint64_t, llvm::StringRef>> text_;
};

// extract's output, for one object: numbers as varints, names as indexes
// into string lists of its own, so that merge need not see the object.
struct Reader {
  llvm::StringRef b;
  size_t at = 0;
  bool bad = false;
  uint64_t num() {
    uint64_t v = 0;
    for (int shift = 0; shift < 64; shift += 7) {
      if (at >= b.size()) break;
      uint8_t c = static_cast<uint8_t>(b[at++]);
      v |= uint64_t(c & 0x7f) << shift;
      if (!(c & 0x80)) return v;
    }
    bad = true;
    return 0;
  }
  std::string str() {
    uint64_t n = num();
    if (bad || n > b.size() - at) {
      bad = true;
      return "";
    }
    std::string s = b.substr(at, n).str();
    at += n;
    return s;
  }
};

void put_str(std::string& b, const std::string& s) {
  put_varint(b, s.size());
  b += s;
}

std::string extract(llvm::Module& mod, llvm::TargetMachine* tm, llvm::StringRef object,
                    const std::vector<std::string>& func_names, std::string* table) {
  std::unordered_map<std::string, std::string> want;
  for (const std::string& n : func_names) want.emplace(n, n);
  if (llvm::NamedMDNode* disp = mod.getNamedMetadata("goc.pcln.names")) {
    for (llvm::MDNode* pair : disp->operands()) {
      auto* l = llvm::dyn_cast<llvm::MDString>(pair->getOperand(0));
      auto* d = llvm::dyn_cast<llvm::MDString>(pair->getOperand(1));
      if (l && d && !d->getString().empty()) want[l->getString().str()] = d->getString().str();
    }
  }

  std::vector<uint64_t> call_offs;
  size_t stats_undecoded = 0;

  Strings strs;
  Strings files;
  strs.id("");
  auto file_of = [&](const std::string& path) -> uint32_t { return files.id(path); };
  auto bad = [](const std::string& s) { return s == llvm::DILineInfo::BadString ? std::string() : s; };

  llvm::DILineInfoSpecifier spec(
      llvm::DILineInfoSpecifier::FileLineInfoKind::AbsoluteFilePath,
      llvm::DILineInfoSpecifier::FunctionNameKind::ShortName);

  struct Row {
    uint64_t off;
    uint32_t node, line, col;
  };
  size_t nfuncs = 0;
  std::string funcs_out;

  auto obj = llvm::object::ObjectFile::createObjectFile(
      llvm::MemoryBufferRef(object, "goc-program.o"));
  if (!obj) {
    return "goc.pcln: reading the object: " + llvm::toString(obj.takeError());
  }
  std::unique_ptr<llvm::DWARFContext> dwarf = llvm::DWARFContext::create(**obj);
  std::vector<FuncSym> funcs = function_symbols(**obj, want);
  CallFinder call_finder(tm, **obj);
  for (const FuncSym& f : funcs) {
    llvm::object::SectionedAddress lo{f.addr, f.section};
    llvm::DILineInfoTable lines = dwarf->getLineInfoForAddressRange(lo, f.size, spec);
    std::vector<uint64_t> starts;
    starts.push_back(0);
    for (const auto& row : lines) {
      if (row.first >= f.addr && row.first < f.addr + f.size) starts.push_back(row.first - f.addr);
    }
    std::sort(starts.begin(), starts.end());
    starts.erase(std::unique(starts.begin(), starts.end()), starts.end());

    uint32_t fname = UINT32_MAX, ffile = UINT32_MAX;
    std::vector<Inl> inl;
    std::map<Inl, uint32_t> inl_ids;
    std::vector<Row> rows;
    bool first = true;
    uint32_t last_node = UINT32_MAX, last_line = UINT32_MAX, last_col = UINT32_MAX;
    for (uint64_t off : starts) {
      llvm::DIInliningInfo fr = dwarf->getInliningInfoForAddress({f.addr + off, f.section}, spec);
      uint32_t n = fr.getNumberOfFrames();
      if (n == 0) continue;
      const llvm::DILineInfo& outer = fr.getFrame(n - 1);
      if (fname == UINT32_MAX) {
        // The function's own name from its DISubprogram in the IR, never
        // the DWARF lookup's guess.
        fname = strs.id(want[f.name].empty() ? bad(outer.FunctionName) : want[f.name]);
        ffile = file_of(bad(outer.FileName));
      }
      // Frames n-2 .. 0 were inlined, each into the next: its node holds
      // its own name and file and where it was called in the next.
      uint32_t node = 0;
      for (uint32_t k = n - 1; k-- > 0;) {
        const llvm::DILineInfo& callee = fr.getFrame(k);
        const llvm::DILineInfo& at = fr.getFrame(k + 1);
        Inl in{strs.id(bad(callee.FunctionName)), file_of(bad(callee.FileName)), at.Line,
               at.Column, node};
        auto it = inl_ids.find(in);
        if (it == inl_ids.end()) {
          inl.push_back(in);
          it = inl_ids.emplace(in, static_cast<uint32_t>(inl.size())).first;
        }
        node = it->second;
      }
      const llvm::DILineInfo& inner = fr.getFrame(0);
      if (!first && node == last_node && inner.Line == last_line && inner.Column == last_col) continue;
      rows.push_back(Row{off, node, inner.Line, inner.Column});
      first = false;
      last_node = node;
      last_line = inner.Line;
      last_col = inner.Column;
    }
    if (fname == UINT32_MAX) {
      fname = strs.id(want[f.name]);
      ffile = files.id("");
    }
    // A column is reported only at calls: a row that covers no call
    // instruction gets column 0 ("not known") rather than one that may
    // belong to another expression on its line, and rows that then match
    // their predecessor merge (Spec34.2.3, 1.1).
    if (call_finder.calls(f, &call_offs)) {
      std::vector<Row> kept;
      size_t ci = 0;
      for (size_t j = 0; j < rows.size(); ++j) {
        uint64_t end = j + 1 < rows.size() ? rows[j + 1].off : f.size;
        while (ci < call_offs.size() && call_offs[ci] < rows[j].off) ++ci;
        Row r = rows[j];
        if (!(ci < call_offs.size() && call_offs[ci] < end)) r.col = 0;
        if (!kept.empty() && kept.back().node == r.node && kept.back().line == r.line &&
            kept.back().col == r.col) {
          continue;
        }
        kept.push_back(r);
      }
      rows = std::move(kept);
    } else {
      ++stats_undecoded;
    }
    ++nfuncs;
    put_str(funcs_out, f.name);
    put_varint(funcs_out, f.size);
    put_varint(funcs_out, fname);
    put_varint(funcs_out, ffile);
    put_varint(funcs_out, inl.size());
    for (const Inl& in : inl) {
      for (uint32_t v : {in.name, in.file, in.line, in.col, in.parent}) put_varint(funcs_out, v);
    }
    put_varint(funcs_out, rows.size());
    for (const Row& r : rows) {
      put_varint(funcs_out, r.off);
      for (uint32_t v : {r.node, r.line, r.col}) put_varint(funcs_out, v);
    }
  }
  for (const Strings* l : {&strs, &files}) {
    put_varint(*table, l->list.size());
    for (const std::string& x : l->list) put_str(*table, x);
  }
  put_varint(*table, stats_undecoded);
  put_varint(*table, nfuncs);
  *table += funcs_out;
  return "";
}

std::string merge(llvm::Module& mod, llvm::TargetMachine* tm, const std::vector<llvm::StringRef>& tables,
                  const std::vector<std::pair<std::string, std::string>>& display_files, const char* out_path) {
  // Absolute source path -> display path (compiler/codegen_debug.goc).
  std::unordered_map<std::string, std::string> display(display_files.begin(), display_files.end());
  Strings strs;
  Strings files;
  strs.id("");
  auto file_of = [&](const std::string& path) -> uint32_t {
    if (path.empty()) return files.id("");
    std::string d;
    auto it = display.find(path);
    if (it != display.end()) {
      d = it->second;
    } else {
      llvm::SmallString<256> norm(path);
      llvm::sys::path::remove_dots(norm, true);
      it = display.find(std::string(norm));
      d = it != display.end() ? it->second : llvm::sys::path::filename(path).str();
    }
    return files.id(d);
  };
  struct FuncOut {
    uint32_t size, blob, blob_len, name, file;
  };
  struct Row {
    uint64_t off;
    uint32_t node, line, col;
  };
  std::vector<FuncOut> fouts;
  std::vector<std::string> fnames;
  std::vector<std::string> inl_blobs;      // per function: its inline nodes
  std::vector<std::vector<Row>> func_rows;  // per function: its rows
  size_t stats_nrows = 0, stats_ninl = 0, stats_undecoded = 0;
  for (llvm::StringRef table : tables) {
    Reader in{table};
    std::vector<uint32_t> smap, fmap;
    for (uint64_t n = in.num(); n > 0 && !in.bad; --n) smap.push_back(strs.id(in.str()));
    for (uint64_t n = in.num(); n > 0 && !in.bad; --n) fmap.push_back(file_of(in.str()));
    auto at = [&](const std::vector<uint32_t>& m) -> uint32_t {
      uint64_t i = in.num();
      if (i >= m.size()) {
        in.bad = true;
        return 0;
      }
      return m[i];
    };
    stats_undecoded += in.num();
    for (uint64_t n = in.num(); n > 0 && !in.bad; --n) {
      std::string link = in.str();
      uint32_t size = static_cast<uint32_t>(in.num());
      uint32_t name = at(smap);
      uint32_t file = at(fmap);
      std::string blob;
      uint64_t ninl = in.num();
      put_varint(blob, ninl);
      for (uint64_t k = 0; k < ninl && !in.bad; ++k) {
        put_varint(blob, at(smap));
        put_varint(blob, at(fmap));
        for (int j = 0; j < 3; ++j) put_varint(blob, in.num());
      }
      stats_ninl += ninl;
      std::vector<Row> rows;
      for (uint64_t k = in.num(); k > 0 && !in.bad; --k) {
        Row r;
        r.off = in.num();
        r.node = static_cast<uint32_t>(in.num());
        r.line = static_cast<uint32_t>(in.num());
        r.col = static_cast<uint32_t>(in.num());
        rows.push_back(r);
      }
      stats_nrows += rows.size();
      inl_blobs.push_back(std::move(blob));
      func_rows.push_back(std::move(rows));
      fouts.push_back(FuncOut{size, 0, 0, name, file});
      fnames.push_back(std::move(link));
    }
    if (in.bad) return "goc.pcln: a damaged table";
  }

  // Rows: offsets in units of the instruction size where it is fixed
  // (arm64), unless some row breaks it; the node only when it changes.
  uint32_t quantum = llvm::Triple(mod.getTargetTriple()).isAArch64() ? 4 : 1;
  for (const auto& rows : func_rows) {
    for (const Row& r : rows) {
      if (r.off % quantum != 0) quantum = 1;
    }
  }
  std::string blobs;
  size_t stats_inl_bytes = 0, stats_row_bytes = 0, stats_colonly = 0;
  for (size_t i = 0; i < fouts.size(); ++i) {
    std::string blob = inl_blobs[i];
    stats_inl_bytes += blob.size();
    size_t before = blob.size();
    uint64_t prev_off = 0;
    uint32_t prev_line = 0, prev_node = 0;
    for (const Row& r : func_rows[i]) {
      if (r.node == prev_node && r.line == prev_line && &r != &func_rows[i][0]) ++stats_colonly;
      put_varint(blob, (r.off - prev_off) / quantum);
      int64_t dl = int64_t(r.line) - int64_t(prev_line);
      uint64_t zl = (uint64_t(dl) << 1) ^ uint64_t(dl >> 63);
      bool changed = r.node != prev_node;
      put_varint(blob, (zl << 1) | (changed ? 1 : 0));
      if (changed) put_varint(blob, r.node);
      put_varint(blob, r.col);
      prev_off = r.off;
      prev_line = r.line;
      prev_node = r.node;
    }
    stats_row_bytes += blob.size() - before;
    fouts[i].blob = static_cast<uint32_t>(blobs.size());
    fouts[i].blob_len = static_cast<uint32_t>(blob.size());
    blobs += blob;
  }

  // File names are strings too; then every string gets its offset.
  for (const std::string& x : files.list) strs.id(x);
  std::string strtab;
  std::vector<uint32_t> str_off;
  for (const std::string& x : strs.list) {
    str_off.push_back(static_cast<uint32_t>(strtab.size()));
    strtab += x;
    strtab.push_back('\0');
  }
  std::vector<uint32_t> file_str;
  for (const std::string& x : files.list) file_str.push_back(str_off[strs.id(x)]);
  // Blobs name strings by index: one more table, index -> offset.
  std::string data = std::string("GOCPCL3\0", 8);
  const uint32_t header = 8 + 9 * 4;
  uint32_t funcs_off = header;
  uint32_t files_off = funcs_off + static_cast<uint32_t>(fouts.size()) * 20;
  uint32_t sidx_off = files_off + static_cast<uint32_t>(file_str.size()) * 4;
  uint32_t blobs_off = sidx_off + static_cast<uint32_t>(str_off.size()) * 4;
  uint32_t strs_off = blobs_off + static_cast<uint32_t>(blobs.size());
  uint32_t total = strs_off + static_cast<uint32_t>(strtab.size());
  put_u32(data, static_cast<uint32_t>(fouts.size()));
  put_u32(data, funcs_off);
  put_u32(data, static_cast<uint32_t>(file_str.size()));
  put_u32(data, files_off);
  put_u32(data, sidx_off);
  put_u32(data, blobs_off);
  put_u32(data, strs_off);
  put_u32(data, total);
  put_u32(data, quantum);
  for (const FuncOut& f : fouts) {
    put_u32(data, f.size);
    put_u32(data, f.blob);
    put_u32(data, f.blob_len);
    put_u32(data, str_off[f.name]);
    put_u32(data, f.file);
  }
  for (uint32_t off : file_str) put_u32(data, off);
  for (uint32_t off : str_off) put_u32(data, off);
  data += blobs;
  data += strtab;
  if (std::getenv("GOC_PCLN_STATS") != nullptr) {
    size_t inl_bytes = stats_inl_bytes, row_bytes = stats_row_bytes, nrows_total = stats_nrows,
           ninl = stats_ninl;
    std::fprintf(stderr,
                 "goc.pcln: %zu funcs (%zu B table), %zu files, %zu strings (%zu B index, %zu B text), "
                 "inline nodes %zu (%zu B), rows %zu (%zu B, %zu only change the column), %zu undecoded, total %zu B\n",
                 fouts.size(), fouts.size() * 20, file_str.size(), str_off.size(), str_off.size() * 4,
                 strtab.size(), ninl, inl_bytes, nrows_total, row_bytes, stats_colonly, stats_undecoded, data.size());
  }

  // pcln.o: the data, the function pointers, and the root the runtime finds.
  llvm::LLVMContext& ctx = mod.getContext();
  llvm::Module pm("goc_pcln", ctx);
  pm.setTargetTriple(mod.getTargetTriple());
  pm.setDataLayout(mod.getDataLayout());
  auto* ptr = llvm::PointerType::getUnqual(ctx);
  auto* bytes = llvm::ConstantDataArray::get(
      ctx, llvm::ArrayRef<uint8_t>(reinterpret_cast<const uint8_t*>(data.data()), data.size()));
  auto* gdata = new llvm::GlobalVariable(pm, bytes->getType(), true,
                                         llvm::GlobalValue::PrivateLinkage, bytes, "goc_pcln_data");
  gdata->setAlignment(llvm::Align(4));
  std::vector<llvm::Constant*> fptrs;
  auto* fty = llvm::FunctionType::get(llvm::Type::getVoidTy(ctx), false);
  for (const std::string& n : fnames) {
    llvm::Function* decl = llvm::Function::Create(fty, llvm::GlobalValue::ExternalLinkage, n, pm);
    decl->setVisibility(llvm::GlobalValue::HiddenVisibility);
    decl->setDSOLocal(true);
    fptrs.push_back(decl);
  }
  auto* aty = llvm::ArrayType::get(ptr, fptrs.size());
  auto* gfuncs = new llvm::GlobalVariable(pm, aty, true, llvm::GlobalValue::PrivateLinkage,
                                          llvm::ConstantArray::get(aty, fptrs), "goc_pcln_funcs");
  auto* rty = llvm::StructType::get(ctx, {ptr, ptr});
  auto* root = new llvm::GlobalVariable(
      pm, rty, true, llvm::GlobalValue::ExternalLinkage,
      llvm::ConstantStruct::get(rty, {gfuncs, gdata}), "goc_pcln");
  root->setVisibility(llvm::GlobalValue::HiddenVisibility);
  // This object has only data, and the runtime's first function comes right
  // after it: some code keeps ld64.lld from hiding that function's unwind info.
  // See runtime/asm/goc_macho_text.h.
  // TODO(lld-empty-text): remove when ld64.lld is fixed.
  if (pm.getTargetTriple().isOSBinFormatMachO()) {
    llvm::Function* text = llvm::Function::Create(fty, llvm::GlobalValue::InternalLinkage, "goc_pcln_text", pm);
    llvm::ReturnInst::Create(ctx, llvm::BasicBlock::Create(ctx, "", text));
  }

  std::error_code ec;
  llvm::raw_fd_ostream dest(out_path, ec, llvm::sys::fs::OF_None);
  if (ec) return std::string("goc.pcln: could not open ") + out_path + ": " + ec.message();
  llvm::legacy::PassManager pass;
  if (tm->addPassesToEmitFile(pass, dest, nullptr, llvm::CodeGenFileType::ObjectFile)) {
    return "goc.pcln: the target machine cannot emit an object file";
  }
  pass.run(pm);
  dest.flush();
  if (dest.has_error()) {
    std::string em = dest.error().message();
    dest.clear_error();
    return "goc.pcln: writing " + std::string(out_path) + ": " + em;
  }
  return "";
}

std::vector<std::pair<std::string, std::string>> display_files(llvm::Module& mod) {
  std::vector<std::pair<std::string, std::string>> out;
  if (llvm::NamedMDNode* files = mod.getNamedMetadata("goc.pcln.files")) {
    for (llvm::MDNode* pair : files->operands()) {
      if (pair->getNumOperands() != 2) continue;
      auto* a = llvm::dyn_cast<llvm::MDString>(pair->getOperand(0));
      auto* d = llvm::dyn_cast<llvm::MDString>(pair->getOperand(1));
      if (a && d) out.emplace_back(a->getString().str(), d->getString().str());
    }
  }
  return out;
}

std::string build(llvm::Module& mod, llvm::TargetMachine* tm, const std::vector<llvm::StringRef>& objects,
                  const std::vector<std::string>& func_names, const char* out_path) {
  std::vector<std::string> tables(objects.size());
  std::vector<llvm::StringRef> refs;
  for (size_t i = 0; i < objects.size(); ++i) {
    std::string err = extract(mod, tm, objects[i], func_names, &tables[i]);
    if (!err.empty()) return err;
    refs.push_back(tables[i]);
  }
  return merge(mod, tm, refs, display_files(mod), out_path);
}

}  // namespace goc_pcln
