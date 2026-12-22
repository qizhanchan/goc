// Minimal Clang-driven C header manifest for the self-hosted front end.
// It parses one header with libclang and prints a line-based
// manifest that compiler/cpp.goc can consume without linking Clang:
//
//   F|name|ret|p1:T,p2:T|variadic
//   S|name|f1:T,f2:T
//   E|name|CONST=val,...
//   Y|name            (the function F|name is declared in a system header)
//
// Types are canonical scalar spellings (i8/u8/..., f32/f64, bool, void),
// `cstr` for `const char*`, `ptr:T` for other pointers, or `name:Tag` for
// records we don't lower yet.
#include <clang-c/Index.h>

#include <cctype>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>
#include <vector>

#include <fcntl.h>
#include <sys/file.h>
#include <sys/stat.h>
#include <unistd.h>
#include <limits.h>
#ifdef __APPLE__
#include <mach-o/dyld.h>
#endif
#include <set>
#include <map>

static std::string type_str(CXType t);
namespace cxx {
std::string dotted(std::string q);
}

static bool is_const_char(CXType t) {
  if (t.kind != CXType_Char_S && t.kind != CXType_Char_U)
    return false;
  return clang_isConstQualifiedType(t);
}

// sized_typedef: "usz" / "isz" for the pointer-width C typedefs Spec30 maps
// to uint / int (size_t, uintptr_t; ssize_t, ptrdiff_t, intptr_t), found by
// walking the type's sugar; "" for anything else. Only on 64-bit targets,
// where they are as wide as goc's int (wasm32 keeps the u32 they are).
static std::string sized_typedef(CXType t) {
  for (int guard = 0; guard < 32; guard++) {
    if (t.kind == CXType_Elaborated) {
      t = clang_Type_getNamedType(t);
      continue;
    }
    if (t.kind != CXType_Typedef) return "";
    CXString s = clang_getTypedefName(t);
    std::string n = clang_getCString(s) ? clang_getCString(s) : "";
    clang_disposeString(s);
    if (clang_Type_getSizeOf(t) == 8) {
      if (n == "size_t" || n == "uintptr_t" || n == "__darwin_size_t") return "usz";
      if (n == "ssize_t" || n == "ptrdiff_t" || n == "intptr_t" || n == "__darwin_ssize_t") return "isz";
    }
    t = clang_getTypedefDeclUnderlyingType(clang_getTypeDeclaration(t));
  }
  return "";
}

static std::string type_str(CXType t) {
  std::string sized = sized_typedef(t);
  if (!sized.empty()) return sized;
  // A pointer's pointee keeps its sugar (size_t*), so look at it before
  // the pointer type is canonicalized.
  {
    CXType d = t;
    for (int guard = 0; guard < 32 && (d.kind == CXType_Elaborated || d.kind == CXType_Typedef); guard++)
      d = d.kind == CXType_Elaborated ? clang_Type_getNamedType(d)
                                      : clang_getTypedefDeclUnderlyingType(clang_getTypeDeclaration(d));
    if (d.kind == CXType_Pointer) {
      CXType p = clang_getPointeeType(d);
      std::string ps = sized_typedef(p);
      if (!ps.empty())
        return (clang_isConstQualifiedType(p) ? "cptr:" : "ptr:") + ps;
    }
  }
  t = clang_getCanonicalType(t);
  switch (t.kind) {
    case CXType_Void: return "void";
    case CXType_Bool: return "bool";
    case CXType_Char_S:
    case CXType_SChar: return "i8";
    case CXType_Char_U:
    case CXType_UChar: return "u8";
    case CXType_Short: return "i16";
    case CXType_UShort: return "u16";
    case CXType_Int: return "i32";
    case CXType_UInt: return "u32";
    case CXType_Long: {
      long long sz = clang_Type_getSizeOf(t);
      return sz == 4 ? "i32" : "i64";
    }
    case CXType_LongLong: return "i64";
    case CXType_ULong: {
      long long sz = clang_Type_getSizeOf(t);
      return sz == 4 ? "u32" : "u64";
    }
    case CXType_ULongLong: return "u64";
    case CXType_Float: return "f32";
    case CXType_Double: return "f64";
    case CXType_Enum: {
      CXCursor decl = clang_getTypeDeclaration(t);
      CXType ut = clang_getEnumDeclIntegerType(decl);
      if (ut.kind != CXType_Invalid && ut.kind != CXType_Enum) {
        std::string s = type_str(ut);
        if (s != "?") return s;
      }
      return "i32";
    }
    case CXType_Pointer: {
      CXType p = clang_getPointeeType(t);
      CXType cp = clang_getCanonicalType(p);
      if (cp.kind == CXType_FunctionProto || cp.kind == CXType_FunctionNoProto)
        return "fnptr";
      if (is_const_char(p)) return "cstr";
      bool c = clang_isConstQualifiedType(p) ? true : false;
      return (c ? "cptr:" : "ptr:") + type_str(p);
    }
    case CXType_Typedef:
      return type_str(clang_getTypedefDeclUnderlyingType(clang_getTypeDeclaration(t)));
    case CXType_Elaborated: return type_str(clang_Type_getNamedType(t));
    case CXType_Record: {
      CXString s = clang_getTypeSpelling(t);
      std::string n = clang_getCString(s) ? clang_getCString(s) : "";
      clang_disposeString(s);
      while (n.rfind("const ", 0) == 0 || n.rfind("volatile ", 0) == 0)
        n = n.substr(n.find(' ') + 1);
      if (n.rfind("struct ", 0) == 0) n = n.substr(7);
      else if (n.rfind("union ", 0) == 0) n = n.substr(6);
      else if (n.rfind("enum ", 0) == 0) n = n.substr(5);
      return "name:" + cxx::dotted(n);
    }
    default: return "?";
  }
}

static std::string cursor_name(CXCursor c) {
  CXString s = clang_getCursorSpelling(c);
  std::string out = clang_getCString(s) ? clang_getCString(s) : "";
  clang_disposeString(s);
  return out;
}

struct Ctx {
  std::string out;
  std::string main_header;
  CXTranslationUnit tu;
  std::map<std::string, long long> macros;
  std::string wrap_src;
  // Wrapper functions, one per symbol, so a wrapper that does not compile
  // can be dropped with its manifest lines.
  std::vector<std::pair<std::string, std::string>> wrap_units;
  std::vector<std::string> static_names;
  std::set<std::string> seen_funcs;
  std::set<std::string> seen_structs;
  std::set<std::string> seen_enums;
  // The system include directories (resolved): the SDK or /usr/include
  // and clang's own headers. A function declared under one is the C
  // library's (32 2.4).
  std::vector<std::string> sys_dirs;
};

static std::string cursor_file(CXCursor c);
static std::string type_str(CXType t);

// def_hash: a hash of the tokens of a definition (a class, an inline
// function), for 32 2.16 #3: one name in a build has one definition. Two
// imports that show different tokens under one name are an error.
static std::string def_hash(CXCursor c) {
  CXTranslationUnit tu = clang_Cursor_getTranslationUnit(c);
  CXToken* toks = nullptr;
  unsigned n = 0;
  clang_tokenize(tu, clang_getCursorExtent(c), &toks, &n);
  unsigned long long h = 1469598103934665603ULL;
  for (unsigned i = 0; i < n; i++) {
    CXString s = clang_getTokenSpelling(tu, toks[i]);
    const char* p = clang_getCString(s);
    for (; p && *p; p++) {
      h ^= static_cast<unsigned char>(*p);
      h *= 1099511628211ULL;
    }
    h ^= ' ';
    h *= 1099511628211ULL;
    clang_disposeString(s);
  }
  if (toks) clang_disposeTokens(tu, toks, n);
  char buf[32];
  std::snprintf(buf, sizeof(buf), "%016llx", h);
  return buf;
}
struct Ctx;
static void emit_c_record(Ctx* ctx, CXCursor c, const std::string& name, bool isUnion);

// Whether file is a header of the C library or POSIX (32 2.4): under a
// system include directory, one of the standard's headers or a private
// header they are split into (`sys/`, `bits/`, Darwin's `_ctype.h`). Other
// libraries the SDK happens to ship (sqlite3.h, zlib.h) are not.
static bool c_library_file(const Ctx* ctx, const std::string& file) {
  static const std::set<std::string> std_headers = {
      "assert.h", "complex.h", "ctype.h", "errno.h", "fenv.h", "float.h", "inttypes.h", "iso646.h",
      "limits.h", "locale.h", "math.h", "setjmp.h", "signal.h", "stdalign.h", "stdarg.h",
      "stdatomic.h", "stdbool.h", "stddef.h", "stdint.h", "stdio.h", "stdlib.h", "stdnoreturn.h",
      "string.h", "tgmath.h", "threads.h", "time.h", "uchar.h", "wchar.h", "wctype.h",
      // POSIX
      "aio.h", "arpa", "cpio.h", "dirent.h", "dlfcn.h", "fcntl.h", "fnmatch.h", "glob.h", "grp.h",
      "iconv.h", "langinfo.h", "libgen.h", "monetary.h", "mqueue.h", "netdb.h", "net", "netinet",
      "nl_types.h", "poll.h", "pthread.h", "pwd.h", "regex.h", "sched.h", "search.h", "semaphore.h",
      "spawn.h", "strings.h", "syslog.h", "tar.h", "termios.h", "ulimit.h", "unistd.h", "utime.h",
      "utmpx.h", "wordexp.h", "sys", "bits", "machine", "arm", "i386", "secure", "malloc", "pthread",
      "_types", "gnu", "asm", "asm-generic", "xlocale"};
  for (const std::string& d : ctx->sys_dirs) {
    if (d.empty() || file.compare(0, d.size(), d) != 0) continue;
    std::string rel = file.substr(d.size());
    if (rel.compare(0, 12, "usr/include/") == 0) rel = rel.substr(12);
    if (rel.compare(0, 8, "include/") == 0) return true;  // clang's own headers
    std::string first = rel.substr(0, rel.find('/'));
    if (std_headers.count(first) || (!first.empty() && first[0] == '_')) return true;
  }
  return false;
}

// emit_c_record gives a C struct or union its layout and members (32 2.8,
// 2.10): `C|name|size|align|t` (`tu` for a union: trivially copyable, all
// zero is its zero value) and a `G|name|field|type|offset[|flags]` line
// per member of scalar or pointer type at a byte offset (bit-fields, nested
// records and arrays are not members goc can name).
static void emit_c_record(Ctx* ctx, CXCursor c, const std::string& name, bool isUnion) {
  CXType rt = clang_getCursorType(c);
  long long size = clang_Type_getSizeOf(rt);
  long long align = clang_Type_getAlignOf(rt);
  if (size <= 0 || align <= 0) return;
  std::string lines = "C|" + name + "|" + std::to_string(size) + "|" + std::to_string(align) + "|t" + (isUnion ? "u" : "") + "\n" +
                      "H|C:" + name + "|" + def_hash(c) + "\n";
  struct GCtx { std::string* lines; const std::string* name; } gc{&lines, &name};
  clang_visitChildren(c, [](CXCursor f, CXCursor, CXClientData d) -> CXChildVisitResult {
    auto* gc = static_cast<GCtx*>(d);
    if (clang_getCursorKind(f) != CXCursor_FieldDecl || clang_Cursor_isBitField(f)) return CXChildVisit_Continue;
    long long off = clang_Cursor_getOffsetOfField(f);
    std::string fname = cursor_name(f);
    if (off < 0 || off % 8 || fname.empty()) return CXChildVisit_Continue;
    CXType ft = clang_getCursorType(f);
    CXType cft = clang_getCanonicalType(ft);
    if (cft.kind == CXType_Record || cft.kind == CXType_ConstantArray || cft.kind == CXType_IncompleteArray)
      return CXChildVisit_Continue;
    std::string t = type_str(ft);
    if (t == "?" || t == "fnptr" || t.rfind("name:", 0) == 0) return CXChildVisit_Continue;
    if (t == "cstr") t = "cptr:i8";  // a member holds the pointer itself
    std::string flags = std::string(clang_isConstQualifiedType(ft) ? "c" : "") + (clang_isVolatileQualifiedType(ft) ? "v" : "");
    *gc->lines += "G|" + *gc->name + "|" + fname + "|" + t + "|" + std::to_string(off / 8) + (flags.empty() ? "" : "|" + flags) + "\n";
    return CXChildVisit_Continue;
  }, &gc);
  ctx->out += lines;
}

static std::string cursor_file(CXCursor c) {
  CXSourceLocation loc = clang_getCursorLocation(c);
  CXFile file;
  unsigned line, col, off;
  clang_getSpellingLocation(loc, &file, &line, &col, &off);
  // A name pasted together by a macro (`f_##n`) is spelled in no file: it
  // belongs to the one that uses the macro.
  if (!file) clang_getExpansionLocation(loc, &file, &line, &col, &off);
  if (!file) return "";
  CXString s = clang_getFileName(file);
  std::string out = clang_getCString(s) ? clang_getCString(s) : "";
  clang_disposeString(s);
  char resolved[PATH_MAX];
  if (!out.empty() && realpath(out.c_str(), resolved)) return resolved;
  return out;
}

// Parses one integer literal with integer suffixes; false on overflow or
// anything else in the spelling.
static bool parse_int_literal(std::string num, long long* v) {
  while (!num.empty() && (num.back() == 'L' || num.back() == 'l' || num.back() == 'U' || num.back() == 'u'))
    num.pop_back();
  if (num.empty()) return false;
  errno = 0;
  char* end = nullptr;
  long long x = std::strtoll(num.c_str(), &end, 0);
  if (!end || *end != 0 || errno == ERANGE) return false;
  *v = x;
  return true;
}

// Evaluates a token sequence that is exactly one integer literal, optionally
// negated once and wrapped in parentheses: `4`, `-1`, `(-2L)`, `((8))`.
// Anything else (`1 + 2`, `1 2`, `- -1`, a cast) is not a constant here.
static bool eval_int_seq(const std::vector<std::string>& ts, long long* value) {
  size_t lo = 0, hi = ts.size();
  while (hi - lo >= 2 && ts[lo] == "(" && ts[hi - 1] == ")") { lo++; hi--; }
  bool neg = false;
  if (hi > lo && ts[lo] == "-") { neg = true; lo++; }
  while (hi - lo >= 2 && ts[lo] == "(" && ts[hi - 1] == ")") { lo++; hi--; }
  if (hi - lo != 1) return false;
  long long v = 0;
  if (!parse_int_literal(ts[lo], &v)) return false;
  *value = neg ? -v : v;
  return true;
}

static std::vector<std::string> cursor_tokens(CXCursor c) {
  CXSourceRange range = clang_getCursorExtent(c);
  CXToken* toks = nullptr;
  unsigned n = 0;
  CXTranslationUnit tu = clang_Cursor_getTranslationUnit(c);
  clang_tokenize(tu, range, &toks, &n);
  std::vector<std::string> ts;
  for (unsigned i = 0; i < n; i++) {
    CXString sp = clang_getTokenSpelling(tu, toks[i]);
    ts.push_back(clang_getCString(sp) ? clang_getCString(sp) : "");
    clang_disposeString(sp);
  }
  clang_disposeTokens(tu, toks, n);
  return ts;
}

static bool parse_int_tokens(CXCursor c, long long* value) {
  std::vector<std::string> ts = cursor_tokens(c);
  if (ts.size() < 2) return false;
  ts.erase(ts.begin());  // the macro name
  return eval_int_seq(ts, value);
}

// A pointer-typed constant whose initializer Clang does not evaluate as an
// integer: `static void* const kNone = 0;`, `= (cb_t)0`, `= NULL`, or a known
// sentinel.  Only the whole initializer counts: an optional parenthesized
// cast, then one integer (or `NULL`, a sentinel, or an integer macro).
static bool cursor_int_fallback(CXCursor c, Ctx* ctx, long long* value) {
  std::vector<std::string> ts = cursor_tokens(c);
  size_t eq = 0;
  while (eq < ts.size() && ts[eq] != "=") eq++;
  if (eq >= ts.size()) return false;
  std::vector<std::string> init(ts.begin() + eq + 1, ts.end());
  while (!init.empty() && init.back() == ";") init.pop_back();
  // Drop one leading cast `( type-tokens )` when more follows it.
  if (init.size() >= 3 && init[0] == "(") {
    size_t depth = 0, close = 0;
    for (size_t i = 0; i < init.size(); i++) {
      if (init[i] == "(") depth++;
      else if (init[i] == ")" && --depth == 0) { close = i; break; }
    }
    bool isCast = close > 0 && close + 1 < init.size();
    for (size_t i = 1; isCast && i < close; i++)
      if (!(std::isalpha((unsigned char)init[i][0]) || init[i][0] == '_' || init[i] == "*")) isCast = false;
    if (isCast) init.erase(init.begin(), init.begin() + close + 1);
  }
  if (eval_int_seq(init, value)) return true;
  std::vector<std::string> core = init;
  while (core.size() >= 2 && core.front() == "(" && core.back() == ")") {
    core.erase(core.begin());
    core.pop_back();
  }
  if (core.size() != 1) return false;
  const std::string& t = core[0];
  if (t == "NULL" || t == "nullptr") { *value = 0; return true; }
  // Common destructor sentinels in C headers.
  if (t == "SQLITE_TRANSIENT") { *value = -1; return true; }
  if (t == "SQLITE_STATIC") { *value = 0; return true; }
  if (ctx->macros.count(t)) { *value = ctx->macros[t]; return true; }
  return false;
}

static std::string shell_quote(const std::string& s) {
  std::string out = "'";
  for (char ch : s) {
    if (ch == '\'') out += "'\\''";
    else out += ch;
  }
  out += "'";
  return out;
}

static bool wrapper_type_ok(const std::string& t) {
  // Function pointers, qualified ones too (`void (*const)(int)`), and
  // member pointers (05 P2).
  if (t.find("(*") != std::string::npos || t.find("::*") != std::string::npos) return false;
  if (t.find('[') != std::string::npos) return false;
  if (t.find("...") != std::string::npos) return false;
  return true;
}

static CXChildVisitResult visit(CXCursor c, CXCursor parent, CXClientData data) {
  Ctx* ctx = static_cast<Ctx*>(data);
  CXCursorKind k = clang_getCursorKind(c);
  if (k == CXCursor_MacroDefinition) {
    if (clang_Cursor_isMacroFunctionLike(c)) return CXChildVisit_Continue;
    std::string name = cursor_name(c);
    if (name.empty() || name.rfind("__", 0) == 0) return CXChildVisit_Continue;
    long long v = 0;
    if (!parse_int_tokens(c, &v)) return CXChildVisit_Continue;
    // Keep the manifest focused: project macros and SQLITE_* constants are
    // the ones C APIs expose as values (CBLAS and friends use enums).
    bool project = ctx->main_header.empty() || cursor_file(c) == ctx->main_header;
    if (!project && name.rfind("SQLITE_", 0) != 0) return CXChildVisit_Continue;
    ctx->macros[name] = v;
    ctx->out += "M|" + name + "|" + std::to_string(v) + "\n";
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_VarDecl) {
    std::string name = cursor_name(c);
    if (name.empty() || name.rfind("__", 0) == 0) return CXChildVisit_Continue;
    if (cursor_file(c) != ctx->main_header) return CXChildVisit_Continue;
    // Only `const` variables are constants; a mutable `static int n = 3;`
    // is state the C code may change.
    if (!clang_isConstQualifiedType(clang_getCursorType(c))) return CXChildVisit_Continue;
    long long v = 0;
    bool have = false;
    CXEvalResult ev = clang_Cursor_Evaluate(c);
    if (ev) {
      if (clang_EvalResult_getKind(ev) == CXEval_Int) {
        v = clang_EvalResult_getAsLongLong(ev);
        have = true;
      }
      clang_EvalResult_dispose(ev);
    }
    if (!have) have = cursor_int_fallback(c, ctx, &v);
    if (have) {
      std::string ty = type_str(clang_getCursorType(c));
      ctx->out += "V|" + name + "|" + ty + "|" + std::to_string(v) + "\n";
    }
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_FunctionDecl) {
    std::string name = cursor_name(c);
    if (name.empty() || name.rfind("__", 0) == 0) return CXChildVisit_Continue;
    if (ctx->seen_funcs.count(name)) return CXChildVisit_Continue;
    CXType ft = clang_getCursorType(c);
    if (clang_getResultType(ft).kind == CXType_Invalid) return CXChildVisit_Continue;
    std::string ret = type_str(clang_getResultType(ft));
    if (ret == "?") return CXChildVisit_Continue;
    int n = clang_getNumArgTypes(ft);
    if (n < 0) n = clang_Cursor_getNumArguments(c);
    if (n < 0) n = 0;
    std::string params;
    bool bad = false;
    for (int i = 0; i < n; i++) {
      CXType argT = clang_getArgType(ft, static_cast<unsigned>(i));
      if (argT.kind == CXType_Invalid)
        argT = clang_getCursorType(clang_Cursor_getArgument(c, i));
      std::string pt = type_str(argT);
      if (pt == "?") { bad = true; break; }
      if (i) params += ",";
      params += pt;
    }
    if (bad) return CXChildVisit_Continue;
    ctx->seen_funcs.insert(name);
    bool variadic = clang_isFunctionTypeVariadic(ft) ? true : false;
    std::string wrap;
    bool internal = clang_getCursorLinkage(c) == CXLinkage_Internal;
    // A `static` function has no symbol to link against: it is callable only
    // through a generated wrapper, made for the main header and for headers
    // beside it.  System-header inlines are left out of the manifest.
    std::string file = cursor_file(c);
    std::string mainDir = ctx->main_header.substr(0, ctx->main_header.rfind('/') + 1);
    bool projectFile = file == ctx->main_header ||
                       (!mainDir.empty() && file.compare(0, mainDir.size(), mainDir) == 0);
    if (internal && !projectFile) {
      ctx->seen_funcs.erase(name);
      return CXChildVisit_Continue;
    }
    if (!variadic && internal) {
      CXString rs = clang_getTypeSpelling(clang_getResultType(ft));
      std::string rsp = clang_getCString(rs) ? clang_getCString(rs) : "";
      clang_disposeString(rs);
      std::string sig = rsp + " gocw_" + name + "(";
      std::string call = name + "(";
      bool wok = wrapper_type_ok(rsp);
      for (int i = 0; i < n && wok; i++) {
        CXType argT = clang_getArgType(ft, static_cast<unsigned>(i));
        if (argT.kind == CXType_Invalid)
          argT = clang_getCursorType(clang_Cursor_getArgument(c, i));
        CXString ps = clang_getTypeSpelling(argT);
        std::string psp = clang_getCString(ps) ? clang_getCString(ps) : "";
        clang_disposeString(ps);
        if (!wrapper_type_ok(psp)) { wok = false; break; }
        if (i) { sig += ", "; call += ", "; }
        sig += psp + " arg" + std::to_string(i);
        call += "arg" + std::to_string(i);
      }
      sig += ")";
      call += ")";
      if (wok) {
        wrap = "gocw_" + name;
        ctx->static_names.push_back(name);
        ctx->wrap_units.push_back(
            {wrap, sig + " { " + (ret == "void" ? call + ";" : "return " + call + ";") + " }\n"});
      }
    }
    if (internal && wrap.empty()) return CXChildVisit_Continue;  // nothing to call
    ctx->out += "F|" + name + "|" + ret + "|" + params + "|" + (variadic ? "1" : "0");
    if (!wrap.empty()) ctx->out += "|" + wrap;
    ctx->out += "\n";
    if (clang_isCursorDefinition(c)) ctx->out += "H|F:" + name + "|" + def_hash(c) + "\n";
    // A declaration in a system header (the C library, POSIX): the
    // toolchain's list decides whether it is safe, not @trust (32 2.3, 2.4).
    if (c_library_file(ctx, file)) ctx->out += "Y|" + name + "\n";
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_StructDecl || k == CXCursor_UnionDecl) {
    std::string name = cursor_name(c);
    if (name.empty() || !clang_isCursorDefinition(c) || ctx->seen_structs.count(name))
      return CXChildVisit_Continue;
    std::string fields;
    struct FieldCtx { std::string* out; bool bad; } fc{&fields, false};
    clang_visitChildren(c, [](CXCursor f, CXCursor, CXClientData d) -> CXChildVisitResult {
      auto* fc = static_cast<FieldCtx*>(d);
      if (clang_getCursorKind(f) != CXCursor_FieldDecl) return CXChildVisit_Continue;
      std::string t = type_str(clang_getCursorType(f));
      if (t == "?") { fc->bad = true; return CXChildVisit_Break; }
      if (!fc->out->empty()) *fc->out += ",";
      *fc->out += cursor_name(f) + ":" + t;
      return CXChildVisit_Continue;
    }, &fc);
    if (!fc.bad) {
      ctx->seen_structs.insert(name);
      ctx->out += "S|" + name + "|" + fields + "\n";
      emit_c_record(ctx, c, name, k == CXCursor_UnionDecl);
    }
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_TypedefDecl) {
    // `typedef struct thing_s thing;`: Cpp.thing names Cpp.thing_s.
    std::string name = cursor_name(c);
    CXType ut = clang_getCanonicalType(clang_getTypedefDeclUnderlyingType(c));
    if (!name.empty() && ut.kind == CXType_Record) {
      std::string rs = type_str(ut);
      if (rs.rfind("name:", 0) == 0 && rs.substr(5) != name)
        ctx->out += "A|" + name + "|" + rs.substr(5) + "\n";
    }
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_EnumDecl) {
    std::string name = cursor_name(c);
    if (name.empty() || ctx->seen_enums.count(name)) return CXChildVisit_Continue;
    std::string vals;
    struct EnumCtx { std::string* out; } ec{&vals};
    clang_visitChildren(c, [](CXCursor e, CXCursor, CXClientData d) -> CXChildVisitResult {
      auto* ec = static_cast<EnumCtx*>(d);
      if (clang_getCursorKind(e) != CXCursor_EnumConstantDecl) return CXChildVisit_Continue;
      if (!ec->out->empty()) *ec->out += ",";
      *ec->out += cursor_name(e) + "=" + std::to_string(clang_getEnumConstantDeclValue(e));
      return CXChildVisit_Continue;
    }, &ec);
    if (!vals.empty()) {
      ctx->seen_enums.insert(name);
      ctx->out += "E|" + name + "|" + vals + "\n";
    }
    return CXChildVisit_Continue;
  }
  return CXChildVisit_Recurse;
}

#include "goc_clang_cxx.inc"

static uint64_t fnv1a(const std::string& s) {
  uint64_t h = 1469598103934665603ULL;
  for (unsigned char c : s) {
    h ^= c;
    h *= 1099511628211ULL;
  }
  return h;
}

static bool mkdir_p(const std::string& path);

// A directory only this user can write: ours, not a symlink, no group or
// world write. Anything else (another user's planted directory) is not
// used, since its archives and manifests would be linked into the program.
static bool private_dir(const std::string& path) {
  struct stat st;
  if (::lstat(path.c_str(), &st) != 0) return false;
  return S_ISDIR(st.st_mode) && st.st_uid == ::getuid() && (st.st_mode & 022) == 0;
}

// Where manifests, wrapper sources, archives and bitcode go: $GOCCACHE/clang,
// else ~/.cache/goc/clang, else a fresh private directory (mkdtemp) for
// this run only: never a fixed shared /tmp path. "" when none is usable.
static std::string cache_dir() {
  static std::string dir;
  static bool done = false;
  if (done) return dir;
  done = true;
  const char* gc = std::getenv("GOCCACHE");
  const char* home = std::getenv("HOME");
  std::string base;
  if (gc && *gc) base = std::string(gc) + "/clang";
  else if (home && *home) base = std::string(home) + "/.cache/goc/clang";
  if (!base.empty() && mkdir_p(base) && private_dir(base)) {
    dir = base;
    return dir;
  }
  if (!base.empty()) std::fprintf(stderr, "goc-clang: %s is not a private directory; not caching\n", base.c_str());
  const char* tmp = std::getenv("TMPDIR");
  std::string tmpl = std::string(tmp && *tmp ? tmp : "/tmp") + "/goc-clang.XXXXXX";
  std::vector<char> buf(tmpl.begin(), tmpl.end());
  buf.push_back('\0');
  if (::mkdtemp(buf.data()) != nullptr) dir = buf.data();
  return dir;
}

// Whether the cache persists across runs (a mkdtemp directory does not).
static bool cache_persistent() {
  const char* gc = std::getenv("GOCCACHE");
  const char* home = std::getenv("HOME");
  std::string d = cache_dir();
  return !d.empty() && ((gc && *gc && d == std::string(gc) + "/clang") ||
                        (home && *home && d == std::string(home) + "/.cache/goc/clang"));
}

static bool mkdir_p(const std::string& path) {
  if (path.empty()) return false;
  std::string cur;
  size_t i = 0;
  if (path[0] == '/') {
    cur = "/";
    i = 1;
  }
  while (i < path.size()) {
    size_t slash = path.find('/', i);
    std::string seg = (slash == std::string::npos) ? path.substr(i) : path.substr(i, slash - i);
    if (!seg.empty()) {
      if (!cur.empty() && cur.back() != '/') cur.push_back('/');
      cur += seg;
      if (::mkdir(cur.c_str(), 0700) != 0 && errno != EEXIST) {
        struct stat st;
        if (::stat(cur.c_str(), &st) != 0 || !S_ISDIR(st.st_mode)) return false;
      }
    }
    if (slash == std::string::npos) break;
    i = slash + 1;
  }
  return true;
}

static bool escape_c_include(const std::string& p, std::string* out) {
  out->clear();
  for (char c : p) {
    if (c == '\n' || c == '\r' || c == '\0') return false;
    if (c == '\\' || c == '"') out->push_back('\\');
    out->push_back(c);
  }
  return true;
}

static bool write_file_atomic(const std::string& path, const std::string& data) {
  std::string tmp = path + ".tmp." + std::to_string(static_cast<long>(::getpid()));
  FILE* f = std::fopen(tmp.c_str(), "wb");
  if (!f) return false;
  bool ok = std::fwrite(data.data(), 1, data.size(), f) == data.size();
  if (std::fclose(f) != 0) ok = false;
  if (!ok) {
    std::remove(tmp.c_str());
    return false;
  }
  if (std::rename(tmp.c_str(), path.c_str()) != 0) {
    std::remove(tmp.c_str());
    return false;
  }
  return true;
}

static bool read_file(const std::string& path, std::string* out) {
  FILE* f = std::fopen(path.c_str(), "rb");
  if (!f) return false;
  char buf[8192];
  size_t n;
  while ((n = std::fread(buf, 1, sizeof(buf), f)) > 0) out->append(buf, n);
  std::fclose(f);
  return true;
}

static std::string find_clang_binary() {
  const char* suffix = "/bin/clang";
  const char* env = std::getenv("GOC_LLVM_DIR");
  if (env && *env) {
    std::string cand = std::string(env) + suffix;
    if (::access(cand.c_str(), X_OK) == 0) return cand;
  }
  std::string brew = std::string("/opt/homebrew/opt/llvm@22") + suffix;
  if (::access(brew.c_str(), X_OK) == 0) return brew;
  return "clang";
}

static bool deps_fresh(const std::string& deps_path) {
  std::string text;
  if (!read_file(deps_path, &text)) return false;
  size_t pos = 0;
  while (pos < text.size()) {
    size_t nl = text.find('\n', pos);
    std::string line = (nl == std::string::npos) ? text.substr(pos) : text.substr(pos, nl - pos);
    if (nl == std::string::npos) pos = text.size();
    else pos = nl + 1;
    if (line.empty()) continue;
    size_t t1 = line.find('\t');
    if (t1 == std::string::npos) return false;
    size_t t2 = line.find('\t', t1 + 1);
    if (t2 == std::string::npos) return false;
    long long want_mtime = std::strtoll(line.substr(0, t1).c_str(), nullptr, 10);
    long long want_size = std::strtoll(line.substr(t1 + 1, t2 - t1 - 1).c_str(), nullptr, 10);
    std::string path = line.substr(t2 + 1);
    struct stat st;
    if (::stat(path.c_str(), &st) != 0) return false;
    if (static_cast<long long>(st.st_mtime) != want_mtime ||
        static_cast<long long>(st.st_size) != want_size)
      return false;
  }
  return true;
}

// Whether the archives and bitcode a cached manifest names (`L|`, `W|`)
// are still there: a partly cleaned cache rebuilds instead of failing at
// link time.
static bool artifacts_exist(const std::string& manifest) {
  size_t pos = 0;
  while (pos < manifest.size()) {
    size_t nl = manifest.find('\n', pos);
    std::string ln = manifest.substr(pos, nl == std::string::npos ? std::string::npos : nl - pos);
    pos = nl == std::string::npos ? manifest.size() : nl + 1;
    if (ln.size() > 2 && (ln[0] == 'L' || ln[0] == 'W') && ln[1] == '|') {
      struct stat st;
      if (::stat(ln.c_str() + 2, &st) != 0) return false;
    }
  }
  return true;
}

// Runs a shell command with the cache directory locked, so concurrent
// goc-clang runs that build the same wrapper do not interleave (every
// output is also written to a per-process name and renamed into place).
static int locked_system(const std::string& dir, const std::string& cmd) {
  std::string lpath = dir + "/.lock";
  int fd = ::open(lpath.c_str(), O_RDWR | O_CREAT | O_NOFOLLOW | O_CLOEXEC, 0600);
  if (fd >= 0) ::flock(fd, LOCK_EX);
  int rc = std::system(cmd.c_str());
  if (fd >= 0) {
    ::flock(fd, LOCK_UN);
    ::close(fd);
  }
  return rc;
}

static std::string g_cxx_std = "-std=c++20";
static std::string g_c_std = "-std=gnu11";

int main(int argc, char** argv) {
  if (argc < 2) {
    std::fprintf(stderr, "usage: goc-clang <header> [-I<dir> ...]\n");
    return 2;
  }
  std::string clang_bin = find_clang_binary();
  std::vector<const char*> args;
  std::string resource_dir;
  {
    std::string rcmd = shell_quote(clang_bin) + " -print-resource-dir 2>/dev/null";
    FILE* p = popen(rcmd.c_str(), "r");
    if (p) {
      char buf[4096];
      if (fgets(buf, sizeof(buf), p)) resource_dir = buf;
      pclose(p);
      while (!resource_dir.empty() && (resource_dir.back() == '\n' || resource_dir.back() == '\r'))
        resource_dir.pop_back();
    }
  }
  // Template requests (`-Tns.f=int32`) are ours, not clang's.
  std::vector<std::string> tmpl_reqs;
  std::set<std::string> name_reqs;
  std::vector<const char*> user_args;
  for (int i = 2; i < argc; i++) {
    if (std::strncmp(argv[i], "-T", 2) == 0) tmpl_reqs.push_back(argv[i] + 2);
    else if (std::strncmp(argv[i], "-N", 2) == 0) name_reqs.insert(argv[i] + 2);
    else if (std::strncmp(argv[i], "-R", 2) == 0) cxx::g_reloc_ok.insert(argv[i] + 2);
    else if (std::strncmp(argv[i], "--goc-std=", 10) == 0) {
      // The build's one standard (docs/spec 32 2.16): for C++ headers if it
      // is a C++ one, for C headers otherwise.
      std::string v = argv[i] + 10;
      if (v.find("++") != std::string::npos) g_cxx_std = "-std=" + v;
      else g_c_std = "-std=" + v;
    } else user_args.push_back(argv[i]);
  }
  std::string hdr_path = argv[1];
  auto ends_with = [&](const char* suf) {
    size_t n = std::strlen(suf);
    return hdr_path.size() >= n && hdr_path.compare(hdr_path.size() - n, n, suf) == 0;
  };
  bool want_cxx = !tmpl_reqs.empty() || ends_with(".hpp") || ends_with(".hh") || ends_with(".hxx");
  args.push_back("-x");
  args.push_back(want_cxx ? "c++" : "c");
  args.push_back(want_cxx ? g_cxx_std.c_str() : g_c_std.c_str());
  if (!resource_dir.empty()) {
    args.push_back("-resource-dir");
    args.push_back(resource_dir.c_str());
  }
#ifdef __APPLE__
  bool has_sysroot = false;
  for (int i = 2; i < argc; i++)
    if (std::strncmp(argv[i], "-isysroot", 9) == 0) has_sysroot = true;
  std::string sysroot;
  if (!has_sysroot) {
    FILE* p = popen("xcrun --show-sdk-path 2>/dev/null", "r");
    if (p) {
      char buf[4096];
      if (fgets(buf, sizeof(buf), p)) sysroot = buf;
      pclose(p);
      while (!sysroot.empty() && (sysroot.back() == '\n' || sysroot.back() == '\r'))
        sysroot.pop_back();
    }
    if (!sysroot.empty()) {
      args.push_back("-isysroot");
      args.push_back(sysroot.c_str());
    }
  }
#endif
  for (const char* a : user_args) args.push_back(a);
  std::string cache_path;
  if (std::getenv("GOC_NO_CACHE") == nullptr && cache_persistent()) {
    std::string src;
    if (read_file(argv[1], &src)) {
      // The header's bytes, and where it is (its quoted includes resolve
      // beside it), the arguments, the clang that compiles the wrappers.
      std::string key = src;
      {
        char rp[PATH_MAX];
        key.push_back('\0');
        key += realpath(argv[1], rp) ? rp : argv[1];
      }
      for (int i = 2; i < argc; i++) {
        key.push_back('\0');
        key += argv[i];
      }
      key.push_back('\0');
      key += clang_bin;
      key.push_back('\0');
      key += resource_dir;
#ifdef __APPLE__
      key.push_back('\0');
      key += sysroot;
#endif
      key.push_back('\0');
      key += "goc-clang-v10";
      // This binary's size and mtime: a rebuilt goc-clang does not reuse
      // manifests an older one wrote.
      {
        char self[PATH_MAX];
        std::string self_path;
#ifdef __APPLE__
        uint32_t sz = sizeof(self);
        if (_NSGetExecutablePath(self, &sz) == 0) self_path = self;
#else
        ssize_t n = ::readlink("/proc/self/exe", self, sizeof(self) - 1);
        if (n > 0) self_path.assign(self, static_cast<size_t>(n));
#endif
        struct stat sst;
        if (!self_path.empty() && ::stat(self_path.c_str(), &sst) == 0) {
          key.push_back('\0');
          key += std::to_string(static_cast<long long>(sst.st_mtime)) + ":" +
                 std::to_string(static_cast<long long>(sst.st_size));
        }
      }
      char name[64];
      std::snprintf(name, sizeof(name), "%016llx.manifest",
                    static_cast<unsigned long long>(fnv1a(key)));
      cache_path = cache_dir() + "/" + name;
      std::string cached;
      if (deps_fresh(cache_path + ".deps") && read_file(cache_path, &cached) && artifacts_exist(cached)) {
        std::fputs(cached.c_str(), stdout);
        if (std::getenv("GOC_CLANG_DEPS") != nullptr) std::printf("J|%s.deps\n", cache_path.c_str());
        return 0;
      }
    }
  }
  CXIndex idx = clang_createIndex(0, 0);
  char resolved[PATH_MAX];
  std::string main_header = realpath(argv[1], resolved) ? std::string(resolved) : std::string(argv[1]);
  // C++ mode parses a probe file that includes the header and takes the
  // address of each requested template instantiation.
  std::string probe_dir = main_header.substr(0, main_header.rfind('/') + 1);
  std::string probe_path = probe_dir + "__goc_probe.cc";
  std::string probe_src;
  std::map<std::string, std::string> probes;
  {
    std::string esc;
    if (!escape_c_include(main_header, &esc)) {
      std::fprintf(stderr, "goc-clang: header path %s cannot be #included\n", main_header.c_str());
      return 1;
    }
    probe_src = "#include <cstdint>\n#include \"" + esc + "\"\n";
    for (size_t i = 0; i < tmpl_reqs.size(); i++) {
      const std::string& r = tmpl_reqs[i];
      size_t eq = r.find('=');
      if (eq == std::string::npos) continue;
      std::string fn = r.substr(0, eq), targs = r.substr(eq + 1), cargs;
      bool ok = !fn.empty();
      size_t pos = 0;
      while (ok && pos <= targs.size()) {
        size_t comma = targs.find(',', pos);
        std::string g = targs.substr(pos, comma == std::string::npos ? std::string::npos : comma - pos);
        std::string cty = cxx::cxx_scalar(g);
        if (cty.empty()) ok = false;
        if (!cargs.empty()) cargs += ", ";
        cargs += cty;
        if (comma == std::string::npos) break;
        pos = comma + 1;
      }
      for (char ch : fn)
        if (!(std::isalnum((unsigned char)ch) || ch == '_' || ch == '.')) ok = false;
      if (!ok) {
        std::fprintf(stderr, "goc-clang: bad template request %s\n", r.c_str());
        continue;
      }
      std::string var = "gocq_" + std::to_string(i);  // template function probe
      std::string callee = cxx::colons(fn) + "<" + cargs + ">";
      probe_src += "static auto* " + var + " = &" + callee + ";\n";
      probes[var] = fn + "[" + targs + "]|" + callee;
    }
    // Class templates the source names (`std.unique_ptr[rocksdb.DB]`) and
    // std::string: an alias the C++ visitor follows, and a sizeof that
    // makes Clang instantiate the class so its layout is known.
    int ti = 0;
    for (const std::string& r : name_reqs) {
      if (r.find('[') == std::string::npos && r != "std.string") continue;
      std::string cs = cxx::template_spelling(r);
      if (cs.empty()) continue;
      std::string alias = "gocq_t" + std::to_string(ti++);
      probe_src += "using " + alias + " = " + cs + "; static_assert(sizeof(" + alias + ") > 0);\n";
    }
  }
  auto parse = [&](bool cxx) -> CXTranslationUnit {
    args[1] = cxx ? "c++" : "c";
    args[2] = cxx ? g_cxx_std.c_str() : g_c_std.c_str();
    if (!cxx)
      return clang_parseTranslationUnit(idx, argv[1], args.data(), static_cast<int>(args.size()),
                                        nullptr, 0, CXTranslationUnit_DetailedPreprocessingRecord);
    CXUnsavedFile uf{probe_path.c_str(), probe_src.c_str(), static_cast<unsigned long>(probe_src.size())};
    return clang_parseTranslationUnit(idx, probe_path.c_str(), args.data(), static_cast<int>(args.size()),
                                      &uf, 1, CXTranslationUnit_DetailedPreprocessingRecord);
  };
  auto error_count = [](CXTranslationUnit t) {
    unsigned n = 0, nd = clang_getNumDiagnostics(t);
    for (unsigned i = 0; i < nd; i++) {
      CXDiagnostic d = clang_getDiagnostic(t, i);
      if (clang_getDiagnosticSeverity(d) >= CXDiagnostic_Error) n++;
      clang_disposeDiagnostic(d);
    }
    return n;
  };
  // Drops the probe lines with errors (a template that does not exist or
  // cannot take those arguments) and parses again.
  auto parse_cxx = [&]() -> CXTranslationUnit {
    CXTranslationUnit t = parse(true);
    if (!t) return t;
    std::set<unsigned> bad;
    unsigned nd = clang_getNumDiagnostics(t);
    for (unsigned i = 0; i < nd; i++) {
      CXDiagnostic d = clang_getDiagnostic(t, i);
      if (clang_getDiagnosticSeverity(d) >= CXDiagnostic_Error) {
        CXFile f;
        unsigned line = 0, col = 0, off = 0;
        clang_getSpellingLocation(clang_getDiagnosticLocation(d), &f, &line, &col, &off);
        CXString fn = clang_getFileName(f);
        const char* fs = clang_getCString(fn);
        if (fs && probe_path == fs && line > 2) bad.insert(line);
        clang_disposeString(fn);
      }
      clang_disposeDiagnostic(d);
    }
    if (bad.empty()) return t;
    std::string kept;
    unsigned line = 1;
    size_t pos = 0;
    while (pos < probe_src.size()) {
      size_t nl = probe_src.find('\n', pos);
      std::string ln = probe_src.substr(pos, nl == std::string::npos ? std::string::npos : nl - pos);
      pos = nl == std::string::npos ? probe_src.size() : nl + 1;
      if (!bad.count(line)) kept += ln + "\n";
      else std::fprintf(stderr, "goc-clang: dropped request: %s\n", ln.c_str());
      line++;
    }
    probe_src = kept;
    clang_disposeTranslationUnit(t);
    return parse(true);
  };
  bool cxx_mode = want_cxx;
  CXTranslationUnit tu = cxx_mode ? parse_cxx() : parse(false);
  if (tu && !cxx_mode && error_count(tu) > 0) {
    // Not C: try C++ and keep it if it parses.
    CXTranslationUnit tu2 = parse_cxx();
    if (tu2 && error_count(tu2) == 0) {
      clang_disposeTranslationUnit(tu);
      tu = tu2;
      cxx_mode = true;
    } else {
      if (tu2) clang_disposeTranslationUnit(tu2);
      // parse(true) switched the language arguments: back to C, which the
      // wrappers are compiled as.
      args[1] = "c";
      args[2] = g_c_std.c_str();
    }
  }
  if (!tu) {
    std::fprintf(stderr, "goc-clang: cannot parse %s\n", argv[1]);
    clang_disposeIndex(idx);
    return 1;
  }
  bool has_parse_error = false;
  unsigned ndiag = clang_getNumDiagnostics(tu);
  for (unsigned i = 0; i < ndiag; i++) {
    CXDiagnostic d = clang_getDiagnostic(tu, i);
    if (clang_getDiagnosticSeverity(d) >= CXDiagnostic_Error) {
      has_parse_error = true;
      CXString msg = clang_formatDiagnostic(d, clang_defaultDiagnosticDisplayOptions());
      const char* cs = clang_getCString(msg);
      if (cs) std::fprintf(stderr, "goc-clang: %s\n", cs);
      clang_disposeString(msg);
    }
    clang_disposeDiagnostic(d);
  }
  Ctx ctx;
  ctx.main_header = main_header;
  ctx.tu = tu;
  {
    std::vector<std::string> dirs = {resource_dir, "/usr/include"};
#ifdef __APPLE__
    dirs.push_back(sysroot);
#endif
    for (const std::string& d : dirs) {
      char rp[PATH_MAX];
      if (!d.empty() && realpath(d.c_str(), rp)) ctx.sys_dirs.push_back(std::string(rp) + "/");
    }
  }
  CXCursor root = clang_getTranslationUnitCursor(tu);
  if (cxx_mode) {
    cxx::State st;
    st.ctx = &ctx;
    st.probe_file = probe_path;
    st.probes = probes;
    st.requests = name_reqs;
    cxx::run(&st, root);
  } else {
    clang_visitChildren(root, visit, &ctx);
  }
  bool built = ctx.wrap_units.empty();
  if (!ctx.wrap_units.empty()) {
    std::string dir = cache_dir();
    std::string escaped_hdr;
    if (dir.empty()) {
      std::fprintf(stderr, "goc-clang: no private directory for the wrappers\n");
    } else if (!escape_c_include(ctx.main_header, &escaped_hdr)) {
      std::fprintf(stderr, "goc-clang: invalid header path for wrapper\n");
    } else {
      std::string flags_key;
      for (const char* a : args) {
        flags_key += a;
        flags_key.push_back('\0');
      }
      std::string cmd = shell_quote(clang_bin);
      for (const char* a : args) cmd += " " + shell_quote(a);
      // Explicit wrapper functions (never `#define static`), so `static`
      // locals and transitive headers keep their meaning.
      std::string prelude = std::string(cxx_mode ? "#include <cstdlib>\n#include <exception>\n#include <new>\n#include <type_traits>\n"
                                                   "extern \"C\" [[noreturn]] void goc_cxx_panic(const char*);\n"
                                                   "extern \"C\" [[noreturn]] void goc_panic_cstr(const char*);\n" : "") +
                            "#include \"" + escaped_hdr + "\"\n" +
                            (cxx_mode ? "template <class T> static T goc_copy(const T* p) { return *p; }\n" : "");
      // A wrapper that does not compile (a member clang accepts in a header
      // but not in a call) is dropped with its manifest lines, and the rest
      // is compiled again.
      std::set<std::string> dropped;
      // Every output is written under this process's own name and renamed
      // into place: concurrent runs never see a half-written file.
      std::string pid = std::to_string(static_cast<long>(::getpid()));
      for (int attempt = 0; attempt < 6 && !built; attempt++) {
        std::string src = prelude;
        std::vector<std::pair<int, std::string>> line_owner;  // first line of each unit
        int line = 1;
        for (char ch : prelude) if (ch == '\n') line++;
        for (const auto& u : ctx.wrap_units) {
          if (dropped.count(u.first)) continue;
          line_owner.push_back({line, u.first});
          src += u.second;
          for (char ch : u.second) if (ch == '\n') line++;
        }
        uint64_t wh = fnv1a(ctx.main_header + '\0' + flags_key + src);
        char base[80];
        std::snprintf(base, sizeof(base), "%016llx", static_cast<unsigned long long>(wh));
        std::string cpath = dir + "/" + base + (cxx_mode ? ".cc" : ".c");
        std::string opath = dir + "/" + base + "." + pid + ".o";
        std::string apath = dir + "/lib" + base + ".a";
        std::string atmp = dir + "/lib" + base + "." + pid + ".a";
        std::string epath = dir + "/" + base + "." + pid + ".err";
        if (!write_file_atomic(cpath, src)) break;
        std::string wcmd = cmd + " -O2 -ferror-limit=0 -c " + shell_quote(cpath) + " -o " + shell_quote(opath) +
                           " 2>" + shell_quote(epath);
        wcmd += " && rm -f " + shell_quote(atmp) + " && ar rcs " + shell_quote(atmp) + " " + shell_quote(opath) +
                " && mv -f " + shell_quote(atmp) + " " + shell_quote(apath);
        int wrc = locked_system(dir, wcmd);
        std::remove(opath.c_str());
        std::string err;
        read_file(epath, &err);
        std::remove(epath.c_str());
        if (wrc == 0) {
          ctx.out += "L|" + apath + "\n";
          // The same wrappers as LLVM bitcode: goc links it into the goc
          // module before optimizing, so header inline functions inline as
          // they would in C. The archive above still resolves the symbols
          // when the bitcode cannot be linked (a sanitizer build).
          std::string bpath = dir + "/" + base + ".bc";
          std::string btmp = bpath + "." + pid + ".tmp";
          std::string bcmd = cmd + " -O2 -emit-llvm -c " + shell_quote(cpath) + " -o " + shell_quote(btmp) +
                             " 2>/dev/null && mv -f " + shell_quote(btmp) + " " + shell_quote(bpath);
          if (locked_system(dir, bcmd) == 0) ctx.out += "W|" + bpath + "\n";
          else std::remove(btmp.c_str());
          built = true;
          break;
        }
        size_t before = dropped.size();
        // Each error belongs to the wrapper on its line, or, for an error
        // inside a template the wrapper instantiated, to the first wrapper
        // line among the notes that follow it.
        std::string tag = cpath + ":";
        bool pending = false;
        size_t pos = 0;
        while (pos < err.size()) {
          size_t eol = err.find('\n', pos);
          std::string ln = err.substr(pos, eol == std::string::npos ? std::string::npos : eol - pos);
          pos = eol == std::string::npos ? err.size() : eol + 1;
          bool isErr = ln.find(": error:") != std::string::npos;
          size_t at = ln.find(tag);
          if (isErr && at == std::string::npos) {
            pending = true;
            continue;
          }
          if (at == std::string::npos || (!isErr && !pending)) continue;
          int lno = std::atoi(ln.c_str() + at + tag.size());
          std::string owner;
          for (const auto& lo : line_owner)
            if (lo.first <= lno) owner = lo.second;
          if (owner.empty()) {
            pending = true;  // the prelude: keep looking for the wrapper
            continue;
          }
          dropped.insert(owner);
          pending = false;
        }
        if (dropped.size() == before) {
          std::fprintf(stderr, "goc-clang: wrapper compile failed:\n%s", err.c_str());
          break;
        }
      }
      if (!dropped.empty()) {
        // Remove the manifest lines that name a dropped wrapper (a symbol
        // ends at `|` or the line's end; `gocw_cxN_impl` also names its
        // `_impl_init` / `_impl_fini`, never a C `foo_bar` beside `foo`).
        auto names_dropped = [&](const std::string& ln) {
          for (const auto& d : dropped) {
            size_t at = ln.find("|" + d);
            while (at != std::string::npos) {
              size_t end = at + 1 + d.size();
              if (end == ln.size() || ln[end] == '|' ||
                  (d.size() > 5 && d.compare(d.size() - 5, 5, "_impl") == 0 && ln[end] == '_'))
                return true;
              at = ln.find("|" + d, at + 1);
            }
          }
          return false;
        };
        std::vector<std::string> lines;
        size_t pos = 0;
        while (pos < ctx.out.size()) {
          size_t nl = ctx.out.find('\n', pos);
          lines.push_back(ctx.out.substr(pos, nl == std::string::npos ? std::string::npos : nl - pos));
          pos = nl == std::string::npos ? ctx.out.size() : nl + 1;
        }
        // A class whose destructor wrapper was dropped goes entirely: held
        // by value, it would never be destroyed.
        // A dropped `@implements` subclass (B|) takes its virtuals (I|).
        std::set<std::string> gone, implGone;
        auto cls = [](const std::string& ln) {
          size_t bar = ln.find('|', 2);
          return ln.substr(2, bar == std::string::npos ? std::string::npos : bar - 2);
        };
        for (const auto& ln : lines) {
          if (ln.rfind("D|", 0) == 0 && names_dropped(ln)) gone.insert(cls(ln));
          if (ln.rfind("B|", 0) == 0 && names_dropped(ln)) implGone.insert(cls(ln));
        }
        std::string kept;
        for (const auto& ln : lines) {
          if (ln.empty() || names_dropped(ln)) continue;
          if (ln.rfind("I|", 0) == 0 && implGone.count(cls(ln))) continue;
          if (!gone.empty() && ln.size() > 2 && ln[1] == '|' && std::strchr("CKDZXGUOBIR", ln[0])) {
            size_t bar = ln.find('|', 2);
            if (gone.count(ln.substr(2, bar == std::string::npos ? std::string::npos : bar - 2))) continue;
          }
          kept += ln + "\n";
        }
        ctx.out = kept;
      }
    }
  }
  if (!built) {
    // No manifest: its lines name wrappers no archive defines. Not cached.
    std::fprintf(stderr, "goc-clang: wrapper compile failed for %s\n", argv[1]);
    clang_disposeTranslationUnit(tu);
    clang_disposeIndex(idx);
    return 1;
  }
  std::fputs(ctx.out.c_str(), stdout);
  if (!cache_path.empty() && !has_parse_error) {
    std::string dir = cache_dir();
    if (!dir.empty()) {
      std::set<std::string> dep_files;
      dep_files.insert(ctx.main_header);
      clang_getInclusions(
          tu,
          [](CXFile f, CXSourceLocation*, unsigned, CXClientData d) {
            auto* deps = static_cast<std::set<std::string>*>(d);
            CXString s = clang_getFileName(f);
            const char* cs = clang_getCString(s);
            if (cs && *cs) deps->insert(cs);
            clang_disposeString(s);
          },
          &dep_files);
      std::string deps_txt;
      for (const auto& df : dep_files) {
        struct stat st;
        if (::stat(df.c_str(), &st) == 0) {
          deps_txt += std::to_string(static_cast<long long>(st.st_mtime)) + "\t" +
                      std::to_string(static_cast<long long>(st.st_size)) + "\t" + df + "\n";
        }
      }
      if (write_file_atomic(cache_path + ".deps", deps_txt)) {
        // compiler/buildcache.goc keeps the manifest too, while these last.
        if (write_file_atomic(cache_path, ctx.out) && std::getenv("GOC_CLANG_DEPS") != nullptr)
          std::printf("J|%s.deps\n", cache_path.c_str());
      }
    }
  }
  clang_disposeTranslationUnit(tu);
  clang_disposeIndex(idx);
  return 0;
}
