#!/bin/bash
# Runs the KV prototypes against Redis and Go with redis-benchmark, about
# 2–3 minutes; see README.md.
#   bench/kvproto/run.sh [requests-per-client]   (default 150000)
#
# For each server: fill 100k keys (64-byte values), then each scenario
# runs two redis-benchmark processes at once (one client process is
# itself the bottleneck near 50k rps on macOS) doing GET on random keys.
# Reported per run: total rps, the server's CPU time per request (from
# ps before/after: user+sys of all its threads), so rps/core =
# 1e6 / cpu_us, p50/p99 of one of the clients, and the server's RSS.
#
# Servers: redis (redis-server, one thread), go (GOMAXPROCS=1), p1
# (thread per connection), p2 (one event loop). Every server is killed
# past 4 GB RSS or 120 s.
set -e
set -o pipefail
cd "$(dirname "$0")/../.."
n=${1:-150000}
out=$(mktemp -d "${TMPDIR:-/tmp}/kvproto.XXXXXX")
: >"$out/pids"
cleanup() {
  while read -r p; do kill -9 "$p" 2>/dev/null || true; done <"$out/pids"
  rm -rf "$out"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

export GOC_ROOT=${GOC_ROOT:-$PWD}
GOC=${GOC:-bin/goc}
for p in p1 p2; do
  if ! "$GOC" build -o "$out/$p" "bench/kvproto/$p" >"$out/$p.build" 2>&1; then
    grep -v warning "$out/$p.build" >&2; echo "kvproto: $p build failed" >&2; exit 1
  fi
done
go build -o "$out/gosrv" bench/kvproto/go/main.go

secs() { # ps TIME ([[dd-]hh:]mm:ss.cc) to seconds
  awk -F: '{ s = 0; for (i = 1; i <= NF; i++) s = s * 60 + $i; printf "%.2f", s }' <<<"$1"
}

# bench NAME PORT PID CONNS PIPELINE
bench() {
  local name=$1 port=$2 pid=$3 c=$4 p=$5
  local half=$((c / 2))
  local t0 t1
  t0=$(secs "$(ps -o time= -p "$pid" | tr -d ' ')")
  redis-benchmark -p "$port" -t get -n "$n" -c "$half" -P "$p" -r 100000 -d 64 --csv >"$out/b1.csv" 2>/dev/null &
  local b1=$!
  redis-benchmark -p "$port" -t get -n "$n" -c "$half" -P "$p" -r 100000 -d 64 --csv >"$out/b2.csv" 2>/dev/null
  wait "$b1"
  t1=$(secs "$(ps -o time= -p "$pid" | tr -d ' ')")
  local rss
  rss=$(ps -o rss= -p "$pid" | tr -d ' ')
  local l1 l2
  l1=$(tail -1 "$out/b1.csv" | tr -d '"')
  l2=$(tail -1 "$out/b2.csv" | tr -d '"')
  awk -F, -v name="$name" -v c="$c" -v p="$p" -v l2="$l2" -v t0="$t0" -v t1="$t1" -v n="$n" -v rss="$rss" '
    { split(l2, b, ","); rps = $2 + b[2]; cpu = (t1 - t0) * 1e6 / (2 * n)
      printf "%-6s c=%-3d P=%-2d rps=%8.0f  cpu/req=%6.2fus  rps/core=%8.0f  p50=%.3fms p99=%.3fms  rss=%dMB\n",
        name, c, p, rps, cpu, (cpu > 0 ? 1e6 / cpu : 0), $5, $7, rss / 1024 }' <<<"$l1"
}

# run NAME PORT CMD...
run() {
  local name=$1 port=$2; shift 2
  GUARD_SECS=120 GUARD_MB=4096 scripts/guard.sh "$@" >"$out/$name.log" 2>&1 &
  local g=$!
  echo "$g" >>"$out/pids"
  local pid=""
  for _ in $(seq 1 50); do
    pid=$(lsof -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null | head -1 || true)
    [ -n "$pid" ] && break
    sleep 0.2
  done
  if [ -z "$pid" ]; then echo "$name: server did not start"; head -5 "$out/$name.log"; return; fi
  echo "$pid" >>"$out/pids"
  redis-benchmark -p "$port" -t set -n 100000 -r 100000 -d 64 -c 50 -q >/dev/null 2>&1
  bench "$name" "$port" "$pid" 50 1
  bench "$name" "$port" "$pid" 50 16
  bench "$name" "$port" "$pid" 500 1
  kill "$pid" 2>/dev/null || true
  wait "$g" 2>/dev/null || true
}

run redis 6401 redis-server --port 6401 --save "" --appendonly no
GOMAXPROCS=1 ADDR=127.0.0.1:6404 run go 6404 "$out/gosrv"
ADDR=127.0.0.1:6400 run p1 6400 "$out/p1"
PORT=6402 run p2 6402 "$out/p2"
