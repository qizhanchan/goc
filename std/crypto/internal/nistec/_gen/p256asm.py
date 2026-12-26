#!/usr/bin/env python3
"""Translates Go's crypto/internal/fips140/nistec/p256_asm_arm64.s (and the
table in p256_table.go) into the GNU-syntax p256_asm_arm64.S that goc
assembles. The instructions are kept one for one; what changes is the syntax
and the calling convention (Go passes arguments on the stack and keeps no
register; C passes them in x0.. and keeps x19-x30).

Usage: python3 -I p256asm.py GOROOT/src/crypto/internal/fips140/nistec out.S
"""
import re
import subprocess
import sys

# Exported functions: number of arguments, and the offset of a result.
FUNCS = {
    "p256MovCond": (4, None), "p256NegCond": (2, None), "p256Sqr": (3, None),
    "p256Mul": (3, None), "p256FromMont": (2, None), "p256Select": (3, None),
    "p256SelectAffine": (3, None), "p256PointAddAffineAsm": (6, None),
    "p256PointDoubleAsm": (2, None), "p256PointAddAsm": (3, 24),
}
CONSTS = {
    "p256const0": [0x00000000ffffffff], "p256const1": [0xffffffff00000001],
    "p256one": [1, 0xffffffff00000000, 0xffffffffffffffff, 0x00000000fffffffe],
}
# Frame: the callee-saved registers are pushed first; below them 0..400 are
# the source's locals (its largest frame is 392 bytes) and 400..448 the
# arguments.
ARGS, FRAME, PUSH = 400, 448, 96
SAVED = [(19, 20), (21, 22), (23, 24), (25, 26), (27, 28), (29, 30)]

def split(s):
    """Splits at commas outside parentheses."""
    out, depth, cur = [], 0, ""
    for c in s:
        depth += c == "("
        depth -= c == ")"
        if c == "," and depth == 0:
            out.append(cur.strip())
            cur = ""
        else:
            cur += c
    if cur.strip():
        out.append(cur.strip())
    return out


def number(s):
    if not re.fullmatch(r"[0-9a-fA-Fx+\-*() ]+", s):
        raise ValueError("not a number: " + s)
    return eval(s, {"__builtins__": {}})


def reg(s):
    s = s.strip()
    if s == "ZR":
        return "xzr"
    if s == "RSP":
        return "sp"
    m = re.fullmatch(r"R(\d+)", s)
    if not m:
        raise ValueError("not a register: " + s)
    if m.group(1) == "18" or m.group(1) == "27":
        raise ValueError("reserved register: " + s)
    return "x" + m.group(1)


def operand(s):
    """A source operand of an arithmetic instruction."""
    s = s.strip()
    if s.startswith("$"):
        n = number(s[1:])
        return "#%d" % n
    m = re.fullmatch(r"(R\d+)\s*(<<|>>)\s*(\d+)", s)
    if m:
        return "%s, %s #%s" % (reg(m.group(1)), "lsl" if m.group(2) == "<<" else "lsr", m.group(3))
    return reg(s)


def memory(s):
    m = re.fullmatch(r"(.*)\((R\d+|RSP)\)", s.strip())
    if not m:
        raise ValueError("not a memory operand: " + s)
    off = m.group(1).strip()
    return reg(m.group(2)), number(off) if off else 0


def address(s):
    base, off = memory(s)
    return "[%s, #%d]" % (base, off) if off else "[%s]" % base


def symbol(s):
    m = re.fullmatch(r"(\w+)<>(?:\+(0x[0-9a-fA-F]+|\d+))?\(SB\)", s.strip())
    if not m:
        return None
    return CONSTS[m.group(1)][number(m.group(2) or "0") // 8:]


def argument(s):
    m = re.fullmatch(r"\w+\+(\d+)\(FP\)", s.strip())
    return int(m.group(1)) if m else None


def pair(s):
    m = re.fullmatch(r"\(\s*(R\d+)\s*,\s*(R\d+)\s*\)", s.strip())
    return (reg(m.group(1)), reg(m.group(2))) if m else None


def three(op, ops):
    """Go's `OP src2, src1, dst` (or `OP src, dst`) is `op dst, src1, src2`."""
    if len(ops) == 2:
        src, dst = ops
        first = dst
    else:
        src, first, dst = ops
    second = operand(src)
    if op == "eor" and second == "#-1":
        return "mvn %s, %s" % (reg(dst), reg(first))
    if second == "#0" and op in ("adc", "adcs", "sbc", "sbcs"):
        second = "xzr"
    if second.startswith("#") and op in ("mul", "umulh"):
        raise ValueError("immediate multiply")
    return "%s %s, %s, %s" % (op, reg(dst), reg(first), second)


def translate(op, ops, fn):
    args, ret = FUNCS.get(fn, (0, None))
    if op in ("ADDS", "ADD", "ADC", "ADCS", "SUB", "SUBS", "SBC", "SBCS", "AND", "ANDS", "ORR", "EOR", "MUL", "UMULH"):
        return [three(op.lower(), ops)]
    if op == "CMP":
        return ["cmp %s, %s" % (reg(ops[1]), operand(ops[0]))]
    if op == "CSEL":
        cond, a, b, d = ops
        return ["csel %s, %s, %s, %s" % (reg(d), reg(a), reg(b), cond.lower())]
    if op == "EXTR":
        lsb, m, n, d = ops
        return ["extr %s, %s, %s, %s" % (reg(d), reg(n), reg(m), operand(lsb))]
    if op == "LSR":
        if len(ops) == 2:
            return ["lsr %s, %s, %s" % (reg(ops[1]), reg(ops[1]), operand(ops[0]))]
        return ["lsr %s, %s, %s" % (reg(ops[2]), reg(ops[1]), operand(ops[0]))]
    if op == "MOVD":
        src, dst = ops
        if argument(src) is not None:
            return ["ldr %s, [sp, #%d]" % (reg(dst), ARGS + argument(src))]
        if argument(dst) is not None:
            if argument(dst) != ret:
                raise ValueError("store to an argument")
            return ["str %s, [sp, #%d]" % (reg(src), ARGS + argument(dst))]
        if symbol(src) is not None:
            return ["ldr %s, =0x%016x" % (reg(dst), symbol(src)[0])]
        if src.startswith("$"):
            n = number(src[1:])
            if n == -1:
                return ["mov %s, #-1" % reg(dst)]
            return ["mov %s, #%d" % (reg(dst), n)]
        if "(" in src:
            return ["ldr %s, %s" % (reg(dst), address(src))]
        if "(" in dst:
            return ["str %s, %s" % (reg(src), address(dst))]
        return ["mov %s, %s" % (reg(dst), reg(src))]
    if op in ("LDP", "LDP.P"):
        src, dst = ops
        a, b = pair(dst)
        if symbol(src) is not None:
            v = symbol(src)
            return ["ldr %s, =0x%016x" % (a, v[0]), "ldr %s, =0x%016x" % (b, v[1])]
        if op == "LDP.P":
            base, off = memory(src)
            return ["ldp %s, %s, [%s], #%d" % (a, b, base, off)]
        return ["ldp %s, %s, %s" % (a, b, address(src))]
    if op == "STP":
        src, dst = ops
        a, b = pair(src)
        return ["stp %s, %s, %s" % (a, b, address(dst))]
    if op == "CALL":
        return ["bl " + local(re.fullmatch(r"(\w+)<>\(SB\)", ops[0]).group(1))]
    if op == "CBNZ":
        return ["cbnz %s, %s" % (reg(ops[0]), label(fn, ops[1]))]
    if op == "BNE":
        return ["b.ne " + label(fn, ops[0])]
    if op == "RET":
        if fn not in FUNCS:
            return ["ret"]
        out = []
        if ret is not None:
            out.append("ldr x0, [sp, #%d]" % (ARGS + ret))
        out.append("add sp, sp, #%d" % FRAME)
        for i, (a, b) in reversed(list(enumerate(SAVED))):
            if i:
                out.append("ldp x%d, x%d, [sp, #%d]" % (a, b, 16 * i))
        out.append("ldp x19, x20, [sp], #%d" % PUSH)
        out.append("ret")
        return out
    raise ValueError("unknown instruction " + op)


def local(name):
    return "GOC_LOCAL(%s)" % name


def label(fn, name):
    return "GOC_LOCAL(%s_%s)" % (fn, name)


def table(path):
    text = open(path, encoding="utf-8").read()
    body = text[text.index("p256PrecomputedEmbed = [...]byte{"):]
    body = body[body.index("{") + 1:body.index("}")]
    data = bytes(int(x, 0) for x in body.replace("\n", "").split(",") if x.strip())
    assert len(data) == 43 * 32 * 64, len(data)
    words = [int.from_bytes(data[i:i + 8], "little") for i in range(0, len(data), 8)]
    out = ["\t.p2align 6", "GOC_LOCAL(p256Precomputed):"]
    for i in range(0, len(words), 4):
        out.append("\t.quad " + ", ".join("0x%016x" % w for w in words[i:i + 4]))
    return out


def main():
    src, dst = sys.argv[1], sys.argv[2]
    text = open(src + "/p256_asm_arm64.s", encoding="utf-8").read()
    text = text.replace('#include "textflag.h"', "#define NOSPLIT 4")
    text = subprocess.run(["cc", "-E", "-P", "-x", "c", "-"], input=text, capture_output=True,
                          text=True, check=True).stdout
    out = [
        "// Code generated by _gen/p256asm.py from Go's",
        "// crypto/internal/fips140/nistec/p256_asm_arm64.s and p256_table.go.",
        "// DO NOT EDIT.",
        "//",
        "// Copyright 2018 The Go Authors. All rights reserved.",
        "// Use of this source code is governed by a BSD-style",
        "// license that can be found in std/LICENSE.",
        "//",
        "// p256SelectAffine takes the number of a table rather than its address:",
        "// the precomputed multiples of the generator are here, beside it.",
        '#include "goc_asm.h"',
        "",
    ]
    fn = None
    for line in text.split("\n"):
        line = line.strip()
        if not line or line.startswith("DATA") or line.startswith("GLOBL"):
            continue
        if line.startswith("TEXT"):
            m = re.match(r"TEXT\s+(·?)(\w+)(<>)?\(SB\)", line)
            fn = m.group(2)
            if m.group(1) and fn == "p256SelectAffine":
                out.extend(table(src_table))
            out.append("")
            if m.group(1):
                args, _ = FUNCS[fn]
                out.append("GOC_FUNC(%s)" % (fn if fn.endswith("Asm") else fn + "Asm"))
                out.append("\tstp x19, x20, [sp, #-%d]!" % PUSH)
                for i, (a, b) in enumerate(SAVED):
                    if i:
                        out.append("\tstp x%d, x%d, [sp, #%d]" % (a, b, 16 * i))
                out.append("\tsub sp, sp, #%d" % FRAME)
                for i in range(args):
                    out.append("\tstr x%d, [sp, #%d]" % (i, ARGS + 8 * i))
                if fn == "p256SelectAffine":
                    # The second argument is the table's number.
                    out.append("\tadr x9, GOC_LOCAL(p256Precomputed)")
                    out.append("\tadd x9, x9, x1, lsl #11")
                    out.append("\tstr x9, [sp, #%d]" % (ARGS + 8))
            else:
                out.append("\t.p2align 4")
                out.append(local(fn) + ":")
            continue
        for stmt in line.split(";"):
            stmt = stmt.strip()
            if not stmt:
                continue
            if re.fullmatch(r"\w+:", stmt):
                out.append(label(fn, stmt[:-1]) + ":")
                continue
            m = re.match(r"(\S+)\s*(.*)", stmt)
            try:
                for ins in translate(m.group(1), split(m.group(2)), fn):
                    out.append("\t" + ins)
                    if ins == "ret":
                        out.append("\t.ltorg")
            except Exception as e:
                raise SystemExit("%s: %s: %r" % (fn, stmt, e))
    open(dst, "w").write("\n".join(out) + "\n")


src_table = None
if __name__ == "__main__":
    src_table = sys.argv[1] + "/p256_table.go"
    main()
