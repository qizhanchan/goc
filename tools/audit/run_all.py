#!/usr/bin/env python3
"""
Run all combinatorial soundness audit suites in tools/audit/.
Usage:
    python3 tools/audit/run_all.py [suite_name ...]
Examples:
    python3 tools/audit/run_all.py
    python3 tools/audit/run_all.py suite3_drops suite3b_drops suite6_deep
"""
import os
import subprocess
import sys

SUITES = [
    "suite1_lvalue.py",
    "suite2_moves.py",
    "suite3_drops.py",
    "suite3b_drops.py",
    "suite4_semantic.py",
    "suite5_exploits.py",
    "suite6_deep.py",
    "suite7_drop_borrows.py",
    "suite8_operands.py",
    "suite9_moved_parts.py",
]

def main():
    here = os.path.dirname(os.path.abspath(__file__))
    want = sys.argv[1:]
    selected = []
    for s in SUITES:
        stem = s[:-3]
        if not want or s in want or stem in want:
            selected.append(s)
    if not selected:
        print(f"No matching suites for {want}. Available: {[s[:-3] for s in SUITES]}")
        sys.exit(2)
    rc_any = 0
    for s in selected:
        print(f"\n==================== {s} ====================")
        p = subprocess.run([sys.executable, os.path.join(here, s)])
        if p.returncode != 0:
            rc_any = p.returncode
    sys.exit(rc_any)

if __name__ == "__main__":
    main()
