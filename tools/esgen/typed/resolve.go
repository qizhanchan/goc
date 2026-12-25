package main

import (
	"slices"
	"strings"
)

// A gtype is a type of the generated code.
type gtype struct {
	s    string // as written in package types
	kind int
	name string // of the generated type, for kStruct and kUnion
	elem *gtype // kVec, kMap
	null bool   // the API uses null for it, too
}

const (
	kString = iota // also the enumerations: they are strings
	kInt
	kFloat
	kBool
	kRaw
	kStruct
	kUnion // a goc enum
	kVec
	kMap
)

var (
	tString = &gtype{s: "string", kind: kString}
	tRaw    = &gtype{s: "json.Raw", kind: kRaw}
	tField  = &gtype{s: "FieldValue", kind: kUnion, name: "FieldValue"}
)

// builtins are the types that are not generated from their definition.
var builtins = map[string]*gtype{
	"_builtins.string": tString, "_builtins.boolean": {s: "bool", kind: kBool},
	"_builtins.number": {s: "float64", kind: kFloat}, "_builtins.null": tRaw, "_builtins.void": tRaw,
	"_builtins.binary": {s: "Vec[byte]", kind: kVec},
	"_types.byte":      {s: "int", kind: kInt}, "_types.short": {s: "int", kind: kInt}, "_types.integer": {s: "int", kind: kInt},
	"_types.long": {s: "int64", kind: kInt}, "_types.uint": {s: "uint64", kind: kInt}, "_types.ulong": {s: "uint64", kind: kInt},
	"_types.float": {s: "float32", kind: kFloat}, "_types.double": {s: "float64", kind: kFloat},
	// A union of a text and numbers with the same meaning is a string:
	// Elasticsearch reads "2" as it does 2.
	"_types.Duration": tString, "_types.DateTime": tString, "_types.FieldValue": tField, "_types.ScalarValue": tField,
	"_types.aggregations.Missing": tField, "_types.WaitForActiveShards": tString,
	// The unit is in the name of the member.
	"_types.DurationValue": {s: "float64", kind: kFloat}, "_types.EpochTime": {s: "int64", kind: kInt},
}

// handWritten types are in types.goc.
var handWritten = map[string]bool{"FieldValue": true, "Buckets": true}

var renames = map[string]string{
	"_types.query_dsl.QueryContainer":          "Query",
	"_types.aggregations.AggregationContainer": "Aggregations",
}

type generator struct {
	*schema
	names    map[typeName]string // the generated names
	defs     map[string]*def     // by generated name
	order    []*def
	untypedN int
}

// A def is a generated type.
type def struct {
	name  string
	src   *typeDef
	file  string
	doc   string
	kind  string // struct, union, enum
	props []*field
	vars  []*variant
	tag   string // union: the member that tells the variants apart
	deflt string // union: the tag's value when it is absent
	ext   bool   // union: the tag is in the member name, "type#name"
	extra *field // struct: members of any other name
	short string // struct: the member that a value that is no object stands for
	enc   bool   // reachable from a request
	dec   bool   // reachable from a response
}

type field struct {
	json, name, doc string
	t               *gtype
	required        bool
	lit             string // a literal, as JSON
	boxed           bool
	aliases         []string
}

type variant struct {
	name, tag string
	t         *gtype
	keys      []string // the members which show that it is this one
	boxed     bool
}

func (g *generator) assignNames() {
	count := map[string]int{}
	for _, t := range g.Types {
		if t.Kind != "request" && t.Kind != "response" {
			count[camel(t.Name.Name)]++
		}
	}
	for _, n := range renames {
		count[n] += 2
	}
	used := map[string]typeName{}
	ts := slices.Clone(g.Types)
	slices.SortStableFunc(ts, func(a, b *typeDef) int { return min(count[camel(a.Name.Name)], 2) - min(count[camel(b.Name.Name)], 2) })
	for _, t := range ts {
		if t.Kind == "request" || t.Kind == "response" {
			continue
		}
		n := camel(t.Name.Name)
		if r := renames[t.Name.Namespace+"."+t.Name.Name]; r != "" {
			n = r
		} else if count[n] > 1 && t.Name.Namespace != "_types" || n == "ResponseItem" || n == "RequestItem" || n == "ResponseBase" {
			segs := strings.Split(strings.Trim(t.Name.Namespace, "_"), ".")
			prefix := segs[0]
			if prefix == "global" || prefix == "types" {
				prefix = segs[len(segs)-1]
			}
			if prefix2 := camel(prefix) + n; used[prefix2] != (typeName{}) {
				prefix = strings.Join(segs, "_")
			}
			n = camel(prefix) + n
		}
		if o, ok := used[n]; ok {
			fatalf("%v and %v are both named %s", o, t.Name, n)
		}
		used[n] = t.Name
		g.names[t.Name] = n
	}
}

func isUser(v *valueOf) bool { return v.Kind == "user_defined_value" }

type subst map[string]*gtype // generic parameters

// resolve returns the type of v. owner names the union that an inline one
// becomes.
func (g *generator) resolve(v *valueOf, sub subst, owner string) *gtype {
	switch v.Kind {
	case "user_defined_value":
		return tRaw
	case "literal_value":
		switch v.Value[0] {
		case '"':
			return tString
		case 't', 'f':
			return &gtype{s: "bool", kind: kBool}
		}
		return &gtype{s: "int", kind: kInt}
	case "array_of":
		return vecOf(g.resolve(v.elem(), sub, owner))
	case "dictionary_of":
		e := g.resolve(v.elem(), sub, owner)
		if e.kind == kStruct && e.s == "" {
			fatalf("%s: map of nothing", owner)
		}
		return &gtype{s: "map[string]" + e.opt(), kind: kMap, elem: e}
	case "union_of":
		return g.union(v.Items, sub, owner, nil)
	case "instance_of":
	default:
		fatalf("%s: unknown kind %q", owner, v.Kind)
	}
	if t := sub[v.Type.Name]; t != nil {
		return t
	}
	full := v.Type.Namespace + "." + v.Type.Name
	if t := builtins[full]; t != nil {
		return t
	}
	t := g.index[v.Type]
	if t == nil {
		if g.isGeneric(v.Type) {
			return tRaw // a document: TDocument, TEvent
		}
		fatalf("%s: no type %s", owner, full)
	}
	inner := subst{}
	for i, p := range t.Generics {
		if i < len(v.Generics) {
			inner[p.Name] = g.resolve(v.Generics[i], sub, owner)
		}
	}
	name := g.names[v.Type]
	switch t.Kind {
	case "enum":
		g.define(name, t, func(d *def) { d.kind = "enum" })
		return &gtype{s: name, kind: kString, name: name}
	case "interface":
		g.defineStruct(name, t, inner)
		return &gtype{s: name, kind: kStruct, name: name}
	case "type_alias":
	default:
		fatalf("%s: %s is a %s", owner, full, t.Kind)
	}
	switch name {
	case "Stringified", "WithNullValue":
		r := *g.resolve(v.Generics[0], sub, owner)
		r.null = r.null || name == "WithNullValue"
		return &r
	case "PipeSeparatedFlags":
		return tString
	case "Buckets":
		e := inner["TBucket"]
		return &gtype{s: "Buckets[" + e.s + "]", kind: kUnion, name: "Buckets", elem: e}
	}
	if t.Type.Kind != "union_of" {
		return g.resolve(t.Type, inner, name)
	}
	if t.Variants != nil && t.Variants.Kind == "untagged" {
		// Nothing in the JSON tells the variants apart. The untyped one has
		// the members of all; its values are FieldValues.
		base := g.index[t.Variants.UntypedVariant]
		g.defineStruct(name, base, nil)
		g.defs[name].doc = t.Description
		return &gtype{s: name, kind: kStruct, name: name}
	}
	return g.union(t.Type.Items, inner, name, t)
}

func (g *generator) isGeneric(n typeName) bool {
	i := strings.LastIndexByte(n.Namespace, '.')
	return strings.HasPrefix(n.Name, "T") && (i >= 0 || n.Namespace != "")
}

func vecOf(e *gtype) *gtype { return &gtype{s: "Vec[" + e.opt() + "]", kind: kVec, elem: e} }

// opt is the type as an element, where null has to be told apart.
func (t *gtype) opt() string {
	if t.null && t.kind != kStruct && t.kind != kUnion && t.kind != kVec && t.kind != kMap && t.kind != kRaw {
		return "?" + t.s
	}
	return t.s
}

// distinct unions are not made a list although they are of T and [T]: the
// two mean different things.
var distinct = map[string]bool{"TermsInclude": true, "TermsExclude": true}

func (g *generator) union(items []*valueOf, sub subst, name string, src *typeDef) *gtype {
	null := false
	var ts []*gtype
	var vs []*valueOf
	names := []string{}
	for i, v := range items {
		if v.Kind == "instance_of" && (v.Type.Name == "null" || v.Type.Name == "NullValue") {
			null = true
			continue
		}
		t := g.resolve(v, sub, name)
		if slices.ContainsFunc(ts, func(o *gtype) bool { return o.s == t.s }) {
			continue
		}
		ts = append(ts, t)
		vs = append(vs, v)
		if src != nil && i < len(src.CodegenNames) {
			names = append(names, camel(src.CodegenNames[i]))
		} else {
			names = append(names, "")
		}
	}
	done := func(t *gtype) *gtype {
		c := *t
		c.null = c.null || null
		return &c
	}
	if len(ts) == 1 {
		return done(ts[0])
	}
	if len(ts) == 2 && !distinct[name] {
		for i := range ts {
			if ts[i].kind == kVec && ts[i].elem != nil && ts[i].elem.s == ts[1-i].s {
				return done(ts[i])
			}
		}
	}
	texts, scalars := 0, 0
	for _, t := range ts {
		if t.kind <= kBool {
			scalars++
		}
		if t.kind == kString {
			texts++
		}
	}
	if scalars == len(ts) {
		switch {
		case texts > 0 && len(ts) <= texts+1:
			return done(tString)
		case texts == 0 && !slices.ContainsFunc(ts, func(t *gtype) bool { return t.kind == kBool }):
			return done(&gtype{s: "float64", kind: kFloat})
		}
		return done(tField)
	}
	if len(ts) == 2 {
		// A struct whose shortcut is the other one.
		for i := range ts {
			if ts[i].kind == kStruct && ts[1-i].kind <= kBool {
				if d := g.defs[ts[i].name]; d.short != "" && d.shortType() == ts[1-i].s {
					return done(ts[i])
				} else if ts[i].name == "TotalHits" {
					d.short = "Value"
					return done(ts[i])
				}
			}
		}
	}
	if len(ts) == 2 && ts[0].kind == kVec && ts[1].kind == kMap && ts[0].elem.s == ts[1].elem.s && ts[0].elem.kind == kStruct {
		e := ts[0].elem
		return done(&gtype{s: "Buckets[" + e.s + "]", kind: kUnion, name: "Buckets", elem: e})
	}
	g.define(name, src, func(d *def) {
		d.kind = "union"
		if src != nil && src.Variants != nil {
			d.tag, d.deflt, d.ext = src.Variants.Tag, src.Variants.DefaultTag, src.Variants.Kind == "external_tag"
		}
		used := map[string]bool{"Other": true}
		for i, t := range ts {
			x := &variant{t: t, name: names[i]}
			if t.kind == kRaw {
				continue // Other
			}
			if t.kind == kStruct && (d.tag != "" || d.ext) {
				x.tag = g.tagOf(vs[i], d)
				if x.name == "" {
					x.name = camel(x.tag)
				}
				if d.tag == "managed" {
					x.name = map[string]string{"true": "Managed", "false": "Unmanaged"}[x.tag]
				}
			}
			if x.name == "" {
				x.name = map[int]string{kString: "Str", kInt: "Int", kFloat: "Float", kBool: "Bool", kVec: "List", kMap: "Map"}[t.kind]
			}
			if x.name == "" {
				x.name = t.name
			}
			if used[x.name] {
				x.name += camel(strings.NewReplacer("Vec[", "", "]", "", "[", " ").Replace(t.s))
			}
			if used[x.name] {
				fatalf("%s: two variants %s", name, x.name)
			}
			used[x.name] = true
			d.vars = append(d.vars, x)
		}
	})
	return done(&gtype{s: name, kind: kUnion, name: name})
}

func (g *generator) tagOf(v *valueOf, d *def) string {
	t := g.index[v.Type]
	if d.ext {
		return t.VariantName
	}
	// Not from the def: it may be under way.
	for ; t != nil; t = g.index[t.Inherits.Type] {
		for _, p := range t.Properties {
			if p.Name == d.tag && p.Type.Kind == "literal_value" {
				return strings.Trim(string(p.Type.Value), `"`)
			}
		}
		if t.Inherits == nil {
			break
		}
	}
	fatalf("%s: no literal %s in %v", d.name, d.tag, v.Type)
	return ""
}

func (d *def) shortType() string {
	for _, f := range d.props {
		if f.name == d.short {
			return f.t.s
		}
	}
	return ""
}

func (g *generator) define(name string, src *typeDef, fill func(*def)) {
	if g.defs[name] != nil || handWritten[name] {
		return
	}
	if name == "" {
		fatalf("a type without a name")
	}
	d := &def{name: name, src: src, file: "common"}
	if src != nil {
		d.doc = src.Description
		ns := strings.Split(strings.Trim(src.Name.Namespace, "_"), ".")
		d.file = ns[len(ns)-1]
		if ns[0] != "types" && ns[0] != "global" {
			d.file = ns[0]
		} else if ns[0] == "types" && len(ns) == 1 || ns[0] == "spec_utils" {
			d.file = "common"
		} else if ns[0] == "global" {
			d.file = "global"
		}
	}
	g.defs[name] = d
	fill(d)
	g.order = append(g.order, d)
}

func (g *generator) defineStruct(name string, t *typeDef, sub subst) {
	g.define(name, t, func(d *def) {
		d.kind = "struct"
		g.collect(d, t, sub)
		if t.ShortcutProperty != "" {
			for _, f := range d.props {
				if f.json == t.ShortcutProperty {
					d.short = f.name
				}
			}
		}
	})
}

// collect adds the members of t and of what it inherits to d.
func (g *generator) collect(d *def, t *typeDef, sub subst) {
	if in := t.Inherits; in != nil {
		base := g.index[in.Type]
		if base == nil {
			fatalf("%s: no base %v", d.name, in.Type)
		}
		s := subst{}
		for i, p := range base.Generics {
			if i < len(in.Generics) {
				if isUser(in.Generics[i]) {
					s[p.Name] = tField
				} else {
					s[p.Name] = g.resolve(in.Generics[i], sub, d.name)
				}
			}
		}
		g.collect(d, base, s)
	}
	g.addProps(d, t.Properties, sub)
	for _, b := range t.Behaviors {
		if !strings.HasPrefix(b.Type.Name, "Additional") {
			continue
		}
		v := g.resolve(b.Generics[1], sub, d.name+"Extra")
		n := "Extra"
		if b.Type.Name == "AdditionalProperty" {
			n = "Fields"
		}
		if v.name == "Aggregate" {
			n = "Aggregations"
		}
		for _, f := range d.props {
			if f.name == n {
				n += "_"
			}
		}
		d.extra = &field{name: n, t: &gtype{s: "map[string]" + v.s, kind: kMap, elem: v}}
	}
}

func (g *generator) addProps(d *def, props []property, sub subst) {
	for _, p := range props {
		n := p.CodegenName
		if n == "" {
			n = p.Name
		}
		f := &field{json: p.Name, name: camel(n), required: p.Required, aliases: p.Aliases, doc: p.Description}
		if p.Deprecation != nil {
			f.doc += "\n\nDeprecated: " + p.Deprecation.Description
		}
		if p.Type.Kind == "literal_value" {
			f.lit = string(p.Type.Value)
		} else {
			f.t = g.resolve(p.Type, sub, d.name+f.name)
		}
		if d.name == "MatchQuery" && p.Name == "query" {
			f.t = tString // it is analysed as text in any case
		}
		at := slices.IndexFunc(d.props, func(o *field) bool { return o.json == f.json })
		if at >= 0 {
			d.props[at] = f
			continue
		}
		for slices.ContainsFunc(d.props, func(o *field) bool { return o.name == f.name }) {
			f.name += "_"
		}
		d.props = append(d.props, f)
	}
}

// settle finds what the emitters need to know about all types at once:
// which are read and written, which would contain themselves, and how the
// variants of untagged unions are told apart.
func (g *generator) settle() {
	for _, d := range g.order {
		if d.kind != "union" || d.tag != "" || d.ext {
			continue
		}
		var structs []*variant
		for _, v := range d.vars {
			if v.t.kind == kStruct {
				structs = append(structs, v)
			}
		}
		// The variants with the most required members come first; the last
		// takes what is left.
		for _, v := range structs {
			sd := g.defs[v.t.name]
			for _, f := range sd.props {
				if f.required {
					v.keys = append(v.keys, f.json)
				}
			}
			if v.t.name == "RoleTemplateQuery" {
				v.keys = []string{"template"} // the other one is a Query
			}
		}
		slices.SortStableFunc(d.vars, func(a, b *variant) int { return len(b.keys) - len(a.keys) })
	}
	for _, d := range g.order {
		for _, f := range d.props {
			if f.t != nil && f.t.kind == kStruct && (!f.required || f.t.null) {
				f.boxed = true
			}
		}
	}
	for _, d := range g.order {
		for _, f := range d.props {
			if f.t != nil && !f.boxed && g.inline(f.t, d.name, map[string]bool{}) {
				f.boxed = true
			}
		}
		for _, v := range d.vars {
			v.boxed = v.t.kind == kStruct || v.t.kind == kUnion && g.inline(v.t, d.name, map[string]bool{})
		}
	}
}

// inline reports whether a value of t holds one of type name in place.
func (g *generator) inline(t *gtype, name string, seen map[string]bool) bool {
	if t == nil || t.kind != kStruct && t.kind != kUnion || t.name == "Buckets" || seen[t.name] {
		return false
	}
	if t.name == name {
		return true
	}
	seen[t.name] = true
	d := g.defs[t.name]
	if d == nil {
		return false
	}
	for _, f := range d.props {
		if !f.boxed && g.inline(f.t, name, seen) {
			return true
		}
	}
	for _, v := range d.vars {
		if v.t.kind == kUnion && g.inline(v.t, name, seen) {
			return true
		}
	}
	return false
}

func (g *generator) mark(t *gtype, enc bool) {
	if t == nil {
		return
	}
	g.mark(t.elem, enc)
	d := g.defs[t.name]
	if t.name == "" || d == nil || enc && d.enc || !enc && d.dec {
		return
	}
	if enc {
		d.enc = true
	} else {
		d.dec = true
	}
	g.markDef(d, enc)
}

func (g *generator) markDef(d *def, enc bool) {
	for _, f := range d.props {
		g.mark(f.t, enc)
	}
	if d.extra != nil {
		g.mark(d.extra.t, enc)
	}
	for _, v := range d.vars {
		g.mark(v.t, enc)
	}
}
