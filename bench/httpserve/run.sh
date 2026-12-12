#!/bin/bash
# net/http server throughput, latency, CPU per request and RSS: the async
# server (main.goc, one event loop per core) against Go's net/http and,
# if OLD names a binary, an older goc server taking the same argument
# (the thread-per-request net/http before 2026-12-09, see README.md).
#   bench/httpserve/run.sh [seconds]      (default 10; about 3 minutes)
# Env: LOOPS (event loops of the goc server, default 2), GOMAXPROCS
# (default = LOOPS), OLD (baseline binary). wrk -t2 runs on the same machine.
set -e
set -o pipefail
cd "$(dirname "$0")/../.."
secs=${1:-10}
loops=${LOOPS:-2}
export GOMAXPROCS=${GOMAXPROCS:-$loops}
out=$(mktemp -d "${TMPDIR:-/tmp}/httpserve.XXXXXX")
: >"$out/pids"
cleanup() {
  while read -r p; do kill -9 "$p" 2>/dev/null || true; done <"$out/pids"
  rm -rf "$out"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
export GOC_ROOT=${GOC_ROOT:-$PWD}
GOC=${GOC:-bin/goc}
if ! "$GOC" build -o "$out/goc" bench/httpserve >"$out/goc.build" 2>&1; then
  grep -v warning "$out/goc.build" >&2; echo "httpserve: build failed" >&2; exit 1
fi
go build -o "$out/goserve" bench/httpserve/main.go

secs_of() { # ps TIME to seconds
  awk -F: '{ s = 0; for (i = 1; i <= NF; i++) s = s * 60 + $i; printf "%.2f", s }' <<<"$1"
}

start() { # NAME PORT CMD...: starts CMD (guarded by a memory check in load)
  local name=$1 port=$2
  shift 2
  "$@" >"$out/$name.log" 2>&1 &
  echo $! >>"$out/pids"
  pid=$!
  for _ in $(seq 1 50); do curl -s "http://127.0.0.1:$port/plaintext" >/dev/null 2>&1 && return 0; sleep 0.1; done
  echo "httpserve: $name did not start" >&2; cat "$out/$name.log" >&2; exit 1
}

load() { # NAME PORT PATH CONNS
  local name=$1 port=$2 path=$3 c=$4
  wrk -t2 -c"$c" -d1s "http://127.0.0.1:$port$path" >/dev/null 2>&1 # warm-up
  local t0 t1
  t0=$(secs_of "$(ps -o time= -p "$pid" | tr -d ' ')")
  wrk -t2 -c"$c" -d"${secs}s" --latency "http://127.0.0.1:$port$path" >"$out/wrk.txt" 2>&1
  t1=$(secs_of "$(ps -o time= -p "$pid" | tr -d ' ')")
  local rss rps reqs
  rss=$(ps -o rss= -p "$pid" | tr -d ' ')
  if [ "$rss" -gt 2097152 ]; then echo "httpserve: $name over 2 GB, killed" >&2; exit 1; fi
  rps=$(awk '/Requests\/sec/ { print $2 }' "$out/wrk.txt")
  reqs=$(awk '/requests in/ { print $1 }' "$out/wrk.txt")
  local cpu
  cpu=$(awk -v a="$t0" -v b="$t1" -v n="$reqs" 'BEGIN { printf "%.1f", (b - a) * 1e6 / n }')
  local p50 p99
  p50=$(awk '$1 == "50%" { print $2 }' "$out/wrk.txt")
  p99=$(awk '$1 == "99%" { print $2 }' "$out/wrk.txt")
  printf "| %-8s | %-10s | %4d | %8.0f | %7s | %7s | %6s | %5d |\n" "$name" "$path" "$c" "$rps" "$p50" "$p99" "$cpu" $((rss / 1024))
}

echo "| server   | path       | conn |    req/s |     p50 |     p99 | CPU µs/req | RSS MB |"
echo "|---|---|---|---|---|---|---|---|"
port=18080
servers="goc go"
[ -n "$OLD" ] && servers="old goc go"
for s in $servers; do
  port=$((port + 1))
  case $s in
    goc) start goc $port "$out/goc" "127.0.0.1:$port" "$loops" ;;
    go) start go $port "$out/goserve" "127.0.0.1:$port" ;;
    old) start old $port "$OLD" "127.0.0.1:$port" ;;
  esac
  for c in 10 100 500; do
    load $s $port /plaintext $c
  done
  load $s $port /json 100
  kill -9 "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
done
