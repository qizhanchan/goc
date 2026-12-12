#!/bin/sh
# A stand-in for bin/goc that silently drops -sanitize=..., i.e. a broken
# sanitizer setup. scripts/sanitize_selftest.sh runs scripts/sanitize.sh with
# it and requires the ASan canary to turn the run red.
real=${REAL_GOC:?REAL_GOC must name the real goc}
n=$#
i=0
while [ $i -lt $n ]; do
  a=$1
  shift
  case $a in -sanitize=*) ;; *) set -- "$@" "$a" ;; esac
  i=$((i + 1))
done
exec "$real" "$@"
