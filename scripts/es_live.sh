#!/bin/sh
# Runs the live tests of std/database/elasticsearch against a server of its
# own, in a container on a free port of the loopback interface, and removes it.
#
#   scripts/es_live.sh [package ...]     default: . esutil typed
#
# Needs podman or docker, running, with 2 GB for the container.
# ELASTICSEARCH_IMAGE names another image.
set -e
cd "$(dirname "$0")/.."
[ $# -gt 0 ] || set -- . esutil typed
image=${ELASTICSEARCH_IMAGE:-docker.elastic.co/elasticsearch/elasticsearch:9.6.0}
if command -v podman >/dev/null 2>&1; then engine=podman; else engine=docker; fi

umask 077
dir=$(mktemp -d "${TMPDIR:-/tmp}/goc-eslive.XXXXXX")
box=goc-eslive-$$
cleanup() {
  "$engine" rm -f "$box" >/dev/null 2>&1 || true
  rm -rf "${dir:?}"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

GOC_TEST_ELASTICSEARCH_PASSWORD=$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
echo "ELASTIC_PASSWORD=$GOC_TEST_ELASTICSEARCH_PASSWORD" >"$dir/env"
"$engine" run -d --name "$box" -p 127.0.0.1::9200 -m 2g --env-file "$dir/env" \
  -e discovery.type=single-node -e ES_JAVA_OPTS="-Xms1g -Xmx1g" -e xpack.ml.enabled=false \
  -e cluster.routing.allocation.disk.threshold_enabled=false "$image" >/dev/null
port=$("$engine" port "$box" 9200 | sed 's/.*://')
echo "user = \"elastic:$GOC_TEST_ELASTICSEARCH_PASSWORD\"" >"$dir/curl"
n=0
until "$engine" cp "$box:/usr/share/elasticsearch/config/certs/http_ca.crt" "$dir/ca.crt" 2>/dev/null &&
  curl -sf --cacert "$dir/ca.crt" -K "$dir/curl" "https://localhost:$port/" >/dev/null; do
  n=$((n + 1))
  if [ $n -gt 90 ]; then
    echo "es_live: the server did not start" >&2
    "$engine" logs --tail 20 "$box" >&2
    exit 1
  fi
  sleep 1
done

GOC_TEST_ELASTICSEARCH=https://localhost:$port
GOC_TEST_ELASTICSEARCH_CA=$dir/ca.crt
export GOC_TEST_ELASTICSEARCH GOC_TEST_ELASTICSEARCH_PASSWORD GOC_TEST_ELASTICSEARCH_CA
for p in "$@"; do
  bin/goc test "./std/database/elasticsearch/$p"
done
