package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// endpoint is one api.*.go file of upstream.
type endpoint struct {
	name      string // Search, IndicesCreate
	namespace string // "" for the global APIs, else the API field: Indices, Cat
	method    string // name of the method on API or on the namespace
	doc       []string
	fields    []field // without Header, ctx, Instrument and the four common ones
	do        []string
	hasBody   bool
	file      string
}

type field struct {
	name, goType, gocType, doc string
}

type source struct {
	fset      *token.FileSet
	endpoints map[string]*endpoint
}

// parse reads dir, the esapi directory of go-elasticsearch.
func parse(dir string) ([]*endpoint, error) {
	files, err := filepath.Glob(filepath.Join(dir, "api.*.go"))
	if err != nil {
		return nil, err
	}
	s := &source{fset: token.NewFileSet(), endpoints: map[string]*endpoint{}}
	var index *ast.File
	for _, f := range files {
		a, err := parser.ParseFile(s.fset, f, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if filepath.Base(f) == "api._.go" {
			index = a
			continue
		}
		if err := s.file(f, a); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
	}
	if index == nil {
		return nil, fmt.Errorf("no api._.go in %s", dir)
	}
	if err := s.index(index); err != nil {
		return nil, fmt.Errorf("api._.go: %w", err)
	}
	var out []*endpoint
	for _, e := range s.endpoints {
		if e.method == "" {
			return nil, fmt.Errorf("%s is not reachable from API", e.name)
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// index reads which endpoint hangs where in the API struct.
func (s *source) index(a *ast.File) error {
	structs := map[string]*ast.StructType{}
	for _, d := range a.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, sp := range g.Specs {
			t := sp.(*ast.TypeSpec)
			st, ok := t.Type.(*ast.StructType)
			if !ok {
				return fmt.Errorf("type %s is not a struct", t.Name.Name)
			}
			structs[t.Name.Name] = st
		}
	}
	root := structs["API"]
	if root == nil {
		return fmt.Errorf("no API struct")
	}
	add := func(namespace, method, typ string) error {
		e := s.endpoints[typ]
		if e == nil {
			return fmt.Errorf("unknown endpoint type %s", typ)
		}
		if e.method != "" {
			return fmt.Errorf("%s is listed twice", typ)
		}
		e.namespace, e.method = namespace, method
		return nil
	}
	seen := 1
	for _, f := range root.Fields.List {
		if len(f.Names) != 1 {
			return fmt.Errorf("embedded or grouped field in API")
		}
		name := f.Names[0].Name
		switch t := f.Type.(type) {
		case *ast.Ident:
			if err := add("", name, t.Name); err != nil {
				return err
			}
		case *ast.StarExpr:
			ns := structs[s.print(t.X)]
			if ns == nil || s.print(t.X) != name {
				return fmt.Errorf("namespace %s: unexpected type %s", name, s.print(t.X))
			}
			seen++
			for _, m := range ns.Fields.List {
				id, ok := m.Type.(*ast.Ident)
				if !ok || len(m.Names) != 1 {
					return fmt.Errorf("namespace %s: unexpected field", name)
				}
				if err := add(name, m.Names[0].Name, id.Name); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("field %s: unexpected type %s", name, s.print(t))
		}
	}
	if seen != len(structs) {
		return fmt.Errorf("%d structs, %d of them reached from API", len(structs), seen)
	}
	return nil
}

func (s *source) print(n any) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, s.fset, n); err != nil {
		panic(err)
	}
	return b.String()
}

func commentLines(g *ast.CommentGroup) []string {
	if g == nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(g.Text(), "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	return lines
}

var goTypes = map[string]string{
	"string":        "string",
	"[]string":      "Vec[string]",
	"*bool":         "?bool",
	"*int":          "?int",
	"*int64":        "?int64",
	"time.Duration": "time.Duration",
	"io.Reader":     "?Box[io.Reader]",
}

// anyTypes gives the interface{} fields a type, from what the specification
// allows in them.
var anyTypes = map[string]string{
	"TrackTotalHits":        "string", // a boolean or a count
	"Slices":                "string", // a number or "auto"
	"AnomalyScore":          "?float64",
	"InfluencerScore":       "?float64",
	"MinScore":              "?float64",
	"OverallScore":          "?float64",
	"RareActionProbability": "?float64",
	"RecordScore":           "?float64",
}

var commonFields = []struct{ name, typ string }{
	{"Pretty", "bool"}, {"Human", "bool"}, {"ErrorTrace", "bool"}, {"FilterPath", "[]string"},
	{"Header", "http.Header"}, {"ctx", "context.Context"}, {"Instrument", "Instrumentation"},
}

func (s *source) file(path string, a *ast.File) error {
	e := &endpoint{file: filepath.Base(path)}
	var st *ast.StructType
	var do *ast.FuncDecl
	docs := map[string]string{}
	var funcType, ctor string
	for _, d := range a.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			if d.Tok != token.TYPE || len(d.Specs) != 1 {
				return fmt.Errorf("unknown declaration %s", s.print(d))
			}
			t := d.Specs[0].(*ast.TypeSpec)
			switch tt := t.Type.(type) {
			case *ast.FuncType:
				if funcType != "" {
					return fmt.Errorf("second func type %s", t.Name.Name)
				}
				funcType = t.Name.Name
				e.doc = commentLines(d.Doc)
			case *ast.StructType:
				if st != nil || !strings.HasSuffix(t.Name.Name, "Request") {
					return fmt.Errorf("unexpected struct %s", t.Name.Name)
				}
				st = tt
				e.name = strings.TrimSuffix(t.Name.Name, "Request")
			default:
				return fmt.Errorf("unknown type %s", t.Name.Name)
			}
		case *ast.FuncDecl:
			n := d.Name.Name
			switch {
			case d.Recv == nil:
				if ctor != "" {
					return fmt.Errorf("second function %s", n)
				}
				ctor = n
			case n == "Do":
				do = d
			case strings.HasPrefix(n, "With"):
				if f, doc := withDoc(s, d); f != "" {
					docs[f] = doc
				}
			default:
				return fmt.Errorf("unknown method %s", n)
			}
		default:
			return fmt.Errorf("unknown declaration")
		}
	}
	if st == nil || do == nil || funcType != e.name || ctor != "new"+funcType+"Func" {
		return fmt.Errorf("want a func type, its Request struct and Do (got %q and %q)", funcType, e.name)
	}
	if err := s.fields(e, st, docs); err != nil {
		return err
	}
	if err := s.do(e, do); err != nil {
		return err
	}
	if s.endpoints[e.name] != nil {
		return fmt.Errorf("duplicate endpoint %s", e.name)
	}
	s.endpoints[e.name] = e
	return nil
}

var fieldAssign = regexp.MustCompile(`\br\.([A-Z]\w*) = &?v\b`)

// withDoc returns the field a With option sets and the option's description.
func withDoc(s *source, d *ast.FuncDecl) (string, string) {
	m := fieldAssign.FindStringSubmatch(s.print(d.Body))
	if m == nil || d.Doc == nil {
		return "", ""
	}
	text := strings.Join(commentLines(d.Doc), " ")
	_, text, ok := strings.Cut(text, " - ")
	if !ok {
		return m[1], ""
	}
	text = strings.TrimRight(strings.TrimSpace(text), ".")
	return m[1], text
}

func (s *source) fields(e *endpoint, st *ast.StructType, docs map[string]string) error {
	var all []field
	for _, f := range st.Fields.List {
		if len(f.Names) != 1 {
			return fmt.Errorf("embedded or grouped field")
		}
		all = append(all, field{name: f.Names[0].Name, goType: s.print(f.Type), doc: docs[f.Names[0].Name]})
	}
	n := len(all) - len(commonFields)
	if n < 0 {
		return fmt.Errorf("too few fields")
	}
	for i, c := range commonFields {
		if all[n+i].name != c.name || all[n+i].goType != c.typ {
			return fmt.Errorf("field %s %s where %s %s is expected", all[n+i].name, all[n+i].goType, c.name, c.typ)
		}
	}
	for _, f := range all[:n] {
		if f.goType == "interface{}" {
			f.gocType = anyTypes[f.name]
		} else {
			f.gocType = goTypes[f.goType]
		}
		if f.gocType == "" {
			return fmt.Errorf("field %s: unknown type %s", f.name, f.goType)
		}
		if f.goType == "io.Reader" {
			if f.name != "Body" {
				return fmt.Errorf("reader field %s is not Body", f.name)
			}
			e.hasBody = true
		}
		e.fields = append(e.fields, f)
	}
	return nil
}

func unquote(q string) string {
	v, err := strconv.Unquote(q)
	if err != nil {
		panic(err)
	}
	return v
}
