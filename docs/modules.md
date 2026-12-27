# Modules: `goc.mod` and `goc.work`

[中文](modules.zh.md)

A module is a directory tree with a `goc.mod` at its root. Versions, version
selection and workspaces follow Go; section 8 lists the differences. The
overview is `Spec0.5.3`; the implementation is `compiler/modfile.goc`
(versions), `modvcs.goc` (repositories), `modcache.goc` (the cache and
`goc.sum`) and `mod_cmd.goc` (the commands).

```bash
goc mod init example.com/app     # a goc.mod
goc get github.com/owner/repo    # require it, at its latest version
goc mod tidy                     # requirements as the imports need them
```

## 1. Syntax

One directive per line. `//` starts a comment. A word that has blanks or
parentheses goes in double quotes. `require`, `replace` and `use` can be
grouped: `require (`, one entry per line, `)`. A directive or form that is not
listed here is an error with its file and line. That holds in dependencies'
files too.

## 2. `goc.mod`

```
module example.com/app

goc 0.1.4

require (
	example.com/geom v1.2.0
	example.com/text/v2 v2.0.1-rc.1
)

replace example.com/geom => ../geom
```

| Directive | Meaning |
|---|---|
| `module path` | The module's path: the prefix of its packages' import paths. Required, once |
| `goc MAJOR.MINOR[.PATCH]` | The oldest goc that can build the module; `0.1` is `0.1.0`. Optional, once ([below](#the-goc-line)) |
| `require path version` | A module this one uses, at this version or a higher one |
| `replace path => dir` | Use the directory `dir` for that module, whatever version is required. `dir` starts with `./` or `../` (relative to this file) or is absolute. This is the only form: no versions, no other module's path |

<a id="the-goc-line"></a>**The `goc` line.** If the module, or any module it depends on, needs a newer
goc than the one that runs (`goc version`), every command that reads the file
stops and says so, with the command that updates goc: it depends on whether
goc came from Homebrew, from a release archive or from a checkout.

```
goc.mod:3: module example.com/app needs goc 0.2.0 or later, this is goc 0.1.4
	to update: brew update && brew upgrade goc
```

- Nothing else in that file is reported, since it may be what the newer goc
  understands, and nothing is compiled.
- `goc mod init` writes the version of the goc that runs. `goc mod tidy` adds
  the line where it is missing, and never changes one. Raise it when you start
  to use something newer.
- A compiler between releases, such as `0.1.4-dev`, counts as the release it
  leads to.
- goc 0.1.2 and older know only `MAJOR.MINOR` and call a line with a patch
  version invalid. So write `0.1.4` or higher.
- The line is a lower bound. Until 1.0 a newer goc may refuse older code.

**Versions** are semantic versions: `vMAJOR.MINOR.PATCH`, then optionally
`-PRERELEASE` and `+BUILD`. Pre-releases order as in semver 2.0.0:
`v1.0.0-rc.2` < `v1.0.0-rc.10` < `v1.0.0`. Go's pseudo-versions
(`v0.0.0-20261225120000-abcdef123456`) are pre-releases and order by time.
Build metadata has no precedence; it only breaks a tie.

**Major versions.** From v2 on, the module path ends in the major version:
`example.com/text/v2` has the versions `v2.x.y`. `example.com/text` has v0 and
v1. Different major versions are different modules, so one build can use both.

## 3. Which version is used

Minimal version selection: starting from the main module, every `goc.mod`
that a requirement leads to is read, and each module gets the highest version
any of them names. For a replaced module the `goc.mod` in the replacement
directory is read.

Only the main module's `replace` lines apply. Those of a dependency, replaced
or not, are ignored: they are for working on that module by itself.

An import path belongs to the module with the longest path that begins it.
For the same path, a main module comes before a `replace`, and a `replace`
before the cache.

## 4. The module cache

`$GOCMODCACHE`; else `$GOCCACHE/mod`; else `~/.cache/goc/mod` (next to
`build`, the build cache).

| In the cache | What |
|---|---|
| `<module>@<version>/` | A version's files, read-only |
| `cache/download/<module>/@v/<version>.mod` | Its `goc.mod`: all that version selection needs |
| `….zip`, `….ziphash` | Its files, and their hash (section 6) |
| `….info` | Version, time, repository and commit, as JSON |
| `cache/vcs/<sha256 of the URL>/` | A bare git clone, updated by `git fetch` |
| `cache/goc-modcache` | Marks the directory as a goc module cache |

A version is extracted beside its place and then renamed, under a lock of its
own (`flock`), so any number of goc processes can share the cache. A version
that is not selected has only its `.mod` there. One that is selected is
extracted when a package of it is imported.

A version's directory is
`<module>@<version>/`. Upper-case letters are written as `!` and the
lower-case letter, as in Go, so that the names stay distinct on
case-insensitive file systems: `example.com/Acme/kit` v1.0.0 is in
`example.com/!acme/kit@v1.0.0/`.

A directory `<module>@<version>/` that you put there yourself, without
anything in `cache/download`, is used as it is. A build compares it with
`goc.sum` if that has its hash, and does not add the hash.

It is an error when a required version is not in the cache and cannot be
fetched, when its `goc.mod` is missing or has errors, or when that file
declares another path.

## 5. Fetching

### 5.1 Where a module comes from

The repository follows from the path; there is no proxy, no checksum database
and no `?go-get=1` lookup. goc runs the `git` on `$PATH`.

| Path | Repository |
|---|---|
| `github.com/owner/repo[/dir]`, also `gitlab.com`, `bitbucket.org` | `https://<host>/owner/repo` |
| `host.name/any/repo.git[/dir]`: an element ends in `.git` | `https://host.name/any/repo.git` |

GitLab projects in nested groups need the second form. A module in `dir` has
the version tags `dir/v1.2.3`. The module `…/v2` is in the same place without
the `/v2`, or in a directory `v2`, with tags `v2.x.y`. Its `goc.mod` must
declare the path that was asked for.

**Private hosts.** goc handles no credentials: git's own configuration does
(credential helpers, `~/.netrc`, SSH keys). To use SSH for a host:
`git config --global url.ssh://git@host.name/.insteadOf https://host.name/`.
git may use only `https` and `ssh`, whatever `insteadOf` says. It never
prompts.

**For tests**, `GOCVCSMAP=example.com/=/abs/dir/` takes the modules below
`example.com/` from bare repositories in a local directory:
`example.com/a/b/sub` is in `/abs/dir/a/b.git` or `/abs/dir/a/b`. Separate
several with commas.

### 5.2 Versions

After `path@`, `goc get` and `goc mod download` take:

| Query | Version |
|---|---|
| `latest` | The highest release tag; without one the highest pre-release; without tags the head of the default branch |
| `v1.2.3` | That tag |
| `v1`, `v1.2` | The highest tag that starts so |
| a branch, another tag, a commit (7 or more hex digits) | The version tag on that commit, else its pseudo-version |
| `none` (`goc get` only) | Removes the requirement |

Pseudo-versions are Go's: `v0.0.0-<UTC time>-<12 hex digits>` without an
earlier version tag, `v1.2.4-0.<time>-<commit>` after the tag `v1.2.3`,
`v1.3.0-rc.1.0.<time>-<commit>` after `v1.3.0-rc.1`. When one is fetched, its
time, commit and earlier tag must be right. Only commits on a branch or a tag
are found.

### 5.3 Commands

| Command | What it does |
|---|---|
| `goc get path[@version]…` | Requires the module that has the package `path`, and fetches it. Without a version: the one in use, else `latest` |
| `goc get -u [path…]` | Raises the modules that `goc.mod` requires, or those named, to `latest`; never lowers one |
| `goc get` | Fetches what `goc.mod` requires |
| `goc mod init [path]` | Makes a `goc.mod`. Without a path, takes it from a directory `…/src/host.name/…` |
| `goc mod tidy` | Adds requirements for what the module's packages and tests import, drops unused ones, writes `goc.sum` anew |
| `goc mod download [-json] [path@version…]` | Fetches all modules selected, and adds their hashes to `goc.sum`; or the versions named, into the cache only |
| `goc mod verify` | Hashes the zips and directories in the cache again and compares with `ziphash` and `goc.sum`. Fetches nothing |
| `goc mod why path…` | The shortest chain of imports to a package, or to any package of a module |
| `goc mod graph` | Each requirement, one per line |
| `goc clean -modcache` | Removes the module cache; refuses a directory without the mark or with anything else in it |

`tidy` reads all `.goc` files whatever their build tags, except those with
`//goc:build ignore`, and skips `testdata`, `vendor`, nested modules and
directories that start with `.` or `_`. A module that is needed only
indirectly gets a line (`// indirect`) only if the version selected would
change without it. A replaced module keeps its line if it is used, and gets
none if it has none.

`goc get` and `goc mod tidy` keep the comments and blocks of `goc.mod`, write
it in one step, and change nothing when they fail. They ignore `goc.work`.

### 5.4 Builds

`goc build`, `run`, `test`, `bench`, `vet`, `audit`, `debug` and `-check`
fetch the versions `goc.mod` leads to when they are missing, and add new
hashes to `goc.sum`. They never change `goc.mod`.

With `GOCMOD=readonly` they use only what is in the cache, do not write
`goc.sum`, and fail if it lacks a hash. Use it in CI after
`goc mod download`. `goc get` and `goc mod tidy` refuse to run with it.

`goc lsp` never fetches or writes; it reports what is missing.

### 5.5 What a version contains

The files of the module's directory at that commit, but not:

- directories with their own `goc.mod`, and `vendor` directories;
- symbolic links and submodules. A link that leads out of the module is an
  error.

A module in a directory without a `LICENSE` gets the repository's. Errors are:
a file name with characters Go does not allow, names that differ only in
case, more than 500 MB, more than 100000 files, and a `goc.mod` or `LICENSE`
over 16 MB.

## 6. `goc.sum`

Two lines for a module version, one for its files and one for its `goc.mod`:

```
example.com/geom v1.2.0 h1:YQYU6RbMJwmC78BQz7SAtbRidJ96GwUA0NDgf/wI86M=
example.com/geom v1.2.0/goc.mod h1:365DkDEeB6d9ogTzzK1d9LW4n7dPkaAYqm456QN9cGs=
```

The hash is Go's `h1:`: the SHA-256, in base64, of one line
`<SHA-256 in hex>  <module>@<version>/<file>` per file, sorted. For the second
line the only file is `goc.mod`. Versions that are not selected, or from which
nothing is imported, have only the second line. Commit `goc.sum`.

A hash seen for the first time is trusted and recorded, by builds too.
From then on, code with another hash is an error that names both, and nothing
is overwritten. The hash of a `.mod` and the recorded hash of a zip are
compared in every build. A zip is hashed again when it is extracted.
Extracted files are hashed only by `goc mod verify`.

In a workspace, the `goc.sum` files of its modules are read, and new hashes go
to `goc.work.sum` beside `goc.work`.

## 7. Workspaces: `goc.work`

A workspace builds several modules together from their directories, without
`replace` lines in each of them:

```
goc 0.1.4

use (
	.
	./open-pkg/snappy
	./open-pkg/parquet
)

replace example.com/geom => ../geom
```

| Directive | Meaning |
|---|---|
| `goc MAJOR.MINOR[.PATCH]` | As in `goc.mod` |
| `use dir` | The module in `dir`, relative to this file. It must have a `goc.mod`. A directory or a module path listed twice is an error |
| `replace path => dir` | As in `goc.mod` |

**Which file.** The nearest `goc.work` in the directory of the package's
`goc.mod` or above it. `GOCWORK=off` uses none. `GOCWORK=/path/goc.work` (an
absolute path) selects one.

**Meaning.**

- Every module in a `use` is a main module: imports of its packages come from
  its directory, whatever version is required and whether or not a `require`
  names it.
- The requirements of all of them take part in version selection.
- `replace` lines in `goc.work` come first, then those of the used modules. If
  two modules replace a path by different directories, that is an error unless
  `goc.work` replaces it. In a used module's `goc.mod`, a `replace` of another
  used module has no effect. In `goc.work` it is an error.
- A package in a module that the file does not list cannot be built. Add a
  `use`, or set `GOCWORK=off`.

`goc build`, `run`, `test`, `vet`, `audit`, `debug`, `-check` and `lsp`
resolve modules the same way.

A module should build without the workspace too once it is published: keep the
`require` lines. `GOCWORK=off goc build` checks that.

## 8. Differences from Go

| Go | goc |
|---|---|
| Unknown directives in a dependency's `go.mod` are ignored | An error |
| `exclude`, `retract`, `toolchain`, `tool`, `godebug` | Not supported: errors |
| `replace` with versions or by another module | Not supported: an error |
| A `replace` without a `require` is not enough to import the module | It is enough, and the directory's requirements count |
| `go.mod` can be missing from a module version | An error |
| `+incompatible` versions; `gopkg.in/x.v2` paths | No special cases: v2 and up need `/vN` |
| Conflicting `replace` lines for a module of the workspace are an error | They have no effect, so there is no conflict |
| A directory outside any module cannot be built in a workspace | It can; its imports come from the workspace |
| Module proxies, the checksum database, `?go-get=1`, `GOPRIVATE`, `GOINSECURE`; Mercurial and others | Not supported: git, from the repository the path names |
| `-mod=readonly` is the default: a build does not add to `go.sum` | It does, unless `GOCMOD=readonly`. There is no `-mod` flag and no vendoring |
| `go get path@v` lowers or removes other modules that need a higher version | An error that names the module that needs it |
| `go get -u` also raises what the dependencies require | Only what `goc.mod` requires |
| Every module needed is listed, with `// indirect` | Only if its version would be another without the line: `goc.mod` files of all dependencies are always read |
| `go get` and `go mod download` in a workspace use it | `goc get` does not; `download`, `verify`, `why` and `graph` do |
| `@upgrade`, `@patch`, `@<v1.2.3` | Not supported |
| A symbolic link in a module is left out | So it is, but one that leads out of the module is an error |
| `go mod edit`, `vendor` | Not supported |
| A package directory with its own `go.mod` is not part of the module around it | Not checked: without a `use`, `replace` or `require` for the nested module, the import resolves inside the outer one |
