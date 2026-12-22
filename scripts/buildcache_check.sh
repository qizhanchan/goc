#!/bin/sh
# The build cache (bridge/llvm/partition.cpp, compiler/buildcache.goc): a
# build that uses it gives the binary that one without it gives, and every
# kind of edit reaches the binary. Small programs are compiled as one, so
# GOC_PARTITIONS=1 has them split.
#
#   scripts/buildcache_check.sh        $GOC (default bin/goc)
cd "$(dirname "$0")/.." || exit 1
root=$PWD
GOC=${GOC:-bin/goc}
case "$GOC" in /*) ;; *) GOC="$root/$GOC" ;; esac
export GOC_ROOT="${GOC_ROOT:-$root}" GOC_PARTITIONS=1
unset GOC_NO_CACHE
out=$(mktemp -d "${TMPDIR:-/tmp}/goc-buildcache.XXXXXX")
trap 'rm -rf "$out"' EXIT
export GOCCACHE="$out/cache"
mkdir -p "$out/p/util" "$out/cache"
chmod 700 "$out/cache"
status=0
fail() { echo "build cache: $*: FAILED"; status=1; }

cat >"$out/p/goc.mod" <<'X'
module example.com/p
X
cat >"$out/p/main.goc" <<'X'
package main

import (
	"errors"
	"example.com/p/util"
	"fmt"
)

type shape interface{ Area() int }
type square struct{ side int }

func (s *const square) Area() int { return s.side * s.side }

type myErr struct{ code int }

func (e myErr) Error() string { return fmt.Sprintf("code %d", e.code) }

func fails() error { return Box(myErr{code: 7}) }

func main() {
	sq := square{side: 3}
	var s *const shape = &sq
	f := func(n int) int { return n + util.Small(n) }
	fmt.Println(s.Area(), f(1), util.CValue())
	if q := s.(?*const square); q != nil {
		fmt.Println("square", q.side)
	}
	err := fails()
	if e := errors.As[myErr](err); e != nil {
		fmt.Println("myErr", e.code)
	}
}
X
cat >"$out/p/util/util.goc" <<'X'
package util

import Cpp "value.h"

// Small is inlined into other files' code.
func Small(n int) int { return n * 10 }

func CValue() int { return int(unsafe(Cpp.cache_value())) }
X
printf 'int cache_value(void);\n' >"$out/p/util/value.h"
printf '#define VALUE 5\n' >"$out/p/util/number.h"
printf '#include "value.h"\n#include "number.h"\nint cache_value(void) { return VALUE; }\n' >"$out/p/util/value.c"

# build NAME [ENV=…]: builds $dir to $out/NAME, its log in $out/NAME.log;
# compiled is how many parts were not in the cache.
dir="$out/p"
build() {
  name=$1
  shift
  if ! (cd "$dir" && env GOC_LLVM_TIMES=1 "$@" "$GOC" build -o "$out/$name" .) >"$out/$name.log" 2>&1; then
    fail "building $name"
    grep -v "goc llvm" "$out/$name.log" | head -10
    exit 1
  fi
  compiled=$(sed -n 's|.*llvm: parts \([0-9]*\)/.*|\1|p' "$out/$name.log")
}
# prints NAME WANT: what the binary prints.
prints() {
  got=$("$out/$1" 2>&1 | tr '\n' ';')
  [ "$got" = "$2" ] || fail "$1 prints $got, not $2"
}
edit() { sed "$2" "$dir/$1" >"$out/edit" && cp "$out/edit" "$dir/$1"; }

build none GOC_NO_CACHE=1
prints none "9 11 5;square 3;myErr 7;"
build cold
[ "$compiled" -gt 3 ] || fail "cold build compiled $compiled parts"
build warm
[ "$compiled" = 0 ] || fail "unchanged program: $compiled parts compiled"
cmp -s "$out/none" "$out/cold" || fail "the cold build differs from one without a cache"
cmp -s "$out/none" "$out/warm" || fail "the warm build differs from one without a cache"

# The same program elsewhere has the same parts.
cp -R "$out/p" "$out/q"
dir="$out/q"
build moved
[ "$compiled" = 0 ] || fail "in another directory: $compiled parts compiled"
cmp -s "$out/none" "$out/moved" || fail "the binary depends on the directory"

# Each edit shows, and gives what a build without a cache gives.
edited() {
  build "$1"
  prints "$1" "$2"
  build "$1.none" GOC_NO_CACHE=1
  cmp -s "$out/$1" "$out/$1.none" || fail "$1: differs from a build without a cache"
}
edit util/util.goc 's/n \* 10/n * 20/'
edited callee "9 21 5;square 3;myErr 7;"
edit util/number.h 's/5/6/'
edited c_header "9 21 6;square 3;myErr 7;"
printf '\ntype extra struct{ a, b string }\n\nfunc unused(e extra) int { f := func() int { return len(e.a + e.b) }; return f() }\n' >>"$dir/util/util.goc"
edited new_type "9 21 6;square 3;myErr 7;"
[ "$compiled" -gt 0 ] || fail "GOC_NO_CACHE used the cache"
build again
[ "$compiled" = 0 ] || fail "after the edits: $compiled parts compiled"

# Several builds into one cold cache.
export GOCCACHE="$out/cache2"
mkdir -p "$GOCCACHE" && chmod 700 "$GOCCACHE"
pids=""
for i in 1 2 3 4; do
  (cd "$dir" && "$GOC" build -o "$out/par$i" .) >"$out/par$i.log" 2>&1 &
  pids="$pids $!"
done
for p in $pids; do wait "$p" || fail "a concurrent build"; done
for i in 1 2 3 4; do cmp -s "$out/again" "$out/par$i" || fail "concurrent build $i differs"; done

[ $status = 0 ] && echo "build cache: ok"
exit $status
