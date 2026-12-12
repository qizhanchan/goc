#!/bin/sh
# scripts/guard.sh must kill the whole process group on a limit, not just
# the direct child, and pass the status through.
cd "$(dirname "$0")/../.." || exit 1
. scripts/guard.sh
tag="guard_test_$$"
GUARD_SECS=1 guarded sh -c "sleep 37 & exec sh -c 'sleep 38; : $tag'" 2>/dev/null
rc=$?
[ $rc = 124 ] || { echo "timeout status $rc, want 124"; exit 1; }
sleep 0.3
if ps -A -o command= | grep -v grep | grep -q "$tag\|sleep 37"; then
  echo "children survived the guard"; exit 1
fi
GUARD_SECS=5 guarded sh -c 'exit 3'
rc=$?
[ $rc = 3 ] || { echo "exit status $rc, want 3"; exit 1; }
echo ok
