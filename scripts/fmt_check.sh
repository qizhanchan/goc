#!/bin/sh
# Checks goc fmt against gofmt on Go's own sources: the
# formatter (compiler/goc_format.goc) is written in the part of goc that is also
# Go, so it's compiled with Go here, with scripts/fmt_check/harness.go.
# Needs go. GOFMT_TREE is the tree to check, $(go env GOROOT)/src by default.
set -e
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf 'module fmtcheck\n\ngo 1.24\n' >"$tmp/go.mod"
cp scripts/fmt_check/harness.go "$tmp/harness.go"
cp compiler/goc_format.goc "$tmp/format.go"
tree=${GOFMT_TREE:-$(go env GOROOT)/src}
(cd "$tmp" && go build -o fmtcheck . && ./fmtcheck same "$tree" && ./fmtcheck scramble "$tree")
