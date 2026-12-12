# Generates std/crypto/aes/gcm_arm64.S:
#   python3 scripts/gen_gcm_arm64.py std/crypto/aes/gcm_arm64.S
import sys
L=[]
A=L.append
ZERO,C,TPL=31,30,29
LO,HI,MID=25,26,27
T1,T2,T3=9,10,11
HR,HKR=24,28
KEYOFF=0; HKOFF=240; SAVEOFF=368; FRAME=400
def rev(v): A(f"\trev64\tv{v}.16b, v{v}.16b"); A(f"\text\tv{v}.16b, v{v}.16b, v{v}.16b, #8")
def mul(a,power,first):
    A(f"\tldr\tq{HR}, [x7, #{16*(power-1)}]")
    A(f"\tldr\tq{HKR}, [sp, #{HKOFF+16*(power-1)}]")
    lo,hi,mid=(LO,HI,MID) if first else (T1,T2,T3)
    A(f"\tpmull\tv{lo}.1q, v{a}.1d, v{HR}.1d")
    A(f"\tpmull2\tv{hi}.1q, v{a}.2d, v{HR}.2d")
    A(f"\text\tv{mid}.16b, v{a}.16b, v{a}.16b, #8")
    A(f"\teor\tv{mid}.16b, v{mid}.16b, v{a}.16b")
    A(f"\tpmull\tv{mid}.1q, v{mid}.1d, v{HKR}.1d")
    if not first:
        for d,s in ((LO,T1),(HI,T2),(MID,T3)): A(f"\teor\tv{d}.16b, v{d}.16b, v{s}.16b")
def reduce():
    lo,hi,mid=LO,HI,MID
    a,b,c=T1,T2,T3
    for x in [f"eor\tv{mid}.16b, v{mid}.16b, v{lo}.16b",f"eor\tv{mid}.16b, v{mid}.16b, v{hi}.16b",
              f"ext\tv{a}.16b, v{ZERO}.16b, v{mid}.16b, #8",f"eor\tv{lo}.16b, v{lo}.16b, v{a}.16b",
              f"ext\tv{a}.16b, v{mid}.16b, v{ZERO}.16b, #8",f"eor\tv{hi}.16b, v{hi}.16b, v{a}.16b",
              f"ushr\tv{a}.2d, v{lo}.2d, #63",f"ushr\tv{b}.2d, v{hi}.2d, #63",
              f"shl\tv{lo}.2d, v{lo}.2d, #1",f"shl\tv{hi}.2d, v{hi}.2d, #1",
              f"ext\tv{c}.16b, v{ZERO}.16b, v{a}.16b, #8",f"eor\tv{lo}.16b, v{lo}.16b, v{c}.16b",
              f"ext\tv{c}.16b, v{a}.16b, v{b}.16b, #8",f"eor\tv{hi}.16b, v{hi}.16b, v{c}.16b",
              f"pmull\tv{a}.1q, v{lo}.1d, v{C}.1d",f"ext\tv{b}.16b, v{ZERO}.16b, v{lo}.16b, #8",
              f"eor\tv{a}.16b, v{a}.16b, v{b}.16b",f"ext\tv{b}.16b, v{ZERO}.16b, v{a}.16b, #8",
              f"eor\tv{lo}.16b, v{lo}.16b, v{b}.16b",f"ext\tv{b}.16b, v{a}.16b, v{ZERO}.16b, #8",
              f"eor\tv{hi}.16b, v{hi}.16b, v{b}.16b",f"pmull2\tv{a}.1q, v{lo}.2d, v{C}.2d",
              f"ext\tv{b}.16b, v{lo}.16b, v{lo}.16b, #8",f"ext\tv{b}.16b, v{ZERO}.16b, v{b}.16b, #8",
              f"eor\tv{a}.16b, v{a}.16b, v{b}.16b",f"eor\tv0.16b, v{hi}.16b, v{a}.16b"]:
        A("\t"+x)
def group(k, seal, lab):
    st=list(range(16,16+k)); src=list(range(1,1+k))
    for i in range(k):
        A(f"\tadd\tw13, w9, #{i}" if i else "\tmov\tw13, w9")
        A("\trev\tw13, w13")
        A(f"\tmov\tv{st[i]}.16b, v{TPL}.16b")
        A(f"\tmov\tv{st[i]}.s[3], w13")
    A(f"\tadd\tw9, w9, #{k}")
    A(f"\t// AES on the {k} counter blocks, interleaved.")
    A("\tmov\tx10, sp")
    A("\tsub\tx12, x0, #1")
    A(f"{lab}:\tld1\t{{v{HR}.16b}}, [x10], #16")
    for s in st:
        A(f"\taese\tv{s}.16b, v{HR}.16b"); A(f"\taesmc\tv{s}.16b, v{s}.16b")
    A("\tsubs\tx12, x12, #1")
    A(f"\tb.ne\t{lab}b")
    A(f"\tld1\t{{v{HR}.16b}}, [x10], #16")
    for s in st: A(f"\taese\tv{s}.16b, v{HR}.16b")
    A(f"\tld1\t{{v{HR}.16b}}, [x10]")
    for s in st: A(f"\teor\tv{s}.16b, v{s}.16b, v{HR}.16b")
    A("\t// XOR with the input and store.")
    for j in range(0,k,4):
        A(f"\tld1\t{{v{src[j]}.16b, v{src[j+1]}.16b, v{src[j+2]}.16b, v{src[j+3]}.16b}}, [x3], #64")
    for i in range(k): A(f"\teor\tv{st[i]}.16b, v{st[i]}.16b, v{src[i]}.16b")
    for j in range(0,k,4):
        A(f"\tst1\t{{v{st[j]}.16b, v{st[j+1]}.16b, v{st[j+2]}.16b, v{st[j+3]}.16b}}, [x2], #64")
    X = st if seal else src
    A(f"\t// GHASH of the {'ciphertext written' if seal else 'ciphertext read'}: y = (y^X1)H^{k} + ... + X{k} H.")
    for v in X: rev(v)
    A(f"\teor\tv{X[0]}.16b, v{X[0]}.16b, v0.16b")
    for i,v in enumerate(X): mul(v, k-i, i==0)
    reduce()
def func(name, seal):
    A(f"GOC_FUNC({name})")
    A(f"\tsub\tsp, sp, #{FRAME}")
    A(f"\tstp\td9, d10, [sp, #{SAVEOFF}]")
    A(f"\tstr\td11, [sp, #{SAVEOFF+16}]")
    A("\t// The round keys, in AESE's byte order, on the stack.")
    A("\tmov\tx10, sp")
    A("\tadd\tx12, x0, #1")
    A(f"1:\tld1\t{{v{HR}.16b}}, [x1], #16")
    A(f"\trev32\tv{HR}.16b, v{HR}.16b")
    A(f"\tst1\t{{v{HR}.16b}}, [x10], #16")
    A("\tsubs\tx12, x12, #1")
    A("\tb.ne\t1b")
    A("\t// The Karatsuba halves of H^1..H^8 on the stack; y, the reduction")
    A("\t// constant, zero, the counter block and its counter (w9).")
    for k in range(1,9):
        A(f"\tldr\tq{HR}, [x7, #{16*(k-1)}]")
        A(f"\text\tv{HKR}.16b, v{HR}.16b, v{HR}.16b, #8")
        A(f"\teor\tv{HKR}.16b, v{HKR}.16b, v{HR}.16b")
        A(f"\tstr\tq{HKR}, [sp, #{HKOFF+16*(k-1)}]")
    A("\tld1\t{v0.16b}, [x6]")
    A(f"\tmovi\tv{ZERO}.2d, #0")
    A("\tmovz\tx9, #0xc200, lsl #48")
    A(f"\tdup\tv{C}.2d, x9")
    A(f"\tld1\t{{v{TPL}.16b}}, [x5]")
    A("\tldr\tw9, [x5, #12]")
    A("\trev\tw9, w9")
    A("\tcmp\tx4, #128")
    A("\tb.lo\t5f")
    A("2:")
    group(8, seal, "3")
    A("\tsub\tx4, x4, #128")
    A("\tcmp\tx4, #128")
    A("\tb.hs\t2b")
    A("5:\tcbz\tx4, 6f")
    group(4, seal, "4")
    A("6:\tst1\t{v0.16b}, [x6]")
    A("\trev\tw9, w9")
    A("\tstr\tw9, [x5, #12]")
    A(f"\tldp\td9, d10, [sp, #{SAVEOFF}]")
    A(f"\tldr\td11, [sp, #{SAVEOFF+16}]")
    A(f"\tadd\tsp, sp, #{FRAME}")
    A("\tret")
    A(f"GOC_END({name})")
    A("")
A("""// Generated by scripts/gen_gcm_arm64.py; edit that, not this file.
//
// GCM's counter mode fused with GHASH, eight blocks at a time (then one
// group of four), with the AES and polynomial multiply instructions
// (FEAT_AES, FEAT_PMULL).
//
// x0 = rounds, x1 = the expanded key (as aes_arm64.S), x2 = out,
// x3 = src, x4 = n (a non-zero multiple of 64), x5 = the counter block
// (its last four bytes a big-endian counter, advanced by n/16),
// x6 = the GHASH state y, x7 = H, H^2, ..., H^8 (crypto/cipher's
// ghash_arm64.S has the representation). gcmSealAES hashes what it writes,
// gcmOpenAES what it reads. The GHASH of a group does not depend on the
// next group's AES, so the processor overlaps them.
//
// Registers: v16-v23 AES states, v1-v8 the input, v0 y, v25-v27 the
// product's low, high and middle terms, v24 a round key or a power of H,
// v28 its Karatsuba half, v29 the counter block, v30 the reduction
// constant, v31 zero, v9-v11 temporaries (d9-d11 saved: AAPCS64 keeps the
// low halves of v8-v15 for the caller). The stack holds the round keys
// (240 bytes) and the Karatsuba halves of H^1..H^8 (128).
#include "goc_asm.h"

	.arch_extension aes
""")
func("gcmSealAES", True)
func("gcmOpenAES", False)
open(sys.argv[1],'w').write("\n".join(L))
