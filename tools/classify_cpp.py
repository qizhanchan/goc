"""Classify C/C++ API functions by how safely `import Cpp` can call them.

Usage: python3 classify.py <name> <header-dir-filter> <clang args...> -- <wrapper.h>

Every public function or method declared in a file under <header-dir-filter>
is classified as:
  safe      maps onto the borrow model with no extra information
  cstr      safe only if `const char*` parameters count as NUL-terminated input
  handle    safe only if opaque struct pointers count as library handles
  unsafe    needs `unsafe` or a contract; reasons are listed
  unknown   depends on template parameters
"""

import collections
import json
import sys

sys.path.insert(0, "/opt/homebrew/opt/llvm@22/lib/python3.13/site-packages")
from clang import cindex  # noqa: E402

cindex.Config.set_library_file("/opt/homebrew/opt/llvm@22/lib/libclang.dylib")
K = cindex.CursorKind
T = cindex.TypeKind

STD_OWNING = (
    "std::basic_string<", "std::vector<", "std::unique_ptr<", "std::shared_ptr<",
    "std::map<", "std::unordered_map<", "std::set<", "std::unordered_set<",
    "std::optional<", "std::function<", "std::pair<", "std::tuple<",
    "std::deque<", "std::list<", "std::array<", "std::chrono::", "std::atomic<",
    "std::mutex", "std::thread",
)
STD_VIEW = ("std::basic_string_view<", "std::span<", "std::initializer_list<")
CHAR_KINDS = {T.CHAR_S, T.CHAR_U, T.SCHAR, T.UCHAR}
SCALARS = {
    T.VOID, T.BOOL, T.CHAR_U, T.UCHAR, T.CHAR16, T.CHAR32, T.USHORT, T.UINT,
    T.ULONG, T.ULONGLONG, T.UINT128, T.CHAR_S, T.SCHAR, T.WCHAR, T.SHORT,
    T.INT, T.LONG, T.LONGLONG, T.INT128, T.FLOAT, T.DOUBLE, T.LONGDOUBLE,
    T.NULLPTR, T.ENUM, T.FLOAT128, T.HALF, T.FLOAT16,
}


def norm(spelling):
    for p in ("const ", "volatile ", "struct ", "class ", "enum "):
        spelling = spelling.replace(p, "")
    return spelling.replace("std::__1::", "std::").replace("std::__cxx11::", "std::")


record_cache = {}
opaque_names = set()


def record_kind(t):
    """'owning', 'pod', 'view', 'opaque' or 'unknown' for a record type."""
    name = norm(t.spelling)
    if name.startswith(STD_OWNING):
        return "owning"
    if name.startswith(STD_VIEW):
        return "view"
    decl = t.get_declaration()
    defn = decl.get_definition()
    if defn is None:
        opaque_names.add(name)
        return "opaque"
    key = defn.get_usr() or name
    if key in record_cache:
        return record_cache[key]
    record_cache[key] = "pod"  # break cycles
    user_copy_or_dtor = False
    has_pointer = False
    for c in defn.get_children():
        if c.kind == K.DESTRUCTOR:
            user_copy_or_dtor = True
        elif c.kind == K.CONSTRUCTOR and (c.is_copy_constructor() or c.is_move_constructor()):
            user_copy_or_dtor = True
        elif c.kind == K.FIELD_DECL:
            ft = c.type.get_canonical()
            if ft.kind in (T.POINTER, T.LVALUEREFERENCE, T.RVALUEREFERENCE, T.MEMBERPOINTER):
                has_pointer = True
            elif ft.kind == T.RECORD and record_kind(ft) in ("view", "unknown"):
                has_pointer = True
        elif c.kind == K.CXX_BASE_SPECIFIER:
            if record_kind(c.type.get_canonical()) == "view":
                has_pointer = True
    if user_copy_or_dtor:
        kind = "owning"
    elif has_pointer:
        kind = "view"
    else:
        kind = "pod"
    record_cache[key] = kind
    return kind


borrow_field_cache = {}


def has_borrow_field(t, depth=0):
    """Whether a record, or a base of it, has a pointer, reference or view
    field: somewhere a constructor could keep a borrowed argument (D19)."""
    if depth > 8:
        return False
    decl = t.get_declaration()
    defn = decl.get_definition()
    if defn is None:
        return False
    key = defn.get_usr() or norm(t.spelling)
    if key in borrow_field_cache:
        return borrow_field_cache[key]
    borrow_field_cache[key] = False  # break cycles
    found = False
    for c in defn.get_children():
        if c.kind == K.FIELD_DECL:
            ft = c.type.get_canonical()
            if ft.kind in (T.POINTER, T.LVALUEREFERENCE, T.RVALUEREFERENCE, T.MEMBERPOINTER):
                found = True
            elif ft.kind == T.RECORD and (record_kind(ft) == "view" or has_borrow_field(ft, depth + 1)):
                found = True
        elif c.kind == K.CXX_BASE_SPECIFIER:
            if has_borrow_field(c.type.get_canonical(), depth + 1):
                found = True
        if found:
            break
    borrow_field_cache[key] = found
    return found


def is_borrow_param(t):
    """A reference, pointer or view parameter: one a constructor could keep."""
    t = t.get_canonical()
    if t.kind in (T.LVALUEREFERENCE, T.RVALUEREFERENCE):
        # Even `const T&` of an owning type: the class may keep its address.
        return True
    if t.kind == T.POINTER:
        return t.get_pointee().get_canonical().kind not in (T.FUNCTIONPROTO, T.FUNCTIONNOPROTO)
    if t.kind == T.RECORD:
        return record_kind(t) == "view"
    return False


def classify_type(t, role, annotations, f7=False):
    """Return a set of reasons; empty means safe. role is 'param' or 'return'."""
    t = t.get_canonical()
    k = t.kind
    if k in SCALARS:
        return set()
    if k in (T.UNEXPOSED, T.DEPENDENT, T.AUTO) or "type-parameter" in t.spelling:
        return {"unknown"}
    if k in (T.ELABORATED,):
        return classify_type(t.get_named_type(), role, annotations)
    if k == T.RECORD:
        rk = record_kind(t)
        if rk in ("owning", "pod"):
            return set()
        if rk == "view":
            if role == "param" and norm(t.spelling).startswith(STD_VIEW):
                return set()
            return set() if "lifetimebound" in annotations else {"view-type"}
        return {"unknown"}
    if k in (T.LVALUEREFERENCE, T.RVALUEREFERENCE):
        pointee = t.get_pointee().get_canonical()
        inner = classify_type(pointee, "param", annotations) - {"view-type"}
        if role == "param":
            return inner
        if "lifetimebound" in annotations:
            return inner
        return inner | ({"ret-borrow-f7"} if f7 else {"ref-return"})
    if k == T.POINTER:
        pointee = t.get_pointee().get_canonical()
        pk = pointee.kind
        if pk in (T.FUNCTIONPROTO, T.FUNCTIONNOPROTO):
            return {"callback"}
        if role == "param":
            if "counted_by" in annotations:
                return set()
            if pk in CHAR_KINDS and pointee.is_const_qualified():
                return {"cstr"}
            if pk == T.RECORD and record_kind(pointee) == "opaque":
                return {"handle"}
            if pk == T.POINTER:
                return {"out-pointer"}
            if pk == T.VOID:
                return {"void-pointer"}
            if pk == T.RECORD:
                return {"object-pointer"}
            if pk in CHAR_KINDS:
                return {"char-buffer"}
            return {"scalar-pointer-param"}
        if "lifetimebound" in annotations:
            return set()
        if pk == T.RECORD and record_kind(pointee) == "opaque":
            return {"handle-return"}
        if f7:
            return {"ret-borrow-f7"}
        return {"pointer-return"}
    if k in (T.CONSTANTARRAY, T.INCOMPLETEARRAY, T.VARIABLEARRAY):
        return {"raw-pointer-param"}
    if k == T.MEMBERPOINTER:
        return {"raw-pointer-param"}
    return {"unknown"}


def annotations_of(cursor):
    text = " ".join(tok.spelling for tok in cursor.get_tokens())
    found = set()
    if "lifetimebound" in text or "LIFETIMEBOUND" in text:
        found.add("lifetimebound")
    if "__counted_by" in text or "__sized_by" in text:
        found.add("counted_by")
    if "lifetime_capture_by" in text:
        found.add("capture_by")
    deleted = "= delete" in text or "=delete" in text
    return found, deleted


FUNC_KINDS = {K.FUNCTION_DECL, K.CXX_METHOD, K.CONSTRUCTOR, K.CONVERSION_FUNCTION}


def walk(cursor, path_filter, out, seen):
    for c in cursor.get_children():
        loc = c.location
        if loc.file is None or path_filter not in loc.file.name:
            if c.kind in (K.NAMESPACE, K.LINKAGE_SPEC, K.UNEXPOSED_DECL):
                walk(c, path_filter, out, seen)
            continue
        if c.kind in (K.NAMESPACE, K.LINKAGE_SPEC, K.UNEXPOSED_DECL, K.CLASS_DECL,
                      K.STRUCT_DECL, K.CLASS_TEMPLATE):
            if c.kind in (K.CLASS_DECL, K.STRUCT_DECL, K.CLASS_TEMPLATE) and not c.is_definition():
                continue
            walk(c, path_filter, out, seen)
            continue
        if c.kind == K.FUNCTION_TEMPLATE:
            usr = c.get_usr()
            if usr not in seen:
                seen.add(usr)
                out.append((c, "template"))
            continue
        if c.kind not in FUNC_KINDS:
            continue
        if c.access_specifier in (cindex.AccessSpecifier.PRIVATE, cindex.AccessSpecifier.PROTECTED):
            continue
        usr = c.get_usr()
        if usr in seen:
            continue
        seen.add(usr)
        out.append((c, "func"))


def qualified(c):
    parts = []
    p = c
    while p is not None and p.kind != K.TRANSLATION_UNIT:
        if p.spelling:
            parts.append(p.spelling)
        p = p.semantic_parent
    return "::".join(reversed(parts))


def main():
    name, path_filter = sys.argv[1], sys.argv[2]
    sep = sys.argv.index("--")
    args, header = sys.argv[3:sep], sys.argv[sep + 1]
    tu = cindex.Index.create().parse(header, args=args)
    errors = [d for d in tu.diagnostics if d.severity >= cindex.Diagnostic.Error]
    for d in errors[:5]:
        print("clang error:", d, file=sys.stderr)
    found = []
    walk(tu.cursor, path_filter, found, set())

    results = []
    for c, kind in found:
        if kind == "template":
            results.append((qualified(c), {"unknown"}, False))
            continue
        ann, deleted = annotations_of(c)
        if deleted:
            continue
        reasons = set()
        borrowish = sum(1 for a in c.get_arguments()
                        if a.type.get_canonical().kind in (T.POINTER, T.LVALUEREFERENCE, T.RVALUEREFERENCE))
        f7 = (c.kind == K.CXX_METHOD and not c.is_static_method()) or borrowish == 1
        if c.kind not in (K.CONSTRUCTOR,):
            reasons |= classify_type(c.result_type, "return", ann, f7)
        for a in c.get_arguments():
            reasons |= classify_type(a.type, "param", ann)
        if c.type.kind == T.FUNCTIONPROTO and c.type.is_function_variadic():
            reasons.add("varargs")
        # The constructor rule: a constructor of a class with somewhere to
        # keep a borrow may keep a reference, pointer or view argument, unless
        # annotated `lifetime_capture_by`/`lifetimebound`. A view class's
        # constructor (`Slice(const std::string&)`) is still safe: the new
        # view borrows every such argument. Any other class needs a contract.
        ctor_capture = False
        if (c.kind == K.CONSTRUCTOR
                and not (c.is_copy_constructor() or c.is_move_constructor())
                and not ({"capture_by", "lifetimebound"} & ann)
                and any(is_borrow_param(a.type) for a in c.get_arguments())):
            cls = c.semantic_parent.type.get_canonical()
            if record_kind(cls) == "view":
                ctor_capture = "view"
            elif has_borrow_field(cls):
                ctor_capture = True
        results.append((qualified(c), reasons, ctor_capture))

    levels = [
        ("L0 D19 as written", set()),
        ("L1 + const char* input", {"cstr"}),
        ("L2 + opaque C handles", {"cstr", "handle", "handle-return"}),
        ("L3 + object pointer params as ?*T", {"cstr", "handle", "handle-return", "object-pointer"}),
        ("L4 + F7 for returned borrows", {"cstr", "handle", "handle-return", "object-pointer", "ret-borrow-f7"}),
    ]
    allowed_all = levels[-1][1]

    def bucket(r):
        if "unknown" in r:
            return "unknown"
        for name, allowed in levels:
            if r <= allowed:
                return name
        return "unsafe"

    def cumulative_of(rs):
        buckets = collections.Counter(bucket(r) for r in rs)
        known = len(rs) - buckets.get("unknown", 0)
        cumulative = {}
        running = 0
        for lv, _ in levels:
            running += buckets.get(lv, 0)
            cumulative[lv] = f"{running} ({100 * running / max(known, 1):.0f}%)"
        return buckets, known, cumulative

    without_rule = [r for _, r, _ in results]
    view_ctors = sum(1 for _, r, cap in results if cap == "view" and "unknown" not in r)
    results = [(q, r | {"ctor-capture"} if cap is True else r) for q, r, cap in results]
    with_rule = [r for _, r in results]
    _, _, cumulative_without = cumulative_of(without_rule)
    buckets, known, cumulative = cumulative_of(with_rule)
    ctor_capture = sum(1 for r in with_rule if "ctor-capture" in r and "unknown" not in r)
    reasons = collections.Counter()
    for _, r in results:
        if bucket(r) == "unsafe":
            for x in r - allowed_all:
                reasons[x] += 1
    examples = collections.defaultdict(list)
    for q, r in results:
        b = bucket(r)
        if len(examples[b]) < 8:
            examples[b].append([q, sorted(r)])
    ctor_examples = [q for q, r in results if "ctor-capture" in r][:12]
    print(json.dumps({
        "library": name,
        "functions": len(results),
        "clang_errors": len(errors),
        "templates_or_unknown": buckets.get("unknown", 0),
        "classified": known,
        "cumulative_safe": cumulative,
        "cumulative_safe_without_ctor_rule": cumulative_without,
        "ctor_capture": ctor_capture,
        "view_ctors_borrowing_args": view_ctors,
        "ctor_capture_examples": ctor_examples,
        "still_unsafe": buckets.get("unsafe", 0),
        "opaque_handle_types": len(opaque_names),
        "unsafe_reasons": dict(reasons.most_common()),
        "examples": examples,
    }, ensure_ascii=False, indent=1))


main()
