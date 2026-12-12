package scanner_test

import (
	"fmt"
	"strings"
	"testing"
	"text/scanner"
	"unicode"
)

func Example() {
	const src = `
if a > 10 {
	someParsable = text
}`

	var s scanner.Scanner
	r := strings.NewReader(src)
	s.Init(r)
	s.Position.Filename = "example"
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s: %s\n", s.Position.String(), s.TokenText())
	}
	// Output:
	// example:2:1: if
	// example:2:4: a
	// example:2:6: >
	// example:2:8: 10
	// example:2:11: {
	// example:3:2: someParsable
	// example:3:15: =
	// example:3:17: text
	// example:4:1: }
}

func isPercentIdent(ch rune, i int) bool {
	return ch == '%' && i == 0 || unicode.IsLetter(ch) || unicode.IsDigit(ch) && i > 0
}

func Example_isIdentRune() {
	const src = "%var1 var2%"

	var s scanner.Scanner
	r := strings.NewReader(src)
	s.Init(r)
	s.Position.Filename = "default"
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s: %s\n", s.Position.String(), s.TokenText())
	}

	fmt.Println()
	r2 := strings.NewReader(src)
	s.Init(r2)
	s.Position.Filename = "percent"
	// treat leading '%' as part of an identifier
	s.IsIdentRune = isPercentIdent
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s: %s\n", s.Position.String(), s.TokenText())
	}
	// Output:
	// default:1:1: %
	// default:1:2: var1
	// default:1:7: var2
	// default:1:11: %
	//
	// percent:1:1: %var1
	// percent:1:7: var2
	// percent:1:11: %
}

func Example_mode() {
	const src = `
    // Comment begins at column 5.

This line should not be included in the output.

/*
This multiline comment
should be extracted in
its entirety.
*/
`

	var s scanner.Scanner
	r := strings.NewReader(src)
	s.Init(r)
	s.Position.Filename = "comments"
	s.Mode ^= scanner.SkipComments // don't skip comments

	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		txt := s.TokenText()
		if strings.HasPrefix(txt, "//") || strings.HasPrefix(txt, "/*") {
			fmt.Printf("%s: %s\n", s.Position.String(), txt)
		}
	}
	// Output:
	// comments:2:5: // Comment begins at column 5.
	// comments:6:1: /*
	// This multiline comment
	// should be extracted in
	// its entirety.
	// */
}

func Example_whitespace() {
	// tab-separated values
	const src = `aa	ab	ac	ad
ba	bb	bc	bd
ca	cb	cc	cd
da	db	dc	dd`

	var (
		col, row int
		s        scanner.Scanner
		tsv      [4][4]string // large enough for example above
	)
	r := strings.NewReader(src)
	s.Init(r)
	s.Whitespace ^= 1<<'\t' | 1<<'\n' // don't skip tabs and new lines

	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		switch tok {
		case '\n':
			row++
			col = 0
		case '\t':
			col++
		default:
			tsv[row][col] = s.TokenText()
		}
	}
	fmt.Println(tsv)
	// Output:
	// [[aa ab ac ad] [ba bb bc bd] [ca cb cc cd] [da db dc dd]]
}

func Example_tokens() {
	const src = "x 42 0x1F 1.5e3 .5 0b101 'c' \"str\\n\" `raw` /* c */ // line\n+ 1_000 日本"
	var s scanner.Scanner
	r := strings.NewReader(src)
	s.Init(r)
	s.Mode = scanner.ScanIdents | scanner.ScanInts | scanner.ScanFloats | scanner.ScanChars | scanner.ScanStrings | scanner.ScanRawStrings | scanner.ScanComments
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s %s %q valid=%v\n", s.Position.String(), scanner.TokenString(tok), s.TokenText(), s.IsValid())
	}
	var p scanner.Position = s.Pos()
	fmt.Println(p.String(), p.Offset, p.IsValid(), s.ErrorCount, s.String())
	fmt.Println(scanner.Ident, scanner.Int, scanner.Float, scanner.Char, scanner.String, scanner.RawString, scanner.Comment)
	fmt.Println(scanner.TokenString(scanner.EOF), scanner.TokenString('+'), scanner.GoTokens, scanner.GoWhitespace)
	// Output:
	// <input>:1:1 Ident "x" valid=true
	// <input>:1:3 Int "42" valid=true
	// <input>:1:6 Int "0x1F" valid=true
	// <input>:1:11 Float "1.5e3" valid=true
	// <input>:1:17 Float ".5" valid=true
	// <input>:1:20 Int "0b101" valid=true
	// <input>:1:26 Char "'c'" valid=true
	// <input>:1:30 String "\"str\\n\"" valid=true
	// <input>:1:38 RawString "`raw`" valid=true
	// <input>:1:44 Comment "/* c */" valid=true
	// <input>:1:52 Comment "// line" valid=true
	// <input>:2:1 "+" "+" valid=true
	// <input>:2:3 Int "1_000" valid=true
	// <input>:2:9 Ident "日本" valid=true
	// <input>:2:11 73 true 0 <input>:2:11
	// -2 -3 -4 -5 -6 -7 -8
	// EOF "+" 1012 4294977024
}

func Example_errors() {
	const src = "08 0x 1e 'ab' \"open\n0b12 1__0 /* never closed"
	var s scanner.Scanner
	r := strings.NewReader(src)
	s.Init(r)
	s.Mode ^= scanner.SkipComments
	s.Error = func(s *scanner.Scanner, msg string) {
		fmt.Printf("error at %s: %s\n", s.Pos().String(), msg)
	}
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		fmt.Printf("%s %q\n", scanner.TokenString(tok), s.TokenText())
	}
	fmt.Println(s.ErrorCount)
	// Output:
	// error at <input>:1:3: invalid digit '8' in octal literal
	// Int "08"
	// error at <input>:1:6: hexadecimal literal has no digits
	// Int "0x"
	// error at <input>:1:9: exponent has no digits
	// Float "1e"
	// error at <input>:1:13: invalid char literal
	// Char "'ab'"
	// error at <input>:1:20: literal not terminated
	// String "\"open\n"
	// error at <input>:2:5: invalid digit '2' in binary literal
	// Int "0b12"
	// error at <input>:2:10: '_' must separate successive digits
	// Int "1__0"
	// error at <input>:2:26: comment not terminated
	// Comment "/* never closed"
	// 8
}

func Example_next() {
	var s scanner.Scanner
	r := strings.NewReader("ab\ncé")
	s.Init(r)
	fmt.Printf("%q\n", s.Peek())
	for ch := s.Next(); ch != scanner.EOF; ch = s.Next() {
		pos := s.Pos()
		fmt.Printf("%q %d:%d %d %v\n", ch, pos.Line, pos.Column, pos.Offset, s.Position.IsValid())
	}
	fmt.Printf("%q\n", s.Peek())
	// Output:
	// 'a'
	// 'a' 1:2 1 false
	// 'b' 1:3 2 false
	// '\n' 2:1 3 false
	// 'c' 2:2 4 false
	// 'é' 2:3 6 false
	// '�'
}

func BenchmarkScan(b *testing.B) {
	src := strings.Repeat("func f(x int) int { return x*2 + 0x1F // c\n}\n", 50)
	for i := 0; i < b.N; i++ {
		var s scanner.Scanner
		r := strings.NewReader(src)
		s.Init(r)
		for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		}
	}
}
