// Command gen writes ../golden.txt: for every case in ../cases.txt and every
// file in ../corpus, the node tree gopkg.in/yaml.v3 parses (all documents),
// or the error, and what yaml.v3 writes back for each document: once with
// the parsed styles, once with every style cleared.
//
// Run from this directory: GOFLAGS=-mod=mod GOPROXY=off go run .
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type input struct {
	name string
	text []byte
}

func readCases(path string) []input {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	var out []input
	var cur *input
	var lines []string
	flush := func() {
		if cur == nil {
			return
		}
		text := strings.Join(lines, "")
		name := cur.name
		if strings.HasSuffix(name, " !esc") {
			name = strings.TrimSuffix(name, " !esc")
			text = unescape(strings.TrimSuffix(text, "\n"))
		}
		if strings.HasSuffix(name, " !nonl") {
			name = strings.TrimSuffix(name, " !nonl")
			text = strings.TrimSuffix(text, "\n")
		}
		cur.name = name
		cur.text = []byte(text)
		out = append(out, *cur)
	}
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if strings.HasPrefix(line, "=== ") {
			flush()
			cur = &input{name: strings.TrimSpace(line[4:])}
			lines = nil
			continue
		}
		if cur != nil {
			lines = append(lines, line)
		}
	}
	flush()
	return out
}

func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'n':
			b.WriteByte('\n')
		case '\\':
			b.WriteByte('\\')
		case 'x':
			v, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			b.WriteByte(byte(v))
			i += 2
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// esc renders s with every byte outside printable ASCII, '"' and '\' as \xHH,
// so the golden file is plain ASCII and both sides escape alike.
func esc(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e || c == '"' || c == '\\' {
			fmt.Fprintf(&b, "\\x%02x", c)
		} else {
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func styleName(s yaml.Style) string {
	var parts []string
	if s&yaml.TaggedStyle != 0 {
		parts = append(parts, "tagged")
	}
	if s&yaml.DoubleQuotedStyle != 0 {
		parts = append(parts, "double")
	}
	if s&yaml.SingleQuotedStyle != 0 {
		parts = append(parts, "single")
	}
	if s&yaml.LiteralStyle != 0 {
		parts = append(parts, "literal")
	}
	if s&yaml.FoldedStyle != 0 {
		parts = append(parts, "folded")
	}
	if s&yaml.FlowStyle != 0 {
		parts = append(parts, "flow")
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ",")
}

func dump(b *strings.Builder, n *yaml.Node, depth int) {
	pad := strings.Repeat("  ", depth)
	anchor := ""
	if n.Anchor != "" {
		anchor = " &" + n.Anchor
	}
	switch n.Kind {
	case yaml.DocumentNode:
		fmt.Fprintf(b, "%sDOC %d:%d\n", pad, n.Line, n.Column)
	case yaml.MappingNode:
		fmt.Fprintf(b, "%sMAP %s %s%s %d:%d\n", pad, n.Tag, styleName(n.Style), anchor, n.Line, n.Column)
	case yaml.SequenceNode:
		fmt.Fprintf(b, "%sSEQ %s %s%s %d:%d\n", pad, n.Tag, styleName(n.Style), anchor, n.Line, n.Column)
	case yaml.ScalarNode:
		fmt.Fprintf(b, "%sSCALAR %s %s%s %d:%d %s\n", pad, n.Tag, styleName(n.Style), anchor, n.Line, n.Column, esc(n.Value))
	case yaml.AliasNode:
		fmt.Fprintf(b, "%sALIAS *%s %d:%d\n", pad, n.Value, n.Line, n.Column)
		return
	default:
		fmt.Fprintf(b, "%sZERO\n", pad)
	}
	for _, c := range n.Content {
		dump(b, c, depth+1)
	}
}

func strip(n *yaml.Node, styles bool) {
	n.HeadComment, n.LineComment, n.FootComment = "", "", ""
	if styles {
		n.Style = 0
	}
	for _, c := range n.Content {
		strip(c, styles)
	}
}

// emit is yaml.Marshal of the document, or "!error <message>".
func emit(n *yaml.Node) string {
	out, err := yaml.Marshal(n)
	if err != nil {
		return "!error " + err.Error()
	}
	return string(out)
}

func block(b *strings.Builder, header, text string) {
	b.WriteString(header + "\n")
	for _, line := range strings.SplitAfter(text, "\n") {
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, "\n") {
			b.WriteString("| " + strings.TrimSuffix(line, "\n") + "\n")
		} else {
			b.WriteString("\\ " + line + "\n") // last line without a newline
		}
	}
}

// decodes writes, for every node of a document, what yaml.v3's
// Node.Decode makes of it as each type the accessors stand for.
func decodes(b *strings.Builder, n *yaml.Node) {
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			decodes(b, c)
		}
		return
	case yaml.ScalarNode, yaml.AliasNode:
		fmt.Fprintf(b, "S %d:%d", n.Line, n.Column)
		{
			v := "unset"
			err := n.Decode(&v)
			fmt.Fprintf(b, " str=%s", result(esc(v), err))
		}
		{
			var v int64 = -7
			err := n.Decode(&v)
			fmt.Fprintf(b, " int=%s", result(strconv.FormatInt(v, 10), err))
		}
		{
			var v uint64 = 7
			err := n.Decode(&v)
			fmt.Fprintf(b, " uint=%s", result(strconv.FormatUint(v, 10), err))
		}
		{
			var v float64 = -7.5
			err := n.Decode(&v)
			fmt.Fprintf(b, " float=%s", result(strconv.FormatFloat(v, 'g', -1, 64), err))
		}
		{
			v := true
			err := n.Decode(&v)
			fmt.Fprintf(b, " bool=%s", result(strconv.FormatBool(v), err))
		}
		b.WriteString("\n")
		if n.Kind == yaml.AliasNode {
			return
		}
	case yaml.SequenceNode:
		v := []string{"unset"}
		err := n.Decode(&v)
		fmt.Fprintf(b, "L %d:%d %s\n", n.Line, n.Column, result(list(v), err))
	case yaml.MappingNode:
		var v map[string]string
		err := n.Decode(&v)
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			parts = append(parts, esc(k)+"="+esc(v[k]))
		}
		out := "nil"
		if v != nil {
			out = "{" + strings.Join(parts, " ") + "}"
		}
		fmt.Fprintf(b, "M %d:%d %s\n", n.Line, n.Column, result(out, err))
	}
	for _, c := range n.Content {
		decodes(b, c)
	}
}

func list(v []string) string {
	if v == nil {
		return "nil"
	}
	var parts []string
	for _, s := range v {
		parts = append(parts, esc(s))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// result is the value, or the error with the value the decode left behind.
func result(v string, err error) string {
	if err != nil {
		return "!" + esc(err.Error())
	}
	return v
}

func run(in input, b *strings.Builder) {
	fmt.Fprintf(b, "=== %s\n", in.name)
	dec := yaml.NewDecoder(bytes.NewReader(in.text))
	var docs []*yaml.Node
	for {
		var n yaml.Node
		err := dec.Decode(&n)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			fmt.Fprintf(b, "--- error\n%s\n", esc(err.Error()))
			break
		}
		docs = append(docs, &n)
	}
	// What yaml.Unmarshal (the first document only) says.
	var first yaml.Node
	if err := yaml.Unmarshal(in.text, &first); err != nil {
		fmt.Fprintf(b, "--- first-error\n%s\n", esc(err.Error()))
	} else if first.Kind == 0 {
		b.WriteString("--- first-none\n")
	}
	for _, d := range docs {
		var t strings.Builder
		dump(&t, d, 0)
		if !strings.HasPrefix(in.name, "corpus/") {
			var dec strings.Builder
			decodes(&dec, d)
			block(b, "--- decode", dec.String())
		}
		b.WriteString("--- tree\n" + t.String())
		strip(d, false)
		block(b, "--- emit", emit(d))
		strip(d, true)
		block(b, "--- emit-plain", emit(d))
	}
	b.WriteString("--- end\n")
}

func main() {
	var b strings.Builder
	for _, in := range readCases("../cases.txt") {
		run(in, &b)
	}
	files, _ := filepath.Glob("../corpus/*.yml")
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			panic(err)
		}
		run(input{name: "corpus/" + filepath.Base(f), text: data}, &b)
	}
	if err := os.WriteFile("../golden.txt", []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
}
