"""
Shared oracle of suites 7-9: each case is a function body with what the checker
must say about it.

  reject  `goc -check` must refuse it. One it accepts is built with
          -sanitize=address and run: UNSOUND if the sanitizer reports, else
          ACCEPTED (the rule is broken, though this run did not show it).
  accept  it must check, build and run under the sanitizer with exit code 0.
          (Checked one by one, run many to a program.)
  either  refusing it is fine; if it is accepted it must run clean.

A suite exits 1 when any case is UNSOUND, ACCEPTED, REFUSED (a legal program
refused), DIRTY (a legal program the sanitizer reports), a compiler CRASH or a
BADCASE (refused, but not for its borrows: the case itself is wrong).

CASE=text runs only the cases whose names contain it.
"""
import collections
import concurrent.futures
import os
import subprocess
import sys
import tempfile

GOC = os.path.abspath(os.environ.get(
    "GOC", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "bin", "goc")))
BATCH = 40


def check(code):
    """-check: ("ok" | "errors" | "CRASH", the errors)."""
    with tempfile.TemporaryDirectory(prefix="goc_bo_") as d:
        with open(os.path.join(d, "main.goc"), "w") as f:
            f.write(code)
        p = subprocess.run([GOC, "-check", d], capture_output=True, text=True, timeout=120)
    out = p.stdout + p.stderr
    if p.returncode not in (0, 1):
        return "CRASH", [out[:300]]
    errs = [l.split("main.goc:", 1)[-1] for l in out.splitlines() if "main.goc:" in l and "warning" not in l]
    return ("ok" if p.returncode == 0 else "errors"), errs or [out[:300]]


def run(code):
    """Builds and runs under the sanitizer: ("ok" | "bad" | "CRASH", output)."""
    with tempfile.TemporaryDirectory(prefix="goc_bo_") as d:
        with open(os.path.join(d, "main.goc"), "w") as f:
            f.write(code)
        prog = os.path.join(d, "prog")
        b = subprocess.run([GOC, "build", "-sanitize=address", "-o", prog, d], capture_output=True, text=True, timeout=600)
        if b.returncode != 0:
            return "CRASH", (b.stdout + b.stderr)[:300]
        try:
            r = subprocess.run([prog], capture_output=True, text=True, timeout=60)
        except subprocess.TimeoutExpired:
            return "CRASH", "the program hung"
    out = r.stdout + r.stderr
    return ("bad" if "AddressSanitizer" in out or r.returncode != 0 else "ok"), out[:300].replace("\n", " | ")


def main(title, cases, program):
    """program(bodies) is a program that runs each body in a function."""
    st, out = run(program([""]))
    assert st == "ok", f"the common part alone: {st}: {out}"
    only = os.environ.get("CASE", "")
    cases = [c for c in cases if only in c[0]]
    print(f"Running {len(cases)} {title} cases...", flush=True)
    res = collections.defaultdict(list)
    legal = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as ex:
        def one(c):
            name, want, body = c
            st, errs = check(program([body]))
            text = "; ".join(errs)[:300]
            if st == "CRASH":
                return c, "CRASH", text
            if want == "either":
                return c, "legal" if st == "ok" else "ok", text
            if want == "accept":
                return c, "legal" if st == "ok" else "REFUSED", text
            if st == "errors":
                ok = all("borrow" in e or "after it was moved" in e or " was moved (" in e for e in errs)
                return c, "ok" if ok else "BADCASE", text
            st, out = run(program([body]))
            return c, {"ok": "ACCEPTED", "bad": "UNSOUND"}.get(st, st), out
        for c, st, text in ex.map(one, cases):
            if st == "legal":
                legal.append(c)
            else:
                res[st].append((c[0], text))

        def batch(cs):
            st, _ = run(program([c[2] for c in cs]))
            if st == "ok":
                return [(c[0], "ok", "") for c in cs]
            each = [(c[0],) + run(program([c[2]])) for c in cs]
            return [(n, {"bad": "DIRTY"}.get(st, st), out) for n, st, out in each]
        for rs in ex.map(batch, [legal[i:i + BATCH] for i in range(0, len(legal), BATCH)]):
            for name, st, text in rs:
                res[st].append((name, text))
    for st in ("UNSOUND", "ACCEPTED", "REFUSED", "DIRTY", "CRASH", "BADCASE"):
        print(f"\n=== {st} ({len(res[st])}) ===")
        for name, text in res[st]:
            print(f"  [{st}] {name}: {text}")
    print(f"\n{len(res['ok'])} of {len(cases)} as expected")
    sys.exit(0 if len(res["ok"]) == len(cases) else 1)
