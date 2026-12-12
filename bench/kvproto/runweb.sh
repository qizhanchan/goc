#!/bin/bash
# Workload B: GET /u/<id> makes two calls to a KV server (redis-server,
# filled by fill.py) and returns JSON. About 2 minutes; see README.md.
#   bench/kvproto/runweb.sh [seconds]   (default 8)
#
# For each front server and 50 and 500 connections: wrk -t2 for the given
# seconds on random ids. Reported: rps, the front server's CPU time per
# request (ps before/after, all threads; rps/core = 1e6 / cpu_us), wrk's
# latency percentiles and the server's RSS. Redis's own CPU is not counted.
#
# Front servers: go (GOMAXPROCS=1, goroutine per connection), p1 (thread
# per connection, blocking), p2 (one event loop, callbacks), p3 (one event
# loop, hand-lowered async/await frames), p5 (one event loop, the same
# handler as real async/await on std/exec).
set -e
set -o pipefail
cd "$(dirname "$0")/../.."
secs=${1:-8}
out=$(mktemp -d "${TMPDIR:-/tmp}/kvweb.XXXXXX")
: >"$out/pids"
cleanup() {
  while read -r p; do kill -9 "$p" 2>/dev/null || true; done <"$out/pids"
  redis-cli -p 6411 shutdown nosave >/dev/null 2>&1 || true
  rm -rf "$out"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

export GOC_ROOT=${GOC_ROOT:-$PWD}
GOC=${GOC:-bin/goc}
for p in p1web p2web p3web p5web; do
  if ! "$GOC" build -o "$out/$p" "bench/kvproto/$p" >"$out/$p.build" 2>&1; then
    grep -v warning "$out/$p.build" >&2; echo "kvproto: $p build failed" >&2; exit 1
  fi
done
go build -o "$out/goweb" bench/kvproto/goweb/main.go

redis-server --port 6411 --save "" --appendonly no >"$out/redis.log" 2>&1 &
echo $! >>"$out/pids"
for _ in $(seq 1 50); do redis-cli -p 6411 ping >/dev/null 2>&1 && break; sleep 0.1; done
python3 -I bench/kvproto/fill.py | redis-cli -p 6411 --pipe >/dev/null

cat >"$out/rnd.lua" <<'EOF'
request = function()
  return wrk.format("GET", "/u/" .. math.random(0, 9999))
end
EOF

secs_of() { # ps TIME to seconds
  awk -F: '{ s = 0; for (i = 1; i <= NF; i++) s = s * 60 + $i; printf "%.2f", s }' <<<"$1"
}

load() { # NAME PORT PID CONNS
  local name=$1 port=$2 pid=$3 c=$4
  wrk -t2 -c"$c" -d1s -s "$out/rnd.lua" "http://127.0.0.1:$port" >/dev/null 2>&1 # warm-up
  local t0 t1
  t0=$(secs_of "$(ps -o time= -p "$pid" | tr -d ' ')")
  wrk -t2 -c"$c" -d"${secs}s" --latency -s "$out/rnd.lua" "http://127.0.0.1:$port" >"$out/wrk.txt" 2>&1
  t1=$(secs_of "$(ps -o time= -p "$pid" | tr -d ' ')")
  local rss
  rss=$(ps -o rss= -p "$pid" | tr -d ' ')
  awk -v name="$name" -v c="$c" -v t0="$t0" -v t1="$t1" -v rss="$rss" '
    /Requests\/sec/ { rps = $2 }
    /^ +50%/ { p50 = $2 } /^ +90%/ { p90 = $2 } /^ +99%/ { p99 = $2 }
    /requests in/ { n = $1 }
    /Socket errors|Non-2xx/ { err = err " [" $0 "]" }
    END { cpu = (t1 - t0) * 1e6 / n
      printf "%-3s c=%-3d rps=%7.0f  cpu/req=%6.2fus  rps/core=%7.0f  p50=%s p90=%s p99=%s  rss=%dMB%s\n",
        name, c, rps, cpu, (cpu > 0 ? 1e6 / cpu : 0), p50, p90, p99, rss / 1024, err }' "$out/wrk.txt"
}

run() { # NAME PORT CMD...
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
  load "$name" "$port" "$pid" 50
  load "$name" "$port" "$pid" 500
  kill "$pid" 2>/dev/null || true
}

GOMAXPROCS=1 ADDR=127.0.0.1:8094 KV=127.0.0.1:6411 run go 8094 "$out/goweb"
ADDR=127.0.0.1:8090 KV=127.0.0.1:6411 run p1 8090 "$out/p1web"
PORT=8092 KVPORT=6411 run p2 8092 "$out/p2web"
PORT=8093 KVPORT=6411 run p3 8093 "$out/p3web"
PORT=8095 KVPORT=6411 run p5 8095 "$out/p5web"
