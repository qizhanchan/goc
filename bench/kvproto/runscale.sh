#!/bin/bash
# Multi-core scaling of workload A, about 3 minutes; see README.md.
#   bench/kvproto/runscale.sh [requests]   (default 600000)
#
# p2 with LOOPS=1, 2, 4 (one event loop per thread, shared-nothing, all
# waiting on one listening socket), p4 (the same on std/eventloop, whose
# Group hands each loop its share of the connections) and the Go server with
# GOMAXPROCS=1, 2, 4 (goroutine per connection, one store behind a mutex).
# The load is one redis-benchmark with 4 threads and 200 connections doing
# GET on random keys (no pipelining). Reported: total rps, the server's
# CPU per request (all threads), and for p2 each loop's share of the
# server's CPU (from ps -M), which shows how evenly the connections were
# spread over the loops.
#
# Load generator and servers share the machine (4 performance and 6
# efficiency cores here), so rps stops scaling once the cores run out; the
# CPU per request is the number that says whether more loops cost more per
# request.
set -e
set -o pipefail
cd "$(dirname "$0")/../.."
n=${1:-600000}
out=$(mktemp -d "${TMPDIR:-/tmp}/kvscale.XXXXXX")
: >"$out/pids"
cleanup() {
  while read -r p; do kill -9 "$p" 2>/dev/null || true; done <"$out/pids"
  rm -rf "$out"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

export GOC_ROOT=${GOC_ROOT:-$PWD}
GOC=${GOC:-bin/goc}
for p in p2 p4; do
  if ! "$GOC" build -o "$out/$p" "bench/kvproto/$p" >"$out/$p.build" 2>&1; then
    grep -v warning "$out/$p.build" >&2; echo "kvproto: $p build failed" >&2; exit 1
  fi
done
go build -o "$out/gosrv" bench/kvproto/go/main.go

secs() { # ps TIME to seconds
  awk -F: '{ s = 0; for (i = 1; i <= NF; i++) s = s * 60 + $i; printf "%.2f", s }' <<<"$1"
}

threads() { # per-thread user+sys seconds, one per line, from ps -M
  ps -M -p "$1" | awk 'NR > 1 { print $(NF-2) " " $(NF-1) }' | while read -r s u; do
    awk -v a="$(secs "$s")" -v b="$(secs "$u")" 'BEGIN { printf "%.2f\n", a + b }'
  done
}

# bench NAME PORT PID
bench() {
  local name=$1 port=$2 pid=$3
  redis-benchmark -p "$port" -t get -n 50000 -c 200 --threads 4 -r 100000 -q >/dev/null 2>&1 # warm-up
  local t0 t1
  t0=$(secs "$(ps -o time= -p "$pid" | tr -d ' ')")
  threads "$pid" >"$out/th0"
  redis-benchmark -p "$port" -t get -n "$n" -c 200 --threads 4 -r 100000 --csv >"$out/b.csv" 2>/dev/null
  t1=$(secs "$(ps -o time= -p "$pid" | tr -d ' ')")
  threads "$pid" >"$out/th1"
  local share
  share=$(paste "$out/th0" "$out/th1" | awk -v tot="$(awk -v a="$t0" -v b="$t1" 'BEGIN { print b - a }')" '
    { d = $2 - $1; if (d > 0.05 * tot) s = s sprintf(" %.0f%%", 100 * d / tot) } END { print s }')
  tail -1 "$out/b.csv" | tr -d '"' | awk -F, -v name="$name" -v t0="$t0" -v t1="$t1" -v n="$n" -v share="$share" '
    { cpu = (t1 - t0) * 1e6 / n
      printf "%-8s rps=%8.0f  cpu/req=%6.2fus  p50=%.3fms p99=%.3fms  busy threads:%s\n",
        name, $2, cpu, $5, $7, share }'
}

# run NAME PORT CMD...
run() {
  local name=$1 port=$2; shift 2
  GUARD_SECS=120 GUARD_MB=4096 scripts/guard.sh "$@" >"$out/$name.log" 2>&1 &
  echo $! >>"$out/pids"
  local pid=""
  for _ in $(seq 1 50); do
    pid=$(lsof -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null | head -1 || true)
    [ -n "$pid" ] && break
    sleep 0.2
  done
  if [ -z "$pid" ]; then echo "$name: server did not start"; head -5 "$out/$name.log"; return; fi
  echo "$pid" >>"$out/pids"
  case $name in go*) redis-benchmark -p "$port" -t set -n 100000 -r 100000 -d 64 -c 50 -q >/dev/null 2>&1 ;; esac
  bench "$name" "$port" "$pid"
  kill "$pid" 2>/dev/null || true
}

for l in 1 2 4; do
  LOOPS=$l PORT=$((6460 + l)) run "p2x$l" $((6460 + l)) "$out/p2"
  LOOPS=$l PORT=$((6480 + l)) run "p4x$l" $((6480 + l)) "$out/p4"
  GOMAXPROCS=$l ADDR=127.0.0.1:$((6470 + l)) run "gox$l" $((6470 + l)) "$out/gosrv"
done
