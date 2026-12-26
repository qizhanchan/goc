#!/usr/bin/env python3
"""Translates Go's crypto/internal/fips140/nistec/p256_asm_amd64.s (and the
table in p256_table.go) into the GNU-syntax p256_asm_amd64.S that goc
assembles. The instructions are kept one for one; what changes is the syntax
and the calling convention (Go passes arguments on the stack and keeps no
register; the System V ABI passes them in registers and keeps rbx, rbp and
r12-r15). Only baseline x86-64 and SSE2 are used.

Usage: python3 -I p256asm_amd64.py GOROOT/src/crypto/internal/fips140/nistec out.S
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
# Below the six saved registers: 0..688 are the source's locals (its largest
# frame is 680 bytes), then the arguments. FRAME leaves rsp 16-byte aligned.
ARGS, FRAME = 688, 744
SAVED = ["rbp", "rbx", "r12", "r13", "r14", "r15"]
ARGREGS = ["rdi", "rsi", "rdx", "rcx", "r8", "r9"]
Q = {"AX": "rax", "BX": "rbx", "CX": "rcx", "DX": "rdx", "SI": "rsi", "DI": "rdi", "BP": "rbp"}
L = {k: "e" + v[1:] for k, v in Q.items()}
for i in range(8, 16):
    Q["R%d" % i] = "r%d" % i
    L["R%d" % i] = "r%dd" % i

# Go's mnemonic, the GNU one, and the width of its general registers.
OPS = {
    "MOVQ": ("movq", Q), "MOVL": ("movl", L), "MOVOU": ("movdqu", Q), "ADDQ": ("addq", Q),
    "ADCQ": ("adcq", Q), "SUBQ": ("subq", Q), "SBBQ": ("sbbq", Q), "ANDQ": ("andq", Q),
    "ORQ": ("orq", Q), "XORQ": ("xorq", Q), "TESTQ": ("testq", Q), "MULQ": ("mulq", Q),
    "DECQ": ("decq", Q), "SHLQ": ("shlq", Q), "SHRQ": ("shrq", Q), "CMOVQCS": ("cmovcq", Q),
    "CMOVQEQ": ("cmoveq", Q), "CMOVQNE": ("cmovneq", Q), "PXOR": ("pxor", Q), "PAND": ("pand", Q),
    "PANDN": ("pandn", Q), "PCMPEQL": ("pcmpeqd", Q), "PSHUFD": ("pshufd", Q),
    "PADDL": ("paddd", Q), "PSUBL": ("psubd", Q),
}


def local(name):
    return "GOC_LOCAL(%s)" % name


def operand(s, regs, exported):
    if s.startswith("$"):
        return s
    if s in regs:
        return "%" + regs[s]
    if re.fullmatch(r"X\d+", s):
        return "%xmm" + s[1:]
    m = re.fullmatch(r"\w+\+(\d+)\(FP\)", s)
    if m:
        return "%d(%%rsp)" % (ARGS + int(m.group(1)))
    m = re.fullmatch(r"(\w+)<>(?:\+(\w+))?\(SB\)", s)
    if m:
        return "%s+%d(%%rip)" % (local(m.group(1)), int(m.group(2) or "0", 0))
    m = re.fullmatch(r"([0-9a-fx+*() -]*)\((\w+)\)", s)
    if not m:
        raise ValueError("unknown operand " + s)
    off = m.group(1).strip()
    off = eval(off, {"__builtins__": {}}) if off else 0
    base = m.group(2)
    if base == "SP":
        # An internal function sits below a return address: it has no locals.
        if not exported:
            raise ValueError("stack use in an internal function")
        return "%d(%%rsp)" % off
    return "%s(%%%s)" % (off or "", Q[base])


def translate(op, ops, fn):
    exported = fn in FUNCS
    if op == "RET":
        if not exported:
            return ["ret"]
        ret = FUNCS[fn][1]
        out = [] if ret is None else ["movq\t%d(%%rsp), %%rax" % (ARGS + ret)]
        out.append("addq\t$%d, %%rsp" % FRAME)
        out += ["popq\t%" + r for r in reversed(SAVED)]
        return out + ["ret"]
    if op == "CALL":
        return ["call\t" + local(re.fullmatch(r"(\w+)(?:<>)?\(SB\)", ops[0]).group(1))]
    if op == "JNE":
        return ["jne\t" + local("%s_%s" % (fn, ops[0]))]
    name, regs = OPS[op]
    # Go's MOVL to or from an X register is MOVD.
    if op == "MOVL" and any(re.fullmatch(r"X\d+", o) for o in ops):
        name = "movd"
    # Go's `SHLQ n, src, dst` is the double shift.
    if op in ("SHLQ", "SHRQ") and len(ops) == 3:
        name = name[:3] + "dq"
    return ["%s\t%s" % (name, ", ".join(operand(o, regs, exported) for o in ops))]


def table(path):
    text = open(path, encoding="utf-8").read()
    body = text[text.index("p256PrecomputedEmbed = [...]byte{"):]
    body = body[body.index("{") + 1:body.index("}")]
    data = bytes(int(x, 0) for x in body.replace("\n", "").split(",") if x.strip())
    assert len(data) == 43 * 32 * 64, len(data)
    words = [int.from_bytes(data[i:i + 8], "little") for i in range(0, len(data), 8)]
    out = ["\t.p2align 6", local("p256Precomputed") + ":"]
    for i in range(0, len(words), 4):
        out.append("\t.quad " + ", ".join("0x%016x" % w for w in words[i:i + 4]))
    return out


def main():
    src, dst = sys.argv[1], sys.argv[2]
    text = open(src + "/p256_asm_amd64.s", encoding="utf-8").read()
    text = text.replace('#include "textflag.h"', "#define NOSPLIT 4")
    text = subprocess.run(["cc", "-E", "-P", "-x", "c", "-"], input=text, capture_output=True,
                          text=True, check=True).stdout
    out = [
        "// Code generated by _gen/p256asm_amd64.py from Go's",
        "// crypto/internal/fips140/nistec/p256_asm_amd64.s and p256_table.go.",
        "// DO NOT EDIT.",
        "//",
        "// Copyright 2015 The Go Authors. All rights reserved.",
        "// Use of this source code is governed by a BSD-style",
        "// license that can be found in std/LICENSE.",
        "//",
        "// p256SelectAffine takes the number of a table rather than its address:",
        "// the precomputed multiples of the generator are here, beside it.",
        '#include "goc_asm.h"',
        "",
    ]
    data = {}
    fn = None
    for line in text.split("\n"):
        line = line.split("//")[0].strip()
        if not line or line.startswith("GLOBL"):
            continue
        if line.startswith("DATA"):
            m = re.match(r"DATA\s+(\w+)<>\+(\w+)\(SB\)/8,\s*\$(\w+)", line)
            data.setdefault(m.group(1), []).append(int(m.group(3), 0))
            continue
        if line.startswith("TEXT"):
            m = re.match(r"TEXT\s+(·?)(\w+)(?:<>)?\(SB\)", line)
            fn = m.group(2)
            out.append("")
            if m.group(1):
                args = FUNCS[fn][0]
                out.append("GOC_FUNC(%s)" % (fn if fn.endswith("Asm") else fn + "Asm"))
                out += ["\tpushq\t%" + r for r in SAVED]
                out.append("\tsubq\t$%d, %%rsp" % FRAME)
                for i in range(args):
                    out.append("\tmovq\t%%%s, %d(%%rsp)" % (ARGREGS[i], ARGS + 8 * i))
                if fn == "p256SelectAffine":
                    # The second argument is the table's number.
                    out.append("\tshlq\t$11, %rsi")
                    out.append("\tleaq\t%s(%%rip), %%rax" % local("p256Precomputed"))
                    out.append("\taddq\t%rax, %rsi")
                    out.append("\tmovq\t%%rsi, %d(%%rsp)" % (ARGS + 8))
            else:
                assert fn not in FUNCS
                out.append("\t.p2align 4")
                out.append(local(fn) + ":")
            continue
        for stmt in line.split(";"):
            stmt = stmt.strip()
            if not stmt:
                continue
            if re.fullmatch(r"\w+:", stmt):
                out.append(local("%s_%s" % (fn, stmt[:-1])) + ":")
                continue
            m = re.match(r"(\S+)\s*(.*)", stmt)
            ops = [o.strip() for o in m.group(2).split(",") if o.strip()]
            try:
                out += ["\t" + ins for ins in translate(m.group(1), ops, fn)]
            except Exception as e:
                raise SystemExit("%s: %s: %r" % (fn, stmt, e))
    out += ["", "\t.section .rodata", "\t.p2align 4"]
    for name, values in data.items():
        out.append(local(name) + ":")
        out += ["\t.quad 0x%016x" % v for v in values]
    out += table(src + "/p256_table.go")
    open(dst, "w").write("\n".join(out) + "\n")


if __name__ == "__main__":
    main()
