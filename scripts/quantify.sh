#!/bin/sh
# The numbers for the C/C++ ecosystem examples: lines of goc,
# how many of them are `unsafe` or contracts, lines of C/C++ glue the demo
# carries, and the size of the binary (as built, and stripped). A hello
# world in goc, Go and C gives the baseline size. The cost of a C call
# and the inference latency are benchmarks: bench/ffi and bench/onnx
# (`goc bench -compare`).
#
#   scripts/quantify.sh [demo...]     default: sqlite rocksdb onnx cortexm
set -e
cd "$(dirname "$0")/.."
. scripts/exdir.sh
out=$(mktemp -d "${TMPDIR:-/tmp}/goc-quantify-XXXXXX")
trap 'rm -r "$out"' EXIT

demos=${*:-"sqlite rocksdb onnx cortexm"}

# Non-blank lines that aren't only a comment.
code_lines() {
  cat "$@" | awk '{ t = $0; sub(/^[ \t]+/, "", t) }
    t != "" && t !~ /^\/\// && t !~ /^\*/ && t !~ /^\/\*/ { n++ } END { print n + 0 }'
}

size_of() {
  stat -f %z "$1" 2>/dev/null || stat -c %s "$1"
}

# An ELF image for a bare-metal target: what goes into flash, code and
# initialized data (the file itself is mostly debug information).
llvm_size=$(command -v llvm-size || ls /opt/homebrew/opt/llvm*/bin/llvm-size 2>/dev/null | head -1 || true)
is_elf() {
  [ "$(head -c 4 "$1" | od -An -c | tr -d ' ')" = "177ELF" ]
}

stripped() {
  if is_elf "$1" && [ "$(uname -s)" = Darwin ] && [ -n "$llvm_size" ]; then
    "$llvm_size" "$1" | awk 'NR == 2 { print $1 + $2 " (flash)" }'
    return
  fi
  cp "$1" "$1.s"
  strip -x "$1.s" 2>/dev/null || strip "$1.s"
  size_of "$1.s"
}

printf '%-10s %6s %7s %9s %6s %10s %10s\n' demo lines unsafe contracts glue binary stripped
for d in $demos; do
  dir=$(exdir $d)
  goc=$(ls "$dir"/*.goc)
  lines=$(code_lines $goc)
  # Lines with an `unsafe(...)` block or an `unsafe` declaration.
  unsafe=$(cat $goc | grep -v '^[[:space:]]*//' | grep -c 'unsafe(\|^unsafe ' || true)
  contracts=$(cat $goc | grep -v '^[[:space:]]*//' | grep -c '@contract' || true)
  glue_files=$(ls "$dir"/*.h "$dir"/*.c "$dir"/*.cc "$dir"/*.cpp 2>/dev/null || true)
  glue=0
  if [ -n "$glue_files" ]; then
    glue=$(code_lines $glue_files)
  fi
  if bin/goc build -o "$out/$d" "$dir" >"$out/$d.log" 2>&1; then
    size=$(size_of "$out/$d")
    ssize=$(stripped "$out/$d")
  else
    size="(build failed)"
    ssize="-"
  fi
  printf '%-10s %6s %7s %9s %6s %10s %10s\n' "$d" "$lines" "$unsafe" "$contracts" "$glue" "$size" "$ssize"
done

# Hello world: the size every program starts from.
cat >"$out/hello.goc" <<'GOC'
package main

import "fmt"

func main() {
	fmt.Println("hello, world")
}
GOC
mkdir "$out/hello_go"
cp "$out/hello.goc" "$out/hello_go/main.go"
printf '#include <stdio.h>\nint main(void) { puts("hello, world"); return 0; }\n' >"$out/hello.c"
echo
printf '%-14s %10s %10s\n' hello binary stripped
if bin/goc build -o "$out/hello" "$out/hello.goc" >"$out/hello.log" 2>&1; then
  printf '%-14s %10s %10s\n' goc "$(size_of "$out/hello")" "$(stripped "$out/hello")"
fi
if command -v go >/dev/null 2>&1 &&
   (cd "$out/hello_go" && GO111MODULE=off go build -o "$out/hello_go_bin" main.go) 2>/dev/null; then
  printf '%-14s %10s %10s\n' go "$(size_of "$out/hello_go_bin")" "$(stripped "$out/hello_go_bin")"
fi
if clang -O2 -o "$out/hello_c" "$out/hello.c" 2>/dev/null; then
  printf '%-14s %10s %10s\n' "c (clang -O2)" "$(size_of "$out/hello_c")" "$(stripped "$out/hello_c")"
fi
