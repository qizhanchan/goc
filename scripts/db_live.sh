#!/bin/sh
# Runs the live tests of std/database (live_test.goc) against real servers.
# They skip themselves unless the environment says where the servers are; this
# script starts servers of its own on free ports, in a directory of its own,
# runs the tests and removes both. It touches no server that already runs.
#
#   scripts/db_live.sh                    everything
#   scripts/db_live.sh redis mysql        some of: redis mysql postgres
#   scripts/db_live.sh env [redis...]     start them, print the environment for
#                                         `goc test`, and wait for Enter
#
# TESTFLAGS are the flags of goc test (-sanitize=address). Needs redis-server and redis-cli for Redis; podman or docker, running, for the
# others (the official images; MYSQL_IMAGE and POSTGRES_IMAGE name others).
set -e
cd "$(dirname "$0")/.."
hold=
if [ "${1:-}" = env ]; then hold=1; shift; fi
what=${*:-redis mysql postgres}

dir=$(mktemp -d "${TMPDIR:-/tmp}/goc-dblive.XXXXXX")
pids=
boxes=
if command -v podman >/dev/null 2>&1; then engine=podman; else engine=docker; fi
cleanup() {
  for p in $pids; do kill "$p" 2>/dev/null || true; done
  # shellcheck disable=SC2086
  [ -z "$boxes" ] || "$engine" rm -f $boxes >/dev/null 2>&1 || true
  for p in $pids; do wait "$p" 2>/dev/null || true; done
  rm -rf "${dir:?}"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

secret() { od -An -N12 -tx1 /dev/urandom | tr -d ' \n'; }
# A run of free ports, below the range the system hands out.
port=$((20000 + $$ % 9000))
free() {
  while nc -z 127.0.0.1 "$port" 2>/dev/null; do port=$((port + 1)); done
  got=$port
  port=$((port + 1))
}
until_ok() { # what, command...
  name=$1; shift
  i=0
  until "$@" >/dev/null 2>&1; do
    i=$((i + 1))
    if [ $i -gt 300 ]; then echo "db_live.sh: $name did not start" >&2; tail -20 "$dir"/*.log >&2; exit 1; fi
    sleep 0.2
  done
}

start_redis() {
  REDISCLI_AUTH=$(secret); export REDISCLI_AUTH
  spw=$(secret)
  # A master, two replicas, three sentinels.
  free; master=$got; free; r1=$got; free; r2=$got
  for p in $master $r1 $r2; do
    mkdir "$dir/r$p"
    {
      echo "port $p"; echo "bind 127.0.0.1"; echo "dir $dir/r$p"; echo 'save ""'
      echo "requirepass $REDISCLI_AUTH"; echo "masterauth $REDISCLI_AUTH"; echo "repl-diskless-sync-delay 0"
      [ "$p" = "$master" ] || echo "replicaof 127.0.0.1 $master"
    } >"$dir/r$p/conf"
    redis-server "$dir/r$p/conf" >"$dir/r$p.log" 2>&1 &
    pids="$pids $!"
  done
  until_ok "redis replica" sh -c "redis-cli -p $r1 info replication | grep -q master_link_status:up && redis-cli -p $r2 info replication | grep -q master_link_status:up"
  sent=
  for _ in 1 2 3; do
    free; mkdir "$dir/s$got"
    {
      echo "port $got"; echo "bind 127.0.0.1"; echo "dir $dir/s$got"; echo "requirepass $spw"; echo "sentinel sentinel-pass $spw"
      echo "sentinel monitor gocmaster 127.0.0.1 $master 2"; echo "sentinel auth-pass gocmaster $REDISCLI_AUTH"
      echo "sentinel down-after-milliseconds gocmaster 1000"; echo "sentinel failover-timeout gocmaster 5000"
    } >"$dir/s$got/conf"
    redis-server "$dir/s$got/conf" --sentinel >"$dir/s$got.log" 2>&1 &
    pids="$pids $!"
    sent="$sent $got"
  done
  for s in $sent; do
    until_ok "redis sentinel" sh -c "REDISCLI_AUTH=$spw redis-cli -p $s sentinel ckquorum gocmaster | grep -q '^OK 3' && REDISCLI_AUTH=$spw redis-cli -p $s sentinel master gocmaster | grep -A1 num-slaves | grep -q 2"
  done
  # One sentinel is given: the others are to be learned.
  GOC_TEST_REDIS_SENTINEL="redis+sentinel://:$REDISCLI_AUTH@127.0.0.1:$got/gocmaster/3?sentinel_password=$spw"
  # Three masters with a replica each.
  nodes=
  for _ in 1 2 3 4 5 6; do
    free; bus=$got; free; mkdir "$dir/c$got"
    {
      echo "port $got"; echo "bind 127.0.0.1"; echo "dir $dir/c$got"; echo 'save ""'; echo "cluster-enabled yes"
      echo "cluster-port $bus"; echo "cluster-node-timeout 2000"; echo "repl-diskless-sync-delay 0"
      echo "requirepass $REDISCLI_AUTH"; echo "masterauth $REDISCLI_AUTH"
    } >"$dir/c$got/conf"
    redis-server "$dir/c$got/conf" >"$dir/c$got.log" 2>&1 &
    pids="$pids $!"
    nodes="$nodes 127.0.0.1:$got"
  done
  for n in $nodes; do until_ok "redis cluster node" redis-cli -p "${n#*:}" ping; done
  # shellcheck disable=SC2086
  redis-cli --cluster create $nodes --cluster-replicas 1 --cluster-yes >"$dir/create.log" 2>&1
  for n in $nodes; do
    until_ok "redis cluster" sh -c "redis-cli -p ${n#*:} cluster info | grep -q cluster_state:ok && redis-cli -p ${n#*:} cluster slots | grep -c 127.0.0.1 | grep -q 6"
  done
  GOC_TEST_REDIS_CLUSTER="redis+cluster://:$REDISCLI_AUTH@${nodes# }"
  GOC_TEST_REDIS_CLUSTER=${GOC_TEST_REDIS_CLUSTER%% *}
  export GOC_TEST_REDIS_SENTINEL GOC_TEST_REDIS_CLUSTER
  unset REDISCLI_AUTH
}

start_mysql() {
  free; my_port=$got
  my_pw=$(secret)
  "$engine" run -d --name "goc-dblive-my-$$" -e MYSQL_ALLOW_EMPTY_PASSWORD=1 -e MYSQL_DATABASE=goclive -e MYSQL_USER=goc \
    -e MYSQL_PASSWORD="$my_pw" -p "127.0.0.1:$my_port:3306" --tmpfs /var/lib/mysql "${MYSQL_IMAGE:-docker.io/library/mysql:9}" \
    --mysqlx=OFF --max-allowed-packet=64M >/dev/null
  boxes="$boxes goc-dblive-my-$$"
}

wait_mysql() {
  # The image starts the server twice; only the second one listens on TCP.
  until_ok mysql "$engine" exec "goc-dblive-my-$$" mysql -h127.0.0.1 -uroot -e "GRANT CONNECTION_ADMIN ON *.* TO goc"
  GOC_TEST_MYSQL="goc:$my_pw@tcp(127.0.0.1:$my_port)/goclive"
  export GOC_TEST_MYSQL
}

start_postgres() {
  free; pg_port=$got
  POSTGRES_PASSWORD=$(secret); export POSTGRES_PASSWORD
  box=goc-dblive-pg-$$
  boxes="$boxes $box"
  # With a certificate of its own, for sslmode=require.
  "$engine" run -d --name "$box" -e POSTGRES_PASSWORD -p "127.0.0.1:$pg_port:5432" --tmpfs /var/lib/postgresql/data \
    --entrypoint sh "${POSTGRES_IMAGE:-docker.io/library/postgres:17-alpine}" -c '
      command -v openssl >/dev/null || apk add -q openssl
      openssl req -new -x509 -nodes -days 2 -subj /CN=localhost -out /tmp/c.pem -keyout /tmp/k.pem 2>/dev/null
      chown postgres /tmp/c.pem /tmp/k.pem; chmod 600 /tmp/k.pem
      exec docker-entrypoint.sh postgres -c ssl=on -c ssl_cert_file=/tmp/c.pem -c ssl_key_file=/tmp/k.pem' >/dev/null
}

wait_postgres() {
  until_ok postgres "$engine" exec "$box" pg_isready -h 127.0.0.1 -U postgres
  GOC_TEST_POSTGRES="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$pg_port/postgres"
  export GOC_TEST_POSTGRES
  unset POSTGRES_PASSWORD
}

pkgs=
for w in $what; do
  case $w in
  redis) pkgs="$pkgs ./std/database/redis" ;;
  mysql) start_mysql; pkgs="$pkgs ./std/database/mysql ./std/database/orm" ;;
  postgres) start_postgres; pkgs="$pkgs ./std/database/postgres ./std/database/orm" ;;
  *) echo "db_live.sh: unknown: $w" >&2; exit 2 ;;
  esac
done
for w in $what; do
  case $w in
  redis) start_redis ;;
  *) "wait_$w" ;;
  esac
done
if [ -n "$hold" ]; then
  for v in GOC_TEST_REDIS_SENTINEL GOC_TEST_REDIS_CLUSTER GOC_TEST_MYSQL GOC_TEST_POSTGRES; do
    eval "[ -z \"\${$v:-}\" ] || echo \"export $v='\$$v'\""
  done
  echo "# ready"
  read -r _ || true
  exit 0
fi
rc=0
for p in $(printf '%s\n' $pkgs | sort -u); do
  # shellcheck disable=SC2086
  bin/goc test ${TESTFLAGS:--O 1} -v -run Live "$p" || rc=1
done
exit $rc
