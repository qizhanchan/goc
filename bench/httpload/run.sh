#!/bin/bash
# Load test of main.goc against main.go with wrk, about 4 minutes; see README.md.
#   bench/httpload/run.sh [rounds] [seconds]     (defaults: 2 rounds, 15s)
# Builds both servers (a failed build stops the script), then for each
# scenario runs the goc and the Go server in turn (Go with GOMAXPROCS=3; the
# goc server runs a thread per connection on all processors, so pin it to
# three for a like-for-like run), warms up 3s, and
# runs wrk -t4 for the given seconds. Prints one line per run, then the
# median of each scenario over the rounds. A server killed for memory is
# reported as such and not measured; wrk's error count is kept (err=).
set -e
set -o pipefail
cd "$(dirname "$0")/../.."
rounds=${1:-2}
secs=${2:-15}
out=$(mktemp -d "${TMPDIR:-/tmp}/httpload.XXXXXX")
: >"${out}.pids"
cleanup() {
  # Servers and wrk still running (an interrupted run) go too, so no
  # orphan keeps listening on 8080/8081.
  # (the runs happen in a pipeline subshell, so their pids are in a file)
  while read -r p; do kill -9 "$p" 2>/dev/null || true; done <"${out}.pids"
  rm -f "${out}.pids"
  rm -rf "$out"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

if ! bin/goc build -o "$out/gocsrv" bench/httpload >"$out/gocbuild.log" 2>&1; then
  grep -v warning "$out/gocbuild.log" >&2
  echo "httpload: goc build failed" >&2
  exit 1
fi
go build -o "$out/gosrv" bench/httpload/main.go

# Runs a server (killed past 6 GB RSS: a miscompiled program can allocate
# without end), loads it, prints a line.
one() {
  local name=$1 port=$2 ep=$3 conns=$4; shift 4
  "$@" >"$out/$name.log" 2>&1 &
  local pid=$!
  echo "$pid" >>"${out}.pids"
  local up=no
  for _ in $(seq 1 100); do
    if lsof -tiTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then up=yes; break; fi
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.2
  done
  if [ $up = no ]; then
    echo "$name FAILED: server did not start"; head -5 "$out/$name.log"
    kill -9 "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true
    return
  fi
  wrk -t4 -c"$conns" -d3s "http://127.0.0.1:$port/$ep" >/dev/null 2>&1 &
  local w=$!
  echo "$w" >>"${out}.pids"
  local killed=no rss
  while kill -0 $w 2>/dev/null; do
    rss=$(ps -o rss= -p $pid | tr -d ' ')
    if [ -n "$rss" ] && [ "$rss" -gt $((6 * 1024 * 1024)) ]; then
      kill -9 $pid; killed=yes
    fi
    sleep 0.5
  done
  wait $w 2>/dev/null || true
  if [ $killed = yes ] || ! kill -0 "$pid" 2>/dev/null; then
    echo "$name FAILED: server died during warm-up (killed for memory: $killed)"
    wait "$pid" 2>/dev/null || true
    return
  fi
  local res
  res=$(wrk -t4 -c"$conns" -d"${secs}s" --timeout 5s -s bench/httpload/latency.lua "http://127.0.0.1:$port/$ep" | grep RESULT) ||
    res="RESULT wrk-failed"
  rss=$(ps -o rss= -p $pid | tr -d ' ')
  kill -TERM $pid 2>/dev/null || true
  wait $pid 2>/dev/null || true
  # main.go prints gcs=N when it stops; goc has no collector.
  local gcs
  gcs=$(sed -n 's/^gcs=//p' "$out/$name.log" | tail -1)
  echo "$name ${res#RESULT } rss_kb=$rss gcs=${gcs:-0}"
}

for r in $(seq 1 "$rounds"); do
  for sc in "plaintext 100 200000" "json 100 2000000" "json 10 2000000"; do
    read -r ep conns cache <<<"$sc"
    tag="$ep-c$conns-n$cache"
    one "goc $tag $r" 8080 "$ep" "$conns" env CACHE_N=$cache "$out/gocsrv"
    one "go $tag $r" 8081 "$ep" "$conns" env CACHE_N=$cache GOMAXPROCS=3 "$out/gosrv"
  done
done | tee "$out/runs.txt"

echo
echo "median over $rounds rounds (latency in us; err = wrk's connect/read/write/status/timeout errors):"
grep -v FAILED "$out/runs.txt" | awk '
  { key = $2 " " $1; n[key]++
    for (i = 4; i <= NF; i++) { split($i, kv, "="); v[key, kv[1], n[key]] = kv[2] } }
  function med(key, f,   k, m, a, i, j, t) {
    m = n[key]; for (i = 1; i <= m; i++) a[i] = v[key, f, i] + 0
    for (i = 1; i <= m; i++) for (j = i + 1; j <= m; j++) if (a[j] < a[i]) { t = a[i]; a[i] = a[j]; a[j] = t }
    return m % 2 ? a[(m + 1) / 2] : (a[m / 2] + a[m / 2 + 1]) / 2
  }
  END {
    printf "%-22s %-3s %7s %6s %6s %6s %6s %7s %7s %7s %6s %4s\n", "scenario", "", "rps", "err", "p50", "p90", "p99", "p99.9", "p99.99", "max", "rssMB", "gcs"
    for (key in n) keys[++nk] = key
    for (i = 1; i <= nk; i++) for (j = i + 1; j <= nk; j++) if (keys[j] < keys[i]) { t = keys[i]; keys[i] = keys[j]; keys[j] = t }
    for (i = 1; i <= nk; i++) { key = keys[i]; split(key, p, " ")
      printf "%-22s %-3s %7d %6d %6d %6d %6d %7d %7d %7d %6d %4d\n", p[1], p[2], med(key, "rps"), med(key, "err"), med(key, "p50"), med(key, "p90"),
        med(key, "p99"), med(key, "p999"), med(key, "p9999"), med(key, "max"), med(key, "rss_kb") / 1024, med(key, "gcs") }
  }'
if grep -q FAILED "$out/runs.txt"; then
  echo "some runs FAILED (above)"; exit 1
fi
