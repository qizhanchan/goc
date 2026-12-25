package main

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// An api is an endpoint as it is generated.
type api struct {
	e            *endpoint
	ns, method   string // "" and Search, Indices and Create
	name         string // IndicesCreate
	path, params []*field
	body         []*field // the members of the body, or its value
	bodyValue    bool
	bodyDoc      string
	resp         *def   // the response, if it is a struct of its own
	respType     *gtype // else its type
	respKind     string // json, bool, text, bytes, stream
	also         []int  // statuses with a response besides 2xx
	typedKeys    bool
}

var identifier = regexp.MustCompile(`[A-Z][A-Za-z0-9_]*`)

// qualify writes the types of package types from outside.
func (g *generator) qualify(s string) string {
	return identifier.ReplaceAllStringFunc(s, func(n string) string {
		if g.defs[n] != nil || handWritten[n] {
			return "types." + n
		}
		return n
	})
}

func (g *generator) endpoint(e *endpoint) *api {
	segs := strings.SplitN(e.Name, ".", 2)
	a := &api{e: e, method: camel(segs[len(segs)-1])}
	if len(segs) == 2 {
		a.ns = camel(segs[0])
	}
	a.name = a.ns + a.method
	req, res := g.index[*e.Request], g.index[*e.Response]

	tmp := &def{name: a.name + "Request"}
	g.addProps(tmp, req.Path, nil)
	a.path = tmp.props
	for _, f := range a.path {
		f.required = true // spelled without ?
	}

	b := &def{name: a.name + "Request"}
	switch req.Body.Kind {
	case "properties":
		g.addProps(b, req.Body.Properties, nil)
	case "value":
		n := req.Body.CodegenName
		if n == "" {
			n = "body"
		}
		b.props = []*field{{name: camel(n), t: g.resolve(req.Body.Value, nil, a.name+camel(n)), required: true}}
		a.bodyValue = true
	}
	for _, f := range b.props {
		if f.t != nil && f.t.kind == kStruct && !f.required {
			f.boxed = true
		}
		i := slices.IndexFunc(a.path, func(p *field) bool { return p.name == f.name })
		if i >= 0 {
			f.name += "Body"
		}
	}
	a.body = b.props

	q := &def{name: a.name + "Params"}
	in := req.Inherits
	for in != nil {
		base := g.index[in.Type]
		if base.Kind == "request" {
			g.addProps(q, base.Query, nil)
		}
		in = base.Inherits
	}
	g.addProps(q, req.Query, nil)
	if slices.Contains(req.AttachedBehaviors, "CommonCatQueryParameters") {
		cat := g.index[typeName{"_spec_utils", "CommonCatQueryParameters"}]
		for _, p := range cat.Properties {
			if p.Name == "bytes" || p.Name == "time" { // the others are about the text form
				g.addProps(q, []property{p}, nil)
			}
		}
	}
	for _, f := range q.props {
		if f.json == "typed_keys" {
			a.typedKeys = true
			continue
		}
		if f.json == "rest_total_hits_as_int" || f.lit != "" {
			continue // would change the shape of the response
		}
		clash := func(p *field) bool { return p.json == f.json || p.name == f.name }
		if slices.ContainsFunc(a.body, clash) && !a.bodyValue {
			if slices.ContainsFunc(a.body, func(p *field) bool { return p.json == f.json }) {
				continue // the body has it, too
			}
			f.name += "Param"
		} else if slices.ContainsFunc(append(slices.Clone(a.path), a.body...), clash) {
			f.name += "Param"
		}
		a.params = append(a.params, f)
	}

	a.respKind = "json"
	media := e.ResponseMediaType
	head := !slices.ContainsFunc(e.Urls, func(u struct {
		Path        string
		Methods     []string
		Deprecation jsonRaw
	}) bool {
		return !slices.Contains(u.Methods, "HEAD")
	})
	for _, x := range res.Exceptions {
		a.also = append(a.also, x.StatusCodes...)
	}
	switch {
	case head:
		a.respKind = "bool"
	case len(media) > 0 && media[0] == "text/event-stream":
		a.respKind = "stream"
	case len(media) == 1 && media[0] == "text/plain":
		a.respKind = "text"
	case len(media) > 0 && !slices.ContainsFunc(media, func(m string) bool { return strings.Contains(m, "json") || m == "text/plain" }):
		a.respKind = "bytes"
	case res.Body.Kind == "value":
		a.respType = g.resolve(res.Body.Value, nil, a.name+"Response")
		if a.respType.s == "Vec[byte]" {
			a.respKind = "bytes"
		}
	case res.Body.Kind == "no_body":
		a.respType = tRaw
	default:
		d := &def{name: a.name + "Response", kind: "struct"}
		g.collect(d, &typeDef{Inherits: res.Inherits, Properties: res.Body.Properties}, nil)
		for _, f := range d.props {
			if f.t != nil && f.t.kind == kStruct && (!f.required || f.t.null) {
				f.boxed = true
			}
		}
		a.resp = d
	}
	return a
}

// param is how a path or query parameter is spelled: "" and an empty list
// are not sent.
func param(f *field) string {
	switch f.t.kind {
	case kString, kVec, kRaw:
		return f.t.s
	}
	if f.required {
		return f.t.s
	}
	return "?" + f.t.s
}

func (g *generator) emitAPI(f *file, a *api) {
	e := a.e
	f.comment("", a.name+"Request is the request of "+e.Name+".", "")
	f.p("type %sRequest struct {", a.name)
	w := len("Common")
	all := append(append(slices.Clone(a.path), a.params...), a.body...)
	for _, p := range all {
		w = max(w, len(p.name))
	}
	line := func(p *field, t string) {
		if p.doc != "" {
			f.comment("\t", "", p.doc)
		}
		f.p("\t%s %s", p.name, g.qualify(t))
	}
	if len(a.path) > 0 {
		f.p("\t// Of the path.\n")
		for _, p := range a.path {
			line(p, param(p))
		}
	}
	if len(a.body) > 0 {
		if len(a.path) > 0 {
			f.p("")
		}
		f.p("\t// Of the body.\n")
		for _, p := range a.body {
			if p.lit == "" {
				line(p, p.spell())
			}
		}
	}
	if len(a.params) > 0 {
		if len(a.path)+len(a.body) > 0 {
			f.p("")
		}
		f.p("\t// Of the query string.\n")
		for _, p := range a.params {
			line(p, param(p))
		}
	}
	if len(all) > 0 {
		f.p("")
	}
	if len(a.body) > 0 {
		f.p("\t// RawBody, if set, is sent as the body instead.\n\tRawBody json.Raw")
	}
	f.p("\tCommon Common\n}\n")

	if len(a.body) > 0 && !a.bodyValue {
		f.p("// EncodeJSON writes the body.")
		f.p("func (s *const %sRequest) EncodeJSON(e *esjson.Encoder) {", a.name)
		f.encodeBody(a.body, nil)
		f.p("}\n")
		f.p("// DecodeJSON reads the body, for example a query that is kept as JSON.")
		f.p("func (s *%sRequest) DecodeJSON(d *esjson.Decoder) {", a.name)
		g.decodeBody(f, a.body, nil, g.qualify)
		f.p("}\n")
		f.p("func (s *const %sRequest) MarshalJSON() (Vec[byte], error) { return esjson.Marshal(s) }\n", a.name)
		f.p("func (s *%sRequest) UnmarshalJSON(b []const byte) error { return esjson.Unmarshal(b, s) }\n", a.name)
	}
	ret := ""
	switch a.respKind {
	case "bool", "text", "bytes", "stream":
		ret = map[string]string{"bool": "bool", "text": "string", "bytes": "Vec[byte]", "stream": "Stream"}[a.respKind]
	default:
		if a.resp == nil {
			ret = g.qualify(a.respType.s)
			break
		}
		ret = a.name + "Response"
		d := a.resp
		f.comment("", ret+" is the response of "+e.Name+".", "")
		f.p("type %s struct {", ret)
		f.fields(d.props, g.qualify)
		if d.extra != nil {
			f.p("\t// %s holds the members of other names.\n\t%s %s", d.extra.name, d.extra.name, g.qualify(d.extra.t.s))
		}
		f.p("}\n")
		f.p("func (s *%s) DecodeJSON(d *esjson.Decoder) {", ret)
		g.decodeBody(f, d.props, d.extra, g.qualify)
		f.p("}\n")
		f.p("func (s *%s) UnmarshalJSON(b []const byte) error { return esjson.Unmarshal(b, s) }\n", ret)
	}

	recv := a.ns + "API"
	if a.ns == "" {
		recv = "GlobalAPI"
	}
	doc := strings.TrimSpace(strings.SplitN(e.Description, "\n", 2)[0])
	f.comment("", a.method+" calls "+e.Name+": "+doc, "")
	if e.DocURL != "" {
		f.p("//\n// %s", e.DocURL)
	}
	f.p("func (a *const %s) %s(ctx context.Context, r %sRequest) (%s, error) {", recv, a.method, a.name, ret)
	f.p("\tq := a.c.call(ctx, %q, &r.Common)", e.Name)
	g.emitPath(f, a)
	if a.typedKeys {
		f.p("\tq.set(\"typed_keys\", \"true\")")
	}
	for _, p := range a.params {
		f.p("\tq.param(%q, &r.%s)", p.json, p.name)
	}
	if len(a.body) > 0 {
		lines := len(e.RequestMediaType) > 0 && strings.Contains(e.RequestMediaType[0], "ndjson")
		switch {
		case lines:
			f.p("\tq.lines(&r.%s, r.RawBody)", a.body[0].name)
		case a.bodyValue:
			f.p("\tq.value(&r.%s, r.RawBody)", a.body[0].name)
		default:
			f.p("\tq.object(&r, r.RawBody, %v)", e.RequestBodyRequired)
		}
	}
	for _, s := range a.also {
		f.p("\tq.also(%d)", s)
	}
	switch a.respKind {
	case "bool", "text", "bytes", "stream":
		f.p("\treturn q.%s()\n}\n", map[string]string{"bool": "exists", "text": "text", "bytes": "bytes", "stream": "stream"}[a.respKind])
	default:
		f.p("\tvar out %s", ret)
		f.p("\tif err := q.do(&out); err != nil {\n\t\treturn _, err\n\t}\n\treturn out, nil\n}\n")
	}
}

type route struct {
	path, method string
	parts        []string
}

var part = regexp.MustCompile(`\{([^}]+)\}`)

func (g *generator) emitPath(f *file, a *api) {
	var routes []route
	for _, u := range a.e.Urls {
		if len(u.Deprecation) > 0 && len(a.e.Urls) > 1 {
			continue
		}
		m := u.Methods[0]
		if len(a.body) > 0 && slices.Contains(u.Methods, "POST") && m == "GET" {
			m = "POST"
		}
		r := route{path: u.Path, method: m}
		for _, x := range part.FindAllStringSubmatch(u.Path, -1) {
			r.parts = append(r.parts, x[1])
		}
		// /_alias/{name} and /_aliases/{name} are the same.
		if !slices.ContainsFunc(routes, func(o route) bool { return slices.Equal(o.parts, r.parts) }) {
			routes = append(routes, r)
		}
	}
	sort.SliceStable(routes, func(i, j int) bool { return len(routes[i].parts) > len(routes[j].parts) })
	name := func(part string) string {
		for _, p := range a.path {
			if p.json == part {
				return p.name
			}
		}
		fatalf("%s: no path parameter %s", a.e.Name, part)
		return ""
	}
	write := func(indent string, r route) {
		f.p("%sq.method = %q", indent, r.method)
		rest := r.path
		for _, x := range r.parts {
			lit, after, _ := strings.Cut(rest, "{"+x+"}")
			f.p("%sq.lit(%q)", indent, lit)
			f.p("%sq.part(%q, &r.%s)", indent, x, name(x))
			rest = after
		}
		if rest != "" {
			f.p("%sq.lit(%q)", indent, rest)
		}
	}
	if len(routes) == 1 {
		write("\t", routes[0])
		return
	}
	common := slices.DeleteFunc(slices.Clone(routes[len(routes)-1].parts), func(p string) bool {
		return slices.ContainsFunc(routes, func(r route) bool { return !slices.Contains(r.parts, p) })
	})
	f.p("\tswitch {")
	for i, r := range routes {
		conds := []string{}
		for _, x := range r.parts {
			if !slices.Contains(common, x) {
				conds = append(conds, fmt.Sprintf("given(&r.%s)", name(x)))
			}
		}
		if i == len(routes)-1 {
			f.p("\tdefault:")
		} else {
			f.p("\tcase %s:", strings.Join(conds, " && "))
		}
		write("\t\t", r)
	}
	f.p("\t}")
}
