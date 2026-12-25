# Modules: `goc.mod` and `goc.work`

[中文](modules.zh.md)

A module is a directory tree with a `goc.mod` at its root. Versions, version
selection and workspaces follow Go; section 6 lists the differences. The
overview is `Spec0.5.3`; the implementation is `compiler/modfile.goc`.

There is no command that downloads modules yet: a required module comes from
the module cache, a `replace` or a workspace.

## 1. Syntax

One directive per line. `//` starts a comment. A word that has blanks or
parentheses goes in double quotes. `require`, `replace` and `use` can be
grouped: `require (`, one entry per line, `)`. A directive or form that is not
listed here is an error with its file and line. That holds in dependencies'
files too.

## 2. `goc.mod`

```
module example.com/app

goc 0.1

require (
	example.com/geom v1.2.0
	example.com/text/v2 v2.0.1-rc.1
)

replace example.com/geom => ../geom
```

| Directive | Meaning |
|---|---|
| `module path` | The module's path: the prefix of its packages' import paths. Required, once |
| `goc MAJOR.MINOR` | The language version the module needs. Optional, once. An error if it is newer than the compiler (`goc version`) |
| `require path version` | A module this one uses, at this version or a higher one |
| `replace path => dir` | Use the directory `dir` for that module, whatever version is required. `dir` starts with `./` or `../` (relative to this file) or is absolute. This is the only form: no versions, no other module's path |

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
`build`, the build cache). A version is the directory
`<module>@<version>/`. Upper-case letters are written as `!` and the
lower-case letter, as in Go, so that the names stay distinct on
case-insensitive file systems: `example.com/Acme/kit` v1.0.0 is in
`example.com/!acme/kit@v1.0.0/`.

It is an error when a required version is not in the cache, when its
`goc.mod` is missing or has errors, or when that file declares another path.

## 5. Workspaces: `goc.work`

A workspace builds several modules together from their directories, without
`replace` lines in each of them:

```
goc 0.1

use (
	.
	./open-pkg/snappy
	./open-pkg/parquet
)

replace example.com/geom => ../geom
```

| Directive | Meaning |
|---|---|
| `goc MAJOR.MINOR` | As in `goc.mod` |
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

## 6. Differences from Go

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
| A package directory with its own `go.mod` is not part of the module around it | Not checked: without a `use`, `replace` or `require` for the nested module, the import resolves inside the outer one |
