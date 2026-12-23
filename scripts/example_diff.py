#!/usr/bin/env python3
"""Prints, for each failing example in a test binary's output (go test or
goc test: `--- FAIL: ExampleX`, then `got:` and `want:` blocks), the lines
where got and want differ, numbered from 1:

    scripts/example_diff.py OUT [PREFIX]

At most 8 lines per example; PREFIX starts every line printed. Exits 1 when
OUT holds a failure without got/want blocks (a panic, a timeout) or no
failure at all (the binary died before it could report one), so the
caller can show the raw output instead. Used by scripts/stdlib_check.sh.
"""
import re, sys

MAX = 8


def blocks(text):
    """(name, got lines, want lines or None) for each failing example."""
    out = []
    parts = re.split(r"^--- FAIL: (\S+).*$", text, flags=re.M)
    # parts: [before, name1, body1, name2, body2, ...]
    for i in range(1, len(parts), 2):
        name, body = parts[i], parts[i + 1]
        m = re.search(r"^got:\n(.*?)^want:\n(.*)", body, flags=re.M | re.S)
        if not m:
            out.append((name, None, None))
            continue
        got = m.group(1).splitlines()
        want = m.group(2).splitlines()
        # The want block runs to the next result line of the test binary.
        for j, line in enumerate(want):
            if line in ("FAIL", "PASS") or line.startswith(("--- ", "=== ", "FAIL\t")):
                want = want[:j]
                break
        out.append((name, got, want))
    return out


def window(g, w, width=160):
    """g and w cut to width characters around where they first differ."""
    if len(g) <= width and len(w) <= width:
        return g, w
    c = next((i for i, (a, b) in enumerate(zip(g, w)) if a != b), min(len(g), len(w)))
    lo = max(0, c - 40)
    cut = lambda x: ("..." if lo else "") + x[lo:lo + width] + ("..." if len(x) > lo + width else "")
    return cut(g), cut(w)


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    text = open(sys.argv[1], errors="replace").read()
    prefix = sys.argv[2] if len(sys.argv) > 2 else ""
    failed = blocks(text)
    # None at all: the binary died, or a test outside the examples failed.
    raw = not failed
    for name, got, want in failed:
        if got is None:
            print(f"{prefix}{name}: no got/want (see the output)")
            raw = True
            continue
        n = max(len(got), len(want))
        diffs = [k for k in range(n) if (got[k] if k < len(got) else None) != (want[k] if k < len(want) else None)]
        print(f"{prefix}{name}: {len(diffs)} line(s) differ")
        for k in diffs[:MAX]:
            g = got[k] if k < len(got) else "<missing>"
            w = want[k] if k < len(want) else "<missing>"
            g, w = window(g, w)
            print(f"{prefix}  {k + 1}: got  {g}")
            print(f"{prefix}  {k + 1}: want {w}")
        if len(diffs) > MAX:
            print(f"{prefix}  ...")
    sys.exit(1 if raw else 0)


if __name__ == "__main__":
    main()
