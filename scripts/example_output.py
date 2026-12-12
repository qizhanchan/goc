#!/usr/bin/env python3
"""Rewrites the `// Output:` comment of each ExampleX in std/<pkg>/example_test.go
and example_test.goc with what Go's version actually prints.

    scripts/example_output.py unicode/utf8 strings ...

Each example runs as its own Go program (package main, the example body as
main). Output that Go cannot keep in a comment (trailing spaces, several
blank lines in a row: go test trims and merges those in the expected text but
not in what the example prints) is reported, and the example should be changed
to print something visible instead.
"""
import glob, os, re, subprocess, sys, tempfile

root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")


def block_end(lines, i):
    """Index of the line holding the `}` that closes the `{` opened on line i.
    Braces inside comments, strings, raw strings and runes do not count."""
    depth = 0
    in_raw = False
    in_block = False
    for j in range(i, len(lines)):
        l = lines[j]
        k = 0
        while k < len(l):
            c = l[k]
            if in_raw:
                if c == "`":
                    in_raw = False
                k += 1
                continue
            if in_block:
                if l.startswith("*/", k):
                    in_block = False
                    k += 2
                else:
                    k += 1
                continue
            if l.startswith("//", k):
                break
            if l.startswith("/*", k):
                in_block = True
                k += 2
                continue
            if c == "`":
                in_raw = True
            elif c in "\"'":
                q = c
                k += 1
                while k < len(l) and l[k] != q:
                    k += 2 if l[k] == "\\" else 1
            elif c == "{":
                depth += 1
            elif c == "}":
                depth -= 1
                if depth == 0:
                    return j
            k += 1
    sys.exit(f"line {i + 1}: unterminated block")


def examples(lines):
    """(name, start, end) of each `func ExampleX() {` ... `}` block."""
    out = []
    for i, l in enumerate(lines):
        m = re.match(r"func (Example\w*)\(\) \{", l)
        if m:
            out.append((m.group(1), i, block_end(lines, i)))
    return out


def strip_output(lines, start, end):
    """(cut, header): where the example's trailing Output comment block
    starts (end if it has none), and its header, "Output:" or
    "Unordered output:" (go test compares the latter as a set of lines, so
    it must survive a rewrite)."""
    k = end
    while k - 1 > start and lines[k - 1].strip().startswith("//"):
        k -= 1
    for x in range(k, end):
        t = lines[x].strip().lstrip("/").strip().lower()
        if t.startswith("output:"):
            return x, "Output:"
        if t.startswith("unordered output:"):
            return x, "Unordered output:"
    return end, "Output:"


def run_go(pkgdir, name):
    src = open(os.path.join(pkgdir, "example_test.go")).read().split("\n")
    prog = []
    exs = {n: (s, e) for n, s, e in examples(src)}
    s0, e0 = exs[name]
    cut, _ = strip_output(src, s0, e0)
    skip = set()
    for n, (s, e) in exs.items():
        if n != name:
            skip.update(range(s, e + 1))
    for i, l in enumerate(src):
        if i in skip or (cut <= i < e0):
            continue
        if l.startswith("package "):
            l = "package main"
        if i == s0:
            l = "func main() {"
        prog.append(l)
    with tempfile.TemporaryDirectory() as d:
        f = os.path.join(d, "main.go")
        open(f, "w").write("\n".join(prog))
        r = subprocess.run(["go", "run", f], cwd=pkgdir, capture_output=True, text=True, timeout=300)
        if r.returncode:
            sys.exit(f"{name}: go run failed:\n{r.stderr[:2000]}")
        return r.stdout


def rewrite(path, outputs):
    lines = open(path).read().split("\n")
    for name, s, e in reversed(examples(lines)):
        if name not in outputs:
            continue
        cut, header = strip_output(lines, s, e)
        body = ["\t// " + header] + [("\t// " + o) if o else "\t//" for o in outputs[name]]
        lines[cut:e] = body
    open(path, "w").write("\n".join(lines))


def main(pkgs):
    for pkg in pkgs:
        pkgdir = os.path.join(root, "std", pkg)
        golines = open(os.path.join(pkgdir, "example_test.go")).read().split("\n")
        outputs = {}
        for name, _, _ in examples(golines):
            text = run_go(pkgdir, name)
            lines = text.strip().split("\n") if text.strip() else []
            bad = [i for i, l in enumerate(lines) if l != l.rstrip()]
            blanks = [i for i in range(1, len(lines)) if lines[i] == "" and lines[i - 1] == ""]
            if bad or blanks:
                print(f"{pkg}.{name}: output line(s) {(bad + blanks)[:5]} have trailing space or repeated blank lines; go test cannot match them")
            outputs[name] = lines
        rewrite(os.path.join(pkgdir, "example_test.go"), outputs)
        for path in goc_example_files(pkgdir):
            rewrite(path, outputs)
        print(f"{pkg}: {len(outputs)} example(s) updated")


def goc_example_files(pkgdir):
    """The goc side of a package's examples: example_test.goc, and the
    example_*_test.goc files that hold examples not run on every target
    (example_nowasm_test.goc), all against Go's single example_test.go."""
    rest = sorted(glob.glob(os.path.join(pkgdir, "example_*_test.goc")))
    return [os.path.join(pkgdir, "example_test.goc")] + rest


def output_blocks(path):
    """{name: [header, line, ...]} of each example's Output comment."""
    lines = open(path).read().split("\n")
    out = {}
    for name, s, e in examples(lines):
        cut, header = strip_output(lines, s, e)
        out[name] = [header] + [l.strip()[2:].strip() for l in lines[cut + 1:e]]
    return out


def compare(pkgs):
    """Checks that example_test.go and example_test.goc of each package have
    the same examples with the same Output comments (stdlib_check.sh): the
    .goc examples are only proved against Go if they expect what Go prints."""
    bad = 0
    for pkg in pkgs:
        pkgdir = os.path.join(root, "std", pkg)
        go = output_blocks(os.path.join(pkgdir, "example_test.go"))
        goc = {}
        for path in goc_example_files(pkgdir):
            goc.update(output_blocks(path))
        for name in sorted(set(go) | set(goc)):
            if name not in goc:
                print(f"{pkg}: {name} missing from example_test.goc (and example_*_test.goc)")
                bad += 1
            elif name not in go:
                print(f"{pkg}: {name} missing from example_test.go")
                bad += 1
            elif go[name] != goc[name]:
                print(f"{pkg}: {name}: Output comment differs between .go and .goc")
                bad += 1
    return bad


if __name__ == "__main__":
    if sys.argv[1:2] == ["--compare"]:
        sys.exit(1 if compare(sys.argv[2:]) else 0)
    main(sys.argv[1:])
