#!/usr/bin/env python3
"""Run the four C/C++ interop benchmarks through goc and their C++ versions.

The gate: each goc benchmark must stay within 10% of the
C++ version.  Raw outputs are saved under bench/results/<label>-<commit>/
(label "goc" by default, e.g. "stage2" or "stage3" for the self-host
stages) so the numbers can be compared across stages.

The compiler and the benchmark programs run under a watchdog (time and
RSS, BENCH_RSS_MB, default 4096), since a miscompiled program can allocate
without end.
"""
from __future__ import annotations

import argparse
import os
import platform
import re
import shlex
import statistics
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BENCHES = {
    "blas": {"c": ["c/blas.c"], "cxx": False},
    "ffi": {"c": ["c/ffi.c"], "cxx": False},
    "onnx": {"c": ["c/onnx.cc"], "cxx": True},
    "resnet": {"c": ["c/resnet.cc"], "cxx": True},
}


RSS_LIMIT_KB = int(os.environ.get("BENCH_RSS_MB", "4096")) * 1024


def run(cmd: list[str], timeout: float = 1800, **kw) -> subprocess.CompletedProcess:
    """Runs cmd in the repository, killing its process group past `timeout`
    seconds or when its processes together exceed RSS_LIMIT_KB."""
    import time
    with tempfile.TemporaryFile("w+") as out, tempfile.TemporaryFile("w+") as err:
        p = subprocess.Popen(cmd, cwd=ROOT, text=True, stdout=out, stderr=err,
                             start_new_session=True, **kw)
        start = time.monotonic()
        killed = ""
        while p.poll() is None:
            if time.monotonic() - start > timeout:
                killed = f"timeout after {timeout}s"
            else:
                ps = subprocess.run(["ps", "-A", "-o", "pgid=,rss="],
                                    capture_output=True, text=True)
                rss = []
                for line in ps.stdout.splitlines():
                    f = line.split()
                    if len(f) == 2 and f[0] == str(p.pid) and f[1].isdigit():
                        rss.append(int(f[1]))
                if sum(rss) > RSS_LIMIT_KB:
                    killed = f"RSS over {RSS_LIMIT_KB} KB"
            if killed:
                os.killpg(p.pid, 9)
                p.wait()
                break
            time.sleep(0.2)
        out.seek(0)
        err.seek(0)
        so, se = out.read(), err.read()
        if killed:
            se += f"\nbench_compare: killed: {killed}\n"
        return subprocess.CompletedProcess(cmd, p.returncode if not killed else 137, so, se)


def parse(text: str) -> dict[str, list[float]]:
    out: dict[str, list[float]] = {}
    for line in text.splitlines():
        m = re.match(r"^(Benchmark\S+)\s+\d+\s+([\d.]+)\s+ns/op", line)
        if not m:
            continue
        name = re.sub(r"-\d+$", "", m.group(1))
        out.setdefault(name, []).append(float(m.group(2)))
    return out


def pkg_config(pkg: str) -> list[str]:
    r = run(["pkg-config", "--cflags", "--libs", pkg])
    if r.returncode != 0:
        return []
    return shlex.split(r.stdout)


def build_cpp(name: str, spec: dict, tmp: Path) -> Path | None:
    srcs = [ROOT / "bench" / name / s for s in spec["c"]]
    if not all(s.exists() for s in srcs):
        return None
    out = tmp / f"bench_{name}"
    if spec["cxx"]:
        cmd = ["clang++", "-O2", "-std=c++20", f"-Ibench/{name}"]
        cmd += pkg_config("libonnxruntime")
        cmd += [str(s) for s in srcs]
        cmd += ["-o", str(out)]
    else:
        cmd = ["clang", "-O2", f"-Ibench/{name}", *map(str, srcs), "-o", str(out)]
        if name == "blas":
            if platform.system() == "Darwin":
                cmd += ["-framework", "Accelerate"]
            else:
                cmd += ["-lopenblas"]
    r = run(cmd)
    if r.returncode != 0:
        print(f"{name}: C++ build failed\n{r.stderr[:2000]}", file=sys.stderr)
        return None
    return out


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--benchtime", default="500ms")
    ap.add_argument("--count", type=int, default=3)
    ap.add_argument("--threshold", type=float, default=10.0)
    ap.add_argument("--compiler", default=str(ROOT / "bin" / "goc"),
                    help="self-hosted compiler to benchmark (default: bin/goc)")
    ap.add_argument("--label", default="goc",
                    help="results directory prefix, e.g. stage2 or stage3")
    ap.add_argument("benches", nargs="*", default=sorted(BENCHES))
    args = ap.parse_args()
    unknown = [b for b in args.benches if b not in BENCHES]
    if unknown:
        ap.error(f"unknown benchmark(s) {', '.join(unknown)}; known: {', '.join(BENCHES)}")

    rev = run(["git", "rev-parse", "--short", "HEAD"]).stdout.strip() or "unknown"
    dirty = run(["git", "status", "--porcelain", "--", "compiler", "bridge", "runtime",
                 "std", "scripts", "bench", ":(exclude)bench/results"]).stdout.strip()
    label = args.label + ("-dirty" if dirty else "")
    save = ROOT / "bench" / "results" / f"{label}-{rev}"
    save.mkdir(parents=True, exist_ok=True)
    status = 0
    print(f"{'benchmark':28} {'goc':>13} {'C++':>13} {'delta':>9}")
    with tempfile.TemporaryDirectory() as td:
        tmp = Path(td)
        for name in args.benches:
            spec = BENCHES[name]
            env = dict(os.environ)
            model = Path.home() / "goc" / "models" / "resnet50-v1-7.onnx"
            if name == "resnet" and "GOC_RESNET_MODEL" not in env and model.exists():
                env["GOC_RESNET_MODEL"] = str(model)
            g = run([
                args.compiler, "bench", "-benchtime", args.benchtime,
                "-count", str(args.count), f"bench/{name}",
            ], env=env)
            (save / f"{name}.goc.txt").write_text(g.stdout + g.stderr)
            if g.returncode != 0:
                print(f"{name}: goc bench failed\n{g.stderr[:1000]}", file=sys.stderr)
                status = 1
                continue
            cexe = build_cpp(name, spec, tmp)
            if cexe is None:
                print(f"{name}: C++ reference unavailable/failed", file=sys.stderr)
                status = 1
                continue
            c = run([
                str(cexe), f"-benchtime={args.benchtime}",
                f"-count={args.count}",
            ], env=env)
            (save / f"{name}.cpp.txt").write_text(c.stdout + c.stderr)
            if c.returncode != 0:
                print(f"{name}: C++ bench failed\n{c.stderr[:1000]}", file=sys.stderr)
                status = 1
                continue
            gv = parse(g.stdout)
            cv = parse(c.stdout)
            common = sorted(set(gv) & set(cv))
            if not common:
                print(f"{name}: no matching benchmarks between goc and C++", file=sys.stderr)
                status = 1
                continue
            for bench in common:
                gm = statistics.median(gv[bench])
                cm = statistics.median(cv[bench])
                delta = (gm / cm - 1.0) * 100.0
                print(f"{name + '/' + bench:28} {gm:10.2f}ns {cm:10.2f}ns {delta:+8.2f}%")
                if delta > args.threshold:
                    status = 1
    print(f"saved in {save.relative_to(ROOT)}")
    return status


if __name__ == "__main__":
    raise SystemExit(main())
