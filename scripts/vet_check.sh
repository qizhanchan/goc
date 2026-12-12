#!/bin/sh
# Checks goc vet against go vet. The checks (compiler/goc_vet.goc) are
# written in the part of goc that is also Go, so they're compiled with Go
# here, with scripts/vet_check/harness.go, and
#
#   - must find in scripts/vet_check/bad what go vet finds there, line for
#     line and message for message;
#   - must find next to nothing in Go's own sources, which go vet accepts
#     (at most VET_LIMIT findings, 3 by default: the tree has a real printf
#     mistake in a wrapper go vet doesn't know).
#
# Needs go. VET_TREE is the tree to check, $(go env GOROOT)/src by default.
set -e
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf 'module vetcheck\n\ngo 1.24\n' >"$tmp/go.mod"
cp scripts/vet_check/harness.go "$tmp/harness.go"
# goc's read-only views (`[]const T`) are plain slices in Go.
sed 's/\[\]const /[]/g' compiler/goc_vet.goc >"$tmp/vet.go"
(cd "$tmp" && go build -o vetcheck .)
status=0

(cd scripts/vet_check/bad && go vet . 2>&1) | sed -n 's|^\(\./\)\{0,1\}\([^:]*:[0-9]*\):[0-9]*: |\2: |p' | sort >"$tmp/govet"
(cd scripts/vet_check/bad && "$tmp/vetcheck" .) | sed 's|^\./||' | sort >"$tmp/gocvet"
if diff "$tmp/govet" "$tmp/gocvet"; then
  echo "bad: same findings as go vet ($(wc -l <"$tmp/gocvet" | tr -d ' '))"
else
  echo "bad: DIFFERS from go vet"; status=1
fi

tree=${VET_TREE:-$(go env GOROOT)/src}
"$tmp/vetcheck" "$tree" >"$tmp/tree"
n=$(wc -l <"$tmp/tree" | tr -d ' ')
echo "$tree: $n findings (limit ${VET_LIMIT:-3})"
head -10 "$tmp/tree"
[ "$n" -le "${VET_LIMIT:-3}" ] || status=1
exit $status
