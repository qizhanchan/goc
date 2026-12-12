#!/usr/bin/env python3
"""Generate std/unicode/tables.goc from Go's $GOROOT/src/unicode/tables.go
and casetables.go.

usage: python3 std/unicode/gen_tables.py $(go env GOROOT) std/unicode/tables.goc

Transformations (goc rules):
  * `var _X = &RangeTable{...}` -> `var _X = RangeTable{...}`: *T is a borrow,
    so tables are values; their R16/R32 fields are []const view literals
    of constants: static data, which a package variable may hold (27 AG1).
  * maps hold RangeTable values: map[string]RangeTable.
  * package vars are initialised in declaration order (no dependency sort),
    so declarations are reordered: tables, then aliases, then maps.
  * keyed / sized array literals become []const slices.
  * `d{a, b, c}` -> `[3]rune{a, b, c}` (goc has no named array types).
  * SpecialCase is a struct wrapping its []const CaseRange.
"""
import os
import re
import sys


def chunks(src):
    """Split Go source into top-level declarations (comments dropped)."""
    lines = src.split("\n")
    out = []
    i = 0
    while i < len(lines):
        ln = lines[i]
        if ln.startswith("var ") or ln.startswith("const "):
            if ln.endswith("{") or ln.endswith("("):
                closer = "}" if ln.endswith("{") else ")"
                j = i + 1
                while lines[j] != closer:
                    j += 1
                out.append(lines[i:j + 1])
                i = j + 1
                continue
            out.append([ln])
        i += 1
    return out


R16, R32 = [], []  # every table's entries, in table order
CASES = []  # CaseRanges entries


def esc(data):
    """Go string literal body for raw bytes."""
    return "".join("\\x%02x" % b for b in data)


def be(vals, width):
    return b"".join(v.to_bytes(width, "big") for v in vals)


def case_entry(l):
    m = re.match(r"\t\{(0x[0-9A-F]+), (0x[0-9A-F]+), d\{([^}]*)\}\},$", l)
    assert m, l
    deltas = [eval(x, {}, {"UpperLower": 0x110000}) for x in m.group(3).split(",")]
    assert len(deltas) == 3
    return (int(m.group(1), 16), int(m.group(2), 16), *[d & 0xffffffff for d in deltas])


def pack_table(c):
    """`var _X = &RangeTable{...}` -> `var _X = RangeTable{R16: []const Range16{...}, ...}`.

    Each table's ranges are a view literal of constants, which the compiler
    emits as static data (no stores in the package init function), and
    which a package variable may hold (27 AG1: its borrows are of static
    arrays only)."""
    name = c[0].split()[1]
    sect, r16, r32, lat = None, [], [], None
    for l in c[1:-1]:
        t = l.strip()
        if t == "R16: []Range16{":
            sect = r16
        elif t == "R32: []Range32{":
            sect = r32
        elif t == "},":
            sect = None
        elif t in ("R16: []Range16{},", "R32: []Range32{},"):
            pass
        elif t.startswith("LatinOffset:"):
            lat = int(t.split()[1].rstrip(","))
        else:
            m = re.match(r"\{(0x[0-9a-f]+), (0x[0-9a-f]+), (\d+)\},$", t)
            assert m and sect is not None, (name, l)
            sect.append(tuple(int(x, 0) for x in m.groups()))
    def lit(typ, rs):
        return "[]const %s{%s}" % (typ, ", ".join("{0x%x, 0x%x, %d}" % r for r in rs))
    fields = []
    if r16:
        fields.append("R16: " + lit("Range16", r16))
    if r32:
        fields.append("R32: " + lit("Range32", r32))
    if lat is not None:
        fields.append("LatinOffset: %d" % lat)
    return ["var %s = RangeTable{%s}" % (name, ", ".join(fields))]


DECODE = """func be16(s string, i int) uint16 {
	return uint16(s[i])<<8 | uint16(s[i+1])
}

func be32(s string, i int) uint32 {
	return uint32(s[i])<<24 | uint32(s[i+1])<<16 | uint32(s[i+2])<<8 | uint32(s[i+3])
}

"""


def main():
    goroot, outp = sys.argv[1], sys.argv[2]
    src = open(os.path.join(goroot, "src/unicode/tables.go")).read()
    first, tables, aliases, maps = [], [], [], []
    for c in chunks(src):
        head = c[0]
        if head.startswith("const "):
            first.append(c)
        elif "map[string]" in head:
            c = [head.replace("map[string]*RangeTable", "map[string]RangeTable")] + c[1:]
            maps.append(c)
        elif head == "var (" or head == "var CaseRanges = _CaseRanges":
            if head == "var CaseRanges = _CaseRanges":
                continue  # CaseRanges is the literal itself (see below)
            aliases.append(c)
        elif "= &RangeTable{" in head:
            tables.append(pack_table(c))
        elif head.startswith("var _CaseRanges = []CaseRange{"):
            for l in c[1:-1]:
                CASES.append(case_entry(l))
            # A view literal of constants: static data (27 AG1).
            def neg(d):
                return d - (1 << 32) if d >= 1 << 31 else d
            tables.append(["var CaseRanges = []const CaseRange{" + ", ".join(
                "{0x%x, 0x%x, [3]rune{%d, %d, %d}}" % (e[0], e[1], neg(e[2]), neg(e[3]), neg(e[4]))
                for e in CASES) + "}"])
        elif head.startswith("var properties = [MaxLatin1 + 1]uint8{"):
            pc = dict(pC=1, pP=2, pN=4, pS=8, pZ=16, pLu=32, pLl=64, pp=128)
            pc["pg"] = pc["pp"] | pc["pZ"]
            pc["pLo"] = pc["pLl"] | pc["pLu"]
            out = ""
            for k, l in enumerate(c[1:-1]):
                m = re.match(r"\t0x([0-9A-F]{2}): ([^,]*),", l)
                v = 0
                if m:
                    assert int(m.group(1), 16) == k, l
                    v = eval(m.group(2), {}, pc)
                else:
                    assert re.match(r"\t0x([0-9A-F]{2}): 0x00,", l) or False, l
                out += "\\x%02x" % v
            assert k == 255
            tables.append(["// properties holds the p* bits of each code point under U+0100.",
                           'const properties = "%s"' % out])
        elif head.startswith("var asciiFold = [MaxASCII + 1]uint16{"):
            assert len(c) == 130
            vals = [int(l.strip().rstrip(","), 16) for l in c[1:-1]]
            tables.append(["// asciiFold is SimpleFold for code points under U+0080, 2 big-endian bytes each.",
                           'const asciiFold = "%s"' % esc(be(vals, 2))])
        elif head.startswith("var caseOrbit = []foldPair{"):
            pairs = []
            for l in c[1:-1]:
                m = re.match(r"\t\{(0x[0-9A-F]+), (0x[0-9A-F]+)\},$", l)
                assert m, l
                pairs.append((int(m.group(1), 16), int(m.group(2), 16)))
            tables.append(["// caseOrbit lists (From, To) pairs, 2 big-endian bytes each.",
                           'const caseOrbit = "%s"' % esc(be([x for p in pairs for x in p], 2))])
        else:
            raise SystemExit("unhandled declaration: " + head)

    # casetables.go: TurkishCase / AzeriCase.
    cs = open(os.path.join(goroot, "src/unicode/casetables.go")).read()
    turk = []
    for c in chunks(cs):
        if c[0].startswith("var _TurkishCase = SpecialCase{"):
            body = [re.sub(r"\bd\{", "[3]rune{", l.replace("CaseRange{", "{", 1)) for l in c[1:-1]]
            turk = (["var _TurkishCase = SpecialCase{ranges: []CaseRange{"] + body + ["}}"])
    assert turk
    tables.append(turk)
    aliases.append(["var TurkishCase SpecialCase = _TurkishCase"])
    aliases.append(["var AzeriCase SpecialCase = _TurkishCase"])
    # graphic.go's range lists; here because they must be initialised after
    # the tables they copy.
    aliases.append(["// GraphicRanges defines the set of graphic characters according to Unicode.",
                    "var GraphicRanges []const RangeTable = []RangeTable{",
                    "\tL, M, N, P, S, Zs,", "}"])
    aliases.append(["// PrintRanges defines the set of printable characters according to Go.",
                    "// ASCII space, U+0020, is handled separately.",
                    "var PrintRanges []const RangeTable = []RangeTable{",
                    "\tL, M, N, P, S,", "}"])

    with open(outp, "w") as f:
        f.write("// Code generated by std/unicode/gen_tables.py from Go's unicode/tables.go and\n")
        f.write("// casetables.go (BSD license). DO NOT EDIT.\n\n")
        f.write("package unicode\n\n")
        f.write(DECODE + "\n")
        decls = [c for group in (first, tables, aliases, maps) for c in group]
        f.write("\n\n".join("\n".join(c) for c in decls) + "\n")


main()
