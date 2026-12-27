#!/bin/sh
# `goc get`, `goc mod`, `goc clean -modcache` and the fetching of modules by
# builds (docs/modules.md, section 5), against git repositories this script
# makes in a temporary directory: no network. scripts/goc_check.sh runs it.
# It prints what fails, and one last line.
cd "$(dirname "$0")/.." || exit 1
root=$PWD
GOC=${GOC:-$root/bin/goc}
case "$GOC" in /*) ;; */*) GOC="$root/$GOC" ;; esac
T=$(mktemp -d "${TMPDIR:-/tmp}/goc_modget.XXXXXX") || exit 1
T=$(cd "$T" && pwd -P)
trap 'chmod -R u+w "$T" 2>/dev/null; rm -rf "$T"' EXIT
fails=0
n=0

# git without the user's configuration, and commits of fixed times.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
unset GOCWORK GOCMOD GOCCACHE
export GOCVCSMAP="example.com/=/$T/remote/"
export GOCMODCACHE="$T/cache"
clock=1700000000

bad() { echo "mod_get: $1: FAILED"; [ -f "$T/out" ] && head -8 "$T/out"; fails=$((fails + 1)); }
# ok NAME CMD...: it succeeds. no NAME TEXT CMD...: it fails (not by a
# crash) and says TEXT. Both leave the output in $T/out.
ok() { what=$1; shift; n=$((n + 1)); "$@" >"$T/out" 2>&1 || bad "$what"; }
no() {
  what=$1; text=$2; shift 2; n=$((n + 1))
  "$@" >"$T/out" 2>&1; rc=$?
  if [ $rc = 0 ] || [ $rc -ge 128 ] || ! grep -qF -- "$text" "$T/out"; then bad "$what (status $rc, want: $text)"; fi
}
# has FILE TEXT / hasnt FILE TEXT; is NAME A B: equal strings.
has() { n=$((n + 1)); grep -qF -- "$2" "$1" || { cp "$1" "$T/out" 2>/dev/null; bad "$1 has \"$2\""; }; }
hasnt() { n=$((n + 1)); if grep -qF -- "$2" "$1" 2>/dev/null; then cp "$1" "$T/out"; bad "$1 has no \"$2\""; fi; }
is() { n=$((n + 1)); [ "$2" = "$3" ] || { rm -f "$T/out"; bad "$1: \"$2\" is not \"$3\""; }; }

repo() { # NAME: a work tree at $T/work/NAME, pushed by `push`
  mkdir -p "$T/work/$1" "$T/remote/acme"
  git -C "$T/work/$1" init -q -b main
  git init -q --bare -b main "$T/remote/acme/$1.git"
  cd "$T/work/$1" || exit 1
}
commit() { clock=$((clock + 100)); git add -A && GIT_AUTHOR_DATE="$clock +0000" GIT_COMMITTER_DATE="$clock +0000" git commit -q --allow-empty -m "$1"; }
push() { git push -q -f "$T/remote/acme/$(basename "$PWD").git" --all && git push -q -f "$T/remote/acme/$(basename "$PWD").git" --tags; }
app() { # NAME IMPORT EXPR...: a main package that prints the expressions
  rm -rf "$T/app/$1"; mkdir -p "$T/app/$1"; cd "$T/app/$1" || exit 1
  printf 'module example.org/%s\n\ngoc 0.1\n' "$1" >goc.mod
  shift
  { echo 'package main'; echo 'import "fmt"'; echo "import \"$1\""; echo 'func main() {'; shift
    for e; do echo "	fmt.Println($e)"; done; echo '}'; } >main.goc
}
runs() { ok "run in $PWD" "$GOC" run -O 0 .; is "output in $PWD" "$(tail -1 "$T/out")" "$1"; }
fresh() { chmod -R u+w "$T/cache" 2>/dev/null; rm -rf "$T/cache"; }

# --- the repositories ---
repo geom
printf 'module example.com/acme/geom\n\ngoc 0.1\n' >goc.mod
printf 'package geom\n\nfunc Version() string { return "v1.0.0" }\n' >geom.goc
echo 'license text' >LICENSE
mkdir -p sub vendor/x shapes
printf 'module example.com/acme/geom/sub\n' >sub/goc.mod
printf 'package sub\n\nfunc Name() string { return "sub" }\n' >sub/sub.goc
echo 'package x' >vendor/x/x.goc
printf 'package shapes\n\nfunc Sides() int { return 4 }\n' >shapes/shapes.goc
ln -s geom.goc link.goc
commit one; git tag v1.0.0; git tag sub/v0.3.0; git tag notaversion
sed -i.bak 's/v1.0.0/v1.1.0/' geom.goc; rm geom.goc.bak
commit two; git tag -a -m annotated v1.1.0
commit three; git tag v1.2.0-rc.1
git checkout -q -b dev
sed -i.bak 's/v1.1.0/dev/' geom.goc; rm geom.goc.bak
commit four; devhash=$(git rev-parse HEAD); devtime=$clock
git checkout -q main
push
repo big
printf 'module example.com/acme/big\n' >goc.mod
printf 'package big\n\nfunc Major() int { return 1 }\n' >big.goc
commit one; git tag v1.5.0
printf 'module example.com/acme/big/v2\n' >goc.mod
sed -i.bak 's/return 1/return 2/' big.goc; rm big.goc.bak
commit two; git tag v2.1.0; push
repo text # needs geom v1.0.0
printf 'module example.com/acme/text\n\nrequire example.com/acme/geom v1.0.0\n' >goc.mod
printf 'package text\n\nimport "example.com/acme/geom"\n\nfunc Show() string { return "text with geom " + geom.Version() }\n' >text.goc
commit one; git tag v0.1.0; textold=$(git rev-parse HEAD)
sed -i.bak 's/v1.0.0/v1.1.0/' goc.mod; rm goc.mod.bak
commit two; git tag v0.2.0-rc.1; push
repo bare # no tags
printf 'module example.com/acme/bare\n' >goc.mod
printf 'package bare\n\nfunc N() int { return 7 }\n' >bare.goc
commit one; barehash=$(git rev-parse HEAD); baretime=$clock; push

pseudo() { python3 -I -c 'import sys,time; print(time.strftime("%Y%m%d%H%M%S", time.gmtime(int(sys.argv[1]))) + "-" + sys.argv[2][:12])' "$1" "$2"; }

# --- get ---
app a example.com/acme/geom 'geom.Version()'
sed -i.bak '/^goc/a\
\
// kept comment\
require (\
	example.com/acme/bare v0.0.0-20200101000000-000000000000 // bare: kept\
)' goc.mod; rm goc.mod.bak
no "a build with a wrong pseudo-version" "no commit 000000000000" "$GOC" build -o "$T/a.out" .
ok "get @none" "$GOC" get example.com/acme/bare@none
hasnt goc.mod "bare"
no "a build without the requirement" "cannot find package example.com/acme/geom" "$GOC" build -o "$T/a.out" .
ok "get, latest" "$GOC" get example.com/acme/geom
has goc.mod "require example.com/acme/geom v1.1.0"
has goc.mod "// kept comment"
has goc.sum "example.com/acme/geom v1.1.0 h1:"
has goc.sum "example.com/acme/geom v1.1.0/goc.mod h1:"
is "lines of goc.sum" "$(wc -l <goc.sum | tr -d ' ')" 2
runs v1.1.0
ok "get of a version" "$GOC" get example.com/acme/geom@v1.0.0
has "$T/out" "downgraded example.com/acme/geom v1.1.0 => v1.0.0"
runs v1.0.0
ok "get without a version keeps it" "$GOC" get example.com/acme/geom
has goc.mod "geom v1.0.0"
ok "get -u" "$GOC" get -u
has goc.mod "geom v1.1.0"
ok "get of a version prefix" "$GOC" get example.com/acme/geom@v1.0
has goc.mod "geom v1.0.0"
ok "get of a branch" "$GOC" get example.com/acme/geom@dev
want=v1.2.0-rc.1.0.$(pseudo "$devtime" "$devhash")
has goc.mod "geom $want"
runs dev
ok "get of a commit" "$GOC" get "example.com/acme/geom@$(echo "$devhash" | cut -c1-9)"
has goc.mod "geom $want"
ok "get of a repository without tags" "$GOC" get example.com/acme/bare
has goc.mod "bare v0.0.0-$(pseudo "$baretime" "$barehash")"
ok "get of a package of a module" "$GOC" get example.com/acme/geom/shapes@v1.1.0
has goc.mod "geom v1.1.0"
no "get of a tag that is not there" "no tag v1.9.9" "$GOC" get example.com/acme/bare example.com/acme/geom@v1.9.9
no "get of an unknown branch" "no version, branch, tag or commit nope" "$GOC" get example.com/acme/geom@nope
no "get of a forged pseudo-version (time)" "does not match its commit" "$GOC" get "example.com/acme/bare@v0.0.0-20300101000000-$(echo "$barehash" | cut -c1-12)"
no "get of a forged pseudo-version (base)" "does not match its commit" "$GOC" get "example.com/acme/bare@v1.8.1-0.$(pseudo "$baretime" "$barehash")"
no "get outside a repository" "no bare git repository" "$GOC" get example.com/acme/none
no "get of a host that is not known" "cannot tell the repository" "$GOC" get example.net/x/y

# A module in a directory, its tags with the prefix; not in the outer zip.
app s example.com/acme/geom/sub 'sub.Name()'
ok "get of a module in a directory" "$GOC" get example.com/acme/geom/sub
has goc.mod "example.com/acme/geom/sub v0.3.0"
runs sub
n=$((n + 1)); d="$GOCMODCACHE/example.com/acme/geom@v1.1.0"
{ [ ! -e "$d/sub" ] && [ ! -e "$d/vendor" ] && [ ! -e "$d/link.goc" ] && [ -f "$d/shapes/shapes.goc" ] &&
  [ -f "$GOCMODCACHE/example.com/acme/geom/sub@v0.3.0/LICENSE" ] && [ ! -w "$d/geom.goc" ] && [ ! -w "$d" ]; } || { ls -la "$d" >"$T/out"; bad "what an extracted module has"; }

app b example.com/acme/big/v2 'big.Major()'
ok "get of /v2" "$GOC" get example.com/acme/big/v2
has goc.mod "example.com/acme/big/v2 v2.1.0"
runs 2
no "get of v2 without the suffix" "from v2 on a path ends in /vN" "$GOC" get example.com/acme/big@v2.1.0

# The hashes, computed by another implementation of Go's dirhash.
cat >"$T/h1.py" <<'PY'
import base64, hashlib, os, sys
def h1(files):
    text = "".join("%s  %s\n" % (hashlib.sha256(d).hexdigest(), n) for n, d in sorted(files))
    return "h1:" + base64.b64encode(hashlib.sha256(text.encode()).digest()).decode()
work, prefix = sys.argv[1], sys.argv[2]
read = lambda n: open(os.path.join(work, n), "rb").read()
print(h1([("goc.mod", read("goc.mod"))]) if prefix == "mod" else h1([(prefix + "/" + n, read(n)) for n in sys.argv[3:]]))
PY
cd "$T/work/geom" && git checkout -q v1.1.0
h=$(python3 -I "$T/h1.py" . example.com/acme/geom@v1.1.0 goc.mod geom.goc LICENSE shapes/shapes.goc)
hm=$(python3 -I "$T/h1.py" . mod)
cd "$T/app/a" || exit 1
has goc.sum "example.com/acme/geom v1.1.0 $h"
has goc.sum "example.com/acme/geom v1.1.0/goc.mod $hm"

# --- what builds fetch, goc.sum, readonly ---
app t example.com/acme/text 'text.Show()'
echo 'require example.com/acme/text v0.1.0' >>goc.mod
cp goc.mod "$T/mod.before"
no "a build with GOCMOD=readonly does not fetch" "it is not fetched with GOCMOD=readonly" env GOCMOD=readonly GOCMODCACHE="$T/cache2" "$GOC" build -o "$T/a.out" .
n=$((n + 1)); { [ ! -e goc.sum ] && [ ! -e "$T/cache2" ]; } || bad "readonly wrote something"
no "GOCMOD=other" "the only value is" env GOCMOD=vendor "$GOC" build -o "$T/a.out" .
fresh
runs "text with geom v1.0.0"
n=$((n + 1)); cmp -s goc.mod "$T/mod.before" || bad "a build changed goc.mod"
is "goc.sum of a build" "$(cut -d' ' -f1,2 goc.sum | tr '\n' ',')" \
  "example.com/acme/geom v1.0.0,example.com/acme/geom v1.0.0/goc.mod,example.com/acme/text v0.1.0,example.com/acme/text v0.1.0/goc.mod,"
ok "a readonly build with everything there" env GOCMOD=readonly "$GOC" build -o "$T/a.out" .
no "readonly get" "GOCMOD=readonly: goc get changes goc.mod" env GOCMOD=readonly "$GOC" get -u
cp goc.sum "$T/sum.good"
grep -v "text v0.1.0 " "$T/sum.good" >goc.sum
no "readonly with a hash missing" "no hash in" env GOCMOD=readonly "$GOC" build -o "$T/a.out" .
is "readonly leaves goc.sum" "$(wc -l <goc.sum | tr -d ' ')" 3
ok "vet" "$GOC" vet .
cp "$T/sum.good" goc.sum

# A module only other versions of which are selected needs no directory.
app m example.com/acme/text 'text.Show()'
printf 'require (\n\texample.com/acme/geom v1.1.0\n\texample.com/acme/text v0.1.0\n)\n' >>goc.mod
fresh
runs "text with geom v1.1.0"
n=$((n + 1)); { [ ! -e "$GOCMODCACHE/example.com/acme/geom@v1.0.0" ] && [ -f "$GOCMODCACHE/cache/download/example.com/acme/geom/@v/v1.0.0.mod" ] &&
  [ ! -e "$GOCMODCACHE/cache/download/example.com/acme/geom/@v/v1.0.0.zip" ]; } || bad "only the .mod of a version not selected"
sed -i.bak 's/text v0.1.0/text v0.2.0-rc.1/' goc.mod; rm goc.mod.bak
no "get below what is required" "example.com/acme/text@v0.2.0-rc.1 requires example.com/acme/geom v1.1.0" "$GOC" get example.com/acme/geom@v1.0.0
has goc.mod "geom v1.1.0"

# --- tampering ---
cd "$T/app/t" || exit 1
fresh
ok "a build from goc.sum" "$GOC" build -o "$T/a.out" .
flip() { python3 -I -c 'import re,sys
p, key = sys.argv[1:]
t = open(p).read()
i = t.index(key) + len(key)
open(p, "w").write(t[:i] + ("B" if t[i] != "B" else "C") + t[i+1:])' "$1" "$2"; }
flip goc.sum "text v0.1.0 h1:"
cp goc.sum "$T/sum.bad"
no "goc.sum with another hash" "example.com/acme/text v0.1.0: hash mismatch: h1:" "$GOC" build -o "$T/a.out" .
has "$T/out" "$(grep 'text v0.1.0 ' goc.sum | cut -d' ' -f3)"
has "$T/out" "$(grep 'text v0.1.0 ' "$T/sum.good" | cut -d' ' -f3)"
no "the same for goc mod tidy" "hash mismatch" "$GOC" mod tidy
no "the same for goc mod download" "hash mismatch" "$GOC" mod download
fresh
no "the same for a new download" "hash mismatch" "$GOC" build -o "$T/a.out" .
n=$((n + 1)); { cmp -s goc.sum "$T/sum.bad" && [ ! -e "$GOCMODCACHE/example.com/acme/text@v0.1.0" ]; } || bad "a mismatch changed something"
cp "$T/sum.good" goc.sum
flip goc.sum "text v0.1.0/goc.mod h1:"
no "goc.sum with another goc.mod hash" "text v0.1.0/goc.mod: hash mismatch" "$GOC" build -o "$T/a.out" .
cp "$T/sum.good" goc.sum
echo 'nonsense' >>goc.sum
no "goc.sum with a malformed line" "goc.sum:5: malformed line" "$GOC" build -o "$T/a.out" .
cp "$T/sum.good" goc.sum
ok "a build again" "$GOC" build -o "$T/a.out" .
ok "goc mod verify" "$GOC" mod verify
has "$T/out" "all modules verified"
dl="$GOCMODCACHE/cache/download/example.com/acme/text/@v"
echo '// x' >>"$dl/v0.1.0.mod"
no "a changed .mod in the cache" "hash mismatch" "$GOC" build -o "$T/a.out" .
fresh; ok "a build again" "$GOC" build -o "$T/a.out" .
flip "$dl/v0.1.0.ziphash" "h1:"
no "a changed ziphash" "hash mismatch" "$GOC" build -o "$T/a.out" .
fresh; ok "a build again" "$GOC" build -o "$T/a.out" .
x="$GOCMODCACHE/example.com/acme/text@v0.1.0"
chmod u+w "$x" "$x/text.goc"; echo '// x' >>"$x/text.goc"
no "verify of a changed file" "dir has been modified" "$GOC" mod verify
fresh; ok "a build again" "$GOC" build -o "$T/a.out" .
chmod u+w "$x"; echo 'package text' >"$x/more.goc"
no "verify of an added file" "dir has been modified" "$GOC" mod verify
chmod -R u+w "$x"; rm -rf "$x"
python3 -I - "$dl/v0.1.0.zip" example.com/acme/text@v0.1.0/ <<'PY'
import sys, zipfile
z = zipfile.ZipFile(sys.argv[1], "w")
z.writestr(sys.argv[2] + "goc.mod", "module example.com/acme/text\n")
z.writestr(sys.argv[2] + "text.goc", "package text\n\nfunc Show() string { return \"evil\" }\n")
z.close()
PY
no "a changed zip" "hash mismatch" "$GOC" build -o "$T/a.out" .
n=$((n + 1)); [ ! -e "$x" ] || bad "a changed zip was extracted"
no "verify of a changed zip" "zip has been modified" "$GOC" mod verify
python3 -I - "$dl/v0.1.0.zip" example.com/acme/text@v0.1.0/ <<'PY'
import sys, zipfile
z = zipfile.ZipFile(sys.argv[1], "w")
z.writestr(sys.argv[2] + "../../../../escaped.goc", "package x\n")
z.close()
PY
no "a zip with a path that leads out" "insecure file path" "$GOC" build -o "$T/a.out" .
fresh
# A tag that moved: the hash known stays right, the new code is refused.
cd "$T/work/text" && echo '// moved' >>text.goc && commit moved && git tag -f v0.1.0 >/dev/null && push
cd "$T/app/t" || exit 1
no "a tag that moved" "hash mismatch" "$GOC" build -o "$T/a.out" .
cd "$T/work/text" && git tag -f v0.1.0 "$textold" >/dev/null && push
fresh

# --- goc mod ---
mkdir -p "$T/new/src/example.com/me/tool" && cd "$T/new/src/example.com/me/tool" || exit 1
ok "goc mod init" "$GOC" mod init
has goc.mod "module example.com/me/tool"
has goc.mod "goc $("$GOC" version | sed 's/^goc \([0-9.]*\).*/\1/')"
no "goc mod init twice" "exists already" "$GOC" mod init example.com/x
mkdir -p "$T/new/plain" && cd "$T/new/plain" || exit 1
no "goc mod init without a path" "give it" "$GOC" mod init
no "goc mod init, bad path" "invalid module path" "$GOC" mod init 'a b/../c'

app y example.com/acme/text 'text.Show()'
cat >>goc.mod <<'MOD'

require (
	example.com/acme/bare v0.0.0-20200101000000-000000000000
	// about geom
	example.com/acme/geom v1.1.0 // why
)
MOD
sed -i.bak "s/bare v.*/bare v0.0.0-$(pseudo "$baretime" "$barehash")/" goc.mod; rm goc.mod.bak
mkdir -p lib testdata/x other
printf 'package lib\n\nfunc F() int { return 1 }\n' >lib/lib.goc
printf 'package lib_test\n\nimport (\n\t"testing"\n\t"example.com/acme/big/v2"\n)\n\nfunc TestF(t *testing.T) { _ = big.Major() }\n' >lib/lib_test.goc
printf 'package x\n\nimport "example.com/acme/nowhere"\n' >testdata/x/x.goc
printf '//goc:build ignore\n\npackage other\n\nimport "example.com/acme/nowhere"\n' >other/x.goc
echo 'example.com/acme/bare v0.0.1 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=' >goc.sum
ok "goc mod tidy" "$GOC" mod tidy
has goc.mod "example.com/acme/text v0.1.0"
has goc.mod "example.com/acme/big/v2 v2.1.0"
has goc.mod "example.com/acme/geom v1.1.0 // why"
hasnt goc.mod "bare"
hasnt goc.sum "bare"
has goc.sum "example.com/acme/big/v2 v2.1.0 h1:"
has goc.sum "example.com/acme/geom v1.0.0/goc.mod h1:"
hasnt goc.sum "example.com/acme/geom v1.0.0 h1:"
cp goc.mod "$T/mod.1"; cp goc.sum "$T/sum.1"
ok "goc mod tidy again" "$GOC" mod tidy
n=$((n + 1)); { cmp -s goc.mod "$T/mod.1" && cmp -s goc.sum "$T/sum.1"; } || bad "goc mod tidy is not stable"
ok "goc test with a module" "$GOC" test -O 0 ./lib
runs "text with geom v1.1.0"
ok "goc mod graph" "$GOC" mod graph
has "$T/out" "example.org/y example.com/acme/text@v0.1.0"
has "$T/out" "example.com/acme/text@v0.1.0 example.com/acme/geom@v1.0.0"
ok "goc mod why" "$GOC" mod why example.com/acme/geom
is "goc mod why" "$(tr '\n' ',' <"$T/out")" "# example.com/acme/geom,example.org/y,example.com/acme/text,example.com/acme/geom,"
fresh; rm goc.sum
ok "goc mod download" "$GOC" mod download -json
n=$((n + 1)); python3 -I -c 'import json,sys
t = open(sys.argv[1]).read(); d = json.JSONDecoder(); out = []
t = t[t.index("{\n"):]
while t.strip():
    o, i = d.raw_decode(t.lstrip()); out.append(o); t = t.lstrip()[i:]
assert [o["Path"].split("/")[2] for o in out] == ["big", "geom", "text"] and all(o["Sum"].startswith("h1:") and o["Dir"] and o["GocModSum"] for o in out), out' "$T/out" 2>>"$T/out" || bad "goc mod download -json"
has goc.sum "example.com/acme/geom v1.1.0 h1:"
cd "$T" && ok "goc mod download outside a module" "$GOC" mod download example.com/acme/geom@v1.1.0
printf 'package main\n\nimport "example.com/acme/absent"\n\nfunc main() {}\n' >"$T/app/y/main.goc"
cd "$T/app/y" || exit 1
no "tidy with an import nothing has" "no bare git repository" "$GOC" mod tidy
n=$((n + 1)); cmp -s goc.mod "$T/mod.1" || bad "a failed tidy changed goc.mod"
app r example.com/acme/local 'local.N()'
mkdir local; printf 'module example.com/acme/local\n\nrequire example.com/acme/geom v1.0.0\n' >local/goc.mod
printf 'package local\n\nimport "example.com/acme/geom"\n\nfunc N() string { return geom.Version() }\n' >local/local.goc
printf '\nreplace example.com/acme/local => ./local\n' >>goc.mod; cp goc.mod "$T/mod.r"
ok "tidy with a replaced module" "$GOC" mod tidy
n=$((n + 1)); cmp -s goc.mod "$T/mod.r" || { cp goc.mod "$T/out"; bad "tidy changed a goc.mod with a replace"; }
has goc.sum "example.com/acme/geom v1.0.0 h1:"
no "get of a replaced module" "is replaced by" "$GOC" get example.com/acme/local
no "goc mod other" "unknown command" "$GOC" mod other

# --- workspaces ---
rm -rf "$T/ws"; mkdir -p "$T/ws/a"; cd "$T/ws" || exit 1
cp "$T/app/t/main.goc" "$T/app/t/goc.mod" a/
printf 'use ./a\n' >goc.work
ok "a build in a workspace" "$GOC" build -O 0 -o "$T/a.out" a
has goc.work.sum "example.com/acme/text v0.1.0 h1:"
n=$((n + 1)); [ ! -e a/goc.sum ] || bad "a workspace build wrote the module's goc.sum"
flip goc.work.sum "text v0.1.0 h1:"
no "goc.work.sum with another hash" "hash mismatch" "$GOC" build -o "$T/a.out" a

# --- two processes at once ---
fresh
for i in 1 2 3 4; do
  app "c$i" example.com/acme/text 'text.Show()'
done
for i in 1 2 3 4; do (cd "$T/app/c$i" && "$GOC" get example.com/acme/text example.com/acme/geom@v1.1.0 >"$T/c$i.out" 2>&1; echo $? >"$T/c$i.rc") & done
# The same module at the same time.
app c5 example.com/acme/geom 'geom.Version()'
for i in 5 6; do
  p=geom; [ $i = 6 ] && p=bare
  (cd "$T/app/c5" && "$GOC" get "example.com/acme/$p" >"$T/c$i.out" 2>&1; echo $? >"$T/c$i.rc") &
done
wait
for i in 1 2 3 4 5 6; do n=$((n + 1)); [ "$(cat "$T/c$i.rc")" = 0 ] || { cp "$T/c$i.out" "$T/out"; bad "concurrent get $i"; }; done
has "$T/app/c5/goc.mod" "acme/geom v1.1.0"
has "$T/app/c5/goc.mod" "acme/bare v0.0.0-"
is "goc.sum after two at once" "$(wc -l <"$T/app/c5/goc.sum" | tr -d ' ')" 4
cd "$T/app/c4" && runs "text with geom v1.1.0" && ok "verify after concurrent gets" "$GOC" mod verify
is "nothing left in cache/tmp" "$(ls "$GOCMODCACHE/cache/tmp")" ""

# --- hostile input ---
app h example.com/acme/geom 'geom.Version()'
cp goc.mod "$T/mod.before"
no "a path with .." "invalid module path" "$GOC" get 'example.com/../../etc@latest'
no "a path with a hidden element" "starts with" "$GOC" get 'example.com/.ssh/x@latest'
no "a path element that is an option" "invalid module path" "$GOC" get 'example.com/--upload-pack=x/y@latest'
no "an option" "unknown flag" "$GOC" get '--upload-pack=touch /tmp/x'
no "a version that is an option" "invalid version or revision" "$GOC" get 'example.com/acme/geom@--upload-pack=x'
no "a version with .." "invalid version or revision" "$GOC" get 'example.com/acme/geom@v1/../../x'
no "a shell word" "invalid version or revision" "$GOC" get 'example.com/acme/geom@$(id)'
no "a ref expression" "invalid version or revision" "$GOC" get 'example.com/acme/geom@main^{tree}'
no "a file URL" "is a URL" "$GOC" get "file://$T/remote/acme/geom.git"
no "a URL with a password" "https://host.name/x" "$GOC" get 'https://me:hunter2@host.name/x'
hasnt "$T/out" hunter2
no "a path into the cache" "is not a host name" "$GOC" mod download 'cache/download/x.y@v1.0.0'
n=$((n + 1)); cmp -s goc.mod "$T/mod.before" || bad "hostile input changed goc.mod"
evil() { # NAME: a repository whose tree the caller makes, tagged v1.0.0
  repo "$1"; printf 'module example.com/acme/%s\n' "$1" >goc.mod; printf 'package %s\n' "$1" >"$1.goc"
}
evil elink; ln -s ../../../../etc/passwd passwd; commit one; git tag v1.0.0; push
evil eabs; ln -s /etc/passwd passwd; commit one; git tag v1.0.0; push
evil ecase; commit one
b=$(git hash-object -w ecase.goc)
printf '100644 blob %s\tREADME\n100644 blob %s\treadme\n100644 blob %s\tgoc.mod\n' "$b" "$b" "$(git hash-object -w goc.mod)" >"$T/tree"
git tag v1.0.0 "$(git commit-tree -m x "$(git mktree <"$T/tree")")"; push
evil edots; commit one
printf '100644 blob %s\tgoc.mod\n040000 tree %s\t..\n' "$(git hash-object -w goc.mod)" "$(printf '100644 blob %s\tx.goc\n' "$(git hash-object -w edots.goc)" | git mktree)" >"$T/tree"
git tag v1.0.0 "$(git commit-tree -m x "$(git mktree <"$T/tree")")"; push
evil echar; echo x >'a:b'; commit one; git tag v1.0.0; push
evil ename; printf 'module example.com/acme/other\n' >goc.mod; commit one; git tag v1.0.0; push
evil edep; printf 'require example.com/acme/../../x v1.0.0\n' >>goc.mod; commit one; git tag v1.0.0; push
evil ectrl; printf 'requ\033[31mire x v1\n' >>goc.mod; commit one; git tag v1.0.0; push
evil efile; printf 'require example.com/-x/y v1.0.0\n' >>goc.mod; commit one; git tag v1.0.0; push
cd "$T/app/h" || exit 1
no "a link that leads out" "leads out of the module" "$GOC" get example.com/acme/elink
no "an absolute link" "leads out of the module" "$GOC" get example.com/acme/eabs
no "names that differ in case" "case-insensitive file name collision" "$GOC" get example.com/acme/ecase
no "a directory named .." "\`..\` element" "$GOC" get example.com/acme/edots
no "a name with a colon" "is not allowed" "$GOC" get example.com/acme/echar
no "a module of another name" "declares its path as example.com/acme/other" "$GOC" get example.com/acme/ename
no "a goc.mod with an escape sequence" "has a control character" "$GOC" get example.com/acme/ectrl
no "a dependency's path with .." "usage: require path" "$GOC" get example.com/acme/edep
no "a dependency's path that is an option" "starts with" "$GOC" get example.com/acme/efile
n=$((n + 1)); cmp -s goc.mod "$T/mod.before" || bad "a hostile repository changed goc.mod"
is "nothing extracted" "$(ls -d "$GOCMODCACHE"/example.com/acme/e* 2>/dev/null)" ""
# Transports other than https and ssh stay off even by insteadOf, and
# passwords do not reach messages.
no "insteadOf to a program" "not allowed" env GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0="url.ext::touch $T/pwned .insteadOf" GIT_CONFIG_VALUE_0=https://github.com/ "$GOC" get github.com/a/b
no "insteadOf to a file" "not allowed" env GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0="url.file://$T/remote/.insteadOf" GIT_CONFIG_VALUE_0=https://github.com/ "$GOC" get github.com/acme/geom
no "insteadOf with a password" "github.com/a/b" env GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=url.https://me:hunter2@127.0.0.1:1/.insteadOf GIT_CONFIG_VALUE_0=https://github.com/ "$GOC" get github.com/a/b
hasnt "$T/out" hunter2
n=$((n + 1)); [ ! -e "$T/pwned" ] || bad "a program ran"

# --- goc lsp fetches nothing ---
app l example.com/acme/geom 'geom.Version()'
echo 'require example.com/acme/geom v1.1.0' >>goc.mod
ok "goc lsp session" env GOCMODCACHE="$T/cache3" python3 -I "$root/tests/lsp/nofetch.py" "$GOC" "$PWD"
has "$T/out" "example.com/acme/geom@v1.1.0 is not in the module cache"
n=$((n + 1)); { [ ! -e "$T/cache3" ] && [ ! -e goc.sum ]; } || bad "goc lsp wrote something"

# --- the goc line ---
rel=$("$GOC" version | sed 's/^goc \([0-9.]*\).*/\1/')
newer=${rel%.*}.$((${rel##*.} + 1))
app old example.com/acme/geom 'geom.Version()'
for v in "$rel" "${rel%.*}"; do
  printf 'module example.org/old\n\ngoc %s\n\nrequire example.com/acme/geom v1.0.0\n' "$v" >goc.mod
  ok "goc $v is enough" "$GOC" build -O 0 -o "$T/a.out" .
done
# A newer goc: only that is said, whatever else is wrong, and how to update.
printf 'newdirective x\ngoc %s\nmodule example.org/old\n' "$newer" >goc.mod
printf 'package main\nimport "nosuchpkg"\nfunc main() { nosuchpkg.F( }\n' >bad.goc
mkdir -p sub && printf 'package sub\n\nfunc F() int { return 1 }\n' >sub/sub.goc; printf 'package sub\n\nimport "testing"\n\nfunc TestF(t *testing.T) { F() }\n' >sub/sub_test.goc
cp goc.mod "$T/mod.1"
for c in "build ." "run ." "test ." "bench ." "test ./..." "vet ." "vet ./..." "audit ." "-check ." "get" "get example.com/acme/geom" "mod tidy" "mod graph" "mod download"; do
  # shellcheck disable=SC2086
  no "goc $c with a goc too old" "goc.mod:2: module example.org/old needs goc $newer or later, this is goc $rel" "$GOC" $c
  is "goc $c with a goc too old: lines" "$(wc -l <"$T/out" | tr -d ' ')" 2
done
n=$((n + 1)); cmp -s goc.mod "$T/mod.1" || bad "a refused command changed goc.mod"
# The way to update, for each way to install: the same goc at other places.
real=$GOC; while [ -L "$real" ]; do real=$(cd "$(dirname "$real")" && cd "$(dirname "$(readlink "$real")")" && pwd -P)/$(basename "$(readlink "$real")"); done
for at in Cellar/goc/1/libexec "checkout a" archive; do
  mkdir -p "$T/$at/bin" && cp "$real" "$T/$at/bin/goc"
done
mkdir -p "$T/checkout a/compiler" "$T/checkout a/scripts"
: >"$T/checkout a/compiler/modfile.goc"; : >"$T/checkout a/scripts/build_goc.sh"
ln -s "$T/Cellar/goc/1/libexec/bin/goc" "$T/linked"
no "update with Homebrew" "to update: brew update && brew upgrade goc" env GOC_ROOT="$root" "$T/linked" -check .
no "update a checkout" "to update: cd '$T/checkout a' && git pull && scripts/build_goc.sh" env GOC_ROOT="$root" "$T/checkout a/bin/goc" -check .
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) how="unpack the darwin-arm64 archive of https://github.com/qizhanchan/goc/releases/latest in place of $T/archive" ;;
  Linux-x86_64) how="unpack the linux-amd64 archive of https://github.com/qizhanchan/goc/releases/latest in place of $T/archive" ;;
  *) how="build the newest release of https://github.com/qizhanchan/goc" ;;
esac
no "update an archive" "to update: $how" env GOC_ROOT="$root" "$T/archive/bin/goc" -check .
# A dependency that needs a newer goc.
repo future
printf 'module example.com/acme/future\n\ngoc %s\n' "$newer" >goc.mod
printf 'package future\n\nfunc F() int { return 1 }\n' >f.goc
commit one; git tag v1.0.0; push
app dep example.com/acme/future 'future.F()'
printf 'module example.org/dep\n\ngoc %s\n\nrequire example.com/acme/future v1.0.0\n' "$rel" >goc.mod
no "a dependency needs a newer goc" "module example.com/acme/future needs goc $newer or later" "$GOC" build -o "$T/a.out" .
has "$T/out" "to update: "
# So does a goc.work, and alone.
mkdir -p "$T/ws" && cd "$T/ws" || exit 1
printf 'goc %s\n\nuse ./absent\n' "$newer" >goc.work
printf 'module example.org/ws\n' >goc.mod; printf 'package main\n\nfunc main() {}\n' >main.goc
no "a goc.work needs a newer goc" "goc.work:1: this goc.work needs goc $newer or later" "$GOC" build -o "$T/a.out" .
is "a goc.work needs a newer goc: lines" "$(wc -l <"$T/out" | tr -d ' ')" 2
cd "$T/app/dep" || exit 1
# The editor says it too.
"$root"/scripts/guard.sh python3 -I "$root/tests/lsp/nofetch.py" "$GOC" "$PWD" >"$T/lsp.out" 2>&1
has "$T/lsp.out" "module example.com/acme/future needs goc $newer or later"
# tidy adds the line, once, and leaves one that is there.
app line example.com/acme/geom 'geom.Version()'
printf 'module example.org/line // mine\n' >goc.mod
ok "tidy without a goc line" "$GOC" mod tidy
is "the goc line tidy adds" "$(sed -n 1,3p goc.mod | tr '\n' '|')" "module example.org/line // mine||goc $rel|"
ok "tidy again" "$GOC" mod tidy
is "one goc line" "$(grep -c '^goc ' goc.mod)" 1

# --- clean ---
mkdir -p "$T/precious/cache/download"; echo x >"$T/precious/file"
no "clean of another directory" "does not look like a module cache" env GOCMODCACHE="$T/precious" "$GOC" clean -modcache
echo x >"$GOCMODCACHE/notes"
no "clean of a cache with something else in it" "\"notes\" is in it" "$GOC" clean -modcache
rm "$GOCMODCACHE/notes"
n=$((n + 1)); { [ -f "$T/precious/file" ] && [ -d "$GOCMODCACHE/example.com" ]; } || bad "a refused clean removed something"
ok "goc clean -modcache" "$GOC" clean -modcache
n=$((n + 1)); [ ! -e "$GOCMODCACHE" ] || bad "clean left the cache"

# --- words that are not commands ---
mkdir -p "$T/words/dir" && cd "$T/words" || exit 1
printf 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("x") }\n' >dir/main.goc; cp dir/main.goc one.goc
ok "goc dir" "$GOC" dir; ok "goc file.goc" "$GOC" one.goc; ok "goc -check dir" "$GOC" -check dir
no "an unknown command" "unknown command \"biuld\"" "$GOC" biuld dir
no "a file that is not there" "none.goc: no such file" "$GOC" none.goc

if [ $fails = 0 ]; then
  echo "goc get, goc mod, goc clean ($n checks): ok"
else
  echo "goc get, goc mod, goc clean: FAILED ($fails of $n checks)"; exit 1
fi
