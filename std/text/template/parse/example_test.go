// Examples for text/template/parse, run against Go's package
// (example_test.go) and goc's (example_test.goc). The template table is
// mostly the one of Go's parse_test.go.
package parse_test

import (
	"fmt"
	"strings"
	"text/template/parse"
)

var cases = []string{
	"",
	"{{/*\n\n\n*/}}",
	" \t\n",
	"some text",
	"{{}}",
	"{{.X}}",
	"{{printf}}",
	"{{$}}",
	"{{with $x := 3}}{{$x 23}}{{end}}",
	"{{$.I}}",
	"{{printf `%d` 23}}",
	"{{.X|.Y}}",
	"{{$x := .X|.Y}}",
	"{{.X (.Y .Z) (.A | .B .C) (.E)}}",
	"{{(.Y .Z).Field}}",
	"{{if .X}}hello{{end}}",
	"{{if .X}}true{{else}}false{{end}}",
	"{{if .X}}true{{else if .Y}}false{{end}}",
	"+{{if .X}}X{{else if .Y}}Y{{else if .Z}}Z{{end}}+",
	"{{range .X}}hello{{end}}",
	"{{range .X.Y.Z}}hello{{end}}",
	"{{range .X}}hello{{range .Y}}goodbye{{end}}{{end}}",
	"{{range .X}}true{{else}}false{{end}}",
	"{{range .X|.M}}true{{else}}false{{end}}",
	"{{range $x := .SI}}{{.}}{{end}}",
	"{{range $x, $y := .SI}}{{.}}{{end}}",
	"{{range .SI}}{{.}}{{break}}{{end}}",
	"{{range .SI}}{{.}}{{continue}}{{end}}",
	"{{range .SI 1 -3.2i true false 'a' nil}}{{end}}",
	"{{template `x`}}",
	"{{template `x` .Y}}",
	"{{with .X}}hello{{else}}goodbye{{end}}",
	"{{with .X}}hello{{else with .Y}}goodbye{{end}}",
	"{{with .X}}X{{else with .Y}}Y{{else with .Z}}Z{{end}}",
	"x \r\n\t{{- 3}}",
	"{{3 -}}\n\n\ty",
	"x \r\n\t{{- 3 -}}\n\n\ty",
	"x\n{{-  3   -}}\ny",
	"x \r\n\t{{- /* hi */}}",
	"{{/* hi */ -}}\n\n\ty",
	"x \r\n\t{{- /* */ -}}\n\n\ty",
	"{{block \"foo\" .}}hello{{end}}",
	"{{ $x \n := \n 1 \n }}",
	"{{\n}}",
	"{{\n\"x\"\n|\nprintf\n}}",
	"{{-\n/*\nhello\n*/\n-}}",
	"{{range .SI}}{{.}}{{ continue }}{{end}}",
	"hello{{range",
	"{{end}}",
	"{{else}}",
	"{{if .X}}hello{{end}}{{else}}",
	"{{if .X}}1{{else}}2{{else}}3{{end}}",
	"hello{{range .x}}",
	"hello{{range .x}}{{else}}",
	"hello{{undefined}}",
	"{{$x}}",
	"{{with $x := 4}}{{end}}{{$x}}",
	"{{template $v}}",
	"{{with $x.Y := 4}}{{end}}",
	"{{template .X}}",
	"{{printf 3, 4}}",
	"{{with $v, $u := 3}}{{end}}",
	"{{range $u, $v, $w := 3}}{{end}}",
	"{{printf (printf .).}}",
	"{{printf 3`x`}}",
	"{{printf `x`.}}",
	"{{if .X}}a{{else if .Y}}b{{end}}{{end}}",
	"{{range .}}{{end}} {{break}}",
	"{{range .}}{{else}}{{continue}}{{end}}",
	"{{$x := 0}}{{$x}}",
	"{{$x += 1}}{{$x}}",
	"{{$x ! 2}}{{$x}}",
	"{{range $x := $y := 3}}{{end}}",
	"{{$x:=.}}{{$x!2}}",
	"{{$x:=.}}{{$x+2}}",
	"{{$x:=.}}{{$x +2}}",
	"{{range $x = 0}}{{$x}}{{end}}",
	"{{1.E}}",
	"{{true.E}}",
	"{{'a'.any}}",
	"{{\"hello\".guys}}",
	"{{..E}}",
	"{{nil.E}}",
	"{{12|.}}",
	"{{.|12|printf}}",
	"{{.|printf|\"error\"}}",
	"{{printf \"%d\" ( ) }}",
	"{{define \"a\"}}A{{end}}{{define \"a\"}}B{{end}}",
	"{{define \"a\"}}A{{end}}{{define \"a\"}} {{end}}x",
	"{{define `a`}}{{.X}}{{end}}{{template `a` .}}",
	"line1\nline2{{if\n.X}}{{.Y\n}}",
	"{{\"\\x\"}}",
	"{{'ab'}}",
	"{{0x1_0}} {{1e3}} {{0b101}} {{0o17}} {{1+2i}} {{-0}} {{3.5}} {{99999999999999999999}}",
	"{{.X | printf `%s`",
	"{{`unterminated}}",
	"{{\"unterminated}}",
	"{{ /* comment */ }}",
	"{{(1}}",
	"{{1)}}",
	"{{#}}",
	"{{.X.}}",
}

var funcs = map[string]any{"printf": fmt.Sprintf, "contains": strings.Contains}

// ExampleParse parses each template and prints its tree or the error.
func ExampleParse() {
	for i, text := range cases {
		trees, err := parse.Parse("t", text, "", "", funcs)
		if err != nil {
			fmt.Printf("%d: error: %v\n", i, err)
			continue
		}
		names := []string{}
		for name := range trees {
			names = append(names, name)
		}
		sortStrings(names)
		for _, name := range names {
			tr := trees[name]
			fmt.Printf("%d: %s [%s/%s]: %q\n", i, name, tr.Name, tr.ParseName, tr.Root.String())
		}
	}
	// Output:
	// 0: t [t/t]: ""
	// 1: t [t/t]: ""
	// 2: t [t/t]: " \t\n"
	// 3: t [t/t]: "some text"
	// 4: error: template: t:1: missing value for command
	// 5: t [t/t]: "{{.X}}"
	// 6: t [t/t]: "{{printf}}"
	// 7: t [t/t]: "{{$}}"
	// 8: t [t/t]: "{{with $x := 3}}{{$x 23}}{{end}}"
	// 9: t [t/t]: "{{$.I}}"
	// 10: t [t/t]: "{{printf `%d` 23}}"
	// 11: t [t/t]: "{{.X | .Y}}"
	// 12: t [t/t]: "{{$x := .X | .Y}}"
	// 13: t [t/t]: "{{.X (.Y .Z) (.A | .B .C) (.E)}}"
	// 14: t [t/t]: "{{(.Y .Z).Field}}"
	// 15: t [t/t]: "{{if .X}}hello{{end}}"
	// 16: t [t/t]: "{{if .X}}true{{else}}false{{end}}"
	// 17: t [t/t]: "{{if .X}}true{{else}}{{if .Y}}false{{end}}{{end}}"
	// 18: t [t/t]: "+{{if .X}}X{{else}}{{if .Y}}Y{{else}}{{if .Z}}Z{{end}}{{end}}{{end}}+"
	// 19: t [t/t]: "{{range .X}}hello{{end}}"
	// 20: t [t/t]: "{{range .X.Y.Z}}hello{{end}}"
	// 21: t [t/t]: "{{range .X}}hello{{range .Y}}goodbye{{end}}{{end}}"
	// 22: t [t/t]: "{{range .X}}true{{else}}false{{end}}"
	// 23: t [t/t]: "{{range .X | .M}}true{{else}}false{{end}}"
	// 24: t [t/t]: "{{range $x := .SI}}{{.}}{{end}}"
	// 25: t [t/t]: "{{range $x, $y := .SI}}{{.}}{{end}}"
	// 26: t [t/t]: "{{range .SI}}{{.}}{{break}}{{end}}"
	// 27: t [t/t]: "{{range .SI}}{{.}}{{continue}}{{end}}"
	// 28: t [t/t]: "{{range .SI 1 -3.2i true false 'a' nil}}{{end}}"
	// 29: t [t/t]: "{{template \"x\"}}"
	// 30: t [t/t]: "{{template \"x\" .Y}}"
	// 31: t [t/t]: "{{with .X}}hello{{else}}goodbye{{end}}"
	// 32: t [t/t]: "{{with .X}}hello{{else}}{{with .Y}}goodbye{{end}}{{end}}"
	// 33: t [t/t]: "{{with .X}}X{{else}}{{with .Y}}Y{{else}}{{with .Z}}Z{{end}}{{end}}{{end}}"
	// 34: t [t/t]: "x{{3}}"
	// 35: t [t/t]: "{{3}}y"
	// 36: t [t/t]: "x{{3}}y"
	// 37: t [t/t]: "x{{3}}y"
	// 38: t [t/t]: "x"
	// 39: t [t/t]: "y"
	// 40: t [t/t]: "xy"
	// 41: foo [foo/t]: "hello"
	// 41: t [t/t]: "{{template \"foo\" .}}"
	// 42: t [t/t]: "{{$x := 1}}"
	// 43: error: template: t:2: missing value for command
	// 44: t [t/t]: "{{\"x\" | printf}}"
	// 45: t [t/t]: ""
	// 46: t [t/t]: "{{range .SI}}{{.}}{{continue}}{{end}}"
	// 47: error: template: t:1: unclosed action
	// 48: error: template: t:1: unexpected {{end}}
	// 49: error: template: t:1: unexpected {{else}}
	// 50: error: template: t:1: unexpected {{else}}
	// 51: error: template: t:1: expected end; found {{else}}
	// 52: error: template: t:1: unexpected EOF
	// 53: error: template: t:1: unexpected EOF
	// 54: error: template: t:1: function "undefined" not defined
	// 55: error: template: t:1: undefined variable "$x"
	// 56: error: template: t:1: undefined variable "$x"
	// 57: error: template: t:1: unexpected "$v" in template clause
	// 58: error: template: t:1: undefined variable "$x"
	// 59: error: template: t:1: unexpected ".X" in template clause
	// 60: error: template: t:1: unexpected "," in operand
	// 61: error: template: t:1: too many declarations in with
	// 62: error: template: t:1: too many declarations in range
	// 63: error: template: t:1: unexpected <.> in operand
	// 64: error: template: t:1: unexpected "`x`" in operand
	// 65: error: template: t:1: unexpected <.> in operand
	// 66: error: template: t:1: unexpected {{end}}
	// 67: error: template: t:1: {{break}} outside {{range}}
	// 68: error: template: t:1: {{continue}} outside {{range}}
	// 69: t [t/t]: "{{$x := 0}}{{$x}}"
	// 70: error: template: t:1: undefined variable "$x"
	// 71: error: template: t:1: undefined variable "$x"
	// 72: error: template: t:1: undefined variable "$y"
	// 73: error: template: t:1: bad character U+0021 '!'
	// 74: error: template: t:1: bad character U+002B '+'
	// 75: t [t/t]: "{{$x := .}}{{$x +2}}"
	// 76: t [t/t]: "{{range $x = 0}}{{$x}}{{end}}"
	// 77: error: template: t:1: illegal number syntax: "1.E"
	// 78: error: template: t:1: unexpected . after term "true"
	// 79: error: template: t:1: unexpected . after term "'a'"
	// 80: error: template: t:1: unexpected . after term "\"hello\""
	// 81: error: template: t:1: unexpected . after term "."
	// 82: error: template: t:1: unexpected . after term "nil"
	// 83: error: template: t:1: non executable command in pipeline stage 2
	// 84: error: template: t:1: non executable command in pipeline stage 2
	// 85: error: template: t:1: non executable command in pipeline stage 3
	// 86: error: template: t:1: missing value for parenthesized pipeline
	// 87: error: template: t:1: template: multiple definition of template "a"
	// 88: a [a/t]: "A"
	// 88: t [t/t]: "x"
	// 89: a [a/t]: "{{.X}}"
	// 89: t [t/t]: "{{template \"a\" .}}"
	// 90: error: template: t:4: unexpected EOF
	// 91: error: template: t:1: invalid syntax
	// 92: error: template: t:1: malformed character constant: 'ab'
	// 93: error: template: t:1: integer overflow: "99999999999999999999"
	// 94: error: template: t:1: unclosed action
	// 95: error: template: t:1: unterminated raw quoted string
	// 96: error: template: t:1: unterminated quoted string
	// 97: error: template: t:1: unexpected "/" in command
	// 98: error: template: t:1: unclosed left paren
	// 99: error: template: t:1: unexpected right paren
	// 100: error: template: t:1: unexpected "#" in command
	// 101: error: template: t:1: unexpected <.> in operand
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func typeName(t parse.NodeType) string {
	switch t {
	case parse.NodeText:
		return "Text"
	case parse.NodeAction:
		return "Action"
	case parse.NodeBool:
		return "Bool"
	case parse.NodeChain:
		return "Chain"
	case parse.NodeCommand:
		return "Command"
	case parse.NodeDot:
		return "Dot"
	case parse.NodeField:
		return "Field"
	case parse.NodeIdentifier:
		return "Identifier"
	case parse.NodeIf:
		return "If"
	case parse.NodeList:
		return "List"
	case parse.NodeNil:
		return "Nil"
	case parse.NodeNumber:
		return "Number"
	case parse.NodePipe:
		return "Pipe"
	case parse.NodeRange:
		return "Range"
	case parse.NodeString:
		return "String"
	case parse.NodeTemplate:
		return "Template"
	case parse.NodeVariable:
		return "Variable"
	case parse.NodeWith:
		return "With"
	case parse.NodeComment:
		return "Comment"
	case parse.NodeBreak:
		return "Break"
	case parse.NodeContinue:
		return "Continue"
	}
	return "?"
}

func line(depth int, t parse.NodeType, pos parse.Pos, extra string) {
	fmt.Printf("%s%s@%d %s\n", strings.Repeat("  ", depth), typeName(t), int(pos), extra)
}

func dumpPipe(depth int, p *parse.PipeNode) {
	line(depth, p.Type(), p.Position(), fmt.Sprintf("line=%d assign=%v decl=%d %q", p.Line, p.IsAssign, len(p.Decl), p.String()))
	for _, v := range p.Decl {
		line(depth+1, v.Type(), v.Position(), strings.Join(v.Ident, ","))
	}
	for _, c := range p.Cmds {
		line(depth+1, c.Type(), c.Position(), fmt.Sprintf("args=%d", len(c.Args)))
		for _, a := range c.Args {
			dump(depth+2, a)
		}
	}
}

func dumpBranch(depth int, b *parse.BranchNode) {
	line(depth, b.Type(), b.Position(), fmt.Sprintf("line=%d else=%v", b.Line, b.ElseList != nil))
	dumpPipe(depth+1, b.Pipe)
	dumpList(depth+1, b.List)
	if b.ElseList != nil {
		dumpList(depth+1, b.ElseList)
	}
}

func dumpList(depth int, x *parse.ListNode) {
	line(depth, x.Type(), x.Position(), fmt.Sprintf("nodes=%d", len(x.Nodes)))
	for _, c := range x.Nodes {
		dump(depth+1, c)
	}
}

// dump prints a node and its children.
func dump(depth int, n parse.Node) {
	switch x := n.(type) {
	case *parse.ListNode:
		dumpList(depth, x)
	case *parse.TextNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("%q", x.Text))
	case *parse.CommentNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("%q", x.Text))
	case *parse.ActionNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("line=%d", x.Line))
		dumpPipe(depth+1, x.Pipe)
	case *parse.PipeNode:
		dumpPipe(depth, x)
	case *parse.IfNode:
		dumpBranch(depth, &x.BranchNode)
	case *parse.RangeNode:
		dumpBranch(depth, &x.BranchNode)
	case *parse.WithNode:
		dumpBranch(depth, &x.BranchNode)
	case *parse.BreakNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("line=%d", x.Line))
	case *parse.ContinueNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("line=%d", x.Line))
	case *parse.TemplateNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("line=%d name=%q", x.Line, x.Name))
		if x.Pipe != nil {
			dumpPipe(depth+1, x.Pipe)
		}
	case *parse.FieldNode:
		line(depth, x.Type(), x.Position(), strings.Join(x.Ident, ","))
	case *parse.VariableNode:
		line(depth, x.Type(), x.Position(), strings.Join(x.Ident, ","))
	case *parse.IdentifierNode:
		line(depth, x.Type(), x.Position(), x.Ident)
	case *parse.ChainNode:
		line(depth, x.Type(), x.Position(), strings.Join(x.Field, ","))
		dump(depth+1, x.Node)
	case *parse.BoolNode:
		line(depth, x.Type(), x.Position(), fmt.Sprint(x.True))
	case *parse.StringNode:
		line(depth, x.Type(), x.Position(), x.Quoted+" "+x.Text)
	case *parse.NumberNode:
		line(depth, x.Type(), x.Position(), fmt.Sprintf("%s int=%v:%d uint=%v:%d float=%v:%g complex=%v:%g,%g", x.Text, x.IsInt, x.Int64, x.IsUint, x.Uint64, x.IsFloat, x.Float64, x.IsComplex, real(x.Complex128), imag(x.Complex128)))
	case *parse.DotNode:
		line(depth, x.Type(), x.Position(), x.String())
	case *parse.NilNode:
		line(depth, x.Type(), x.Position(), x.String())
	default:
		line(depth, x.Type(), x.Position(), "?")
	}
}

var dumpCases = []string{
	"a{{.X.Y}}b{{/* c */}}",
	"{{if $v := .A}}{{$v}}{{else if .B}}b{{else}}c{{end}}",
	"{{range $i, $e := .L}}{{$i}}={{$e.N}}{{break}}{{continue}}{{end}}",
	"{{with .W}}{{.}}{{else}}{{nil | printf}}{{end}}",
	"{{template \"x\" (printf \"%d\" 1)}}{{template \"y\"}}",
	"{{(.F 1).G.H}} {{$.A}} {{true}} {{\"s\"}} {{'x'}} {{1.5e3}} {{0x10}} {{-7}} {{2i}} {{1+2i}}",
	"{{$x = 4}}",
}

// ExampleTree dumps the parse trees, with comments kept.
func ExampleTree() {
	for _, text := range dumpCases {
		tr := parse.New("dump")
		tr.Mode = parse.ParseComments
		treeSet := map[string]*parse.Tree{}
		vars := "{{$x := 0}}"
		_, err := tr.Parse(vars+text, "", "", treeSet, funcs)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println(tr.Name, tr.ParseName, tr.Mode == parse.ParseComments, len(treeSet))
		dumpList(0, tr.Root)
	}
	// Output:
	// dump dump true 1
	// List@0 nodes=5
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   Text@11 "a"
	//   Action@14 line=1
	//     Pipe@14 line=1 assign=false decl=0 ".X.Y"
	//       Command@14 args=1
	//         Field@16 X,Y
	//   Text@20 "b"
	//   Comment@23 "/* c */"
	// dump dump true 1
	// List@0 nodes=2
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   If@16 line=1 else=true
	//     Pipe@16 line=1 assign=false decl=1 "$v := .A"
	//       Variable@16 $v
	//       Command@22 args=1
	//         Field@22 A
	//     List@26 nodes=1
	//       Action@28 line=1
	//         Pipe@28 line=1 assign=false decl=0 "$v"
	//           Command@28 args=1
	//             Variable@28 $v
	//     List@39 nodes=1
	//       If@42 line=1 else=true
	//         Pipe@42 line=1 assign=false decl=0 ".B"
	//           Command@42 args=1
	//             Field@42 B
	//         List@46 nodes=1
	//           Text@46 "b"
	//         List@55 nodes=1
	//           Text@55 "c"
	// dump dump true 1
	// List@0 nodes=2
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   Range@19 line=1 else=false
	//     Pipe@19 line=1 assign=false decl=2 "$i, $e := .L"
	//       Variable@19 $i
	//       Variable@23 $e
	//       Command@29 args=1
	//         Field@29 L
	//     List@33 nodes=5
	//       Action@35 line=1
	//         Pipe@35 line=1 assign=false decl=0 "$i"
	//           Command@35 args=1
	//             Variable@35 $i
	//       Text@39 "="
	//       Action@42 line=1
	//         Pipe@42 line=1 assign=false decl=0 "$e.N"
	//           Command@42 args=1
	//             Variable@44 $e,N
	//       Break@50 line=1
	//       Continue@59 line=1
	// dump dump true 1
	// List@0 nodes=2
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   With@18 line=1 else=true
	//     Pipe@18 line=1 assign=false decl=0 ".W"
	//       Command@18 args=1
	//         Field@18 W
	//     List@22 nodes=1
	//       Action@24 line=1
	//         Pipe@24 line=1 assign=false decl=0 "."
	//           Command@24 args=1
	//             Dot@24 .
	//     List@35 nodes=1
	//       Action@37 line=1
	//         Pipe@37 line=1 assign=false decl=0 "nil | printf"
	//           Command@37 args=1
	//             Nil@37 nil
	//           Command@43 args=1
	//             Identifier@43 printf
	// dump dump true 1
	// List@0 nodes=3
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   Template@22 line=1 name="x"
	//     Pipe@26 line=1 assign=false decl=0 "(printf \"%d\" 1)"
	//       Command@26 args=1
	//         Pipe@27 line=1 assign=false decl=0 "printf \"%d\" 1"
	//           Command@27 args=3
	//             Identifier@27 printf
	//             String@34 "%d" %d
	//             Number@39 1 int=true:1 uint=true:1 float=true:1 complex=false:0,0
	//   Template@54 line=1 name="y"
	// dump dump true 1
	// List@0 nodes=20
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   Action@13 line=1
	//     Pipe@13 line=1 assign=false decl=0 "(.F 1).G.H"
	//       Command@13 args=1
	//         Chain@19 G,H
	//           Pipe@14 line=1 assign=false decl=0 ".F 1"
	//             Command@14 args=2
	//               Field@14 F
	//               Number@17 1 int=true:1 uint=true:1 float=true:1 complex=false:0,0
	//   Text@25 " "
	//   Action@28 line=1
	//     Pipe@28 line=1 assign=false decl=0 "$.A"
	//       Command@28 args=1
	//         Variable@29 $,A
	//   Text@33 " "
	//   Action@36 line=1
	//     Pipe@36 line=1 assign=false decl=0 "true"
	//       Command@36 args=1
	//         Bool@36 true
	//   Text@42 " "
	//   Action@45 line=1
	//     Pipe@45 line=1 assign=false decl=0 "\"s\""
	//       Command@45 args=1
	//         String@45 "s" s
	//   Text@50 " "
	//   Action@53 line=1
	//     Pipe@53 line=1 assign=false decl=0 "'x'"
	//       Command@53 args=1
	//         Number@53 'x' int=true:120 uint=true:120 float=true:120 complex=false:0,0
	//   Text@58 " "
	//   Action@61 line=1
	//     Pipe@61 line=1 assign=false decl=0 "1.5e3"
	//       Command@61 args=1
	//         Number@61 1.5e3 int=true:1500 uint=true:1500 float=true:1500 complex=false:0,0
	//   Text@68 " "
	//   Action@71 line=1
	//     Pipe@71 line=1 assign=false decl=0 "0x10"
	//       Command@71 args=1
	//         Number@71 0x10 int=true:16 uint=true:16 float=true:16 complex=false:0,0
	//   Text@77 " "
	//   Action@80 line=1
	//     Pipe@80 line=1 assign=false decl=0 "-7"
	//       Command@80 args=1
	//         Number@80 -7 int=true:-7 uint=false:0 float=true:-7 complex=false:0,0
	//   Text@84 " "
	//   Action@87 line=1
	//     Pipe@87 line=1 assign=false decl=0 "2i"
	//       Command@87 args=1
	//         Number@87 2i int=false:0 uint=false:0 float=false:0 complex=true:0,2
	//   Text@91 " "
	//   Action@94 line=1
	//     Pipe@94 line=1 assign=false decl=0 "1+2i"
	//       Command@94 args=1
	//         Number@94 1+2i int=false:0 uint=false:0 float=false:0 complex=true:1,2
	// dump dump true 1
	// List@0 nodes=2
	//   Action@2 line=1
	//     Pipe@2 line=1 assign=false decl=1 "$x := 0"
	//       Variable@2 $x
	//       Command@8 args=1
	//         Number@8 0 int=true:0 uint=true:0 float=true:0 complex=false:0,0
	//   Action@13 line=1
	//     Pipe@13 line=1 assign=true decl=1 "$x = 4"
	//       Variable@13 $x
	//       Command@18 args=1
	//         Number@18 4 int=true:4 uint=true:4 float=true:4 complex=false:0,0
}

// ExampleTree_Copy copies trees and nodes.
func ExampleTree_Copy() {
	trees, _ := parse.Parse("c", "x{{if .A}}{{.B | printf \"%v\"}}{{else}}{{range .C}}{{.}}{{end}}{{end}}{{template \"t\" .}}{{with $v := 1}}{{$v}}{{end}}", "", "", funcs)
	tr := trees["c"]
	cp := tr.Copy()
	fmt.Println(cp.Name, cp.ParseName, cp.Root.String() == tr.Root.String())
	l := tr.Root.CopyList()
	fmt.Println(l.String(), len(l.Nodes), l.Type() == parse.NodeList, int(l.Position()))
	for _, n := range tr.Root.Nodes {
		c := n.Copy()
		fmt.Println(typeName(c.Type()), int(c.Position()), c.String())
	}
	if ifn, ok := tr.Root.Nodes[1].(*parse.IfNode); ok {
		p := ifn.Pipe.CopyPipe()
		fmt.Println(p.String(), p.Type() == parse.NodePipe, ifn.String(), ifn.Copy().String())
		fmt.Println(ifn.BranchNode.String(), ifn.BranchNode.Copy().String())
		fmt.Println(ifn.List.Nodes[0].(*parse.ActionNode).Copy().String())
		el := ifn.ElseList.Nodes[0].(*parse.RangeNode)
		fmt.Println(el.String(), el.Copy().String(), el.Type() == parse.NodeRange)
		fmt.Println(el.List.Nodes[0].(*parse.ActionNode).Pipe.Cmds[0].Copy().String())
		fmt.Println(el.List.Nodes[0].(*parse.ActionNode).Pipe.Cmds[0].Args[0].(*parse.DotNode).Copy().String())
	}
	if tn, ok := tr.Root.Nodes[2].(*parse.TemplateNode); ok {
		fmt.Println(tn.Copy().String(), tn.Type() == parse.NodeTemplate, int(tn.Position()))
	}
	if wn, ok := tr.Root.Nodes[3].(*parse.WithNode); ok {
		fmt.Println(wn.Copy().String(), wn.Type() == parse.NodeWith, int(wn.Position()))
		v := wn.Pipe.Decl[0]
		fmt.Println(v.Copy().String(), v.Type() == parse.NodeVariable, int(v.Position()))
	}
	// Output:
	// c c true
	// x{{if .A}}{{.B | printf "%v"}}{{else}}{{range .C}}{{.}}{{end}}{{end}}{{template "t" .}}{{with $v := 1}}{{$v}}{{end}} 4 true 0
	// Text 0 x
	// If 6 {{if .A}}{{.B | printf "%v"}}{{else}}{{range .C}}{{.}}{{end}}{{end}}
	// Template 80 {{template "t" .}}
	// With 94 {{with $v := 1}}{{$v}}{{end}}
	// .A true {{if .A}}{{.B | printf "%v"}}{{else}}{{range .C}}{{.}}{{end}}{{end}} {{if .A}}{{.B | printf "%v"}}{{else}}{{range .C}}{{.}}{{end}}{{end}}
	// {{if .A}}{{.B | printf "%v"}}{{else}}{{range .C}}{{.}}{{end}}{{end}} {{if .A}}{{.B | printf "%v"}}{{else}}{{range .C}}{{.}}{{end}}{{end}}
	// {{.B | printf "%v"}}
	// {{range .C}}{{.}}{{end}} {{range .C}}{{.}}{{end}} true
	// .
	// .
	// {{template "t" .}} true 80
	// {{with $v := 1}}{{$v}}{{end}} true 94
	// $v true 94
}

// ExampleNewIdentifier builds nodes by hand.
func ExampleNewIdentifier() {
	tr := parse.New("id")
	id := parse.NewIdentifier("printf").SetTree(tr).SetPos(7)
	fmt.Println(id.String(), int(id.Position()), int(id.Pos), id.Type() == parse.NodeIdentifier, id.NodeType == parse.NodeIdentifier, id.Copy().String())
	fmt.Println(parse.Pos(5).Position(), parse.NodeText.Type() == parse.NodeText)
	trees, _ := parse.Parse("n", "{{(.A).B}}", "", "", funcs)
	act := trees["n"].Root.Nodes[0].(*parse.ActionNode)
	ch := act.Pipe.Cmds[0].Args[0].(*parse.ChainNode)
	fmt.Println(act.String(), act.Type() == parse.NodeAction, int(act.Position()), act.Pos, act.NodeType == parse.NodeAction)
	ch.Add(".Z")
	fmt.Println(ch.String(), ch.Copy().String(), ch.Type() == parse.NodeChain, int(ch.Position()), len(ch.Field), ch.Node.String())
	// Output:
	// printf 7 7 true true printf
	// 5 true
	// {{(.A).B}} true 2 2 true
	// (.A).B.Z (.A).B.Z true 6 2 .A
}

// ExampleIsEmptyTree checks for empty trees and nodes.
func ExampleIsEmptyTree() {
	for _, text := range []string{"", "  \n", "{{/* c */}} ", "x", "{{.}}", "{{if .}}{{end}}", "{{range .}}{{end}}", "{{with .}}{{end}}", "{{template \"x\"}}", " {{define \"x\"}}y{{end}} "} {
		tr := parse.New("e")
		tr.Mode = parse.ParseComments
		_, err := tr.Parse(text, "", "", map[string]*parse.Tree{}, funcs)
		if err != nil {
			fmt.Println(err)
			continue
		}
		empty := true
		for _, n := range tr.Root.Nodes {
			if !parse.IsEmptyTree(n) {
				empty = false
			}
		}
		fmt.Printf("%q %v %d\n", text, empty, len(tr.Root.Nodes))
	}
	// Output:
	// "" true 0
	// "  \n" true 1
	// "{{/* c */}} " true 2
	// "x" false 1
	// "{{.}}" false 1
	// "{{if .}}{{end}}" false 1
	// "{{range .}}{{end}}" false 1
	// "{{with .}}{{end}}" false 1
	// "{{template \"x\"}}" false 1
	// " {{define \"x\"}}y{{end}} " true 2
}

// ExampleTree_ErrorContext reports node positions.
func ExampleTree_ErrorContext() {
	text := "line one\n{{if .X}}\n  two {{.Y.Z}}{{else}}{{printf \"%d\" 3}}{{end}}"
	tr := parse.New("ctx")
	tr.Parse(text, "", "", map[string]*parse.Tree{}, funcs)
	ifn := tr.Root.Nodes[1].(*parse.IfNode)
	for _, n := range []parse.Node{tr.Root.Nodes[0], ifn, ifn.List.Nodes[1], ifn.ElseList.Nodes[0], ifn.Pipe} {
		loc, ctx := tr.ErrorContext(n)
		fmt.Println(loc, ctx)
	}
	// Output:
	// ctx:1:0 line one
	//
	// ctx:2:5 {{if .X}}
	//   two {{.Y.Z}}{{else}}{{printf "%d" 3}}{{end}}
	// ctx:3:8 {{.Y.Z}}
	// ctx:3:24 {{printf "%d" 3}}
	// ctx:2:5 .X
}

// ExampleParse_delims uses other delimiters and modes.
func ExampleParse_delims() {
	trees, err := parse.Parse("d", "<<.X>> {{.Y}} <<if .Z>>z<<else>>w<<end>><</* c */>><<template \"q\">>", "<<", ">>", funcs)
	fmt.Println(err)
	fmt.Println(trees["d"].Root.String())
	tr := parse.New("m")
	tr.Mode = parse.SkipFuncCheck | parse.ParseComments
	_, err = tr.Parse("{{nofunc 1}}{{/* kept */}}{{break}}", "", "", map[string]*parse.Tree{})
	fmt.Println(err)
	_, err = tr.Parse("{{nofunc 1}}{{/* kept */}}", "", "", map[string]*parse.Tree{})
	fmt.Println(err, tr.Root.String())
	if c, ok := tr.Root.Nodes[1].(*parse.CommentNode); ok {
		fmt.Println(c.Copy().String(), c.Type() == parse.NodeComment, int(c.Position()), c.Text)
	}
	_, err = parse.Parse("f", "{{break}}{{continue}}", "", "", map[string]any{"break": 1, "continue": 2})
	fmt.Println(err)
	trees, err = parse.Parse("f", "{{range .}}{{break}}{{continue}}{{end}}", "", "", funcs)
	r := trees["f"].Root.Nodes[0].(*parse.RangeNode)
	b := r.List.Nodes[0].(*parse.BreakNode)
	c := r.List.Nodes[1].(*parse.ContinueNode)
	fmt.Println(err, b.Copy().String(), b.Type() == parse.NodeBreak, int(b.Position()), c.Copy().String(), c.Type() == parse.NodeContinue, int(c.Position()))
	// Output:
	// <nil>
	// <<.X>> {{.Y}} <<if .Z>>z<<else>>w<<end>><<template "q">>
	// template: m:1: {{break}} outside {{range}}
	// <nil> {{nofunc 1}}{{/* kept */}}
	// {{/* kept */}} true 14 /* kept */
	// <nil>
	// <nil> {{break}} true 13 {{continue}} true 22
}

// ExampleNumberNode inspects literal nodes.
func ExampleNumberNode() {
	trees, _ := parse.Parse("lit", "{{printf 1 2.5 'x' 0x1F 1e2 -3 true \"s\" `r` nil .}}", "", "", funcs)
	cmd := trees["lit"].Root.Nodes[0].(*parse.ActionNode).Pipe.Cmds[0]
	for _, a := range cmd.Args {
		fmt.Printf("%s %s %d;", typeName(a.Type()), a.String(), int(a.Position()))
		switch x := a.(type) {
		case *parse.NumberNode:
			fmt.Printf(" %s %v %d %v", x.Copy().String(), x.Type() == parse.NodeNumber, x.Int64, x.Float64)
		case *parse.BoolNode:
			fmt.Printf(" %s %v %v", x.Copy().String(), x.Type() == parse.NodeBool, x.True)
		case *parse.StringNode:
			fmt.Printf(" %s %v %s", x.Copy().String(), x.Type() == parse.NodeString, x.Text)
		case *parse.NilNode:
			fmt.Printf(" %s %v", x.Copy().String(), x.Type() == parse.NodeNil)
		case *parse.DotNode:
			fmt.Printf(" %s %v", x.Copy().String(), x.Type() == parse.NodeDot)
		case *parse.IdentifierNode:
			fmt.Print(" ", x.Ident)
		}
		fmt.Println()
	}
	trees, _ = parse.Parse("f", "{{.A.B}} {{$x := 1}}{{$x.C}}", "", "", funcs)
	f := trees["f"].Root.Nodes[0].(*parse.ActionNode).Pipe.Cmds[0].Args[0].(*parse.FieldNode)
	fmt.Println(f.Copy().String(), f.Type() == parse.NodeField, int(f.Position()), f.Ident)
	t := trees["f"].Root.Nodes[1].(*parse.TextNode)
	fmt.Printf("%q %v %d %q\n", t.Copy().String(), t.Type() == parse.NodeText, int(t.Position()), t.Text)
	// Output:
	// Identifier printf 2; printf
	// Number 1 9; 1 true 1 1
	// Number 2.5 11; 2.5 true 0 2.5
	// Number 'x' 15; 'x' true 120 120
	// Number 0x1F 19; 0x1F true 31 31
	// Number 1e2 24; 1e2 true 100 100
	// Number -3 28; -3 true -3 -3
	// Bool true 31; true true true
	// String "s" 36; "s" true s
	// String `r` 40; `r` true r
	// Nil nil 44; nil true
	// Dot . 48; . true
	// .A.B true 4 [A B]
	// " " true 8 " "
}
