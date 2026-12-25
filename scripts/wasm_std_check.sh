#!/bin/sh
# Runs the standard library's tests for a WebAssembly target under
# wasmtime (docs/spec 33 4, 7): one line per package, non-zero exit on any
# failure.
#
#   scripts/wasm_std_check.sh [-short] [-target T] [PKG...]
#
#   -short     a few packages that cover the language and the runtime on
#              wasm32 (goc_check runs these): strings, strconv, fmt, sort,
#              encoding/json, math, unicode/utf8, testing
#   -target T  wasm32-wasip1 (the default) or wasm32-wasip2
#   PKG...     these packages (std/...) instead
#
# Without -short or PKG, every std package with tests, except those whose
# subject the target lacks (SKIP below). Within a package, tests that need
# what wasm32 does not have (other threads, timers, processes) are kept out
# with //goc:build !wasm.
cd "$(dirname "$0")/.." || exit 1
GOC=${GOC:-bin/goc}
case "$GOC" in /*) ;; */*) GOC="$PWD/$GOC" ;; esac
GUARD_SECS=${GUARD_SECS:-300}
GUARD_MB=${GUARD_MB:-3000}
export GUARD_SECS GUARD_MB
target=wasm32-wasip1
short=0
pkgs=""
while [ $# -gt 0 ]; do
  case $1 in
    -short) short=1 ;;
    -target) shift; target=$1 ;;
    *) pkgs="$pkgs $1" ;;
  esac
  shift
done

# Packages whose subject a wasm32 program does not have (docs/spec 33
# 2.3, 2.5), and so whose tests are about what it lacks:
#   threads and processes: thread queue exec os/exec os/signal eventloop
#   timers (time.Timer, AfterFunc and context's deadlines run on a timer
#     thread): context time/cron
#   Unix permissions, devices, users and processes: os os/user os/fsnotify
#   profiling: prof runtime/pprof
#   sockets (none on WASI 0.1; WASI 0.2 runs them): net and the packages
#     whose tests serve or dial
SKIP="std/thread std/queue std/exec std/os/exec std/os/signal std/eventloop
std/context std/time/cron std/os std/os/fsnotify std/os/user std/prof std/runtime std/runtime/pprof"
NETSKIP="std/net std/net/http std/net/http/httptest std/net/http/httptrace
std/net/http/cookiejar std/net/rpc std/net/rpc/jsonrpc std/net/smtp std/net/mail
std/net/textproto std/net/http/client std/net/http/router std/net/http/websocket std/net/jsonrpc2 std/database/mysql
std/database/postgres std/database/redis std/database/elasticsearch
std/database/elasticsearch/transport std/database/elasticsearch/esapi std/database/elasticsearch/esutil
std/database/elasticsearch/typed std/log/syslog std/expvar"
[ "$target" = wasm32-wasip1 ] && SKIP="$SKIP $NETSKIP"

if [ -z "$pkgs" ]; then
  if [ $short = 1 ]; then
    pkgs="std/strings std/strconv std/fmt std/sort std/encoding/json std/math std/unicode/utf8 std/testing"
  else
    pkgs=$(find std -name '*_test.goc' -not -path '*/.goc-test-*' | xargs -n1 dirname | sort -u)
  fi
fi

status=0
for d in $pkgs; do
  skip=0
  for s in $SKIP; do
    [ "$d" = "$s" ] && skip=1
  done
  if [ $skip = 1 ] && [ $short = 0 ]; then
    echo "skip $d"
    continue
  fi
  log=$(mktemp "${TMPDIR:-/tmp}/wasm_std.XXXXXX")
  if scripts/guard.sh "$GOC" test -O 0 -target "$target" "$d" >"$log" 2>&1; then
    echo "ok   $d"
  else
    echo "FAIL $d"
    grep -E "^--- FAIL|panic:|error|got:|want:" "$log" | head -8 | sed 's/^/     /'
    status=1
  fi
  rm -f "$log"
done
exit $status
