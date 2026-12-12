#!/bin/sh
# Linux x86-64 validation from macOS: runs the three-stage
# self-host, scripts/goc_check.sh and scripts/sanitize.sh in an amd64 Ubuntu
# container (podman; scripts/linux/Containerfile has LLVM 22, Go, sqlite,
# OpenBLAS).
#
# The seed comes from macOS: bin/goc
# emits the compiler's LLVM IR (goc's IR names no target and assumes only a
# 64-bit little-endian machine, so it is the same for x86-64 Linux), and the
# container compiles it with clang into a seed goc. From there everything is
# built on Linux: GOC_SEED=... scripts/selfhost.sh.
#
#   scripts/linux/selfhost.sh            # self-host + checks
#   LINUX_CMD='sh' scripts/linux/selfhost.sh   # a shell in the prepared tree
set -e
cd "$(dirname "$0")/../.."
. scripts/exdir.sh
IMAGE=${IMAGE:-goc-linux}
PLATFORM=${PLATFORM:-linux/amd64}
if ! podman image exists "$IMAGE"; then
  podman build --platform "$PLATFORM" -t "$IMAGE" scripts/linux
fi
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goc-linux.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
[ -x bin/goc ] || scripts/build_goc.sh
bin/goc -emit-ir -o "$tmp/seed.ll" compiler
# The Go versions' outputs, for goc_check/sanitize to compare against: Go's
# runtime crashes under the container's amd64 emulation (lfstack.push).
mkdir -p "$tmp/goref"
for d in mathcalc lrucache webserver orders pipeline; do
  (cd "$(exdir $d)" && go run main.go >"$tmp/goref/$d.out" 2>&1)
done

# Sources only: no macOS build products.
COPYFILE_DISABLE=1 tar --no-xattrs -cf "$tmp/src.tar" \
  --exclude '*.a' --exclude '*.o' --exclude '*.dSYM' --exclude '__pycache__' \
  --exclude 'bench/results' --exclude 'bin/*' \
  compiler std runtime bridge tests bench scripts examples docs bootstrap
cmd=${LINUX_CMD:-sh scripts/linux/in_container.sh}
podman run --rm -i --platform "$PLATFORM" -v "$tmp:/in:ro" -e GO_REF_DIR=/in/goref "$IMAGE" \
  sh -c "mkdir -p /work/bin && cd /work && tar -xf /in/src.tar && cp /in/seed.ll . && $cmd"
