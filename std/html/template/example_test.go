// Examples for html/template, run against Go's package (example_test.go)
// and goc's (example_test.goc). goc's data are text/template Values.
package template_test

import (
	"testing"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"text/template/parse"
)

var _ = errors.New
var _ = testing.Short
var _ = filepath.Join
var _ = parse.NodeText
var _ = strings.ToUpper
var _ = fmt.Sprint
var _ = os.Stdout

func data() map[string]any {
	return map[string]any{
		"F": false, "T": true, "Z": nil,
		"U":     "javascript:alert(1)",
		"S":     "O'Reilly <b>&\"x\"",
		"H":     template.HTML("<b>bold</b> & <i>it</i>"),
		"J":     template.JS("1+2"),
		"JS":    template.JSStr("a'b"),
		"C":     template.CSS("color: red"),
		"URL":   template.URL("javascript:ok()"),
		"A":     []any{"a<b", 3, true},
		"M":     map[string]any{"k": "v<", "n": 1.5},
		"N":     42,
		"Fl":    -1.5e-7,
		"Neg":   -3,
		"Empty": "",
		"Attr":  template.HTMLAttr(` dir="ltr"`),
		"Src":   "http://x/y.png 2x, javascript:bad 1x",
		"Q":     "a?b=c&d e",
		"P":     "/path with space",
		"Expr":  "expression(alert(1))",
		"Col":   "#fff",
		"Re":    "a.b*c",
	}
}

type htmlCase struct {
	name string
	text string
}

var htmlCases = []htmlCase{
	{"text", "{{.S}}"},
	{"attr dq", "<a title=\"{{.S}}\">x</a>"},
	{"attr sq", "<a title='{{.S}}'>x</a>"},
	{"attr unquoted", "<a title={{.S}}>x</a>"},
	{"attr empty unquoted", "<a title={{.Empty}}>x</a>"},
	{"href unsafe", "<a href=\"{{.U}}\">x</a>"},
	{"href query", "<a href=\"/search?q={{.S}}&n={{.N}}\">x</a>"},
	{"href path", "<a href=\"/p/{{.P}}\">x</a>"},
	{"href trusted", "<a href=\"{{.URL}}\">x</a>"},
	{"href whole", "<a href=\"{{.Q}}\">x</a>"},
	{"href unquoted", "<a href={{.Q}}>x</a>"},
	{"data url", "<a data-url=\"{{.U}}\" data-x=\"{{.S}}\">x</a>"},
	{"srcset", "<img srcset=\"{{.Src}}\">"},
	{"script values", "<script>var a = {{.A}}, m = {{.M}}, n = {{.N}}, f = {{.Fl}}, s = {{.S}}, z = {{.Z}}, t = {{.T}}, neg = {{.Neg}};</script>"},
	{"script strings", "<script>var s = \"{{.S}}\"; var q = '{{.S}}';</script>"},
	{"script tmpl lit", "<script>var s = `x${ {{.N}} }y{{.S}}z`;</script>"},
	{"script regexp", "<script>var r = /{{.Re}}/;</script>"},
	{"script empty regexp", "<script>var r = /{{.Empty}}/;</script>"},
	{"script trusted", "<script>var j = {{.J}}; var js = {{.JS}}; var js2 = \"{{.JS}}\";</script>"},
	{"script div", "<script>var x = {{.N}} / 2;</script>"},
	{"onclick", "<button onclick=\"f({{.S}})\">x</button>"},
	{"onclick sq", "<a onclick='alert({{.S}})'>x</a>"},
	{"style attr", "<p style=\"color: {{.Col}}; background: {{.Expr}}\">x</p>"},
	{"style string", "<style>p { font-family: \"{{.S}}\" }</style>"},
	{"style url", "<style>p { background: url({{.U}}) } q { background: url('{{.P}}') }</style>"},
	{"style trusted", "<p style=\"{{.C}}\">x</p>"},
	{"html text", "{{.H}}"},
	{"html attr", "<a title=\"{{.H}}\">x</a>"},
	{"html unquoted", "<a title={{.H}}>x</a>"},
	{"html rcdata", "<textarea>{{.H}}</textarea>"},
	{"attr name", "<input {{.Attr}}><input {{.S}}><input {{\"checked\"}}><input {{\"onclick\"}}=\"x\">"},
	{"html comment", "a<!-- {{.S}} -->b"},
	{"js comments", "<script>/* {{.S}} */ var x = 1; // {{.S}}\nvar y = 2;</script>"},
	{"css comment", "<style>/* {{.S}} */ p {}</style>"},
	{"textarea", "<textarea>{{.S}}</textarea><title>{{.S}}</title>"},
	{"if branches", "{{if .T}}<a href=\"{{.U}}\">{{else}}<a title=\"{{.S}}\">{{end}}x</a>"},
	{"branch error", "{{if .T}}<a href=\"{{else}}<b>{{end}}x"},
	{"range", "<ul>{{range .A}}<li>{{.}}</li>{{end}}</ul>"},
	{"range js", "<script>var a = [{{range .A}}{{.}},{{end}}];</script>"},
	{"range break", "{{range .A}}<a href=\"{{.}}\">{{break}}{{end}}"},
	{"template call", "{{define \"v\"}}{{.}}{{end}}<a title=\"{{template \"v\" .S}}\">{{template \"v\" .S}}</a><script>var v = {{template \"v\" .S}};</script>"},
	{"template call url", "{{define \"u\"}}{{.}}{{end}}<a href=\"{{template \"u\" .U}}\">x</a>"},
	{"predefined html", "{{.S | html}} {{html .S}}"},
	{"predefined urlquery", "<a href=\"/q?{{.S | urlquery}}\">x</a>"},
	{"predefined error", "{{.S | html | print}}"},
	{"predefined unquoted", "<a title={{.S | html}}>x</a>"},
	{"unquoted error", "<a title=x\"{{.S}}\">x</a>"},
	{"end context", "<a href=\"{{.U}}"},
	{"ambiguous url", "<a href=\"{{if .T}}/foo?{{end}}{{.S}}\">x</a>"},
	{"no such template", "{{template \"missing\"}}"},
	{"script close in string", "<script>var s = \"a</script>b\"; var n = {{.N}};</script>"},
	{"meta refresh", "<meta http-equiv=\"refresh\" content=\"0; url={{.U}}\">x"},
	{"script type text", "<script type=\"text/template\">{{.S}}</script>"},
	{"script type js", "<script type=\"text/javascript\">var x = {{.S}};</script>"},
	{"doctype", "<!DOCTYPE html><p>{{.S}}</p>"},
	{"lt in text", "a < b {{.S}} <3"},
	{"print args", "{{print .S .N}} <a title=\"{{.N}} {{.F}}\">x</a>"},
	{"nil", "{{.Z}} <a title=\"{{.Z}}\">x</a> <script>var z = {{.Z}};</script>"},
	{"bad attr name", "<a \"x\"={{.S}}>"},
	{"js slash", "<script>{{if .T}}var x = 1{{end}}/{{.N}}/2</script>"},
	{"css value number", "<p style=\"width: {{.N}}px\">x</p>"},
	{"url in css string", "<p style=\"background: '{{.P}}'\">x</p>"},
}

// Example_contexts escapes values in many HTML contexts.
func Example_contexts() {
	d := data()
	for _, c := range htmlCases {
		t, err := template.New("x").Parse(c.text)
		if err != nil {
			fmt.Printf("%s: parse error: %v\n", c.name, err)
			continue
		}
		var b strings.Builder
		err = t.Execute(&b, d)
		fmt.Printf("%s: %q", c.name, b.String())
		if err != nil {
			fmt.Printf(" error: %v", err)
		}
		fmt.Println()
	}
	// Output:
	// text: "O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;"
	// attr dq: "<a title=\"O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;\">x</a>"
	// attr sq: "<a title='O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;'>x</a>"
	// attr unquoted: "<a title=O&#39;Reilly&#32;&lt;b&gt;&amp;&#34;x&#34;>x</a>"
	// attr empty unquoted: "<a title=ZgotmplZ>x</a>"
	// href unsafe: "<a href=\"#ZgotmplZ\">x</a>"
	// href query: "<a href=\"/search?q=O%27Reilly%20%3cb%3e%26%22x%22&n=42\">x</a>"
	// href path: "<a href=\"/p//path%20with%20space\">x</a>"
	// href trusted: "<a href=\"javascript:ok%28%29\">x</a>"
	// href whole: "<a href=\"a?b=c&amp;d%20e\">x</a>"
	// href unquoted: "<a href=a?b&#61;c&amp;d%20e>x</a>"
	// data url: "<a data-url=\"#ZgotmplZ\" data-x=\"O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;\">x</a>"
	// srcset: "<img srcset=\"http://x/y.png 2x,#ZgotmplZ\">"
	// script values: "<script>var a = [\"a\\u003cb\",3,true], m = {\"k\":\"v\\u003c\",\"n\":1.5}, n =  42 , f =  -1.5e-7 , s = \"O'Reilly \\u003cb\\u003e\\u0026\\\"x\\\"\", z =  null , t =  true , neg =  -3 ;</script>"
	// script strings: "<script>var s = \"O\\u0027Reilly \\u003cb\\u003e\\u0026\\u0022x\\u0022\"; var q = 'O\\u0027Reilly \\u003cb\\u003e\\u0026\\u0022x\\u0022';</script>"
	// script tmpl lit: "<script>var s = `x${  42  }yO\\u0027Reilly \\u003cb\\u003e\\u0026\\u0022x\\u0022z`;</script>"
	// script regexp: "<script>var r = /a\\.b\\*c/;</script>"
	// script empty regexp: "<script>var r = /(?:)/;</script>"
	// script trusted: "<script>var j = 1+2; var js = \"a'b\"; var js2 = \"a\\u0027b\";</script>"
	// script div: "<script>var x =  42  / 2;</script>"
	// onclick: "<button onclick=\"f(&#34;O&#39;Reilly \\u003cb\\u003e\\u0026\\&#34;x\\&#34;&#34;)\">x</button>"
	// onclick sq: "<a onclick='alert(&#34;O&#39;Reilly \\u003cb\\u003e\\u0026\\&#34;x\\&#34;&#34;)'>x</a>"
	// style attr: "<p style=\"color: #fff; background: ZgotmplZ\">x</p>"
	// style string: "<style>p { font-family: \"O\\27Reilly \\3c b\\3e\\26\\22x\\22 \" }</style>"
	// style url: "<style>p { background: url(#ZgotmplZ) } q { background: url('/path%20with%20space') }</style>"
	// style trusted: "<p style=\"color: red\">x</p>"
	// html text: "<b>bold</b> & <i>it</i>"
	// html attr: "<a title=\"bold & it\">x</a>"
	// html unquoted: "<a title=bold&#32;&&#32;it>x</a>"
	// html rcdata: "<textarea>&lt;b&gt;bold&lt;/b&gt; & &lt;i&gt;it&lt;/i&gt;</textarea>"
	// attr name: "<input  dir=\"ltr\"><input ZgotmplZ><input checked><input ZgotmplZ=\"x\">"
	// html comment: "ab"
	// js comments: "<script>   var x = 1; \nvar y = 2;</script>"
	// css comment: "<style>   p {}</style>"
	// textarea: "<textarea>O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;</textarea><title>O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;</title>"
	// if branches: "<a href=\"#ZgotmplZ\">x</a>"
	// branch error: "" error: html/template:x:1:5: {{if}} branches end in different contexts: {stateURL delimDoubleQuote urlPartNone jsCtxRegexp [] attrURL elementNone <nil>}, {stateText delimNone urlPartNone jsCtxRegexp [] attrNone elementNone <nil>}
	// range: "<ul><li>a&lt;b</li><li>3</li><li>true</li></ul>"
	// range js: "<script>var a = [\"a\\u003cb\", 3 , true ,];</script>"
	// range break: "<a href=\"a%3cb\">"
	// template call: "<a title=\"O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;\">O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;</a><script>var v = \"O'Reilly \\u003cb\\u003e\\u0026\\\"x\\\"\";</script>"
	// template call url: "<a href=\"#ZgotmplZ\">x</a>"
	// predefined html: "O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34; O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;"
	// predefined urlquery: "<a href=\"/q?O%27Reilly&#43;%3Cb%3E%26%22x%22\">x</a>"
	// predefined error: "" error: html/template:x:1:2: predefined escaper "html" disallowed in template
	// predefined unquoted: "" error: html/template:x:1:11: predefined escaper "html" disallowed in template
	// unquoted error: "" error: html/template:x: "\"" in unquoted attr: "x\""
	// end context: "" error: html/template:x: ends in a non-text context: {stateURL delimDoubleQuote urlPartNone jsCtxRegexp [] attrURL elementNone <nil>}
	// ambiguous url: "" error: html/template:x:1:32: {{.S}} appears in an ambiguous context within a URL
	// no such template: "" error: html/template:x:1:11: no such template "missing"
	// script close in string: "<script>var s = \"a\\x3C/script>b\"; var n =  42 ;</script>"
	// meta refresh: "<meta http-equiv=\"refresh\" content=\"0; url=#ZgotmplZ\">x"
	// script type text: "<script type=\"text/template\">O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;</script>"
	// script type js: "<script type=\"text/javascript\">var x = \"O'Reilly \\u003cb\\u003e\\u0026\\\"x\\\"\";</script>"
	// doctype: "<!DOCTYPE html><p>O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;</p>"
	// lt in text: "a &lt; b O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34; &lt;3"
	// print args: "O&#39;Reilly &lt;b&gt;&amp;&#34;x&#34;42 <a title=\"42 false\">x</a>"
	// nil: " <a title=\"\">x</a> <script>var z =  null ;</script>"
	// bad attr name: "" error: html/template:x: "\"" in attribute name: " \"x\"="
	// js slash: "" error: html/template:x: '/' could start a division or regexp: "/"
	// css value number: "<p style=\"width: 42px\">x</p>"
	// url in css string: "<p style=\"background: '\\2fpath with space'\">x</p>"
}

// Example is Go's web page example.
func Example() {
	const tpl = `
<!DOCTYPE html>
<html>
	<head>
		<meta charset="UTF-8">
		<title>{{.Title}}</title>
	</head>
	<body>
		{{range .Items}}<div>{{ . }}</div>{{else}}<div><strong>no rows</strong></div>{{end}}
	</body>
</html>`

	t, err := template.New("webpage").Parse(tpl)
	if err != nil {
		panic(err)
	}
	err = t.Execute(os.Stdout, map[string]any{"Title": "My page", "Items": []any{"My photos", "My blog"}})
	if err != nil {
		panic(err)
	}
	err = t.Execute(os.Stdout, map[string]any{"Title": "My another page", "Items": []any{}})
	if err != nil {
		panic(err)
	}
	// Output:
	// <!DOCTYPE html>
	// <html>
	// 	<head>
	// 		<meta charset="UTF-8">
	// 		<title>My page</title>
	// 	</head>
	// 	<body>
	// 		<div>My photos</div><div>My blog</div>
	// 	</body>
	// </html>
	// <!DOCTYPE html>
	// <html>
	// 	<head>
	// 		<meta charset="UTF-8">
	// 		<title>My another page</title>
	// 	</head>
	// 	<body>
	// 		<div><strong>no rows</strong></div>
	// 	</body>
	// </html>
}

// Example_autoescaping is Go's autoescaping example.
func Example_autoescaping() {
	t, err := template.New("foo").Parse(`{{define "T"}}Hello, {{.}}!{{end}}`)
	if err != nil {
		panic(err)
	}
	err = t.ExecuteTemplate(os.Stdout, "T", "<script>alert('you have been pwned')</script>")
	if err != nil {
		panic(err)
	}
	fmt.Println()
	// Output:
	// Hello, &lt;script&gt;alert(&#39;you have been pwned&#39;)&lt;/script&gt;!
}

// Example_escape is Go's escaping functions example.
func Example_escape() {
	const s = `"Fran & Freddie's Diner" <tasty@example.com>`
	v := []any{`"Fran & Freddie's Diner"`, 32, `<tasty@example.com>`}

	fmt.Println(template.HTMLEscapeString(s))
	template.HTMLEscape(os.Stdout, []byte(s))
	fmt.Fprintln(os.Stdout, "")
	fmt.Println(template.HTMLEscaper(v...))

	fmt.Println(template.JSEscapeString(s))
	template.JSEscape(os.Stdout, []byte(s))
	fmt.Fprintln(os.Stdout, "")
	fmt.Println(template.JSEscaper(v...))

	fmt.Println(template.URLQueryEscaper(v...))
	truth, ok := template.IsTrue("x")
	fmt.Println(truth, ok)
	// Output:
	// &#34;Fran &amp; Freddie&#39;s Diner&#34; &lt;tasty@example.com&gt;
	// &#34;Fran &amp; Freddie&#39;s Diner&#34; &lt;tasty@example.com&gt;
	// &#34;Fran &amp; Freddie&#39;s Diner&#34;32&lt;tasty@example.com&gt;
	// \"Fran \u0026 Freddie\'s Diner\" \u003Ctasty@example.com\u003E
	// \"Fran \u0026 Freddie\'s Diner\" \u003Ctasty@example.com\u003E
	// \"Fran \u0026 Freddie\'s Diner\"32\u003Ctasty@example.com\u003E
	// %22Fran+%26+Freddie%27s+Diner%2232%3Ctasty%40example.com%3E
	// true true
}

// ExampleTemplate_Delims is Go's delimiters example.
func ExampleTemplate_Delims() {
	const text = "<<.Greeting>> {{.Name}}"
	data := map[string]any{"Greeting": "Hello", "Name": "Joe"}
	t := template.Must(template.New("tpl").Delims("<<", ">>").Parse(text))
	err := t.Execute(os.Stdout, data)
	if err != nil {
		panic(err)
	}
	fmt.Println()
	// Output:
	// Hello {{.Name}}
}

// ExampleTemplate_helpers exercises the template set methods.
func ExampleTemplate_helpers() {
	funcs := template.FuncMap{"up": strings.ToUpper}
	root := template.Must(template.New("root").Funcs(funcs).Option("missingkey=zero").Parse(`{{define "a"}}<b>{{up .}}</b>{{end}}<p>{{template "a" .}}</p>`))
	c := template.Must(root.Clone())
	template.Must(c.Parse(`{{define "a"}}<i>{{.}}</i>{{end}}`))
	b := root.New("b")
	template.Must(b.Parse(`<a href="{{.}}">{{template "a" .}}</a>`))
	root.Execute(os.Stdout, "x<y")
	fmt.Println()
	c.Execute(os.Stdout, "x<y")
	fmt.Println()
	root.ExecuteTemplate(os.Stdout, "b", "javascript:z")
	fmt.Println()
	fmt.Println(root.Name(), b.Name(), root.Lookup("a") != nil, root.Lookup("zz") == nil)
	names := []string{}
	for _, t := range root.Templates() {
		names = append(names, t.Name())
	}
	sortStrings(names)
	fmt.Println(names, strings.Count(root.DefinedTemplates(), ","))
	_, err := root.Parse("x")
	fmt.Println(err)
	_, err = root.Clone()
	fmt.Println(err)
	err = root.ExecuteTemplate(os.Stdout, "nope", nil)
	fmt.Println(err)
	trees, _ := parse.Parse("t", "<a title={{.}}>", "", "")
	n := template.New("n")
	n2, err := n.AddParseTree("t", trees["t"])
	fmt.Println(n2.Name(), err)
	n.ExecuteTemplate(os.Stdout, "t", "a b")
	fmt.Println()
	e := template.Must(template.New("e").Parse(`<a href="{{.}}`))
	err = e.Execute(os.Stdout, "x")
	fmt.Println(err)
	var he *template.Error
	if errors.As(err, &he) {
		fmt.Println(he.ErrorCode == template.ErrEndContext, he.Name, he.Line, he.Description != "", he.Node == nil)
	}
	e2 := template.Must(template.New("e2").Parse("{{if .}}<a href=\"{{else}}x{{end}}"))
	err = e2.Execute(os.Stdout, true)
	fmt.Println(err)
	if errors.As(err, &he) {
		fmt.Println(he.ErrorCode == template.ErrBranchEnd, he.Node != nil)
	}
	codes := []template.ErrorCode{template.OK, template.ErrAmbigContext, template.ErrBadHTML, template.ErrBranchEnd, template.ErrEndContext, template.ErrNoSuchTemplate, template.ErrOutputContext, template.ErrPartialCharset, template.ErrPartialEscape, template.ErrRangeLoopReentry, template.ErrSlashAmbig, template.ErrPredefinedEscaper, template.ErrJSTemplate}
	fmt.Println(len(codes), int(template.ErrJSTemplate))
	// Output:
	// <p><b>X&lt;Y</b></p>
	// <p><i>x&lt;y</i></p>
	// <a href="#ZgotmplZ"><b>JAVASCRIPT:Z</b></a>
	// root b true true
	// [a b root] 2
	// html/template: cannot Parse after Execute
	// html/template: cannot Clone "root" after it has executed
	// html/template: "nope" is undefined
	// t <nil>
	// <a title=a&#32;b>
	// html/template:e: ends in a non-text context: {stateURL delimDoubleQuote urlPartNone jsCtxRegexp [] attrURL elementNone <nil>}
	// true e 0 true true
	// html/template:e2:1:5: {{if}} branches end in different contexts: {stateURL delimDoubleQuote urlPartNone jsCtxRegexp [] attrURL elementNone <nil>}, {stateText delimNone urlPartNone jsCtxRegexp [] attrNone elementNone <nil>}
	// true true
	// 13 12
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// ExampleParseGlob parses template files.
func ExampleParseGlob() {
	dir, err := os.MkdirTemp("", "htmltemplate")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	os.WriteFile(filepath.Join(dir, "a.tmpl"), []byte(`<p title="{{.}}">{{template "b.tmpl" .}}</p>`), 0644)
	os.WriteFile(filepath.Join(dir, "b.tmpl"), []byte(`<b>{{.}}</b>`), 0644)
	t := template.Must(template.ParseGlob(filepath.Join(dir, "*.tmpl")))
	t.Execute(os.Stdout, "<&>")
	fmt.Println()
	t2 := template.Must(template.ParseFiles(filepath.Join(dir, "a.tmpl"), filepath.Join(dir, "b.tmpl")))
	t2.Execute(os.Stdout, "x")
	fmt.Println()
	t3 := template.Must(template.New("a.tmpl").ParseFiles(filepath.Join(dir, "a.tmpl")))
	t3 = template.Must(t3.ParseGlob(filepath.Join(dir, "b.*")))
	t3.Execute(os.Stdout, "y")
	fmt.Println()
	fsys := os.DirFS(dir)
	t4 := template.Must(template.ParseFS(fsys, "*.tmpl"))
	t4.Execute(os.Stdout, "z")
	fmt.Println()
	t5 := template.Must(template.New("b.tmpl").ParseFS(fsys, "b.tmpl"))
	t5.Execute(os.Stdout, "w")
	fmt.Println()
	_, err = template.ParseFiles()
	fmt.Println(err)
	_, err = template.ParseGlob(filepath.Join(dir, "*.none"))
	fmt.Println(strings.Contains(err.Error(), "pattern matches no files"))
	// Output:
	// <p title="&lt;&amp;&gt;"><b>&lt;&amp;&gt;</b></p>
	// <p title="x"><b>x</b></p>
	// <p title="y"><b>y</b></p>
	// <p title="z"><b>z</b></p>
	// <b>w</b>
	// html/template: no files named in call to ParseFiles
	// true
}

// ExampleHTML shows the trusted content types.
func ExampleHTML() {
	t := template.Must(template.New("c").Parse(`{{.H}} <a href="{{.U}}" style="{{.C}}" {{.A}} srcset="{{.SS}}" onclick="{{.J}}; f('{{.JS}}')">x</a>`))
	t.Execute(os.Stdout, map[string]any{
		"H":  template.HTML("<em>hi</em>"),
		"U":  template.URL("javascript:void(0)"),
		"C":  template.CSS("color:blue"),
		"A":  template.HTMLAttr(`id="me"`),
		"SS": template.Srcset("a.png 1x, b.png 2x"),
		"J":  template.JS("go()"),
		"JS": template.JSStr("it\\'s"),
	})
	fmt.Println()
	// Output:
	// <em>hi</em> <a href="javascript:void%280%29" style="color:blue" id="me" srcset="a.png 1x, b.png 2x" onclick="go(); f('it\\u0027s')">x</a>
}

func BenchmarkExecute(b *testing.B) {
	d := data()
	t := template.Must(template.New("b").Parse(`<ul>{{range .A}}<li title="{{.}}">{{.}}</li>{{end}}</ul><p>{{.S}} <a href="/q?x={{.N}}">x</a></p><script>var m = {{.M}};</script>`))
	var sb strings.Builder
	for i := 0; i < b.N; i++ {
		sb.Reset()
		t.Execute(&sb, d)
	}
}
