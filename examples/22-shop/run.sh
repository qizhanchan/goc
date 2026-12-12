#!/bin/bash
# Runs the shop demo end to end on private servers, then removes them:
#   1. a MySQL server in a temporary data directory (port $MYSQL_PORT) with a
#      user `shop` whose password is generated for this run (never printed,
#      handed to the service only through its environment);
#   2. a Redis server (port $REDIS_PORT), no persistence;
#   3. the service (port $SHOP_PORT), built with $GOC, run under
#      scripts/guard.sh (time and memory limits);
#   4. e2e.py against it; with LOAD=1 also a short wrk load test.
#
#   examples/22-shop/run.sh            # about 20 seconds
#   LOAD=1 examples/22-shop/run.sh     # plus about 30 seconds of load
#
# MYSQLD (default: mysqld on PATH) is the server binary. MYSQLD_DYLD, if set,
# is the DYLD_LIBRARY_PATH for mysqld alone (a Homebrew mysqld whose
# protobuf or abseil was upgraded under it).
set -euo pipefail
cd "$(dirname "$0")/../.."
ROOT=$PWD
SHOP_PORT=${SHOP_PORT:-18080}
MYSQL_PORT=${MYSQL_PORT:-3407}
REDIS_PORT=${REDIS_PORT:-6412}
MYSQLD=${MYSQLD:-mysqld}
GOC=${GOC:-bin/goc}
export GOC_ROOT=${GOC_ROOT:-$ROOT}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/shop.XXXXXX")
pids=()
cleanup() {
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
  # guard.sh runs the service in its own process group: stop it by port.
  for p in $(lsof -tiTCP:"$SHOP_PORT" -sTCP:LISTEN 2>/dev/null); do kill "$p" 2>/dev/null || true; done
  if [ -S "$tmp/mysql.sock" ]; then
    mysqladmin --no-defaults -uroot --socket="$tmp/mysql.sock" shutdown >/dev/null 2>&1 || true
  fi
  redis-cli -p "$REDIS_PORT" shutdown nosave >/dev/null 2>&1 || true
  sleep 0.5
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

mysqld_run() {
  if [ -n "${MYSQLD_DYLD:-}" ]; then
    env DYLD_LIBRARY_PATH="$MYSQLD_DYLD" "$MYSQLD" "$@"
  else
    "$MYSQLD" "$@"
  fi
}

echo "shop: building"
"$GOC" build -o "$tmp/shop" examples/22-shop >"$tmp/build.log" 2>&1 || { grep -v warning "$tmp/build.log" | head -20; exit 1; }

echo "shop: starting MySQL on $MYSQL_PORT"
basedir=$(cd "$(dirname "$(command -v "$MYSQLD")")/.." && pwd)
mysqld_run --no-defaults --initialize-insecure --datadir="$tmp/data" --basedir="$basedir" >"$tmp/init.log" 2>&1 ||
  { tail -5 "$tmp/init.log"; exit 1; }
mysqld_run --no-defaults --datadir="$tmp/data" --basedir="$basedir" --port="$MYSQL_PORT" \
  --bind-address=127.0.0.1 --socket="$tmp/mysql.sock" --mysqlx=OFF --skip-log-bin \
  --pid-file="$tmp/mysqld.pid" >"$tmp/mysqld.log" 2>&1 &
pids+=($!)
for _ in $(seq 1 100); do
  mysqladmin --no-defaults -uroot --socket="$tmp/mysql.sock" ping >/dev/null 2>&1 && break
  sleep 0.2
done
umask 077
openssl rand -hex 16 >"$tmp/pw"
mysql --no-defaults -uroot --socket="$tmp/mysql.sock" -e \
  "CREATE DATABASE shop; CREATE USER 'shop'@'127.0.0.1' IDENTIFIED BY '$(cat "$tmp/pw")'; GRANT ALL ON shop.* TO 'shop'@'127.0.0.1';"

echo "shop: starting Redis on $REDIS_PORT"
redis-server --port "$REDIS_PORT" --bind 127.0.0.1 --save "" --appendonly no >"$tmp/redis.log" 2>&1 &
pids+=($!)
for _ in $(seq 1 50); do redis-cli -p "$REDIS_PORT" ping >/dev/null 2>&1 && break; sleep 0.1; done

echo "shop: starting the service on $SHOP_PORT"
SHOP_ADDR=127.0.0.1:$SHOP_PORT MYSQL_ADDR=127.0.0.1:$MYSQL_PORT MYSQL_PASSWORD="$(cat "$tmp/pw")" \
  REDIS_ADDR=127.0.0.1:$REDIS_PORT SHOP_LOOPS=${SHOP_LOOPS:-2} \
  GUARD_SECS=300 GUARD_MB=1024 scripts/guard.sh "$tmp/shop" >"$tmp/shop.log" 2>&1 &
pids+=($!)
for _ in $(seq 1 50); do
  curl -sf "http://127.0.0.1:$SHOP_PORT/health" >/dev/null 2>&1 && break
  sleep 0.2
done

status=0
python3 -I examples/22-shop/e2e.py "http://127.0.0.1:$SHOP_PORT" || status=1

if [ "${LOAD:-0}" = 1 ] && command -v wrk >/dev/null; then
  B=http://127.0.0.1:$SHOP_PORT
  first=""
  for i in $(seq 1 200); do
    id=$(curl -s -X POST "$B/products" -d "{\"name\":\"item $i\",\"price_cents\":$((i * 100)),\"stock\":1000000}" |
      sed -n 's/^{"id":\([0-9]*\),.*/\1/p')
    [ -z "$first" ] && first=$id
  done
  last=$((first + 199))
  printf 'request = function() return wrk.format("GET", "/products/" .. math.random(%s, %s)) end\n' "$first" "$last" >"$tmp/get.lua"
  printf 'request = function()\n  return wrk.format("POST", "/orders", {["Content-Type"]="application/json"},\n    \x27{"product_id":\x27 .. math.random(%s, %s) .. \x27,"quantity":1}\x27)\nend\n' "$first" "$last" >"$tmp/order.lua"
  pid=$(lsof -tiTCP:"$SHOP_PORT" -sTCP:LISTEN | head -1)
  report() { awk -v n="$1" '/Requests\/sec/{r=$2} /^ +99%/{p=$2} /Non-2xx/{e=" non-2xx " $5} END{printf "%-26s %8.0f req/s  p99 %s%s\n", n, r, p, e}'; }
  wrk -t2 -c50 -d8s --latency -s "$tmp/get.lua" "$B" | report "GET /products/{id} (cache)"
  wrk -t2 -c50 -d8s --latency "$B/products?limit=20" | report "GET /products (MySQL)"
  wrk -t2 -c20 -d8s --latency -s "$tmp/order.lua" "$B" | report "POST /orders (transaction)"
  echo "service RSS: $(ps -o rss= -p "$pid" | tr -d ' ') KB"
fi

if [ -s "$tmp/shop.log" ]; then
  echo "--- service log"
  head -20 "$tmp/shop.log"
fi
exit $status
