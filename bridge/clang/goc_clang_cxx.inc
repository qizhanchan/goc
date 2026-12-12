// C++ headers for goc-clang.  Included by
// goc_clang.cpp after the C visitor.
//
// A header that does not parse as C is parsed as C++20.  C++ symbols are
// mangled and C++ calls are not C calls, so every entry point gets an
// `extern "C"` wrapper compiled into the header's wrapper archive:
//
//   F|ns.f|ret|params|0|gocw   free function (overloads repeat the name)
//   C|ns.T|size|align|flags   class or struct: a=abstract p=polymorphic
//                             d=has a destructor wrapper m=movable
//   K|ns.T|params|gocw         constructor: gocw(void* out, params...)
//   D|ns.T|gocw                destructor:  gocw(T* p)
//   Z|ns.T|gocw                `delete p`:  gocw(T* p), for unsafe.Adopt
//   X|ns.T|name|c|ret|params|gocw  method (c = const); gocw(self, params...)
//   G|ns.T|name|type|offset   a public data member (inherited ones too)
//   U|ns.T|ns.B|gocw           pointer upcast to a public base: gocw(p)
//   O|ns.T|ret|gocw            conversion operator to a pointer: gocw(self)
//   B|ns.T|size|align|init|fini   subclass for `@implements(Cpp.ns.T)`:
//                             init(out, self, vtable, offset), fini(p)
//   I|ns.T|idx|name|c|pure|ret|params  a virtual method of that subclass;
//                             vtable[idx](self, params...) overrides it
//
// Types: `const T&` is `cref:name:T` (the wrapper passes `*a`), `T&` is
// `ref:name:T`, a `const&` scalar is a value, a scalar `T&` is `ref:T`, and
// a class parameter taken by value is `cref:name:T` (the wrapper copies
// it).  A reference is a borrow on the goc side (32 2.2); a pointer
// (`ptr:`, `cptr:`) is a raw pointer.  A class result by value is
// `val:name:T`: the wrapper takes the result storage first, as a
// constructor does.  A reference result is passed as a pointer.  `std::string` is
// the class `std.string` and `std::unique_ptr<T>` is `std.unique_ptr[T]`,
// each with a fixed set of members.  Rvalue references and function
// pointers are left out.
//
// Which classes: those declared beside the header, those the goc source
// names (`-Nns.T.f`), and the classes their members return by value get
// their members; classes they only refer to get their layout, destructor
// and default constructor.  Function templates are instantiated on request:
// `-Tns.f=int32,float64` gives `F|ns.f[int32,float64]|...`.

namespace cxx {

std::string dotted(std::string q) {
  std::string out;
  for (size_t i = 0; i < q.size(); i++) {
    if (q[i] == ':' && i + 1 < q.size() && q[i + 1] == ':') {
      out += '.';
      i++;
    } else {
      out += q[i];
    }
  }
  return out;
}

std::string colons(const std::string& d) {
  std::string out;
  for (char ch : d) {
    if (ch == '.') out += "::";
    else out += ch;
  }
  return out;
}

std::string spell(CXType t) {
  CXString s = clang_getTypeSpelling(t);
  std::string out = clang_getCString(s) ? clang_getCString(s) : "";
  clang_disposeString(s);
  return out;
}

// The qualified name of a declaration, without inline namespaces
// (`std::__1`) and without template arguments: `geo::Shape`.
std::string qual_name(CXCursor c) {
  std::string name = cursor_name(c);
  size_t lt = name.find('<');
  if (lt != std::string::npos) name = name.substr(0, lt);
  CXCursor p = clang_getCursorSemanticParent(c);
  while (!clang_Cursor_isNull(p) && clang_getCursorKind(p) != CXCursor_TranslationUnit) {
    CXCursorKind pk = clang_getCursorKind(p);
    if (pk == CXCursor_Namespace && clang_Cursor_isInlineNamespace(p)) {
      p = clang_getCursorSemanticParent(p);
      continue;
    }
    if (pk == CXCursor_Namespace || pk == CXCursor_ClassDecl || pk == CXCursor_StructDecl || pk == CXCursor_UnionDecl ||
        pk == CXCursor_ClassTemplate || pk == CXCursor_ClassTemplatePartialSpecialization) {
      std::string pn = cursor_name(p);
      size_t plt = pn.find('<');
      if (plt != std::string::npos) pn = pn.substr(0, plt);
      if (pn.empty()) return "";  // anonymous namespace or record
      name = pn + "::" + name;
    }
    p = clang_getCursorSemanticParent(p);
  }
  return name;
}

bool is_record(CXType t) {
  return clang_getCanonicalType(t).kind == CXType_Record;
}

enum RecKind { kNormal, kString, kUniquePtr, kSkip };

// A record type as goc names it and as the wrappers spell it.
struct Rec {
  std::string name;   // dotted: rocksdb.Status, std.string, std.unique_ptr[rocksdb.DB]
  std::string spelling;  // C++: rocksdb::Status
  RecKind kind = kSkip;
  CXType type;
  CXType arg;         // std::unique_ptr's element type
};

bool rec_of(CXType t, Rec* r);

std::string elem_name(CXType t) {
  Rec r;
  if (rec_of(t, &r)) return r.name;
  return "";
}

bool rec_of(CXType t, Rec* r) {
  CXType ct = clang_getCanonicalType(clang_getUnqualifiedType(t));
  if (ct.kind != CXType_Record) return false;
  CXCursor decl = clang_getTypeDeclaration(ct);
  std::string q = qual_name(decl);
  if (q.empty()) return false;
  r->type = ct;
  r->spelling = spell(ct);
  // A cv-qualified canonical type spells its qualifiers: strip them.
  while (r->spelling.rfind("const ", 0) == 0 || r->spelling.rfind("volatile ", 0) == 0)
    r->spelling = r->spelling.substr(r->spelling.find(' ') + 1);
  int nt = clang_Type_getNumTemplateArguments(ct);
  // `char` is unsigned on Linux AArch64 and ARM32 (CXType_Char_U).
  CXTypeKind ck = nt > 0 ? clang_getCanonicalType(clang_Type_getTemplateArgumentAsType(ct, 0)).kind : CXType_Invalid;
  if (q == "std::basic_string" && (ck == CXType_Char_S || ck == CXType_Char_U)) {
    r->name = "std.string";
    r->kind = kString;
    return true;
  }
  if (q == "std::unique_ptr" && nt > 0) {
    CXType a = clang_Type_getTemplateArgumentAsType(ct, 0);
    std::string en = elem_name(a);
    if (en.empty()) return false;
    r->name = "std.unique_ptr[" + en + "]";
    r->kind = kUniquePtr;
    r->arg = clang_getCanonicalType(a);
    return true;
  }
  std::string d = dotted(q);
  if (nt > 0) {
    d += "[";
    for (int i = 0; i < nt; i++) {
      CXType a = clang_Type_getTemplateArgumentAsType(ct, static_cast<unsigned>(i));
      std::string an = elem_name(a);
      if (an.empty()) an = type_str(a);
      if (an.empty() || an == "?") return false;
      if (i) d += ",";
      d += an;
    }
    d += "]";
  }
  r->name = d;
  r->kind = q.rfind("std::", 0) == 0 ? kSkip : kNormal;
  return true;
}

struct State;
void want_class(State* st, const Rec& r, bool full);

// One parameter: its manifest type, the wrapper's parameter type, how the
// wrapper passes it on (`%` is the argument), how an override declares it
// and how the override hands it to its goc thunk.
struct Param {
  std::string mtype, wtype, use, otype, fwd;
};

State* g_state = nullptr;

bool param(CXType t, Param* out) {
  CXType ct = clang_getCanonicalType(t);
  out->otype = spell(ct);
  out->fwd = "%";
  if (ct.kind == CXType_LValueReference) {
    CXType p = clang_getPointeeType(ct);
    bool isConst = clang_isConstQualifiedType(p) != 0;
    Rec r;
    if (rec_of(p, &r)) {
      want_class(g_state, r, false);
      out->mtype = std::string(isConst ? "cref:" : "ref:") + "name:" + r.name;
      out->wtype = std::string(isConst ? "const " : "") + r.spelling + "*";
      out->use = "*%";
      out->fwd = "&%";
      return true;
    }
    if (is_record(p)) return false;
    std::string m = type_str(p);
    if (m == "?" || m == "fnptr") return false;
    if (isConst) {
      out->mtype = m;
      out->wtype = spell(clang_getCanonicalType(clang_getUnqualifiedType(p)));
      out->use = "%";
    } else {
      out->mtype = "ref:" + m;
      out->wtype = spell(clang_getCanonicalType(p)) + "*";
      out->use = "*%";
      out->fwd = "&%";
    }
    return true;
  }
  if (ct.kind == CXType_RValueReference) return false;
  Rec r;
  if (rec_of(ct, &r)) {
    // A class by value: the wrapper copies it from a read-only pointer.
    if (r.kind == kSkip) return false;
    want_class(g_state, r, false);
    out->mtype = "cref:name:" + r.name;
    out->wtype = "const " + r.spelling + "*";
    out->use = "goc_copy(%)";
    out->fwd = "&%";
    return true;
  }
  if (is_record(ct)) return false;
  std::string m = type_str(ct);
  if (m == "?" || m == "fnptr") return false;
  if (ct.kind == CXType_Pointer) {
    CXType p = clang_getPointeeType(ct);
    if (rec_of(p, &r)) {
      want_class(g_state, r, false);
      bool isConst = clang_isConstQualifiedType(p) != 0;
      out->mtype = std::string(isConst ? "cptr:" : "ptr:") + "name:" + r.name;
      out->wtype = std::string(isConst ? "const " : "") + r.spelling + "*";
      out->use = "%";
      return true;
    }
    if (is_record(p)) return false;
  }
  out->mtype = m;
  out->wtype = spell(ct);
  out->use = "%";
  return true;
}

// A result: void, scalars, pointers, `const char*`, a class by value
// (`val:`: the wrapper builds it in the caller's storage) or a reference
// (returned as a pointer; `deref` tells the wrapper to take its address).
bool result(CXType t, std::string* mtype, std::string* wtype, bool* sret, bool* addr) {
  *sret = false;
  *addr = false;
  CXType ct = clang_getCanonicalType(t);
  if (ct.kind == CXType_Void) {
    *mtype = "void";
    *wtype = "void";
    return true;
  }
  if (ct.kind == CXType_RValueReference) return false;
  Rec r;
  if (ct.kind == CXType_LValueReference) {
    CXType p = clang_getPointeeType(ct);
    bool isConst = clang_isConstQualifiedType(p) != 0;
    if (!rec_of(p, &r)) {
      // A reference to a number (`int& operator[](int)`): a borrow of it.
      if (is_record(p)) return false;
      std::string m = type_str(clang_getCanonicalType(clang_getUnqualifiedType(p)));
      if (m == "?" || m == "fnptr" || m.find(':') != std::string::npos) return false;
      *mtype = std::string(isConst ? "cref:" : "ref:") + m;
      *wtype = std::string(isConst ? "const " : "") + spell(clang_getCanonicalType(clang_getUnqualifiedType(p))) + "*";
      *addr = true;
      return true;
    }
    want_class(g_state, r, false);
    *mtype = std::string(isConst ? "cref:" : "ref:") + "name:" + r.name;
    *wtype = std::string(isConst ? "const " : "") + r.spelling + "*";
    *addr = true;
    return true;
  }
  if (rec_of(ct, &r)) {
    if (r.kind == kSkip) return false;  // no layout or members on the goc side
    want_class(g_state, r, true);
    *mtype = "val:name:" + r.name;
    *wtype = r.spelling;
    *sret = true;
    return true;
  }
  Param p;
  if (!param(ct, &p)) return false;
  *mtype = p.mtype;
  *wtype = p.wtype;
  return true;
}

std::string subst(const std::string& pattern, const std::string& a) {
  std::string out;
  for (char ch : pattern) {
    if (ch == '%') out += a;
    else out += ch;
  }
  return out;
}

struct Sig {
  bool ok = true;
  std::vector<Param> ps;
  std::string mret, wret;
  bool sret = false, addr = false;
  std::string mparams() const {
    std::string s;
    for (size_t i = 0; i < ps.size(); i++) {
      if (i) s += ",";
      s += ps[i].mtype;
    }
    return s;
  }
  // `, T0 a0, T1 a1` (lead adds the separator before the first).
  std::string wparams(bool lead) const {
    std::string s;
    for (size_t i = 0; i < ps.size(); i++) {
      if (i || lead) s += ", ";
      s += ps[i].wtype + " a" + std::to_string(i);
    }
    return s;
  }
  std::string oparams() const {
    std::string s;
    for (size_t i = 0; i < ps.size(); i++) {
      if (i) s += ", ";
      s += ps[i].otype + " a" + std::to_string(i);
    }
    return s;
  }
  std::string args() const {
    std::string s;
    for (size_t i = 0; i < ps.size(); i++) {
      if (i) s += ", ";
      s += subst(ps[i].use, "a" + std::to_string(i));
    }
    return s;
  }
  std::string fwds() const {
    std::string s;
    for (size_t i = 0; i < ps.size(); i++) s += ", " + subst(ps[i].fwd, "a" + std::to_string(i));
    return s;
  }
};

Sig sig_of(CXType ft, bool withResult) {
  Sig s;
  if (clang_isFunctionTypeVariadic(ft)) {
    s.ok = false;
    return s;
  }
  int n = clang_getNumArgTypes(ft);
  if (n < 0) n = 0;
  for (int i = 0; i < n && s.ok; i++) {
    Param p;
    if (!param(clang_getArgType(ft, static_cast<unsigned>(i)), &p)) s.ok = false;
    else s.ps.push_back(p);
  }
  if (s.ok && withResult && !result(clang_getResultType(ft), &s.mret, &s.wret, &s.sret, &s.addr))
    s.ok = false;
  return s;
}

// The number of leading parameters without a default argument.
int required_params(CXCursor fn) {
  int n = clang_Cursor_getNumArguments(fn);
  for (int i = 0; i < n; i++) {
    CXCursor a = clang_Cursor_getArgument(fn, static_cast<unsigned>(i));
    bool hasDefault = false;
    clang_visitChildren(a, [](CXCursor ch, CXCursor, CXClientData d) -> CXChildVisitResult {
      if (clang_isExpression(clang_getCursorKind(ch))) {
        *static_cast<bool*>(d) = true;
        return CXChildVisit_Break;
      }
      return CXChildVisit_Continue;
    }, &hasDefault);
    if (hasDefault) return i;
  }
  return n < 0 ? 0 : n;
}

// The signatures to wrap: the full one, then one without each trailing
// defaulted parameter, so a call may leave them out.
std::vector<Sig> sigs_of(CXCursor fn, bool withResult) {
  std::vector<Sig> out;
  Sig full = sig_of(clang_getCursorType(fn), withResult);
  if (!full.ok) return out;
  out.push_back(full);
  int req = required_params(fn);
  for (int n = static_cast<int>(full.ps.size()) - 1; n >= req; n--) {
    Sig s = full;
    s.ps.resize(static_cast<size_t>(n));
    out.push_back(s);
  }
  return out;
}

// Wraps a wrapper body so a C++ exception becomes a goc panic instead of
// unwinding through goc frames.
std::string guarded(const std::string& body) {
  return "try { " + body +
         " } catch (const std::exception& goc_e) { goc_cxx_panic(goc_e.what()); } catch (...) { "
         "goc_cxx_panic(\"unknown exception\"); }";
}

// The body of a wrapper that returns `call`: through the result storage for
// a class by value, as an address for a reference.
std::string ret_body(const Sig& s, const std::string& call) {
  if (s.sret)
    return guarded("::new (out) " + s.wret + "(" + call + ");");
  if (s.addr) return guarded("return &(" + call + ");");
  if (s.wret == "void") return guarded(call + ";");
  return guarded("return " + call + ";");
}

// The wrapper's leading parameters: the result storage, then `self`.
std::string lead_params(const Sig& s, const std::string& self) {
  std::string p;
  if (s.sret) p = "void* out";
  if (!self.empty()) p += (p.empty() ? "" : ", ") + self;
  return p;
}

std::string cret(const Sig& s) { return s.sret ? "void" : s.wret; }

bool is_public(CXCursor c) {
  CX_CXXAccessSpecifier a = clang_getCXXAccessSpecifier(c);
  return a == CX_CXXPublic || a == CX_CXXInvalidAccessSpecifier;
}

bool deleted(CXCursor c) { return clang_CXXMethod_isDeleted(c) != 0; }

bool deprecated(CXCursor c) {
  return clang_getCursorAvailability(c) != CXAvailability_Available;
}

struct Want {
  Rec rec;
  bool full = false;
  bool done = false;      // emitted (shallow or full)
  bool fullDone = false;
};

struct State {
  Ctx* ctx;
  int next = 0;
  std::set<std::string> seen;  // name + signature, so overloads stay apart
  std::string probe_file;
  std::map<std::string, std::string> probes;  // probe var -> requested name
  std::set<std::string> requests;              // -N paths
  std::map<std::string, CXCursor> records;     // dotted -> definition
  std::map<std::string, std::vector<CXCursor>> funcs;  // dotted -> declarations
  std::map<std::string, Want> wants;
  std::vector<std::string> order;
};

std::string fresh(State* st) { return "gocw_cx" + std::to_string(st->next++); }

// One wrapper: its symbol and text, for the compiler's error recovery.
void unit(State* st, const std::string& sym, const std::string& text) {
  st->ctx->wrap_units.push_back({sym, text});
}

void want_class(State* st, const Rec& r, bool full) {
  if (!st || r.name.empty()) return;
  if (r.kind == kSkip) return;
  auto it = st->wants.find(r.name);
  if (it == st->wants.end()) {
    Want w;
    w.rec = r;
    w.full = full;
    st->wants[r.name] = w;
    st->order.push_back(r.name);
    return;
  }
  if (full && !it->second.full) it->second.full = true;
}

void emit_sig(State* st, const std::string& dname, const std::string& callee, const Sig& s);

void emit_function(State* st, const std::string& dname, const std::string& callee, CXType ft) {
  Sig s = sig_of(ft, true);
  if (s.ok) emit_sig(st, dname, callee, s);
}

// param_attrs: the text of the attributes written on parameter i of fn
// (`clang::lifetimebound`, `clang::lifetime_capture_by(this)`), joined.
std::string param_attrs(CXCursor fn, int i) {
  CXCursor p = clang_Cursor_getArgument(fn, static_cast<unsigned>(i));
  std::string out;
  struct A { std::string* out; CXTranslationUnit tu; } a{&out, clang_Cursor_getTranslationUnit(fn)};
  clang_visitChildren(p, [](CXCursor c, CXCursor, CXClientData d) -> CXChildVisitResult {
    if (!clang_isAttribute(clang_getCursorKind(c))) return CXChildVisit_Continue;
    auto* a = static_cast<A*>(d);
    CXToken* toks = nullptr;
    unsigned n = 0;
    clang_tokenize(a->tu, clang_getCursorExtent(c), &toks, &n);
    for (unsigned i = 0; i < n; i++) {
      CXString s = clang_getTokenSpelling(a->tu, toks[i]);
      *a->out += clang_getCString(s) ? clang_getCString(s) : "";
      clang_disposeString(s);
    }
    if (toks) clang_disposeTokens(a->tu, toks, n);
    *a->out += ";";
    return CXChildVisit_Continue;
  }, &a);
  return out;
}

// lifetime_lines: the annotations of 32 2.2 on fn's parameters, for the
// signature s: `LB|name|params|i,j` lists the [[clang::lifetimebound]]
// parameters a reference result borrows from; `CB|name|params|i:this`
// (or `i:k`) a parameter [[clang::lifetime_capture_by]] keeps.
std::string lifetime_lines(CXCursor fn, const std::string& dname, const Sig& s, bool* anyLB) {
  std::string lb, cb;
  int n = static_cast<int>(s.ps.size());
  for (int i = 0; i < n; i++) {
    std::string a = param_attrs(fn, i);
    if (a.find("lifetimebound") != std::string::npos) lb += (lb.empty() ? "" : ",") + std::to_string(i);
    size_t at = a.find("lifetime_capture_by(");
    if (at != std::string::npos) {
      size_t b = at + 20, e = a.find(')', b);
      std::string target = e == std::string::npos ? "" : a.substr(b, e - b);
      cb += (cb.empty() ? "" : ",") + std::to_string(i) + ":" + target;
    }
  }
  *anyLB = !lb.empty();
  std::string out;
  if (!lb.empty()) out += "LB|" + dname + "|" + s.mparams() + "|" + lb + "\n";
  if (!cb.empty()) out += "CB|" + dname + "|" + s.mparams() + "|" + cb + "\n";
  return out;
}

void emit_function_decl(State* st, const std::string& dname, const std::string& callee, CXCursor fn) {
  for (const Sig& s0 : sigs_of(fn, true)) {
    Sig s = s0;
    bool anyLB = false;
    std::string lines = lifetime_lines(fn, dname, s, &anyLB);
    // A reference result of a function (not a method) with no
    // lifetimebound parameter: nothing says what it points into, so it is
    // a raw pointer (32 2.2).
    if (s.addr && !anyLB) {
      if (s.mret.rfind("ref:", 0) == 0) s.mret = "ptr:" + s.mret.substr(4);
      else if (s.mret.rfind("cref:", 0) == 0) s.mret = "cptr:" + s.mret.substr(5);
    }
    emit_sig(st, dname, callee, s);
    st->ctx->out += lines;
  }
  CXCursor def = clang_getCursorDefinition(fn);
  if (!clang_Cursor_isNull(def)) st->ctx->out += "H|F:" + dname + "|" + def_hash(def) + "\n";
}

void emit_sig(State* st, const std::string& dname, const std::string& callee, const Sig& s) {
  std::string key = dname + "|" + s.mparams();
  if (st->seen.count(key)) return;
  st->seen.insert(key);
  std::string w = fresh(st);
  std::string lead = lead_params(s, "");
  std::string ps = s.wparams(!lead.empty());
  unit(st, w, "extern \"C\" " + cret(s) + " " + w + "(" + lead + ps + ") { " +
              ret_body(s, callee + "(" + s.args() + ")") + " }\n");
  st->ctx->out += "F|" + dname + "|" + s.mret + "|" + s.mparams() + "|0|" + w + "\n";
}

struct Virtual {
  std::string name;
  bool isConst, pure;
  Sig sig;
  bool noexc = false;  // the override must repeat the base's noexcept
  int depth = 0;       // 0: declared in the class itself; n: an n-level base
};

struct ClassInfo {
  State* st;
  Rec rec;
  bool full = false;
  std::string lines;
  bool hasDtor = true, abstract = false, polymorphic = false, movable = true;
  bool virtualDtor = false, implementable = true, hasDefaultCtor = false, anyCtor = false;
  // A union (32 2.8): its members are imported only when all of them are
  // trivially copyable (POD); otherwise it is held as an opaque value.
  bool isUnion = false, unionMembers = true;
  std::vector<Virtual> virtuals;
  std::map<std::string, Virtual> inheritedVirtuals;  // name -> nearest base's
  std::set<std::string> methodKeys;   // name + signature, derived first
  std::set<std::string> fieldNames;
  std::set<std::string> virtualNames;
};

void member_sig(ClassInfo* ci, CXCursor m, const std::string& name, bool isConst, const Sig& s);

bool is_noexcept(CXCursor m) {
  int k = clang_getCursorExceptionSpecificationType(m);
  return k == CXCursor_ExceptionSpecificationKind_BasicNoexcept ||
         k == CXCursor_ExceptionSpecificationKind_ComputedNoexcept ||
         k == CXCursor_ExceptionSpecificationKind_DynamicNone;
}

void member_function(ClassInfo* ci, CXCursor m, bool inherited, int depth) {
  State* st = ci->st;
  std::string name = cursor_name(m);
  bool isVirtual = clang_CXXMethod_isVirtual(m) != 0;
  bool pure = clang_CXXMethod_isPureVirtual(m) != 0;
  bool isConst = clang_CXXMethod_isConst(m) != 0;
  Sig s = sig_of(clang_getCursorType(m), true);
  if (isVirtual && !inherited) {
    ci->polymorphic = true;
    bool fwd = s.ok && !s.sret && !s.addr;
    if (fwd && !ci->virtualNames.count(name)) {
      ci->virtualNames.insert(name);
      ci->virtuals.push_back(Virtual{name, isConst, pure, s, is_noexcept(m), 0});
    } else if (pure && !fwd) {
      ci->implementable = false;
    }
  }
  if (isVirtual && inherited) {
    // A base's virtual: the subclass overrides it too, unless a nearer
    // class (or the class itself, merged in impl_lines) declares it.
    ci->polymorphic = true;
    bool fwd = s.ok && !s.sret && !s.addr;
    Virtual v{name, isConst, pure, s, is_noexcept(m), depth};
    auto it = ci->inheritedVirtuals.find(name);
    if (it == ci->inheritedVirtuals.end() || depth < it->second.depth) {
      if (!fwd) v.sig.ok = false;
      ci->inheritedVirtuals[name] = v;
    }
  }
  // Of the operators, the ones goc writes as operators (32 2.14):
  // `a == b`, `a != b`, `a[i]`, `*p` (operator* without parameters),
  // `f(args)`.
  bool op = name.rfind("operator", 0) == 0;
  bool opOK = name == "operator==" || name == "operator!=" || name == "operator[]" || name == "operator()" ||
              (name == "operator*" && clang_Cursor_getNumArguments(m) == 0);
  if (!ci->full || !is_public(m) || deleted(m) || deprecated(m) || (op && !opOK) || !s.ok)
    return;
  for (const Sig& sv : sigs_of(m, true)) {
    member_sig(ci, m, name, isConst, sv);
    bool anyLB = false;
    ci->lines += lifetime_lines(m, ci->rec.name + "." + name, sv, &anyLB);
  }
}

void member_sig(ClassInfo* ci, CXCursor m, const std::string& name, bool isConst, const Sig& s) {
  State* st = ci->st;
  std::string mkey = name + "|" + s.mparams() + (isConst ? "c" : "");
  if (ci->methodKeys.count(mkey)) return;
  ci->methodKeys.insert(mkey);
  std::string w = fresh(st);
  const std::string& q = ci->rec.spelling;
  if (clang_CXXMethod_isStatic(m)) {
    std::string lead = lead_params(s, "");
    unit(st, w, "extern \"C\" " + cret(s) + " " + w + "(" + lead + s.wparams(!lead.empty()) + ") { " +
                ret_body(s, q + "::" + name + "(" + s.args() + ")") + " }\n");
    ci->lines += "F|" + ci->rec.name + "." + name + "|" + s.mret + "|" + s.mparams() + "|0|" + w + "\n";
    return;
  }
  std::string self = std::string(isConst ? "const " : "") + q + "* self";
  unit(st, w, "extern \"C\" " + cret(s) + " " + w + "(" + lead_params(s, self) + s.wparams(true) +
              ") { " + ret_body(s, "self->" + name + "(" + s.args() + ")") + " }\n");
  ci->lines += "X|" + ci->rec.name + "|" + name + "|" + (isConst ? "c" : "m") + "|" + s.mret + "|" +
               s.mparams() + "|" + w + "\n";
}

void visit_class_body(ClassInfo* ci, CXCursor c, bool inherited, long long baseOff, int depth);

struct BodyCtx {
  ClassInfo* ci;
  bool inherited;
  long long baseOff;
  int depth;
  CXCursor cls;
};

CXChildVisitResult visit_member(CXCursor m, CXCursor, CXClientData data) {
  auto* bc = static_cast<BodyCtx*>(data);
  ClassInfo* ci = bc->ci;
  State* st = ci->st;
  CXCursorKind k = clang_getCursorKind(m);
  if (k == CXCursor_CXXBaseSpecifier) {
    if (clang_getCXXAccessSpecifier(m) != CX_CXXPublic || bc->depth > 8) return CXChildVisit_Continue;
    CXType bt = clang_getCanonicalType(clang_getCursorType(m));
    CXCursor bd = clang_getTypeDeclaration(bt);
    Rec br;
    if (!rec_of(bt, &br)) return CXChildVisit_Continue;
    long long off = clang_getOffsetOfBase(bc->cls, m);
    if (ci->full && !bc->inherited && br.kind == kNormal) {
      // Upcasts to this base and, through it, to its bases.
      want_class(st, br, false);
      std::string w = fresh(st);
      unit(st, w, "extern \"C\" const void* " + w + "(const void* p) { return static_cast<const " +
                  br.spelling + "*>(static_cast<const " + ci->rec.spelling + "*>(p)); }\n");
      ci->lines += "U|" + ci->rec.name + "|" + br.name + "|" + w + "\n";
    }
    if (off >= 0 && !clang_isVirtualBase(m))
      visit_class_body(ci, clang_getCursorDefinition(bd), true, bc->baseOff + off / 8, bc->depth + 1);
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_Destructor) {
    if (bc->inherited) {
      if (clang_CXXMethod_isVirtual(m)) ci->virtualDtor = true;  // inherited virtual destructor
      return CXChildVisit_Continue;
    }
    if (!is_public(m) || deleted(m)) ci->hasDtor = false;
    if (clang_CXXMethod_isVirtual(m)) ci->virtualDtor = true;
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_Constructor) {
    if (bc->inherited) return CXChildVisit_Continue;
    ci->anyCtor = true;
    if (clang_CXXConstructor_isMoveConstructor(m) && deleted(m)) ci->movable = false;
    if (!is_public(m) || deleted(m) || clang_CXXConstructor_isCopyConstructor(m) ||
        clang_CXXConstructor_isMoveConstructor(m) || ci->abstract)
      return CXChildVisit_Continue;
    for (const Sig& s : sigs_of(m, false)) {
      if (s.ps.empty()) ci->hasDefaultCtor = true;
      if (!ci->full && !s.ps.empty()) continue;
      std::string key = ci->rec.name + "|K|" + s.mparams();
      if (st->seen.count(key)) continue;
      st->seen.insert(key);
      std::string w = fresh(st);
      unit(st, w, "extern \"C\" void " + w + "(void* out" + s.wparams(true) + ") { " +
                  guarded("::new (out) " + ci->rec.spelling + "(" + s.args() + ");") + " }\n");
      ci->lines += "K|" + ci->rec.name + "|" + s.mparams() + "|" + w + "\n";
    }
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_FieldDecl) {
    if (!ci->full || !is_public(m) || clang_Cursor_isBitField(m)) return CXChildVisit_Continue;
    if (ci->isUnion && !ci->unionMembers) return CXChildVisit_Continue;
    std::string fname = cursor_name(m);
    if (fname.empty() || ci->fieldNames.count(fname)) return CXChildVisit_Continue;
    long long off = clang_Cursor_getOffsetOfField(m);
    if (off < 0 || off % 8) return CXChildVisit_Continue;
    CXType ft = clang_getCanonicalType(clang_getCursorType(m));
    if (ft.kind == CXType_Record || ft.kind == CXType_ConstantArray) return CXChildVisit_Continue;
    // A reference member is a pointer in memory, not the value param()
    // would map a `const&` scalar to.
    if (ft.kind == CXType_LValueReference || ft.kind == CXType_RValueReference) return CXChildVisit_Continue;
    Param p;
    if (!param(ft, &p) || p.use != "%") return CXChildVisit_Continue;
    // A `const char*` member is 8 bytes, not the goc string a `const
    // char*` parameter converts to: a pointer to its bytes.
    if (p.mtype == "cstr") p.mtype = "cptr:i8";
    if (p.mtype == "fnptr") return CXChildVisit_Continue;
    ci->fieldNames.insert(fname);
    // `c`: a const member, which goc must not assign; `v`: a volatile
    // one, read and written only in unsafe, as volatile accesses (32 2.2).
    bool ro = clang_isConstQualifiedType(clang_getCursorType(m)) != 0;
    bool vol = clang_isVolatileQualifiedType(clang_getCursorType(m)) != 0;
    std::string fflags = std::string(ro ? "c" : "") + (vol ? "v" : "");
    ci->lines += "G|" + ci->rec.name + "|" + fname + "|" + p.mtype + "|" +
                 std::to_string(bc->baseOff + off / 8) + (fflags.empty() ? "" : "|" + fflags) + "\n";
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_ConversionFunction) {
    if (bc->inherited || !ci->full || !is_public(m) || deleted(m) || !clang_CXXMethod_isConst(m))
      return CXChildVisit_Continue;
    std::string mret, wret;
    bool sret = false, addr = false;
    if (!result(clang_getResultType(clang_getCursorType(m)), &mret, &wret, &sret, &addr) || sret || addr)
      return CXChildVisit_Continue;
    if (mret.rfind("ptr:", 0) != 0 && mret.rfind("cptr:", 0) != 0) return CXChildVisit_Continue;
    std::string w = fresh(st);
    unit(st, w, "extern \"C\" " + wret + " " + w + "(const " + ci->rec.spelling +
                "* self) { " + guarded("return static_cast<" + wret + ">(*self);") + " }\n");
    ci->lines += "O|" + ci->rec.name + "|" + mret + "|" + w + "\n";
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_CXXMethod) member_function(ci, m, bc->inherited, bc->depth);
  return CXChildVisit_Continue;
}

void visit_class_body(ClassInfo* ci, CXCursor c, bool inherited, long long baseOff, int depth) {
  if (clang_Cursor_isNull(c) || !clang_isCursorDefinition(c)) return;
  BodyCtx bc{ci, inherited, baseOff, depth, c};
  clang_visitChildren(c, visit_member, &bc);
}

std::string impl_lines(ClassInfo& ci, long long size, long long align);

// goc moves the C++ objects it holds by value with memcpy and never runs
// the old object's destructor, so only a class that is trivially
// relocatable in practice may be held that way. Clang's relocatability
// builtins only accept trivially copyable classes (and libc++ marks few of
// its own), so this decides by the declarations, conservatively: a class is
// NOT relocatable ("" means it is) when it
//   - is a std class known to point into itself or to be address-bound:
//     libstdc++'s std::string, the node containers and std::function of
//     both libraries, streams and string buffers, mutexes, condition
//     variables, atomics, std::any;
//   - has a virtual base, a user-provided copy or move constructor or
//     destructor, or no usable move or copy constructor;
//   - has a pointer to its own type, or a pointer to the element type of
//     one of its own arrays (`char* p; char buf[16];`);
//   - has a base or a field (through arrays and cv-qualifiers) that is not.
// Known-relocatable std classes (libc++'s std::string, vector, the smart
// pointers, string_view, ...) are fine; std's tuple-likes (pair, tuple,
// optional, array, variant) and library internals (`std::__compressed_pair`)
// are judged by their contents. A class marked
// `[[clang::annotate("goc::relocatable")]]`, or named by `-Rns.T` (from
// `//goc:relocatable ns.T` in the goc source), is taken at its word.
struct RelocCtx {
  std::string why;
  int depth;
  CXType self;
  bool checkSpecials;
  std::vector<CXType> ptrs, arrs;  // pointee / element types of own fields
};

std::set<std::string> g_reloc_ok;                 // -R names
std::map<std::string, std::string> g_reloc_memo;  // canonical spelling -> why

std::string reloc_blocker(CXType t, int depth);

CXType unqual_canon(CXType t) {
  return clang_getCanonicalType(clang_getUnqualifiedType(clang_getCanonicalType(t)));
}

bool annotated_relocatable(CXCursor d) {
  bool found = false;
  clang_visitChildren(d, [](CXCursor ch, CXCursor, CXClientData data) -> CXChildVisitResult {
    if (clang_getCursorKind(ch) == CXCursor_AnnotateAttr && cursor_name(ch) == "goc::relocatable") {
      *static_cast<bool*>(data) = true;
      return CXChildVisit_Break;
    }
    return CXChildVisit_Continue;
  }, &found);
  return found;
}

CXChildVisitResult reloc_visit(CXCursor c, CXCursor, CXClientData data) {
  RelocCtx* rc = static_cast<RelocCtx*>(data);
  if (!rc->why.empty()) return CXChildVisit_Break;
  CXCursorKind k = clang_getCursorKind(c);
  if (k == CXCursor_CXXBaseSpecifier) {
    if (clang_isVirtualBase(c)) rc->why = "a virtual base";
    else rc->why = reloc_blocker(clang_getCursorType(c), rc->depth + 1);
  } else if (k == CXCursor_FieldDecl) {
    CXType ft = clang_getCanonicalType(clang_getCursorType(c));
    if (ft.kind == CXType_Pointer) {
      rc->ptrs.push_back(unqual_canon(clang_getPointeeType(ft)));
    } else if (ft.kind == CXType_ConstantArray) {
      CXType e = ft;
      while (e.kind == CXType_ConstantArray) e = clang_getCanonicalType(clang_getArrayElementType(e));
      rc->arrs.push_back(unqual_canon(e));
    }
    rc->why = reloc_blocker(ft, rc->depth + 1);
  } else if (rc->checkSpecials && k == CXCursor_Constructor) {
    bool cp = clang_CXXConstructor_isCopyConstructor(c) != 0;
    bool mv = clang_CXXConstructor_isMoveConstructor(c) != 0;
    if ((cp || mv) && !deleted(c) && !clang_CXXMethod_isDefaulted(c))
      rc->why = std::string("a user-defined ") + (mv ? "move" : "copy") + " constructor";
  } else if (rc->checkSpecials && k == CXCursor_Destructor) {
    if (!deleted(c) && !clang_CXXMethod_isDefaulted(c)) rc->why = "a user-defined destructor";
  }
  return rc->why.empty() ? CXChildVisit_Continue : CXChildVisit_Break;
}

// Whether the class has a usable (declared or implicit) move or copy
// constructor: an explicitly deleted move constructor, or a deleted copy
// constructor with no move constructor declared, makes it immovable in C++.
bool cxx_movable(CXCursor d) {
  struct M {
    bool moveDecl = false, moveDel = false, copyDel = false;
  } m;
  clang_visitChildren(d, [](CXCursor ch, CXCursor, CXClientData data) -> CXChildVisitResult {
    auto* m = static_cast<M*>(data);
    if (clang_getCursorKind(ch) != CXCursor_Constructor) return CXChildVisit_Continue;
    if (clang_CXXConstructor_isMoveConstructor(ch)) {
      m->moveDecl = true;
      if (deleted(ch)) m->moveDel = true;
    } else if (clang_CXXConstructor_isCopyConstructor(ch) && deleted(ch)) {
      m->copyDel = true;
    }
    return CXChildVisit_Continue;
  }, &m);
  if (m.moveDel) return false;
  if (m.copyDel && !m.moveDecl) return false;
  return true;
}

bool name_in(const std::string& q, const char* const* list, size_t n) {
  for (size_t i = 0; i < n; i++)
    if (q == list[i]) return true;
  return false;
}

std::string reloc_blocker_uncached(CXType t, int depth) {
  CXCursor decl = clang_getTypeDeclaration(t);
  CXCursor d = clang_getCursorDefinition(decl);
  std::string q = qual_name(decl);
  if (!q.empty() && g_reloc_ok.count(dotted(q))) return "";
  if (!clang_Cursor_isNull(d) && annotated_relocatable(d)) return "";
  bool checkSpecials = true;
  if (q.rfind("std::", 0) == 0) {
    static const char* const bad[] = {
        "std::function", "std::move_only_function", "std::copyable_function",
        "std::list", "std::map", "std::multimap", "std::set", "std::multiset",
        "std::unordered_map", "std::unordered_multimap", "std::unordered_set", "std::unordered_multiset",
        "std::basic_stringstream", "std::basic_istringstream", "std::basic_ostringstream",
        "std::basic_stringbuf", "std::basic_fstream", "std::basic_ifstream", "std::basic_ofstream",
        "std::basic_filebuf", "std::basic_ios", "std::basic_istream", "std::basic_ostream",
        "std::basic_iostream", "std::basic_streambuf", "std::basic_spanstream", "std::basic_syncbuf",
        "std::mutex", "std::recursive_mutex", "std::timed_mutex", "std::recursive_timed_mutex",
        "std::shared_mutex", "std::shared_timed_mutex", "std::condition_variable",
        "std::condition_variable_any", "std::once_flag", "std::atomic", "std::atomic_flag",
        "std::atomic_ref", "std::any", "std::barrier", "std::latch", "std::counting_semaphore",
        "std::stop_source", "std::stop_token", "std::stop_callback"};
    if (name_in(q, bad, sizeof(bad) / sizeof(bad[0]))) return q;
    if (q == "std::basic_string") {
      // Spellings drop inline namespaces, so libstdc++'s std::string (in
      // std::__cxx11, a pointer into its own buffer) and libc++'s (in
      // std::__1, safe to move) look alike: tell them apart by namespace.
      CXCursor tmpl = clang_getSpecializedCursorTemplate(decl);
      CXCursor ns = clang_getCursorSemanticParent(clang_Cursor_isNull(tmpl) ? decl : tmpl);
      if (cursor_name(ns) == "__cxx11") return "std::string (libstdc++)";
      return "";
    }
    // Moving these moves a pointer (or a few) to the heap.
    static const char* const ok[] = {
        "std::unique_ptr", "std::shared_ptr", "std::weak_ptr", "std::vector", "std::deque",
        "std::basic_string_view", "std::span", "std::allocator", "std::default_delete",
        "std::chrono::duration", "std::chrono::time_point", "std::char_traits", "std::less",
        "std::hash", "std::equal_to", "std::exception_ptr"};
    if (name_in(q, ok, sizeof(ok) / sizeof(ok[0]))) return "";
    // Tuple-likes and library internals (`std::__compressed_pair`,
    // `std::_Tuple_impl`): their special members only forward to their
    // contents, so judge the contents.
    static const char* const forward[] = {"std::pair", "std::tuple", "std::optional", "std::array",
                                          "std::variant", "std::expected"};
    if (name_in(q, forward, sizeof(forward) / sizeof(forward[0])) || q.find("::_") != std::string::npos)
      checkSpecials = false;
  }
  if (clang_Cursor_isNull(d)) return "";  // an incomplete class is never held by value
  if (checkSpecials && !cxx_movable(d)) return "a deleted move constructor";
  RelocCtx rc{"", depth, unqual_canon(t), checkSpecials, {}, {}};
  clang_visitChildren(d, reloc_visit, &rc);
  if (!rc.why.empty()) return rc.why;
  // Pointers into itself that no special member fixes up.
  for (const CXType& p : rc.ptrs) {
    if (clang_equalTypes(p, rc.self)) return "a pointer to its own type";
    for (const CXType& a : rc.arrs)
      if (clang_equalTypes(p, a)) return "a pointer into its own array";
  }
  return "";
}

std::string reloc_blocker(CXType t, int depth) {
  t = unqual_canon(t);
  while (t.kind == CXType_ConstantArray || t.kind == CXType_IncompleteArray)
    t = unqual_canon(clang_getArrayElementType(t));
  if (t.kind != CXType_Record) return "";
  if (depth > 24) return "a type nested too deeply to check";
  std::string key = spell(t);
  auto it = g_reloc_memo.find(key);
  if (it != g_reloc_memo.end()) return it->second;
  g_reloc_memo[key] = "";  // a recursive reference (through a pointer) is not a blocker
  std::string why = reloc_blocker_uncached(t, depth);
  g_reloc_memo[key] = why;
  return why;
}

// std::string and std::unique_ptr<T>: a fixed set of members.
void emit_std_class(State* st, const Rec& r, long long size, long long align) {
  std::string& out = st->ctx->out;
  const std::string& U = r.spelling;
  std::string nr = reloc_blocker(r.type, 0);
  out += "C|" + r.name + "|" + std::to_string(size) + "|" + std::to_string(align) + "|dm" + (nr.empty() ? "" : "N") + "\n";
  if (!nr.empty()) out += "R|" + r.name + "|" + nr + "\n";
  std::string w = fresh(st);
  unit(st, w, "extern \"C\" void " + w + "(void* out) { ::new (out) " + U + "(); }\n");
  out += "K|" + r.name + "||" + w + "\n";
  if (r.kind == kString) {
    w = fresh(st);
    unit(st, w, "extern \"C\" void " + w + "(void* out, const char* d, unsigned long long n) { " +
                guarded("::new (out) " + U + "(d ? d : \"\", d ? n : 0);") + " }\n");
    out += "K|" + r.name + "|cptr:i8,u64|" + w + "\n";
    w = fresh(st);
    unit(st, w, "extern \"C\" const char* " + w + "(const " + U + "* s) { return s->data(); }\n");
    out += "X|" + r.name + "|data|c|cptr:i8||" + w + "\n";
    w = fresh(st);
    unit(st, w, "extern \"C\" unsigned long long " + w + "(const " + U + "* s) { return s->size(); }\n");
    out += "X|" + r.name + "|size|c|u64||" + w + "\n";
    w = fresh(st);
    unit(st, w, "extern \"C\" void " + w + "(void* out, const " + U + "* s) { " + guarded("::new (out) " + U + "(*s);") + " }\n");
    out += "X|" + r.name + "|Clone|c|val:name:" + r.name + "||" + w + "\n";
  } else {
    Rec er;
    if (!rec_of(r.arg, &er)) return;
    want_class(st, er, true);
    w = fresh(st);
    // A checked entry of the toolchain's list (32 2.4): the object, never
    // a null pointer; an empty unique_ptr panics.
    unit(st, w, "extern \"C\" " + er.spelling + "* " + w + "(" + U + "* p) { if (!p->get()) goc_panic_cstr(\"std::unique_ptr is empty\"); return p->get(); }\n");
    out += "X|" + r.name + "|get|m|ref:name:" + er.name + "||" + w + "\n";
    out += "X|" + r.name + "|operator*|m|ref:name:" + er.name + "||" + w + "\n";
    w = fresh(st);
    unit(st, w, "extern \"C\" void " + w + "(" + U + "* p) { p->reset(); }\n");
    out += "X|" + r.name + "|reset|m|void||" + w + "\n";
    w = fresh(st);
    unit(st, w, "extern \"C\" " + er.spelling + "* " + w + "(" + U + "* p) { return p->release(); }\n");
    out += "X|" + r.name + "|release|m|ptr:name:" + er.name + "||" + w + "\n";
  }
  w = fresh(st);
  unit(st, w, "extern \"C\" void " + w + "(void* p) { using T = " + U + "; static_cast<T*>(p)->~T(); }\n");
  out += "D|" + r.name + "|" + w + "\n";
}

// scan_members: whether a record (its bases and members, recursively) has
// a pointer or reference member (32 2.6: not Owned, a view class) or a
// `mutable` one (not Shareable).
void scan_members(CXCursor rec, bool* ptr, bool* mut, int depth) {
  if (depth > 8 || clang_Cursor_isNull(rec)) return;
  struct Ctx { bool* ptr; bool* mut; int depth; } cx{ptr, mut, depth};
  clang_visitChildren(rec, [](CXCursor f, CXCursor, CXClientData d) -> CXChildVisitResult {
    auto* cx = static_cast<Ctx*>(d);
    CXCursorKind fk = clang_getCursorKind(f);
    if (fk == CXCursor_CXXBaseSpecifier) {
      CXCursor b = clang_getCursorDefinition(clang_getTypeDeclaration(clang_getCanonicalType(clang_getCursorType(f))));
      scan_members(b, cx->ptr, cx->mut, cx->depth + 1);
      return CXChildVisit_Continue;
    }
    if (fk != CXCursor_FieldDecl) return CXChildVisit_Continue;
    if (clang_CXXField_isMutable(f)) *cx->mut = true;
    CXType t = clang_getCanonicalType(clang_getCursorType(f));
    while (t.kind == CXType_ConstantArray) t = clang_getCanonicalType(clang_getArrayElementType(t));
    if (t.kind == CXType_Pointer || t.kind == CXType_LValueReference || t.kind == CXType_RValueReference ||
        t.kind == CXType_MemberPointer || t.kind == CXType_BlockPointer) {
      *cx->ptr = true;
    } else if (t.kind == CXType_Record) {
      scan_members(clang_getCursorDefinition(clang_getTypeDeclaration(t)), cx->ptr, cx->mut, cx->depth + 1);
    }
    return CXChildVisit_Continue;
  }, &cx);
}

void emit_class(State* st, Want& want) {
  const Rec& r = want.rec;
  long long size = clang_Type_getSizeOf(r.type);
  long long align = clang_Type_getAlignOf(r.type);
  if (size <= 0 || align <= 0) {
    want.done = want.fullDone = true;
    return;
  }
  bool first = !want.done;
  if (r.kind == kString || r.kind == kUniquePtr) {
    if (first) emit_std_class(st, r, size, align);
    want.done = want.fullDone = true;
    return;
  }
  CXCursor c = clang_getCursorDefinition(clang_getTypeDeclaration(r.type));
  if (clang_Cursor_isNull(c)) {
    want.done = want.fullDone = true;
    return;
  }
  ClassInfo ci;
  ci.st = st;
  ci.rec = r;
  ci.full = want.full;
  ci.abstract = clang_CXXRecord_isAbstract(c) != 0;
  ci.isUnion = clang_getCursorKind(c) == CXCursor_UnionDecl;
  if (ci.isUnion) {
    clang_visitChildren(c, [](CXCursor f, CXCursor, CXClientData d) -> CXChildVisitResult {
      if (clang_getCursorKind(f) == CXCursor_FieldDecl && !clang_isPODType(clang_getCursorType(f)))
        static_cast<ClassInfo*>(d)->unionMembers = false;
      return CXChildVisit_Continue;
    }, &ci);
  }
  visit_class_body(&ci, c, false, 0, 0);
  if (!ci.anyCtor && !ci.abstract) {
    // The implicit default constructor.  If the class has none (a
    // reference member, say), this wrapper does not compile and is dropped.
    std::string key = r.name + "|K|";
    if (!st->seen.count(key)) {
      st->seen.insert(key);
      std::string w = fresh(st);
      unit(st, w, "extern \"C\" void " + w + "(void* out) { " + guarded("::new (out) " + r.spelling + "();") + " }\n");
      ci.lines += "K|" + r.name + "||" + w + "\n";
    }
  }
  // Clone (32 2.7): a class whose copy constructor is not trivial is
  // move-only, and copies through a method; a wrapper that does not
  // compile (the copy constructor is deleted or private) is dropped. A
  // member of its own named Clone takes the name.
  bool trivial = clang_isPODType(r.type) != 0;
  bool hasPtrMember = false, hasMutable = false;
  scan_members(c, &hasPtrMember, &hasMutable, 0);
  if (want.full && !trivial && !ci.abstract) {
    bool own = false;
    for (const std::string& k : ci.methodKeys)
      if (k.rfind("Clone|", 0) == 0) own = true;
    std::string key = r.name + "|Clone";
    if (!own && !st->seen.count(key)) {
      st->seen.insert(key);
      std::string w = fresh(st);
      unit(st, w, "extern \"C\" void " + w + "(void* out, const " + r.spelling + "* self) { " +
                  guarded("::new (out) " + r.spelling + "(*self);") + " }\n");
      ci.lines += "X|" + r.name + "|Clone|c|val:name:" + r.name + "||" + w + "\n";
    }
  }
  std::string flags;
  if (ci.isUnion) flags += "u";
  if (trivial) flags += "t";
  if (hasPtrMember) flags += "P";
  if (hasMutable) flags += "M";
  if (ci.abstract) flags += "a";
  if (ci.polymorphic) flags += "p";
  if (ci.hasDtor) flags += "d";
  if (ci.movable) flags += "m";
  std::string nr = reloc_blocker(r.type, 0);
  if (!nr.empty()) flags += "N";
  std::string& out = st->ctx->out;
  if (first) {
    out += "C|" + r.name + "|" + std::to_string(size) + "|" + std::to_string(align) + "|" + flags + "\n";
    out += "H|C:" + r.name + "|" + def_hash(c) + "\n";
    if (!nr.empty()) out += "R|" + r.name + "|" + nr + "\n";
    if (ci.hasDtor) {
      std::string w = fresh(st);
      unit(st, w, "extern \"C\" void " + w + "(void* p) { using T = " + r.spelling +
                  "; static_cast<T*>(p)->~T(); }\n");
      out += "D|" + r.name + "|" + w + "\n";
    }
  }
  out += ci.lines;
  if (want.full && ci.hasDtor) {
    std::string w = fresh(st);
    unit(st, w, "extern \"C\" void " + w + "(void* p) { delete static_cast<" + r.spelling + "*>(p); }\n");
    out += "Z|" + r.name + "|" + w + "\n";
  }
  if (want.full) out += impl_lines(ci, size, align);
  want.done = true;
  if (want.full) want.fullDone = true;
}

// The subclass behind `@implements`: each override calls the goc method
// through vtable[i] with the goc value's address (given at init, or at
// `this + offset` for an object that holds the value); a non-pure one falls
// back to the base when vtable[i] is null.
std::string impl_lines(ClassInfo& ci, long long size, long long align) {
  // The bases' virtuals the class does not redeclare: an inherited pure
  // one left unimplemented would make the subclass abstract.
  for (const auto& kv : ci.inheritedVirtuals) {
    if (ci.virtualNames.count(kv.first)) continue;
    if (!kv.second.sig.ok) {
      if (kv.second.pure) ci.implementable = false;
      continue;
    }
    ci.virtualNames.insert(kv.first);
    ci.virtuals.push_back(kv.second);
  }
  if (!ci.polymorphic || !ci.virtualDtor || !ci.implementable || ci.virtuals.empty()) return "";
  State* st = ci.st;
  std::string impl = fresh(st) + "_impl";
  const std::string& q = ci.rec.spelling;
  std::string src = "namespace { struct " + impl + " final : " + q +
                    " {\n  void* goc_self;\n  void* const* goc_vt;\n  long long goc_off;\n"
                    "  void* goc_target() const { return goc_self ? goc_self : (char*)this + goc_off; }\n";
  std::string ilines;
  for (size_t i = 0; i < ci.virtuals.size(); i++) {
    const Virtual& v = ci.virtuals[i];
    std::string fnty = v.sig.wret + "(*)(void*";
    for (const auto& p : v.sig.ps) fnty += ", " + p.wtype;
    fnty += ")";
    std::string call = "reinterpret_cast<" + fnty + ">(goc_vt[" + std::to_string(i) + "])(goc_target()" +
                       v.sig.fwds() + ")";
    std::string ret = v.sig.wret == "void" ? "" : "return ";
    src += "  " + v.sig.wret + " " + v.name + "(" + v.sig.oparams() + ")" + (v.isConst ? " const" : "") + (v.noexc ? " noexcept" : "") +
           " override {\n";
    src += "    if (goc_vt[" + std::to_string(i) + "]) { " + ret + call + "; " + (ret.empty() ? "return; " : "") +
           "}\n";
    if (v.pure) {
      src += "    std::abort();\n";
    } else {
      std::string base_args;
      for (size_t a = 0; a < v.sig.ps.size(); a++) base_args += (a ? ", a" : "a") + std::to_string(a);
      src += "    " + ret + q + "::" + v.name + "(" + base_args + ");\n";
    }
    src += "  }\n";
    ilines += "I|" + ci.rec.name + "|" + std::to_string(i) + "|" + v.name + "|" + (v.isConst ? "c" : "m") +
              "|" + (v.pure ? "1" : "0") + "|" + v.sig.mret + "|" + v.sig.mparams() + "\n";
  }
  src += "}; }\n";
  // The target's pointer size (goc-clang may run for a 32-bit target):
  // goc passes u64/i64 as `long long`, 64 bits on every target (05 P2).
  long long ptr = static_cast<long long>(sizeof(void*));
  CXTranslationUnit tu = clang_Cursor_getTranslationUnit(clang_getTypeDeclaration(ci.rec.type));
  if (CXTargetInfo ti = tu ? clang_getTranslationUnitTargetInfo(tu) : nullptr) {
    int bits = clang_TargetInfo_getPointerWidth(ti);
    if (bits > 0) ptr = bits / 8;
    clang_TargetInfo_dispose(ti);
  }
  long long ialign = align > ptr ? align : ptr;
  // The base, three pointer-sized members, then the padding to the
  // subclass's alignment (sizeof is a multiple of alignof).
  long long isize = (size + ptr - 1) / ptr * ptr + 3 * ptr;
  isize = (isize + ialign - 1) / ialign * ialign;
  src += "static_assert(sizeof(" + impl + ") <= " + std::to_string(isize) + " && alignof(" + impl +
         ") <= " + std::to_string(ialign) + ", \"goc-clang: subclass layout\");\n";
  src += "extern \"C\" void " + impl + "_init(void* out, void* self, void* const* vt, long long off) { " +
         guarded("auto* o = ::new (out) " + impl + "; o->goc_self = self; o->goc_vt = vt; o->goc_off = off;") + " }\n";
  src += "extern \"C\" void " + impl + "_fini(void* p) { static_cast<" + impl + "*>(p)->~" + impl + "(); }\n";
  unit(st, impl, src);
  return "B|" + ci.rec.name + "|" + std::to_string(isize) + "|" + std::to_string(ialign) + "|" + impl +
         "_init|" + impl + "_fini\n" + ilines;
}

bool project_file(State* st, CXCursor c) {
  std::string file = cursor_file(c);
  const std::string& mh = st->ctx->main_header;
  std::string dir = mh.substr(0, mh.rfind('/') + 1);
  return file == mh || (!dir.empty() && file.compare(0, dir.size(), dir) == 0);
}

// Indexes every class definition and function of the translation unit by
// its dotted name (std excepted), for `-N` requests.
CXChildVisitResult index_visit(CXCursor c, CXCursor, CXClientData data) {
  State* st = static_cast<State*>(data);
  CXCursorKind k = clang_getCursorKind(c);
  if (k == CXCursor_Namespace) {
    if (cursor_name(c) == "std") return CXChildVisit_Continue;
    return CXChildVisit_Recurse;
  }
  if (k == CXCursor_LinkageSpec) return CXChildVisit_Recurse;
  if ((k == CXCursor_ClassDecl || k == CXCursor_StructDecl || k == CXCursor_UnionDecl) && clang_isCursorDefinition(c)) {
    std::string q = qual_name(c);
    if (!q.empty()) st->records[dotted(q)] = c;
    return CXChildVisit_Recurse;  // nested classes
  }
  if (k == CXCursor_FunctionDecl) {
    std::string q = qual_name(c);
    if (!q.empty()) st->funcs[dotted(q)].push_back(c);
  }
  return CXChildVisit_Continue;
}

CXChildVisitResult visit(CXCursor c, CXCursor parent, CXClientData data) {
  State* st = static_cast<State*>(data);
  CXCursorKind k = clang_getCursorKind(c);
  if ((k == CXCursor_TypeAliasDecl || k == CXCursor_TypedefDecl) && cursor_file(c) == st->probe_file) {
    Rec r;
    if (rec_of(clang_getTypedefDeclUnderlyingType(c), &r)) want_class(st, r, true);
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_VarDecl && cursor_file(c) == st->probe_file) {
    std::string var = cursor_name(c);
    auto it = st->probes.find(var);
    if (it == st->probes.end()) return CXChildVisit_Continue;
    CXType pt = clang_getCanonicalType(clang_getCursorType(c));
    CXType ft = clang_getCanonicalType(clang_getPointeeType(pt));
    // it->second is `ns.f[int32]|ns::f<int32_t>`.
    size_t bar = it->second.find('|');
    emit_function(st, it->second.substr(0, bar), it->second.substr(bar + 1), ft);
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_MacroDefinition || k == CXCursor_VarDecl || k == CXCursor_EnumDecl) {
    ::visit(c, parent, st->ctx);
    return CXChildVisit_Continue;
  }
  if (k == CXCursor_Namespace || k == CXCursor_LinkageSpec) {
    if (k == CXCursor_Namespace && cursor_name(c) == "std") return CXChildVisit_Continue;
    return CXChildVisit_Recurse;
  }
  if (!project_file(st, c)) return CXChildVisit_Continue;
  if (k == CXCursor_FunctionDecl) {
    std::string q = qual_name(c);
    // A free operator== / operator!= of two operands is written `a == b`
    // (32 2.14); other operators are not imported.
    std::string fname = cursor_name(c);
    bool eqOp = (fname == "operator==" || fname == "operator!=") && clang_Cursor_getNumArguments(c) == 2;
    if (q.empty() || q.rfind("__", 0) == 0 || (fname.rfind("operator", 0) == 0 && !eqOp))
      return CXChildVisit_Continue;
    if (deleted(c) || deprecated(c)) return CXChildVisit_Continue;
    emit_function_decl(st, dotted(q), q, c);
    return CXChildVisit_Continue;
  }
  if ((k == CXCursor_ClassDecl || k == CXCursor_StructDecl || k == CXCursor_UnionDecl) && clang_isCursorDefinition(c)) {
    Rec r;
    if (rec_of(clang_getCursorType(c), &r)) want_class(st, r, true);
    return CXChildVisit_Continue;
  }
  return CXChildVisit_Continue;
}

// Runs the C++ visitor: the header's own declarations, the requested
// names, then every class they need, until no more are wanted.
void run(State* st, CXCursor root) {
  g_state = st;
  clang_visitChildren(root, index_visit, st);
  clang_visitChildren(root, visit, st);
  for (const std::string& req : st->requests) {
    // The longest prefix that is a class: `rocksdb.DB.Open` wants rocksdb.DB.
    std::string p = req;
    bool found = false;
    while (!p.empty()) {
      auto it = st->records.find(p);
      if (it != st->records.end()) {
        Rec r;
        if (rec_of(clang_getCursorType(it->second), &r)) want_class(st, r, true);
        found = true;
        break;
      }
      auto ft = st->funcs.find(p);
      if (ft != st->funcs.end() && p == req) {
        for (CXCursor fc : ft->second)
          if (!deleted(fc) && !deprecated(fc)) emit_function_decl(st, p, colons(p), fc);
        found = true;
        break;
      }
      size_t dot = p.rfind('.');
      if (dot == std::string::npos) break;
      p = p.substr(0, dot);
    }
    (void)found;
  }
  for (size_t guard = 0; guard < 4096; guard++) {
    bool progress = false;
    for (size_t i = 0; i < st->order.size(); i++) {
      Want& w = st->wants[st->order[i]];
      if (!w.done || (w.full && !w.fullDone)) {
        emit_class(st, w);
        progress = true;
      }
    }
    if (!progress) break;
  }
  g_state = nullptr;
}

// `std.unique_ptr[rocksdb.DB]` -> `std::unique_ptr<rocksdb::DB>`; "" when
// it names anything but classes (scalars inside brackets are not mapped).
std::string template_spelling(const std::string& d) {
  if (d == "std.string") return "std::string";
  std::string out;
  for (size_t i = 0; i < d.size(); i++) {
    char ch = d[i];
    if (ch == '.') out += "::";
    else if (ch == '[') out += "<";
    else if (ch == ']') out += ">";
    else if (ch == ',') out += ", ";
    else if (std::isalnum((unsigned char)ch) || ch == '_') out += ch;
    else return "";
  }
  return out;
}

// `int32` -> `int32_t`: the goc scalar names a template may be given.
std::string cxx_scalar(const std::string& g) {
  static const std::map<std::string, std::string> m = {
      {"int8", "int8_t"},   {"int16", "int16_t"},   {"int32", "int32_t"},   {"int64", "int64_t"},
      {"int", "int64_t"},   {"uint8", "uint8_t"},   {"uint16", "uint16_t"}, {"uint32", "uint32_t"},
      {"uint64", "uint64_t"}, {"uint", "uint64_t"}, {"byte", "uint8_t"},    {"float32", "float"},
      {"float64", "double"}, {"bool", "bool"}};
  auto it = m.find(g);
  return it == m.end() ? "" : it->second;
}

}  // namespace cxx
