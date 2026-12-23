#!/bin/sh
# Builds and checks the working tree on Linux, in a container. Needs podman
# or docker and git, nothing else: goc is built there from bootstrap/, as on
# the CI (.github/workflows/ci.yml).
#
#   scripts/linux/test.sh                  every check, on this machine's arch
#   scripts/linux/test.sh stdlib           some of: selfhost goc_check
#                                          sanitize stdlib stdlib-asan
#   scripts/linux/test.sh shell            a shell in the built tree
#   scripts/linux/test.sh run CMD...       a command in the built tree
#   PLATFORM=linux/amd64 scripts/linux/test.sh
#                                          another arch, emulated: many times
#                                          slower, without Go and without the
#                                          sanitizer checks (their runtimes
#                                          crash there), and some checks fail
#                                          because of the emulator
#   ENGINE=docker                          default: podman if it is there
#   IMAGE=name                             use this image as it is, instead of
#                                          building scripts/linux/Dockerfile
#   LOGS=dir                               where the logs go (default: a new
#                                          directory under $TMPDIR)
#
# Uncommitted files go in too; what .gitignore lists does not. The tree here
# is only read. Settings of the checks (JOBS, GUARD_SECS, GUARD_MB,
# STDLIB_PKGS, SANITIZERS, GOC_CHECK_PART, ...) are passed on.
set -e
cd "$(dirname "$0")/../.."

case "${1:-}" in -h | --help) sed -n '2,/^set -e/{/^set -e/!s/^# \{0,1\}//p;}' "$0"; exit 0 ;; esac
engine=${ENGINE:-}
if [ -z "$engine" ]; then
  if command -v podman >/dev/null 2>&1; then engine=podman
  elif command -v docker >/dev/null 2>&1; then engine=docker
  else echo "test.sh: needs podman or docker" >&2; exit 1; fi
fi
if ! "$engine" info >/dev/null 2>&1; then
  echo "test.sh: $engine is not running (podman machine start, or start Docker)" >&2
  exit 1
fi

case "$(uname -m)" in arm64 | aarch64) host=arm64 ;; *) host=amd64 ;; esac
platform=${PLATFORM:-linux/$host}
arch=${platform#linux/}
image=${IMAGE:-}
if [ -z "$image" ]; then
  # Every time: the layers are cached, so this is quick after the first.
  image=goc-linux:$arch
  echo "building the image $image ($platform)"
  "$engine" build --platform "$platform" -t "$image" scripts/linux
fi

logs=${LOGS:-$(mktemp -d "${TMPDIR:-/tmp}/goc-linux.XXXXXX")}
mkdir -p "$logs"
logs=$(cd "$logs" && pwd -P)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goc-linux-src.XXXXXX")
name=goc-linux-$$
trap '"$engine" rm -f "$name" >/dev/null 2>&1; rm -rf "$tmp"' EXIT
trap 'exit 130' INT TERM HUP

git ls-files -co --exclude-standard | while IFS= read -r f; do
  if [ -e "$f" ] || [ -L "$f" ]; then printf '%s\n' "$f"; fi
done >"$tmp/files"
# No macOS extended attributes in the archive.
noxattr=
[ "$(uname -s)" != Darwin ] || noxattr=--no-xattrs
COPYFILE_DISABLE=1 tar $noxattr -cf "$tmp/src.tar" -T "$tmp/files"

# The engines write different /etc/hosts; the tests of package net look up
# localhost as on a plain machine.
printf '127.0.0.1\tlocalhost\n::1\tlocalhost ip6-localhost ip6-loopback\n' >"$tmp/hosts"

opts="--init"
if [ "$arch" != "$host" ]; then
  opts="$opts -e EMULATED=1"
  # Go's runtime crashes under emulation: what the checks compare with is
  # made here, if there is a Go.
  if command -v go >/dev/null 2>&1; then
    . scripts/exdir.sh
    mkdir "$tmp/goref"
    for d in mathcalc lrucache webserver orders pipeline; do
      (cd "$(exdir $d)" && go run main.go >"$tmp/goref/$d.out" 2>&1) || true
    done
    opts="$opts -v $tmp/goref:/goref:ro,z -e GO_REF_DIR=/goref"
  fi
fi
for v in JOBS GUARD_SECS GUARD_MB CHECK_O GOC_CHECK_PART SANITIZERS STDLIB_PKGS STDLIB_O STDLIB_GO; do
  eval "[ -z \"\${$v:-}\" ]" || opts="$opts -e $v"
done
attach=-a
case "${1:-}" in
  shell | run) if [ -t 0 ]; then opts="$opts -it" attach=-ai; elif [ "$1" = shell ]; then opts="$opts -i" attach=-ai; fi ;;
esac
# shellcheck disable=SC2086
"$engine" create $opts -v "$tmp/hosts:/etc/hosts:ro,z" --platform "$platform" --name "$name" "$image" \
  sh -c 'tar -xf /tmp/src.tar && exec sh scripts/linux/in_container.sh "$@"' sh "$@" >/dev/null
"$engine" cp "$tmp/src.tar" "$name:/tmp/src.tar"
rc=0
"$engine" start $attach "$name" || rc=$?
"$engine" cp "$name:/tmp/logs/." "$logs" 2>/dev/null || true
[ -z "$(ls -A "$logs")" ] || echo "logs: $logs"
exit $rc
