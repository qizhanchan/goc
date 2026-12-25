package main

// This file turns the body of an upstream Do into the body of the goc one. It
// knows every statement shape upstream's generator writes and fails on any
// other: a new shape must be looked at, never skipped.

import (
	"fmt"
	"go/ast"
	"regexp"
	"strings"
)

// rx compiles a whole-statement pattern, written as gofmt prints it. STR
// stands for a string literal, F for a field name.
func rx(p string) *regexp.Regexp {
	p = strings.ReplaceAll(p, "STR", `("(?:[^"\\]|\\.)*")`)
	p = strings.ReplaceAll(p, "F\\b", `([A-Z]\w*)`)
	return regexp.MustCompile("^" + p + "$")
}

const instrumented = `if instrument, ok := r\.Instrument\.\(Instrumentation\); ok \{\n\t`

// value is a path or query value: a field, joined or converted.
const value = `(r\.F\b|strings\.Join\(r\.F\b, ","\)|strconv\.Itoa\(\*r\.F\b\)|strconv\.FormatInt\(\*r\.F\b, 10\)|value)`

var (
	reVars    = rx(`var \(\n\tmethod\s+string\n\tpath\s+strings\.Builder\n\tparams\s+map\[string\]string\n\tctx\s+context\.Context\n\)`)
	reStart   = rx(instrumented + `ctx = instrument\.Start\(providedCtx, STR\)\n\tdefer instrument\.Close\(ctx\)\n\}`)
	reCtx     = rx(`if ctx == nil \{\n\tctx = providedCtx\n\}`)
	reMethod  = rx(`method = STR`)
	reChoose  = rx(`if r\.F\b != "" \{\n\tmethod = STR\n\} else \{\n\tmethod = STR\n\}`)
	reNeed    = rx(`if (len\(r\.F\b\) == 0|r\.F\b == nil) \{\n\treturn nil, errors\.New\(STR\)\n\}`)
	reGrow    = rx(`path\.Grow\(.*\)`)
	reWrite   = rx(`path\.WriteString\((.*)\)`)
	reValue   = rx(value)
	reRecord  = rx(instrumented + `instrument\.RecordPathPart\(ctx, STR, ` + value + `\)\n\}`)
	reInt     = rx(`value := strconv\.FormatInt\(int64\(\*r\.F\b\), 10\)`)
	reGrowV   = rx(`path\.Grow\(1 \+ len\(value\)\)`)
	reParams  = rx(`params = make\(map\[string\]string\)`)
	reNew     = rx(`req, err := newRequest\(method, path\.String\(\), (nil|r\.Body)\)`)
	reFail    = rx(`if err != nil \{\n\t` + instrumented + `\tinstrument\.RecordError\(ctx, err\)\n\t\}\n\treturn nil, err\n\}`)
	reQuery   = rx(`if len\(params\) > 0 \{\n\tq := req\.URL\.Query\(\)\n\tfor k, v := range params \{\n\t\tq\.Set\(k, v\)\n\t\}\n\treq\.URL\.RawQuery = q\.Encode\(\)\n\}`)
	reHeader  = rx(`if len\(r\.Header\) > 0 \{\n\tif len\(req\.Header\) == 0 \{\n\t\treq\.Header = r\.Header\n\t\} else \{\n\t\tfor k, vv := range r\.Header \{\n\t\t\tfor _, v := range vv \{\n\t\t\t\treq\.Header\.Add\(k, v\)\n\t\t\t\}\n\t\t\}\n\t\}\n\}`)
	reCType   = rx(`if r\.Body != nil && req\.Header\.Get\(headerContentType\) == "" \{\n\treq\.Header\[headerContentType\] = headerContentTypeJSON\n\}`)
	reWith    = rx(`if ctx != nil \{\n\treq = req\.WithContext\(ctx\)\n\}`)
	reBefore  = rx(instrumented + `instrument\.BeforeRequest\(req, STR\)\n\}`)
	reBeforeB = rx(instrumented + `instrument\.BeforeRequest\(req, STR\)\n\tif reader := instrument\.RecordRequestBody\(ctx, STR, r\.Body\); reader != nil \{\n\t\treq\.Body = reader\n\t\}\n\}`)
	rePerform = rx(`res, err := transport\.Perform\(req\)`)
	reAfter   = rx(instrumented + `instrument\.AfterRequest\(req, "elasticsearch", STR\)\n\}`)
	reResp    = rx(`response := Response\{\n\tStatusCode:\s+res\.StatusCode,\n\tBody:\s+res\.Body,\n\tHeader:\s+res\.Header,\n\}`)
	reReturn  = rx(`return &response, nil`)

	pBool   = rx(`if r\.F\b != nil \{\n\tparams\[STR\] = strconv\.FormatBool\(\*r\.F\b\)\n\}`)
	pInt    = rx(`if r\.F\b != nil \{\n\tparams\[STR\] = strconv\.FormatInt\(int64\(\*r\.F\b\), 10\)\n\}`)
	pInt64  = rx(`if r\.F\b != nil \{\n\tparams\[STR\] = strconv\.FormatInt\(\*r\.F\b, 10\)\n\}`)
	pString = rx(`if r\.F\b != "" \{\n\tparams\[STR\] = r\.F\b\n\}`)
	pList   = rx(`if len\(r\.F\b\) > 0 \{\n\tparams\[STR\] = strings\.Join\(r\.F\b, ","\)\n\}`)
	pDur    = rx(`if r\.F\b != 0 \{\n\tparams\[STR\] = formatDuration\(r\.F\b\)\n\}`)
	pFlag   = rx(`if r\.F\b \{\n\tparams\[STR\] = "true"\n\}`)
	pAny    = rx(`if r\.F\b != nil \{\n\tparams\[STR\] = fmt\.Sprintf\("%v", r\.F\b\)\n\}`)

	reOptional = rx(`(len\(r\.F\b\) > 0|r\.F\b != ""|r\.F\b != nil)`)
)

type translator struct {
	s      *source
	e      *endpoint
	name   string // the instrumentation name
	types  map[string]field
	out    []string
	used   map[string]bool // fields that have been sent somewhere
	params []string
}

// same checks that all submatches are the same field and returns it.
func (t *translator) same(typ string, names ...string) (string, error) {
	f := names[0]
	for _, n := range names {
		if n != f {
			return "", fmt.Errorf("fields %s and %s in one statement", f, n)
		}
	}
	if got := t.types[f].gocType; got != typ {
		return "", fmt.Errorf("field %s has type %q, the statement wants %q", f, got, typ)
	}
	return f, nil
}

func (t *translator) emit(format string, args ...any) {
	t.out = append(t.out, fmt.Sprintf(format, args...))
}

// valueOf translates a path value and tells whether it is a list.
func (t *translator) valueOf(src string) (expr string, list bool, err error) {
	m := reValue.FindStringSubmatch(src)
	if m == nil {
		return "", false, fmt.Errorf("unknown path value %s", src)
	}
	switch {
	case src == "value":
		return "", false, fmt.Errorf("value outside its block")
	case m[2] != "":
		f, err := t.same("string", m[2])
		return "r." + f, false, err
	case m[3] != "":
		f, err := t.same("Vec[string]", m[3])
		return "r." + f + "[:]", true, err
	case m[4] != "":
		f, err := t.same("?int", m[4])
		return "strconv.Itoa(r." + f + ")", false, err
	default:
		f, err := t.same("?int64", m[5])
		return "strconv.FormatInt(r." + f + ", 10)", false, err
	}
}

// path translates the statements that build the path, inside one block.
func (t *translator) path(stmts []string, indent string) error {
	literal := ""
	flush := func() {
		if literal != "" {
			t.emit(indent+"c.lit(%q)", literal)
			literal = ""
		}
	}
	for i := 0; i < len(stmts); i++ {
		m := reWrite.FindStringSubmatch(stmts[i])
		if m == nil {
			return fmt.Errorf("unknown path statement:\n%s", stmts[i])
		}
		arg := m[1]
		if strings.HasPrefix(arg, `"`) {
			if v := unquote(arg); v != "http://" {
				literal += v
			}
			continue
		}
		// A value: it must follow a "/", which the helpers write.
		if !strings.HasSuffix(literal, "/") {
			return fmt.Errorf("%s does not follow a slash", arg)
		}
		literal = strings.TrimSuffix(literal, "/")
		flush()
		expr, list, err := t.valueOf(arg)
		if err != nil {
			return err
		}
		record := ""
		if i+1 < len(stmts) {
			if r := reRecord.FindStringSubmatch(stmts[i+1]); r != nil {
				if r[2] != arg {
					return fmt.Errorf("records %s after writing %s", r[2], arg)
				}
				record = r[1]
				i++
			}
		}
		fn := "seg"
		if record != "" {
			fn = "part"
		}
		if list {
			fn += "s"
		}
		if record != "" {
			t.emit(indent+"c.%s(%s, %s)", fn, record, expr)
		} else {
			t.emit(indent+"c.%s(%s)", fn, expr)
		}
	}
	flush()
	return nil
}

// optional translates an if around a part of the path.
func (t *translator) optional(st *ast.IfStmt) error {
	cond := t.s.print(st.Cond)
	m := reOptional.FindStringSubmatch(cond)
	if m == nil || st.Else != nil || st.Init != nil {
		return fmt.Errorf("unknown if statement:\n%s", t.s.print(st))
	}
	var body []string
	for _, s := range st.Body.List {
		body = append(body, t.s.print(s))
	}
	switch {
	case m[2] != "":
		f, err := t.same("Vec[string]", m[2])
		if err != nil {
			return err
		}
		t.emit("if len(r.%s) > 0 {", f)
	case m[3] != "":
		f, err := t.same("string", m[3])
		if err != nil {
			return err
		}
		t.emit(`if r.%s != "" {`, f)
	default:
		// if r.F != nil { value := ...; path.Grow; "/"; value; record }
		f := m[4]
		if len(body) != 5 || !reGrowV.MatchString(body[1]) || body[2] != `path.WriteString("/")` || body[3] != `path.WriteString(value)` {
			return fmt.Errorf("unknown optional number:\n%s", t.s.print(st))
		}
		v := reInt.FindStringSubmatch(body[0])
		r := reRecord.FindStringSubmatch(body[4])
		if v == nil || v[1] != f || r == nil || r[2] != "value" {
			return fmt.Errorf("unknown optional number:\n%s", t.s.print(st))
		}
		expr := "int64(r." + f + ")"
		if t.types[f].gocType == "?int64" {
			expr = "r." + f
		} else if _, err := t.same("?int", f); err != nil {
			return err
		}
		t.emit("if r.%s != nil {", f)
		t.emit("\tc.part(%s, strconv.FormatInt(%s, 10))", r[1], expr)
		t.emit("}")
		return nil
	}
	if err := t.path(body, "\t"); err != nil {
		return err
	}
	t.emit("}")
	return nil
}

func (t *translator) param(src string) error {
	for _, p := range []struct {
		re   *regexp.Regexp
		typ  string
		call string
	}{
		{pBool, "?bool", "boolean"}, {pInt, "?int", "integer"}, {pInt64, "?int64", "int64"},
		{pString, "string", "str"}, {pList, "Vec[string]", "list"}, {pDur, "time.Duration", "duration"},
		{pFlag, "bool", "flag"}, {pAny, "", "any"},
	} {
		m := p.re.FindStringSubmatch(src)
		if m == nil {
			continue
		}
		f, key := m[1], m[2]
		if len(m) == 4 && m[3] != f {
			return fmt.Errorf("fields %s and %s in one statement", f, m[3])
		}
		t.params = append(t.params, f+"="+unquote(key))
		// The four parameters all endpoints have are sent by one call.
		switch f {
		case "Pretty", "Human", "ErrorTrace", "FilterPath":
			return nil
		}
		call, typ := p.call, p.typ
		if call == "any" {
			switch typ = t.types[f].gocType; typ {
			case "string":
				call = "str"
			case "?float64":
				call = "float"
			default:
				return fmt.Errorf("no way to send %s of type %q", f, typ)
			}
		}
		if _, err := t.same(typ, f); err != nil {
			return err
		}
		t.used[f] = true
		arg := "r." + f
		if typ == "Vec[string]" {
			arg += "[:]"
		}
		t.emit("c.%s(%s, %s)", call, key, arg)
		return nil
	}
	return fmt.Errorf("unknown parameter statement:\n%s", src)
}

var common = []string{"Pretty=pretty", "Human=human", "ErrorTrace=error_trace", "FilterPath=filter_path"}

func (s *source) do(e *endpoint, fn *ast.FuncDecl) error {
	sig := s.print(fn.Type)
	if sig != "func(providedCtx context.Context, transport Transport) (*Response, error)" {
		return fmt.Errorf("unknown signature of Do: %s", sig)
	}
	t := &translator{s: s, e: e, types: map[string]field{}, used: map[string]bool{}}
	for _, f := range e.fields {
		t.types[f.name] = f
	}
	for _, c := range commonFields {
		t.types[c.name] = field{name: c.name, gocType: map[string]string{"bool": "bool", "[]string": "Vec[string]"}[c.typ]}
	}
	stmts := fn.Body.List
	i := 0
	next := func() string {
		if i >= len(stmts) {
			return ""
		}
		return s.print(stmts[i])
	}
	// expect consumes a statement of one of the fixed shapes.
	expect := func(re *regexp.Regexp) ([]string, error) {
		m := re.FindStringSubmatch(next())
		if m == nil {
			return nil, fmt.Errorf("want %s, have:\n%s", re, next())
		}
		i++
		return m, nil
	}
	named := func(re *regexp.Regexp) error {
		m, err := expect(re)
		if err != nil {
			return err
		}
		for _, n := range m[1:] {
			if unquote(n) != t.name {
				return fmt.Errorf("instrumentation name %s and %q", n, t.name)
			}
		}
		return nil
	}

	if _, err := expect(reVars); err != nil {
		return err
	}
	m, err := expect(reStart)
	if err != nil {
		return err
	}
	t.name = unquote(m[1])
	if _, err := expect(reCtx); err != nil {
		return err
	}

	// The method, then the checks of the required fields.
	var method, other, chooser string
	if m := reMethod.FindStringSubmatch(next()); m != nil {
		method = unquote(m[1])
	} else if m := reChoose.FindStringSubmatch(next()); m != nil {
		if chooser, err = t.same("string", m[1]); err != nil {
			return err
		}
		method, other = unquote(m[2]), unquote(m[3])
	} else {
		return fmt.Errorf("want the method, have:\n%s", next())
	}
	i++
	t.emit("c := newCall(ctx, tp, %q, %q)", t.name, method)
	for ; reNeed.MatchString(next()); i++ {
		m := reNeed.FindStringSubmatch(next())
		f := m[2] + m[3]
		switch typ := t.types[f].gocType; {
		case m[2] != "" && typ == "Vec[string]":
			t.emit("if len(r.%s) == 0 {", f)
		case m[3] != "" && strings.HasPrefix(typ, "?"):
			t.emit("if r.%s == nil {", f)
		default:
			return fmt.Errorf("required field %s of type %q", f, typ)
		}
		t.emit("\treturn _, errors.New(%s)", m[4])
		t.emit("}")
	}
	if chooser != "" {
		t.emit(`if r.%s == "" {`, chooser)
		t.emit("\tc.method = %q", other)
		t.emit("}")
	}
	if _, err := expect(reGrow); err != nil {
		return err
	}

	// The path.
	var run []string
	flush := func() error {
		err := t.path(run, "")
		run = nil
		return err
	}
	for ; i < len(stmts) && !reParams.MatchString(next()); i++ {
		if st, ok := stmts[i].(*ast.IfStmt); ok && st.Init == nil {
			if err := flush(); err != nil {
				return err
			}
			if err := t.optional(st); err != nil {
				return err
			}
			continue
		}
		run = append(run, next())
	}
	if err := flush(); err != nil {
		return err
	}
	if _, err := expect(reParams); err != nil {
		return err
	}

	// The query.
	for ; i < len(stmts) && !reNew.MatchString(next()); i++ {
		if err := t.param(next()); err != nil {
			return err
		}
	}
	tail := []string{}
	if n := len(t.params); n >= len(common) {
		tail = t.params[n-len(common):]
	}
	if strings.Join(tail, " ") != strings.Join(common, " ") {
		return fmt.Errorf("common parameters are %v", tail)
	}
	t.emit("c.common(r.Pretty, r.Human, r.ErrorTrace, r.FilterPath[:])")
	for _, f := range e.fields {
		if f.name != "Body" && !t.used[f.name] && !strings.Contains(strings.Join(t.out, "\n"), "r."+f.name) {
			return fmt.Errorf("field %s is never used", f.name)
		}
	}

	// The request and the response.
	m, err = expect(reNew)
	if err != nil {
		return err
	}
	body := m[1] == "r.Body"
	if body != e.hasBody {
		return fmt.Errorf("Body field and request body disagree")
	}
	for _, re := range []*regexp.Regexp{reFail, reQuery, reHeader} {
		if _, err := expect(re); err != nil {
			return err
		}
	}
	if body {
		if _, err := expect(reCType); err != nil {
			return err
		}
	}
	if _, err := expect(reWith); err != nil {
		return err
	}
	if body {
		err = named(reBeforeB)
	} else {
		err = named(reBefore)
	}
	if err != nil {
		return err
	}
	if _, err := expect(rePerform); err != nil {
		return err
	}
	if err := named(reAfter); err != nil {
		return err
	}
	for _, re := range []*regexp.Regexp{reFail, reResp, reReturn} {
		if _, err := expect(re); err != nil {
			return err
		}
	}
	if i != len(stmts) {
		return fmt.Errorf("statements after return")
	}
	arg := "nil"
	if body {
		arg = "move r.Body"
	}
	t.emit("return c.send(tp, %s, move r.Header)", arg)
	e.do = t.out
	return nil
}
