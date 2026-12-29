// Command stdcov measures how much of Go's standard library API the goc
// standard library (std/) provides, and how much of it the comparison tests
// exercise.
//
// The denominator is every exported API in $GOROOT/api/go1*.txt, less the
// packages that belong to Go's own implementation: syscall, unsafe,
// runtime/..., go/... (the Go toolchain), debug/... (binary formats),
// plugin, reflect (goc reflects at compile time) and testing/... helpers; and
// encoding/json/v2, of which goc's encoding/json has what it needs.
// An API is one function, method, type, struct field, interface method,
// constant or variable, named as Go names it.
//
// Sources are read as tokens (go/scanner: goc's lexical syntax is Go's
// plus a few operators the scanner reports as ILLEGAL and we skip), so
// comments and string literals never count as declarations or uses.
//
// Implemented: std/<import path>/*.goc (not tests) declares the name at
// package level (a method on the same type name, a field of the same
// struct). A function or method whose body is a stub (only a panic, or a
// "not implemented"/"not supported" error) is counted as declared but not
// implemented (column "stubs").
//
// Tested: a test file (std/**/*_test.goc, or tests/stdlib/**/*.goc) uses it,
// resolved per file and per imported package:
//   - pkg.Name for package-level names, with pkg the import's name or alias
//     (unqualified Name in an internal test of the package itself);
//   - T.M / T.F for methods and fields only when the file uses .M / .F and
//     reaches T: names pkg.T, or calls a function or method of the package
//     whose result is T (followed to a fixed point within the file).
//
// A statement `_ = expr` or `var _ = expr` uses nothing: touching a name to
// keep an import is not a test of it.
//
//	(in tools/stdcov; -root names the repository)
//	go run . -root ../..                    summary and per-package table
//	go run . -root ../.. -missing strings   APIs of strings not yet implemented
//	go run . -root ../.. -stubs net/http    APIs of net/http that are stubs
//	go run . -root ../.. -md ../../docs/STDCOV.md  also write the report as Markdown
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

var excluded = regexp.MustCompile(`^(syscall|unsafe|runtime|plugin|reflect)(/|$)|^(go|debug|testing)/|^encoding/json/v2$`)

type api struct {
	pkg, kind, name string // kind: func method type field imethod const var
}

func (a api) key() string { return a.kind + " " + a.name }

var (
	apiLine  = regexp.MustCompile(`^pkg ([^ ,]+)(?: \([^)]*\))?, (.*)$`)
	reFunc   = regexp.MustCompile(`^func (\w+)`)
	reMethod = regexp.MustCompile(`^method \((?:\w+ )?\*?(\w+)(?:\[[^\]]*\])?\) (\w+)`)
	reField  = regexp.MustCompile(`^type (\w+)(?:\[[^\]]*\])? struct, (?:embedded )?\*?([\w.]+)`)
	reIMeth  = regexp.MustCompile(`^type (\w+)(?:\[[^\]]*\])? interface, (\w+)`)
	reType   = regexp.MustCompile(`^type (\w+)`)
	reConst  = regexp.MustCompile(`^const (\w+)`)
	reVar    = regexp.MustCompile(`^var (\w+)`)
)

func goAPIs() map[string]map[string]api {
	files, _ := filepath.Glob(filepath.Join(runtime.GOROOT(), "api", "go1*.txt"))
	out := map[string]map[string]api{}
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			m := apiLine.FindStringSubmatch(sc.Text())
			if m == nil || excluded.MatchString(m[1]) {
				continue
			}
			pkg, rest := m[1], m[2]
			var a api
			switch {
			case reFunc.MatchString(rest):
				a = api{pkg, "func", reFunc.FindStringSubmatch(rest)[1]}
			case reMethod.MatchString(rest):
				s := reMethod.FindStringSubmatch(rest)
				a = api{pkg, "method", s[1] + "." + s[2]}
			case reField.MatchString(rest):
				s := reField.FindStringSubmatch(rest)
				parts := strings.Split(s[2], ".")
				a = api{pkg, "field", s[1] + "." + parts[len(parts)-1]}
			case reIMeth.MatchString(rest):
				s := reIMeth.FindStringSubmatch(rest)
				a = api{pkg, "imethod", s[1] + "." + s[2]}
			case reType.MatchString(rest):
				a = api{pkg, "type", reType.FindStringSubmatch(rest)[1]}
			case reConst.MatchString(rest):
				a = api{pkg, "const", reConst.FindStringSubmatch(rest)[1]}
			case reVar.MatchString(rest):
				a = api{pkg, "var", reVar.FindStringSubmatch(rest)[1]}
			default:
				continue
			}
			if out[pkg] == nil {
				out[pkg] = map[string]api{}
			}
			out[pkg][a.key()] = a
		}
		fh.Close()
	}
	return out
}

// ---- tokens ---------------------------------------------------------------

type tok struct {
	t   token.Token
	lit string
	doc string // the comments just before this token
}

// lex returns the tokens of a goc source, without comments. Characters
// Go has no token for (@, ?) come back as ILLEGAL and are kept as such.
func lex(src []byte) []tok {
	fs := token.NewFileSet()
	f := fs.AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(f, src, func(token.Position, string) {}, scanner.ScanComments)
	var out []tok
	doc := ""
	for {
		_, t, lit := s.Scan()
		if t == token.EOF {
			break
		}
		if t == token.COMMENT {
			doc += lit + "\n"
			continue
		}
		if t == token.SEMICOLON && lit == "\n" {
			// An automatic semicolon keeps the comments for the next line.
			out = append(out, tok{t, lit, ""})
			continue
		}
		out = append(out, tok{t, lit, doc})
		doc = ""
	}
	return out
}

func isExported(name string) bool { return name != "" && name[0] >= 'A' && name[0] <= 'Z' }

// matching returns the index of the token closing the bracket at ts[i].
func matching(ts []tok, i int) int {
	open, cls := ts[i].t, token.RBRACE
	switch open {
	case token.LPAREN:
		cls = token.RPAREN
	case token.LBRACK:
		cls = token.RBRACK
	}
	depth := 0
	for j := i; j < len(ts); j++ {
		switch ts[j].t {
		case open:
			depth++
		case cls:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return len(ts) - 1
}

// ---- declarations ---------------------------------------------------------

type pkgDecls struct {
	have    map[string]bool     // api keys declared (stubs included)
	stub    map[string]bool     // api keys whose body is a stub
	results map[string][]string // "func F" / "method T.M" -> result type names
	bodies  map[string][]tok    // function bodies, judged once stubVars is known
	// Package-level variables holding a "not supported" error: a short body
	// that returns one is a stub too.
	stubVars map[string]bool
}

// typeStubDoc: a whole type documented as not implemented (narrower: a
// type documented "X is not supported" may still work for the rest).
var typeStubDoc = regexp.MustCompile(`(?i)goc: [^.;)]*\bnot (yet )?implemented|\(not implemented\)`)

// stubDoc: a declaration documented as not implemented in goc.
var stubDoc = regexp.MustCompile(`(?i)\b(is|are) not (yet )?(supported|implemented)|goc: not (yet )?(supported|implemented)|\(not implemented\)`)

var stubText = regexp.MustCompile(`(?i)not (yet )?(implemented|supported)|unsupported|unimplemented`)

// isStub reports whether a function body (the tokens between its braces)
// does nothing but panic or return a "not implemented/supported" error.
func isStub(body []tok, stubVars map[string]bool) bool {
	if len(body) == 0 {
		return false
	}
	if len(body) <= 40 {
		for _, t := range body {
			if t.t == token.IDENT && stubVars[t.lit] {
				return true
			}
		}
	}
	// Only `panic(...)`.
	if body[0].t == token.IDENT && body[0].lit == "panic" && len(body) > 1 && body[1].t == token.LPAREN {
		end := matching(body, 1)
		rest := body[end+1:]
		if len(rest) == 0 || (len(rest) == 1 && rest[0].t == token.SEMICOLON) {
			return true
		}
	}
	// A short body that returns or panics with a not-implemented message.
	if len(body) <= 40 {
		for _, t := range body {
			if t.t == token.STRING && stubText.MatchString(t.lit) {
				return true
			}
		}
	}
	return false
}

// typeNames gives the exported-or-not type identifiers in a type expression
// list (a result list): `(*Reader, error)` -> [Reader error].
func typeNames(ts []tok) []string {
	var out []string
	for i, t := range ts {
		if t.t != token.IDENT {
			continue
		}
		// pkg.T names T of another package: skip both.
		if i+1 < len(ts) && ts[i+1].t == token.PERIOD {
			continue
		}
		if i > 0 && ts[i-1].t == token.PERIOD {
			continue
		}
		out = append(out, t.lit)
	}
	return out
}

// recvType is the base type name of a receiver list `(x *const T[K])`.
func recvType(ts []tok) string {
	name := ""
	for i := 0; i < len(ts); i++ {
		if ts[i].t == token.LBRACK {
			i = matching(ts, i)
			continue
		}
		if ts[i].t == token.IDENT && ts[i].lit != "const" && ts[i].lit != "var" {
			name = ts[i].lit
		}
	}
	return name
}

func gocDecls(root, pkg string) pkgDecls {
	d := pkgDecls{map[string]bool{}, map[string]bool{}, map[string][]string{}, map[string][]tok{}, map[string]bool{}}
	embeds := map[string][]string{} // interface -> interfaces it embeds
	files, _ := filepath.Glob(filepath.Join(root, "std", pkg, "*.goc"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.goc") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		ts := lex(src)
		for i := 0; i < len(ts); i++ {
			t := ts[i]
			switch {
			case t.t == token.FUNC:
				i = d.funcDecl(ts, i)
			case t.t == token.TYPE:
				i = d.typeDecl(ts, i, embeds)
			case t.t == token.CONST || t.t == token.VAR:
				i = d.valueDecl(ts, i)
			case t.t == token.LBRACE || t.t == token.LPAREN || t.t == token.LBRACK:
				i = matching(ts, i)
			}
		}
	}
	for k, body := range d.bodies {
		if isStub(body, d.stubVars) {
			d.stub[k] = true
		}
	}
	// A Go interface that goc implements as a concrete type of the same
	// name (net.Conn, net.Listener) has its methods as that type's methods.
	for k := range d.have {
		if strings.HasPrefix(k, "method ") {
			ik := "imethod " + k[len("method "):]
			d.have[ik] = true
			if d.stub[k] {
				d.stub[ik] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for iface, embs := range embeds {
			for _, e := range embs {
				for k := range d.have {
					if strings.HasPrefix(k, "imethod "+e+".") {
						nk := "imethod " + iface + "." + k[len("imethod "+e+"."):]
						if !d.have[nk] {
							d.have[nk] = true
							changed = true
						}
					}
				}
			}
		}
	}
	return d
}

// funcDecl reads `func [recv] Name[T] (params) results {body}` at ts[i];
// returns the index of its last token.
func (d *pkgDecls) funcDecl(ts []tok, i int) int {
	j := i + 1
	recv := ""
	if j < len(ts) && ts[j].t == token.LPAREN {
		end := matching(ts, j)
		recv = recvType(ts[j+1 : end])
		j = end + 1
	}
	if j >= len(ts) || ts[j].t != token.IDENT {
		return j
	}
	name := ts[j].lit
	j++
	if j < len(ts) && ts[j].t == token.LBRACK {
		j = matching(ts, j) + 1
	}
	if j < len(ts) && ts[j].t == token.LPAREN {
		j = matching(ts, j) + 1
	}
	rstart := j
	// Results run to the body's `{` or the end of the declaration.
	for j < len(ts) && ts[j].t != token.LBRACE && ts[j].t != token.SEMICOLON {
		if ts[j].t == token.LPAREN || ts[j].t == token.LBRACK {
			j = matching(ts, j)
		}
		j++
	}
	results := typeNames(ts[rstart:j])
	key := "func " + name
	if recv != "" {
		key = "method " + recv + "." + name
	}
	d.have[key] = true
	d.results[key] = results
	if stubDoc.MatchString(ts[i].doc) {
		d.stub[key] = true
	}
	if j < len(ts) && ts[j].t == token.LBRACE {
		end := matching(ts, j)
		d.bodies[key] = ts[j+1 : end]
		return end
	}
	return j
}

func (d *pkgDecls) typeDecl(ts []tok, i int, embeds map[string][]string) int {
	j := i + 1
	if j < len(ts) && ts[j].t == token.LPAREN {
		end := matching(ts, j)
		for k := j + 1; k < end; k++ {
			if ts[k].t == token.IDENT {
				k = d.typeSpec(ts, k, embeds, ts[k].doc)
			}
		}
		return end
	}
	return d.typeSpec(ts, j, embeds, ts[i].doc)
}

// typeSpec reads `Name[T] [=] type` at ts[j]; returns its last index.
// A type documented as not implemented (HTTP2Config) is a stub, and so
// are its fields.
func (d *pkgDecls) typeSpec(ts []tok, j int, embeds map[string][]string, doc string) int {
	if j >= len(ts) || ts[j].t != token.IDENT {
		return j
	}
	name := ts[j].lit
	d.have["type "+name] = true
	stubbed := typeStubDoc.MatchString(doc)
	if stubbed {
		d.stub["type "+name] = true
	}
	j++
	if j < len(ts) && ts[j].t == token.LBRACK {
		j = matching(ts, j) + 1
	}
	if j < len(ts) && ts[j].t == token.ASSIGN {
		j++
	}
	for j < len(ts) && ts[j].t != token.SEMICOLON {
		switch ts[j].t {
		case token.STRUCT, token.INTERFACE:
			isStruct := ts[j].t == token.STRUCT
			if j+1 < len(ts) && ts[j+1].t == token.LBRACE {
				end := matching(ts, j+1)
				d.members(name, isStruct, ts[j+2:end], embeds, stubbed)
				j = end
			}
		case token.LPAREN, token.LBRACK, token.LBRACE:
			j = matching(ts, j)
		}
		j++
	}
	return j
}

// members records a struct's fields or an interface's methods; each member
// is one line (statement) of the body.
func (d *pkgDecls) members(typ string, isStruct bool, body []tok, embeds map[string][]string, stubbed bool) {
	start := 0
	for k := 0; k <= len(body); k++ {
		if k < len(body) && body[k].t != token.SEMICOLON {
			if body[k].t == token.LPAREN || body[k].t == token.LBRACE || body[k].t == token.LBRACK {
				k = matching(body, k)
			}
			continue
		}
		line := body[start:k]
		start = k + 1
		if len(line) == 0 {
			continue
		}
		if isStruct {
			// Names before the type: `A, B int`; or an embedded `*pkg.T`.
			var names []string
			n := 0
			for n < len(line) && line[n].t == token.IDENT {
				names = append(names, line[n].lit)
				n++
				if n < len(line) && line[n].t == token.COMMA {
					n++
					continue
				}
				break
			}
			if n >= len(line) || line[n].t == token.PERIOD || line[n].t == token.STRING {
				// Embedded: the last identifier is the field name.
				id := ""
				for _, t := range line {
					if t.t == token.IDENT {
						id = t.lit
					}
					if t.t == token.STRING {
						break
					}
				}
				names = []string{id}
			}
			for _, nm := range names {
				if nm != "" {
					d.have["field "+typ+"."+nm] = true
					if stubbed || stubDoc.MatchString(line[0].doc) {
						d.stub["field "+typ+"."+nm] = true
					}
				}
			}
			continue
		}
		// goc marks a method that needs a mutable receiver `*Read(...)`.
		if line[0].t == token.MUL {
			line = line[1:]
			if len(line) == 0 {
				continue
			}
		}
		if line[0].t == token.IDENT && len(line) > 1 && line[1].t == token.LPAREN {
			d.have["imethod "+typ+"."+line[0].lit] = true
			continue
		}
		id := ""
		for _, t := range line {
			if t.t == token.IDENT {
				id = t.lit
			}
		}
		if id != "" {
			embeds[typ] = append(embeds[typ], id)
		}
	}
}

func (d *pkgDecls) valueDecl(ts []tok, i int) int {
	j := i + 1
	specNames := func(k int) {
		var names []string
		for k < len(ts) && ts[k].t == token.IDENT {
			names = append(names, ts[k].lit)
			d.have["const "+ts[k].lit], d.have["var "+ts[k].lit] = true, true
			k++
			if k < len(ts) && ts[k].t == token.COMMA {
				k++
				continue
			}
			break
		}
		// `errX = errors.New("... not supported")` on this line.
		for ; k < len(ts) && ts[k].t != token.SEMICOLON; k++ {
			if ts[k].t == token.STRING && stubText.MatchString(ts[k].lit) {
				for _, n := range names {
					d.stubVars[n] = true
				}
			}
		}
	}
	if j < len(ts) && ts[j].t == token.LPAREN {
		end := matching(ts, j)
		lineStart := true
		for k := j + 1; k < end; k++ {
			switch ts[k].t {
			case token.SEMICOLON:
				lineStart = true
				continue
			case token.LPAREN, token.LBRACE, token.LBRACK:
				k = matching(ts, k)
			}
			if lineStart {
				specNames(k)
			}
			lineStart = false
		}
		return end
	}
	specNames(j)
	// Skip the rest of the spec (a func literal value has braces).
	for j < len(ts) && ts[j].t != token.SEMICOLON {
		if ts[j].t == token.LPAREN || ts[j].t == token.LBRACE || ts[j].t == token.LBRACK {
			j = matching(ts, j)
		}
		j++
	}
	return j
}

// ---- uses ---------------------------------------------------------------------

// fileUses is what one test file uses of each package it imports.
type fileUses struct {
	quals map[string]map[string]bool // import path -> package-level names
	sels  map[string]bool            // .Name selectors anywhere in the file
}

func readImports(ts []tok) (map[string]string, int) {
	imps := map[string]string{} // local name -> import path
	i := 0
	add := func(k int) int {
		alias := ""
		if ts[k].t == token.IDENT || ts[k].t == token.PERIOD {
			alias = ts[k].lit
			k++
		}
		if k < len(ts) && ts[k].t == token.STRING {
			p, err := strconv.Unquote(ts[k].lit)
			if err == nil {
				if alias == "" {
					alias = p[strings.LastIndex(p, "/")+1:]
				}
				imps[alias] = p
			}
		}
		return k
	}
	for i < len(ts) {
		if ts[i].t == token.PACKAGE || ts[i].t == token.SEMICOLON {
			i++
			continue
		}
		if ts[i].t == token.IDENT && i > 0 && ts[i-1].t == token.PACKAGE {
			i++
			continue
		}
		if ts[i].t != token.IMPORT {
			break
		}
		i++
		if i < len(ts) && ts[i].t == token.LPAREN {
			end := matching(ts, i)
			for k := i + 1; k < end; k++ {
				if ts[k].t == token.SEMICOLON {
					continue
				}
				k = add(k)
			}
			i = end + 1
		} else if i < len(ts) {
			i = add(i) + 1
		}
	}
	return imps, i
}

func scanUses(ts []tok, imps map[string]string, self string) fileUses {
	u := fileUses{quals: map[string]map[string]bool{}, sels: map[string]bool{}}
	note := func(path, name string) {
		if u.quals[path] == nil {
			u.quals[path] = map[string]bool{}
		}
		u.quals[path][name] = true
	}
	// Statements `_ = expr` and `var _ = expr` are skipped whole.
	skip := false
	stmtStart := true
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		if t.t == token.SEMICOLON || t.t == token.LBRACE || t.t == token.RBRACE {
			stmtStart = true
			skip = false
			continue
		}
		if stmtStart {
			stmtStart = false
			k := i
			if ts[k].t == token.VAR {
				k++
			}
			if k+1 < len(ts) && ts[k].t == token.IDENT && ts[k].lit == "_" &&
				(ts[k+1].t == token.ASSIGN || ts[k+1].t == token.DEFINE) {
				skip = true
			}
		}
		if skip || t.t != token.IDENT {
			continue
		}
		if i > 0 && ts[i-1].t == token.PERIOD {
			if isExported(t.lit) {
				u.sels[t.lit] = true
			}
			continue
		}
		if path, ok := imps[t.lit]; ok && i+2 < len(ts) && ts[i+1].t == token.PERIOD && ts[i+2].t == token.IDENT {
			note(path, ts[i+2].lit)
			i += 2
			// pkg.Name.Sel: the selector after a package name counts too.
			continue
		}
		if self != "" && isExported(t.lit) {
			note(self, t.lit)
		}
	}
	return u
}

// testedKeys gives the api keys of package `path` (declarations d) that one
// file's uses test.
func testedKeys(path string, d pkgDecls, u fileUses, out map[string]bool) {
	q := u.quals[path]
	if q == nil {
		return
	}
	reached := map[string]bool{}
	for name := range q {
		out["func "+name] = true
		out["type "+name] = true
		out["const "+name] = true
		out["var "+name] = true
		if d.have["type "+name] {
			reached[name] = true
		}
		for _, r := range d.results["func "+name] {
			reached[r] = true
		}
	}
	// Methods of reached types that the file calls reach their results.
	for changed := true; changed; {
		changed = false
		for typ := range reached {
			for sel := range u.sels {
				for _, r := range d.results["method "+typ+"."+sel] {
					if !reached[r] {
						reached[r] = true
						changed = true
					}
				}
			}
		}
	}
	for typ := range reached {
		for sel := range u.sels {
			out["method "+typ+"."+sel] = true
			out["field "+typ+"."+sel] = true
			out["imethod "+typ+"."+sel] = true
		}
	}
}

type testFile struct {
	imps map[string]string
	uses fileUses
}

func testFiles(root string) []testFile {
	var out []testFile
	walk := func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".goc") {
			return nil
		}
		inStd := strings.Contains(p, string(filepath.Separator)+"std"+string(filepath.Separator))
		if inStd && !strings.HasSuffix(p, "_test.goc") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		ts := lex(src)
		imps, _ := readImports(ts)
		self := ""
		if inStd && len(ts) > 1 && ts[0].t == token.PACKAGE && !strings.HasSuffix(ts[1].lit, "_test") {
			// An internal test: unqualified names are the package's own.
			rel, _ := filepath.Rel(filepath.Join(root, "std"), filepath.Dir(p))
			self = filepath.ToSlash(rel)
		}
		out = append(out, testFile{imps, scanUses(ts, imps, self)})
		return nil
	}
	filepath.Walk(filepath.Join(root, "std"), walk)
	filepath.Walk(filepath.Join(root, "tests", "stdlib"), walk)
	return out
}

type row struct {
	pkg                        string
	total, impl, tested, stubs int
}

func main() {
	missing := flag.String("missing", "", "list the APIs of this package not yet implemented")
	stubs := flag.String("stubs", "", "list the APIs of this package that are stubs")
	md := flag.String("md", "", "write the report as Markdown to this file")
	root := flag.String("root", ".", "repository root")
	flag.Parse()

	goA := goAPIs()
	files := testFiles(*root)
	var rows []row
	var tot row
	for pkg, apis := range goA {
		d := gocDecls(*root, pkg)
		tested := map[string]bool{}
		for _, f := range files {
			testedKeys(pkg, d, f.uses, tested)
		}
		r := row{pkg: pkg, total: len(apis)}
		var miss, stubbed []string
		for k := range apis {
			switch {
			case !d.have[k]:
				miss = append(miss, k)
			case d.stub[k]:
				r.stubs++
				stubbed = append(stubbed, k)
			default:
				r.impl++
				if tested[k] {
					r.tested++
				}
			}
		}
		if pkg == *missing || pkg == *stubs {
			list := miss
			if pkg == *stubs {
				list = stubbed
			}
			sort.Strings(list)
			for _, m := range list {
				fmt.Println(m)
			}
			return
		}
		rows = append(rows, r)
		tot.total += r.total
		tot.impl += r.impl
		tot.tested += r.tested
		tot.stubs += r.stubs
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].total != rows[j].total {
			return rows[i].total > rows[j].total
		}
		return rows[i].pkg < rows[j].pkg
	})
	pct := func(a, b int) float64 { return 100 * float64(a) / float64(b) }
	var b strings.Builder
	fmt.Fprintf(&b, "Go std API in scope: %d in %d packages\n", tot.total, len(rows))
	fmt.Fprintf(&b, "implemented: %d (%.1f%%)   tested: %d (%.1f%%)   stubs: %d\n\n", tot.impl, pct(tot.impl, tot.total), tot.tested, pct(tot.tested, tot.total), tot.stubs)
	fmt.Fprintf(&b, "| package | APIs | implemented | tested | stubs |\n|---|---:|---:|---:|---:|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %d | %d (%.0f%%) | %d (%.0f%%) | %d |\n", r.pkg, r.total, r.impl, pct(r.impl, r.total), r.tested, pct(r.tested, r.total), r.stubs)
	}
	fmt.Print(b.String())
	if *md != "" {
		head := "# goc std coverage of Go's standard library\n\n" +
			"Generated by `go run . -root ../.. -md ../../docs/STDCOV.md` in tools/stdcov; " +
			"see tools/stdcov/main.go for what is counted. Sources are read as tokens, so comments and " +
			"strings never count; a use is resolved per test file and per imported package; a method or " +
			"field counts as tested only where its type is reached; `_ = x` uses nothing; stubs (a body " +
			"that only panics or returns a \"not implemented/supported\" error) are not implemented.\n\n"
		os.WriteFile(*md, []byte(head+b.String()), 0o644)
	}
}
