// Examples for text/template, run against Go's package (example_test.go)
// and goc's (example_test.goc). In goc the data are template.Values
// built to match the Go structs, maps and slices used here.
package template_test

import (
	"testing"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"text/template/parse"
)

var _ = parse.NodeText
var _ = filepath.Join
var _ = errors.New
var _ = testing.Short
var _ = log.Println
var _ = os.Stdout
var _ = strings.ToUpper
var _ = fmt.Sprint

type Inner struct {
	X int
	Y string
}

type Point struct {
	X, Y int
}

func (p Point) String() string { return fmt.Sprintf("(%d,%d)", p.X, p.Y) }

type Data struct {
	I     int
	U     uint
	F     float64
	S     string
	B, Z  bool
	L     []any
	E     []any
	M     map[string]any
	LL    []any
	IL    []any
	SL    []any
	Inner Inner
	P     Point
	Add   func(a, b int) int
}

func (d Data) Hello(s string) string { return "hello " + s }

func (d Data) Sum(a, b int) int { return a + b }

func (d Data) Fail() (string, error) { return "", errors.New("boom") }

func (d Data) Self() Data { return d }

func makeData() Data {
	return Data{
		I: 7, U: 3, F: 2.5, S: "hello", B: true, Z: false,
		L:     []any{1, "two", 3.5, true},
		E:     []any{},
		M:     map[string]any{"one": 1, "two": "2", "nested": map[string]any{"k": "v"}, "nil": nil},
		LL:    []any{[]any{1, 2}, []any{"a"}},
		IL:    []any{1, 2, 3},
		SL:    []any{"a", "b"},
		Inner: Inner{7, "seven"},
		P:     Point{1, 2},
		Add:   func(a, b int) int { return a + b },
	}
}

var funcs = template.FuncMap{
	"upper": strings.ToUpper,
	"add":   func(a, b int) int { return a + b },
	"fail":  func() (string, error) { return "", errors.New("boom") },
	"join":  strings.Join,
}

type execCase struct {
	name string
	text string
}

var execCases = []execCase{
	{"empty", ""},
	{"text", "some text"},
	{"dot int", "{{.I}}"},
	{"dot uint", "{{.U}}"},
	{"dot float", "{{.F}}"},
	{"dot string", "{{.S}}"},
	{"dot bool", "{{.B}} {{.Z}}"},
	{"nested field", "{{.Inner.X}} {{.Inner.Y}}"},
	{"struct", "{{.Inner}}"},
	{"list", "{{.L}}"},
	{"empty list", "{{.E}}"},
	{"map", "{{.M}}"},
	{"map key", "{{.M.one}} {{.M.two}} {{.M.nested.k}}"},
	{"map missing", "{{.M.missing}}"},
	{"map nil entry", "{{.M.nil}}"},
	{"missing chain", "{{.M.missing.deeper}}"},
	{"stringer", "{{.P}}"},
	{"dollar field", "{{$.S}}"},
	{"int const", "{{1}} {{-3}} {{0x10}} {{1e3}} {{1.5}} {{'a'}} {{0b11}}"},
	{"string const", "{{\"hello\"}} {{`raw`}}"},
	{"bool const", "{{true}} {{false}}"},
	{"nil cmd", "{{nil}}"},
	{"variable", "{{$x := 5}}{{$x}}"},
	{"variable assign", "{{$x := 1}}{{$x = 2}}{{$x}}"},
	{"var in with", "{{with $x := .S}}{{$x}}{{end}}"},
	{"var scope", "{{with $x := 1}}{{end}}{{$x := 3}}{{$x}}"},
	{"if true", "{{if .B}}yes{{else}}no{{end}}"},
	{"if false", "{{if .Z}}yes{{else}}no{{end}}"},
	{"if zero", "{{if 0}}t{{else}}f{{end}} {{if 1.5}}t{{end}} {{if \"\"}}t{{else}}f{{end}} {{if .E}}t{{else}}f{{end}} {{if .M}}t{{end}} {{if .Inner}}t{{end}} {{if nil}}t{{else}}f{{end}}"},
	{"else if", "{{if .Z}}a{{else if .B}}b{{else}}c{{end}}"},
	{"with", "{{with .Inner}}{{.Y}}{{end}}"},
	{"with else", "{{with .E}}x{{else}}empty{{end}}"},
	{"else with", "{{with .Z}}a{{else with .S}}{{.}}{{end}}"},
	{"range list", "{{range .L}}[{{.}}]{{end}}"},
	{"range index", "{{range $i, $v := .L}}{{$i}}={{$v}} {{end}}"},
	{"range one var", "{{range $v := .L}}<{{$v}}>{{end}}"},
	{"range map", "{{range $k, $v := .M}}{{$k}}:{{$v}};{{end}}"},
	{"range map values", "{{range .M}}({{.}}){{end}}"},
	{"range empty", "{{range .E}}x{{else}}none{{end}}"},
	{"range nil", "{{range .M.missing}}x{{else}}nil{{end}}"},
	{"range int", "{{range 4}}{{.}}{{end}}"},
	{"range int var", "{{range $i := 3}}<{{$i}}>{{end}}"},
	{"range zero int", "{{range 0}}x{{else}}zero{{end}}"},
	{"range break", "{{range .L}}{{if eq . \"two\"}}{{break}}{{end}}{{.}} {{end}}"},
	{"range continue", "{{range $i, $_ := .L}}{{if eq $i 1}}{{continue}}{{end}}{{$i}} {{end}}"},
	{"range assign", "{{$x := 0}}{{range $x = .L}}{{end}}{{$x}}"},
	{"range dollar", "{{range .L}}{{$.S}}{{end}}"},
	{"nested range", "{{range .LL}}[{{range .}}{{.}},{{end}}]{{end}}"},
	{"pipeline", "{{.S | printf \"%q\"}}"},
	{"pipeline chain", "{{\"x\" | printf \"%s-%s\" \"a\" | printf \"<%s>\"}}"},
	{"parens", "{{printf \"%d\" (len .L)}}"},
	{"chain field", "{{(.Inner).Y}}"},
	{"method", "{{.Hello \"world\"}}"},
	{"method pipe", "{{\"bob\" | .Hello}}"},
	{"method two args", "{{.Sum 3 4}}"},
	{"method in pipeline", "{{.Sum 1 2 | printf \"%03d\"}}"},
	{"method error", "{{.Fail}}"},
	{"method chain", "{{.Self.S}}"},
	{"call", "{{call .Add 1 2}}"},
	{"call nil", "{{call .M.missing 1}}"},
	{"call non func", "{{call .S}}"},
	{"func", "{{upper \"abc\"}} {{add 2 3}}"},
	{"func pipe", "{{.S | upper}}"},
	{"func error", "{{fail}}"},
	{"undefined func", "{{undefinedfn}}"},
	{"and", "{{and 1 0 \"x\"}} {{and 1 2}} {{and .B .S}}"},
	{"or", "{{or 0 \"\" \"x\"}} {{or 0 false}} {{or .Z .S}}"},
	{"and short", "{{and false (fail)}}"},
	{"or short", "{{or true (fail)}}"},
	{"not", "{{not true}} {{not 0}} {{not .S}}"},
	{"len", "{{len .S}} {{len .L}} {{len .M}} {{len \"héllo\"}}"},
	{"len bad", "{{len 3}}"},
	{"index list", "{{index .L 1}}"},
	{"index map", "{{index .M \"one\"}} {{index .M \"nested\" \"k\"}}"},
	{"index string", "{{index .S 0}}"},
	{"index out", "{{index .L 10}}"},
	{"index missing", "{{index .M \"zzz\"}}"},
	{"index bad type", "{{index .I 1}}"},
	{"index map bad key", "{{index .M 1}}"},
	{"slice", "{{slice .S 1 3}} {{slice .S 2}} {{slice .S}} {{slice .L 1 3}}"},
	{"slice 3", "{{slice .L 1 2 4}}"},
	{"slice bad", "{{slice .S 3 1}}"},
	{"eq", "{{eq 1 1}} {{eq 1 2}} {{eq \"a\" \"a\"}} {{eq .I 7}} {{eq 1 2 3 1}} {{eq .U 3}} {{eq .I .U}}"},
	{"eq bad", "{{eq 1 \"a\"}}"},
	{"eq nil", "{{eq .M.missing nil}} {{eq nil nil}}"},
	{"ne", "{{ne 1 2}} {{ne \"a\" \"a\"}}"},
	{"lt", "{{lt 1 2}} {{lt 2 1}} {{lt \"a\" \"b\"}} {{lt 1.5 2.5}} {{lt -1 .U}}"},
	{"le gt ge", "{{le 2 2}} {{gt 3 2}} {{ge 1 2}} {{gt \"b\" \"a\"}}"},
	{"lt bad", "{{lt true false}}"},
	{"lt mixed", "{{lt 1 \"x\"}}"},
	{"print", "{{print 1 2 \"a\" \"b\" 3}}"},
	{"println", "{{println 1 \"a\" .L}}"},
	{"printf", "{{printf \"%d %s %v %5.2f %x %q %t\" 42 \"str\" .L 3.14159 255 \"q\" true}}"},
	{"printf width", "{{printf \"|%-6s|%6d|%06.2f|%+d|\" \"ab\" 42 3.14159 5}}"},
	{"printf star", "{{printf \"%*d|%-*d|%.*f\" 5 42 4 7 2 3.14159}}"},
	{"printf missing", "{{printf \"%d %d\" 1}}"},
	{"printf extra", "{{printf \"%d\" 1 2 \"x\"}}"},
	{"printf bad verb", "{{printf \"%d\" \"str\"}}"},
	{"printf type", "{{printf \"%T %T %T %T %T %T\" 1 1.5 \"s\" true .L .M}}"},
	{"printf plusv", "{{printf \"%+v|%v|%s\" .Inner .Inner .P}}"},
	{"printf index", "{{printf \"%[2]d %[1]d\" 1 2}}"},
	{"printf percent", "{{printf \"100%%\"}}"},
	{"printf noverb", "{{printf \"abc%\"}}"},
	{"printf nil", "{{printf \"%v %d\" nil nil}}"},
	{"printf not string", "{{printf 3}}"},
	{"printf list verbs", "{{printf \"%d %q\" .IL .SL}}"},
	{"html", "{{html \"<a href='x'>&\\\"</a>\"}}"},
	{"html args", "{{html 1 \"<\" 2}}"},
	{"js", "{{js \"it's <b> \\\"q\\\" \\\\ =&\"}}"},
	{"urlquery", "{{urlquery \"a b&c=d/é\"}}"},
	{"urlquery args", "{{urlquery 1 2}}"},
	{"comment", "a{{/* c */}}b"},
	{"trim", "a  {{- 1 -}}  b"},
	{"field on int", "{{.I.X}}"},
	{"field args", "{{.Inner.X 1}}"},
	{"map args", "{{.M.one 2}}"},
	{"non function", "{{1 2}}"},
	{"nil field", "{{nil.X}}"},
	{"template undefined", "{{template \"nope\"}}"},
	{"template", "{{define \"t\"}}<{{.}}>{{end}}{{template \"t\" .S}}{{template \"t\"}}"},
	{"block", "{{block \"b\" .I}}[{{.}}]{{end}}"},
	{"template vars", "{{define \"v\"}}{{$}}{{end}}{{$x := 1}}{{template \"v\" .Inner.X}}"},
	{"recursive", "{{define \"r\"}}{{if .}}{{len .}}{{template \"r\" slice . 1}}{{end}}{{end}}{{template \"r\" .S}}"},
	{"not args", "{{not}}"},
	{"eq args", "{{eq}}"},
	{"lt args", "{{lt 1}}"},
	{"with var dot", "{{with $x := .Inner}}{{$x.Y}}/{{.X}}{{end}}"},
	{"dot in range map", "{{range .M}}{{.}}|{{end}}"},
	{"long chain", "{{.Self.Self.Inner.Y}}"},
}

// Example_exec runs templates over Data and prints the output and errors.
func Example_exec() {
	data := makeData()
	for _, c := range execCases {
		t, err := template.New("x").Funcs(funcs).Parse(c.text)
		if err != nil {
			fmt.Printf("%s: parse error: %v\n", c.name, err)
			continue
		}
		var b strings.Builder
		err = t.Execute(&b, data)
		fmt.Printf("%s: %q", c.name, b.String())
		if err != nil {
			fmt.Printf(" error: %v", err)
		}
		fmt.Println()
	}
	// Output:
	// empty: ""
	// text: "some text"
	// dot int: "7"
	// dot uint: "3"
	// dot float: "2.5"
	// dot string: "hello"
	// dot bool: "true false"
	// nested field: "7 seven"
	// struct: "{7 seven}"
	// list: "[1 two 3.5 true]"
	// empty list: "[]"
	// map: "map[nested:map[k:v] nil:<nil> one:1 two:2]"
	// map key: "1 2 v"
	// map missing: "<no value>"
	// map nil entry: "<no value>"
	// missing chain: "<no value>"
	// stringer: "(1,2)"
	// dollar field: "hello"
	// int const: "1 -3 16 1000 1.5 97 3"
	// string const: "hello raw"
	// bool const: "true false"
	// nil cmd: "" error: template: x:1:2: executing "x" at <nil>: nil is not a command
	// variable: "5"
	// variable assign: "2"
	// var in with: "hello"
	// var scope: "3"
	// if true: "yes"
	// if false: "no"
	// if zero: "f t f f t t " error: template: x:1:144: executing "x" at <nil>: nil is not a command
	// else if: "b"
	// with: "seven"
	// with else: "empty"
	// else with: "hello"
	// range list: "[1][two][3.5][true]"
	// range index: "0=1 1=two 2=3.5 3=true "
	// range one var: "<1><two><3.5><true>"
	// range map: "nested:map[k:v];nil:<no value>;one:1;two:2;"
	// range map values: "(map[k:v])(<no value>)(1)(2)"
	// range empty: "none"
	// range nil: "nil"
	// range int: "0123"
	// range int var: "<0><1><2>"
	// range zero int: "zero"
	// range break: "" error: template: x:1:17: executing "x" at <eq . "two">: error calling eq: incompatible types for comparison: int and string
	// range continue: "0 2 3 "
	// range assign: "true"
	// range dollar: "hellohellohellohello"
	// nested range: "[1,2,][a,]"
	// pipeline: "\"hello\""
	// pipeline chain: "<a-x>"
	// parens: "4"
	// chain field: "seven"
	// method: "hello world"
	// method pipe: "hello bob"
	// method two args: "7"
	// method in pipeline: "003"
	// method error: "" error: template: x:1:2: executing "x" at <.Fail>: error calling Fail: boom
	// method chain: "hello"
	// call: "3"
	// call nil: "" error: template: x:1:2: executing "x" at <call .M.missing 1>: error calling call: call of nil
	// call non func: "" error: template: x:1:2: executing "x" at <call .S>: error calling call: non-function .S of type string
	// func: "ABC 5"
	// func pipe: "HELLO"
	// func error: "" error: template: x:1:2: executing "x" at <fail>: error calling fail: boom
	// undefined func: parse error: template: x:1: function "undefinedfn" not defined
	// and: "0 2 hello"
	// or: "x false hello"
	// and short: "false"
	// or short: "true"
	// not: "false true false"
	// len: "5 4 4 6"
	// len bad: "" error: template: x:1:2: executing "x" at <len 3>: error calling len: len of type int
	// index list: "two"
	// index map: "1 v"
	// index string: "104"
	// index out: "" error: template: x:1:2: executing "x" at <index .L 10>: error calling index: index out of range: 10
	// index missing: "<no value>"
	// index bad type: "" error: template: x:1:2: executing "x" at <index .I 1>: error calling index: can't index item of type int
	// index map bad key: "" error: template: x:1:2: executing "x" at <index .M 1>: error calling index: value has type int; should be string
	// slice: "el llo hello [two 3.5]"
	// slice 3: "[two]"
	// slice bad: "" error: template: x:1:2: executing "x" at <slice .S 3 1>: error calling slice: invalid slice index: 3 > 1
	// eq: "true false true true true true false"
	// eq bad: "" error: template: x:1:2: executing "x" at <eq 1 "a">: error calling eq: incompatible types for comparison: int and string
	// eq nil: "true true"
	// ne: "true false"
	// lt: "true false true true true"
	// le gt ge: "true true false true"
	// lt bad: "" error: template: x:1:2: executing "x" at <lt true false>: error calling lt: invalid type for comparison
	// lt mixed: "" error: template: x:1:2: executing "x" at <lt 1 "x">: error calling lt: incompatible types for comparison: int and string
	// print: "1 2ab3"
	// println: "1 a [1 two 3.5 true]\n"
	// printf: "42 str [1 two 3.5 true]  3.14 ff \"q\" true"
	// printf width: "|ab    |    42|003.14|+5|"
	// printf star: "   42|7   |3.14"
	// printf missing: "1 %!d(MISSING)"
	// printf extra: "1%!(EXTRA int=2, string=x)"
	// printf bad verb: "%!d(string=str)"
	// printf type: "int float64 string bool []interface {} map[string]interface {}"
	// printf plusv: "{X:7 Y:seven}|{7 seven}|(1,2)"
	// printf index: "2 1"
	// printf percent: "100%"
	// printf noverb: "abc%!(NOVERB)"
	// printf nil: "<nil> %!d(<nil>)"
	// printf not string: "" error: template: x:1:9: executing "x" at <3>: expected string; found 3
	// printf list verbs: "[1 2 3] [\"a\" \"b\"]"
	// html: "&lt;a href=&#39;x&#39;&gt;&amp;&#34;&lt;/a&gt;"
	// html args: "1&lt;2"
	// js: "it\\'s \\u003Cb\\u003E \\\"q\\\" \\\\ \\u003D\\u0026"
	// urlquery: "a+b%26c%3Dd%2F%C3%A9"
	// urlquery args: "1+2"
	// comment: "ab"
	// trim: "a1b"
	// field on int: "" error: template: x:1:4: executing "x" at <.I.X>: can't evaluate field X in type int
	// field args: "" error: template: x:1:8: executing "x" at <.Inner.X>: X has arguments but cannot be invoked as function
	// map args: "" error: template: x:1:4: executing "x" at <.M.one>: one is not a method but has arguments
	// non function: "" error: template: x:1:2: executing "x" at <1>: can't give argument to non-function 1
	// nil field: parse error: template: x:1: unexpected . after term "nil"
	// template undefined: "" error: template: x:1:11: executing "x" at <{{template "nope"}}>: template "nope" not defined
	// template: "<hello><<no value>>"
	// block: "[7]"
	// template vars: "7"
	// recursive: "54321"
	// not args: "" error: template: x:1:2: executing "x" at <not>: wrong number of args for not: want 1 got 0
	// eq args: "" error: template: x:1:2: executing "x" at <eq>: wrong number of args for eq: want at least 1 got 0
	// lt args: "" error: template: x:1:2: executing "x" at <lt>: wrong number of args for lt: want 2 got 1
	// with var dot: "seven/7"
	// dot in range map: "map[k:v]|<no value>|1|2|"
	// long chain: "seven"
}

// ExampleTemplate is Go's letter example.
func ExampleTemplate() {
	// Define a template.
	const letter = `
Dear {{.Name}},
{{if .Attended}}
It was a pleasure to see you at the wedding.
{{- else}}
It is a shame you couldn't make it to the wedding.
{{- end}}
{{with .Gift -}}
Thank you for the lovely {{.}}.
{{end}}
Best wishes,
Josie
`

	// Prepare some data to insert into the template.
	type Recipient struct {
		Name, Gift string
		Attended   bool
	}
	var recipients = []Recipient{
		{"Aunt Mildred", "bone china tea set", true},
		{"Uncle John", "moleskin pants", false},
		{"Cousin Rodney", "", false},
	}

	// Create a new template and parse the letter into it.
	t := template.Must(template.New("letter").Parse(letter))

	// Execute the template for each recipient.
	for _, r := range recipients {
		err := t.Execute(os.Stdout, r)
		if err != nil {
			log.Println("executing template:", err)
		}
	}
	// Output:
	// Dear Aunt Mildred,
	//
	// It was a pleasure to see you at the wedding.
	// Thank you for the lovely bone china tea set.
	//
	// Best wishes,
	// Josie
	//
	// Dear Uncle John,
	//
	// It is a shame you couldn't make it to the wedding.
	// Thank you for the lovely moleskin pants.
	//
	// Best wishes,
	// Josie
	//
	// Dear Cousin Rodney,
	//
	// It is a shame you couldn't make it to the wedding.
	//
	// Best wishes,
	// Josie
}

// ExampleTemplate_block is Go's block example.
func ExampleTemplate_block() {
	const (
		master  = `Names:{{block "list" .}}{{"\n"}}{{range .}}{{println "-" .}}{{end}}{{end}}`
		overlay = `{{define "list"}} {{join . ", "}}{{end}} `
	)
	var (
		guardians = []string{"Gamora", "Groot", "Nebula", "Rocket", "Star-Lord"}
	)
	masterTmpl, err := template.New("master").Funcs(funcs).Parse(master)
	if err != nil {
		log.Fatal(err)
	}
	overlayTmpl, err := template.Must(masterTmpl.Clone()).Parse(overlay)
	if err != nil {
		log.Fatal(err)
	}
	if err := masterTmpl.Execute(os.Stdout, guardians); err != nil {
		log.Fatal(err)
	}
	if err := overlayTmpl.Execute(os.Stdout, guardians); err != nil {
		log.Fatal(err)
	}
	// Output:
	// Names:
	// - Gamora
	// - Groot
	// - Nebula
	// - Rocket
	// - Star-Lord
	// Names: Gamora, Groot, Nebula, Rocket, Star-Lord
}

// ExampleTemplate_func is Go's function example.
func ExampleTemplate_func() {
	// First we create a FuncMap with which to register the function.
	funcMap := template.FuncMap{
		// The name "title" is what the function will be called in the template text.
		"title": strings.ToTitle,
	}

	// A simple template definition to test our function.
	// We print the input text several ways:
	// - the original
	// - title-cased
	// - title-cased and then printed with %q
	// - printed with %q and then title-cased.
	const templateText = `
Input: {{printf "%q" .}}
Output 0: {{title .}}
Output 1: {{title . | printf "%q"}}
Output 2: {{printf "%q" . | title}}
`

	// Create a template, add the function map, and parse the text.
	tmpl, err := template.New("titleTest").Funcs(funcMap).Parse(templateText)
	if err != nil {
		log.Fatalf("parsing: %s", err)
	}

	// Run the template to verify the output.
	err = tmpl.Execute(os.Stdout, "the go programming language")
	if err != nil {
		log.Fatalf("execution: %s", err)
	}
	// Output:
	// Input: "the go programming language"
	// Output 0: THE GO PROGRAMMING LANGUAGE
	// Output 1: "THE GO PROGRAMMING LANGUAGE"
	// Output 2: "THE GO PROGRAMMING LANGUAGE"
}

// ExampleTemplate_helpers associates templates and looks them up.
func ExampleTemplate_helpers() {
	root := template.New("root").Delims("<<", ">>")
	root = template.Must(root.Parse(`<<define "T1">>ONE<<end>><<define "T2">>TWO <<template "T1">><<end>>[<<template "T2">>]`))
	t3 := root.New("T3")
	t3 = template.Must(t3.Parse(`<<template "T2">>+three`))
	if err := root.ExecuteTemplate(os.Stdout, "T3", nil); err != nil {
		fmt.Println(err)
	}
	fmt.Println()
	root.Execute(os.Stdout, nil)
	fmt.Println()
	fmt.Println(root.Name(), t3.Name(), strings.Count(root.DefinedTemplates(), ","), strings.HasPrefix(root.DefinedTemplates(), "; defined templates are: "))
	names := []string{}
	for _, t := range root.Templates() {
		names = append(names, t.Name())
	}
	sortStrings(names)
	fmt.Println(names)
	if t := root.Lookup("T1"); t != nil {
		fmt.Println("found", t.Name())
	}
	fmt.Println(root.Lookup("nope") == nil)
	err := root.ExecuteTemplate(os.Stdout, "nope", nil)
	fmt.Println(err)
	tr := root.Lookup("T2").Copy()
	fmt.Println(tr.Name, tr.Root.String())
	loc, ctx := root.Lookup("T2").ErrorContext(tr.Root.Nodes[1])
	fmt.Println(loc, ctx)
	// AddParseTree with a tree from parse.Parse.
	trees, _ := parse.Parse("extra", "extra:{{.}}", "", "")
	nt, err := root.AddParseTree("extra", trees["extra"])
	fmt.Println(nt.Name(), err)
	root.ExecuteTemplate(os.Stdout, "extra", 42)
	fmt.Println()
	empty := template.New("empty")
	fmt.Printf("%q\n", empty.DefinedTemplates())
	err = empty.Execute(os.Stdout, nil)
	fmt.Println(err)
	// Output:
	// TWO ONE+three
	// [TWO ONE]
	// root T3 3 true
	// [T1 T2 T3 root]
	// found T1
	// true
	// template: no template "nope" associated with template "root"
	// T2 TWO <<template "T1">>
	// root:1:55 <<template "T1">>
	// extra <nil>
	// extra:42
	// ""
	// template: empty: "empty" is an incomplete or empty template
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// ExampleTemplate_Option shows the missingkey option.
func ExampleTemplate_Option() {
	data := map[string]any{"a": 1}
	for _, opt := range []string{"missingkey=default", "missingkey=invalid", "missingkey=zero", "missingkey=error"} {
		t := template.Must(template.New("o").Option(opt).Parse("{{.a}} {{.b}}"))
		var b strings.Builder
		err := t.Execute(&b, data)
		fmt.Printf("%s: %q %v\n", opt, b.String(), err)
	}
	t := template.Must(template.New("o").Option("missingkey=error").Parse("{{.x.y}}"))
	err := t.Execute(os.Stdout, nil)
	fmt.Println(err)
	var ee template.ExecError
	if errors.As(err, &ee) {
		fmt.Println("ExecError:", ee.Name, ee.Err != nil, ee.Unwrap() != nil, ee.Error() == err.Error())
	}
	t2 := template.Must(template.New("w").Funcs(funcs).Parse("{{fail}}"))
	err = t2.Execute(os.Stdout, nil)
	fmt.Println(err)
	if ee, ok := errors.AsType[template.ExecError](err); ok {
		fmt.Println(errors.Unwrap(ee.Err))
	}
	// Output:
	// missingkey=default: "1 <no value>" <nil>
	// missingkey=invalid: "1 <no value>" <nil>
	// missingkey=zero: "1 <no value>" <nil>
	// missingkey=error: "1 " template: o:1:9: executing "o" at <.b>: map has no entry for key "b"
	// template: o:1:4: executing "o" at <.x.y>: nil data; no entry for key "x"
	// ExecError: o true true true
	// template: w:1:2: executing "w" at <fail>: error calling fail: boom
	// boom
}

// ExampleTemplate_Clone shows that clones are independent.
func ExampleTemplate_Clone() {
	base := template.Must(template.New("base").Parse(`{{define "body"}}base body{{end}}<{{template "body"}}>`))
	c1 := template.Must(base.Clone())
	template.Must(c1.Parse(`{{define "body"}}clone body{{end}}`))
	base.Execute(os.Stdout, nil)
	fmt.Println()
	c1.Execute(os.Stdout, nil)
	fmt.Println()
	// An empty redefinition does not replace a body.
	template.Must(c1.Parse(`{{define "body"}} {{end}}`))
	c1.Execute(os.Stdout, nil)
	fmt.Println()
	// Output:
	// <base body>
	// <clone body>
	// <clone body>
}

// ExampleHTMLEscapeString shows the escapers.
func ExampleHTMLEscapeString() {
	s := "<a href=\"x\">O'Reilly & co</a> \x00 é   ="
	fmt.Println(template.HTMLEscapeString(s))
	fmt.Println(template.JSEscapeString(s))
	fmt.Println(template.HTMLEscaper(1, "<b>", 2.5))
	fmt.Println(template.JSEscaper("it's", 3))
	fmt.Println(template.URLQueryEscaper("a b", "&c"))
	var b strings.Builder
	template.HTMLEscape(&b, []byte(s))
	b.WriteString("|")
	template.JSEscape(&b, []byte(s))
	fmt.Println(b.String())
	for _, v := range []any{0, 1, "", "x", nil, []any{}, []any{1}, map[string]any{}, true, false, 0.0, Inner{}} {
		truth, ok := template.IsTrue(v)
		fmt.Print(truth, ok, " ")
	}
	fmt.Println()
	// Output:
	// &lt;a href=&#34;x&#34;&gt;O&#39;Reilly &amp; co&lt;/a&gt; � é   =
	// \u003Ca href\u003D\"x\"\u003EO\'Reilly \u0026 co\u003C/a\u003E \u0000 é \u2028 \u003D
	// 1&lt;b&gt;2.5
	// it\'s3
	// a+b%26c
	// &lt;a href=&#34;x&#34;&gt;O&#39;Reilly &amp; co&lt;/a&gt; � é   =|\u003Ca href\u003D\"x\"\u003EO\'Reilly \u0026 co\u003C/a\u003E \u0000 é \u2028 \u003D
	// false true true true false true true true false true false true true true false true true true false true false true true true
}

// ExampleParseGlob parses template files from a directory.
func ExampleParseGlob() {
	dir, err := os.MkdirTemp("", "template")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	files := map[string]string{
		"T0.tmpl": `T0 invokes T1: ({{template "T1"}})`,
		"T1.tmpl": `{{define "T1"}}T1 invokes T2: ({{template "T2"}}){{end}}`,
		"T2.tmpl": `{{define "T2"}}This is T2{{end}}`,
	}
	for _, name := range []string{"T0.tmpl", "T1.tmpl", "T2.tmpl"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0644); err != nil {
			log.Fatal(err)
		}
	}
	tmpl := template.Must(template.ParseGlob(filepath.Join(dir, "*.tmpl")))
	if err := tmpl.Execute(os.Stdout, nil); err != nil {
		log.Fatal(err)
	}
	fmt.Println()
	t2 := template.Must(template.ParseFiles(filepath.Join(dir, "T2.tmpl"), filepath.Join(dir, "T1.tmpl")))
	t2.ExecuteTemplate(os.Stdout, "T1", nil)
	fmt.Println()
	t3 := template.Must(template.New("T0.tmpl").ParseFiles(filepath.Join(dir, "T0.tmpl")))
	t3 = template.Must(t3.ParseGlob(filepath.Join(dir, "T[12].tmpl")))
	t3.Execute(os.Stdout, nil)
	fmt.Println()
	fsys := os.DirFS(dir)
	t4 := template.Must(template.ParseFS(fsys, "T0.tmpl", "T1.tmpl", "T2.tmpl"))
	t4.Execute(os.Stdout, nil)
	fmt.Println()
	t5 := template.Must(template.New("T2.tmpl").ParseFS(fsys, "T2.tmpl"))
	t5.Execute(os.Stdout, nil)
	fmt.Println()
	_, err = template.ParseGlob(filepath.Join(dir, "*.nothing"))
	fmt.Println(strings.Contains(err.Error(), "pattern matches no files"))
	_, err = template.ParseFiles()
	fmt.Println(err)
	// Output:
	// T0 invokes T1: (T1 invokes T2: (This is T2))
	// T1 invokes T2: (This is T2)
	// T0 invokes T1: (T1 invokes T2: (This is T2))
	// T0 invokes T1: (T1 invokes T2: (This is T2))
	//
	// true
	// template: no files named in call to ParseFiles
}

func BenchmarkExecute(b *testing.B) {
	d := makeData()
	t := template.Must(template.New("b").Parse(`<ul>{{range .L}}<li title="{{.}}">{{.}}</li>{{end}}</ul><p>{{.S}} {{.Inner.Y}} {{printf "%d" .I}}</p>`))
	var sb strings.Builder
	for i := 0; i < b.N; i++ {
		sb.Reset()
		t.Execute(&sb, d)
	}
}

func BenchmarkParse(b *testing.B) {
	for i := 0; i < b.N; i++ {
		template.New("p").Funcs(funcs).Parse(execCases[i%len(execCases)].text)
	}
}
