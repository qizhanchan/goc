#!/bin/sh
# Builds llama-server, starts it on $LLAMA_MODEL (a GGUF chat model) and runs
# the end-to-end checks (e2e.py). Needs llama.cpp (pkg-config llama ggml) and
# python3.
#
#   LLAMA_MODEL=qwen3-0.6b.gguf examples/23-llama-server/run.sh
set -e
cd "$(dirname "$0")/../.."
[ -n "$LLAMA_MODEL" ] || { echo "run.sh: set LLAMA_MODEL to a GGUF model file" >&2; exit 2; }
GOC=${GOC:-bin/goc}
PORT=${PORT:-18080}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/llama-server.XXXXXX")
"$GOC" build -o "$tmp/llama-server" examples/23-llama-server
"$tmp/llama-server" -model "$LLAMA_MODEL" -addr "127.0.0.1:$PORT" 2>"$tmp/log" &
pid=$!
trap 'kill $pid 2>/dev/null; wait $pid 2>/dev/null; rm -rf "$tmp"' EXIT
i=0
until curl -s "http://127.0.0.1:$PORT/health" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ $i -gt 120 ] || ! kill -0 $pid 2>/dev/null; then
    echo "run.sh: the server did not start:" >&2; cat "$tmp/log" >&2; exit 1
  fi
  sleep 0.5
done
head -1 "$tmp/log"
python3 -I examples/23-llama-server/e2e.py "http://127.0.0.1:$PORT"
