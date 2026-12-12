// Examples for regexp/syntax, run against Go's package (example_test.go)
// and goc's (example_test.goc). The pattern tables are the ones of Go's
// parse_test.go, simplify_test.go and prog_test.go; each example prints the
// parse tree (dumped as Go's tests do), String, Simplify and the compiled
// program, and go test / goc test compare that with the Output comments.
package syntax_test

import (
	"errors"
	"fmt"
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var opNames = []string{
	"",
	"no",
	"emp",
	"lit",
	"cc",
	"dnl",
	"dot",
	"bol",
	"eol",
	"bot",
	"eot",
	"wb",
	"nwb",
	"cap",
	"star",
	"plus",
	"que",
	"rep",
	"cat",
	"alt",
}

// dump prints a string representation of the regexp showing
// the structure explicitly (Go's parse_test.go dump).
func dump(re *syntax.Regexp) string {
	var b strings.Builder
	dumpRegexp(&b, re)
	return b.String()
}

func hex(r rune) string {
	return "0x" + strconv.FormatInt(int64(r), 16)
}

func dumpRegexp(b *strings.Builder, re *syntax.Regexp) {
	if int(re.Op) >= len(opNames) || opNames[re.Op] == "" {
		b.WriteString("op" + strconv.Itoa(int(re.Op)))
	} else {
		switch re.Op {
		default:
			b.WriteString(opNames[re.Op])
		case syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat:
			if re.Flags&syntax.NonGreedy != 0 {
				b.WriteByte('n')
			}
			b.WriteString(opNames[re.Op])
		case syntax.OpLiteral:
			if len(re.Rune) > 1 {
				b.WriteString("str")
			} else {
				b.WriteString("lit")
			}
			if re.Flags&syntax.FoldCase != 0 {
				for _, r := range re.Rune {
					if unicode.SimpleFold(r) != r {
						b.WriteString("fold")
						break
					}
				}
			}
		}
	}
	b.WriteByte('{')
	switch re.Op {
	case syntax.OpEndText:
		if re.Flags&syntax.WasDollar == 0 {
			b.WriteString(`\z`)
		}
	case syntax.OpLiteral:
		for _, r := range re.Rune {
			b.WriteRune(r)
		}
	case syntax.OpConcat, syntax.OpAlternate:
		for i := range re.Sub {
			dumpRegexp(b, re.Sub[i])
		}
	case syntax.OpStar, syntax.OpPlus, syntax.OpQuest:
		dumpRegexp(b, re.Sub[0])
	case syntax.OpRepeat:
		b.WriteString(strconv.Itoa(re.Min) + "," + strconv.Itoa(re.Max) + " ")
		dumpRegexp(b, re.Sub[0])
	case syntax.OpCapture:
		if re.Name != "" {
			b.WriteString(re.Name)
			b.WriteByte(':')
		}
		dumpRegexp(b, re.Sub[0])
	case syntax.OpCharClass:
		sep := ""
		for i := 0; i < len(re.Rune); i += 2 {
			b.WriteString(sep)
			sep = " "
			lo, hi := re.Rune[i], re.Rune[i+1]
			if lo == hi {
				b.WriteString(hex(lo))
			} else {
				b.WriteString(hex(lo) + "-" + hex(hi))
			}
		}
	}
	b.WriteByte('}')
}

// short abbreviates long output.
func short(s string) string {
	if len(s) > 160 {
		n := 160
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		return s[:n] + "...(" + strconv.Itoa(len(s)) + " bytes)"
	}
	return s
}

// show parses pat and prints its tree, String, Simplify and program.
func show(pat string, flags syntax.Flags) {
	re, err := syntax.Parse(pat, flags)
	if err != nil {
		fmt.Printf("%q: %q\n", short(pat), short(err.Error()))
		return
	}
	s := re.Simplify()
	prog, err := syntax.Compile(s)
	if err != nil {
		fmt.Println("compile:", err)
		return
	}
	pre, complete := prog.Prefix()
	fmt.Printf("%q: %s\n", short(pat), short(dump(re)))
	fmt.Printf("  %q %q cap=%d %q prefix=%q,%v cond=%d n=%d\n", short(re.String()), short(s.String()),
		re.MaxCap(), re.CapNames(), pre, complete, prog.StartCond(), len(prog.Inst))
	fmt.Printf("  %s\n", short(strings.ReplaceAll(strings.TrimSuffix(prog.String(), "\n"), "\n", "; ")))
}

func showAll(pats []string, flags syntax.Flags) {
	for _, p := range pats {
		show(p, flags)
	}
}

func ExampleParse() {
	// Go's testFlags (a const here hits goc bug regexp-6)
	showAll(parsePats, syntax.MatchNL|syntax.PerlX|syntax.UnicodeGroups)
	// Output:
	// "a": lit{a}
	//   "a" "a" cap=0 [""] prefix="a",true cond=0 n=3
	//     0	fail;   1*	rune1 "a" -> 2;   2	match
	// "a.": cat{lit{a}dot{}}
	//   "(?s:a.)" "(?s:a.)" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	any -> 3;   3	match
	// "a.b": cat{lit{a}dot{}lit{b}}
	//   "(?s:a.b)" "(?s:a.b)" cap=0 [""] prefix="a",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	any -> 3;   3	rune1 "b" -> 4;   4	match
	// "ab": str{ab}
	//   "ab" "ab" cap=0 [""] prefix="ab",true cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	match
	// "a.b.c": cat{lit{a}dot{}lit{b}dot{}lit{c}}
	//   "(?s:a.b.c)" "(?s:a.b.c)" cap=0 [""] prefix="a",false cond=0 n=7
	//     0	fail;   1*	rune1 "a" -> 2;   2	any -> 3;   3	rune1 "b" -> 4;   4	any -> 5;   5	rune1 "c" -> 6;   6	match
	// "abc": str{abc}
	//   "abc" "abc" cap=0 [""] prefix="abc",true cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 4;   4	match
	// "a|^": alt{lit{a}bol{}}
	//   "(?m:a|^)" "(?m:a|^)" cap=0 [""] prefix="",false cond=0 n=5
	//     0	fail;   1	rune1 "a" -> 4;   2	empty 1 -> 4;   3*	alt -> 1, 2;   4	match
	// "a|b": cc{0x61-0x62}
	//   "[ab]" "[ab]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ab" -> 2;   2	match
	// "(a)": cap{lit{a}}
	//   "(a)" "(a)" cap=1 ["" ""] prefix="a",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 4;   4	match
	// "(a)|b": alt{cap{lit{a}}lit{b}}
	//   "(a)|b" "(a)|b" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 6;   4	rune1 "b" -> 6;   5*	alt -> 1, 4;   6	match
	// "a*": star{lit{a}}
	//   "a*" "a*" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 2;   2*	alt -> 1, 3;   3	match
	// "a+": plus{lit{a}}
	//   "a+" "a+" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	match
	// "a?": que{lit{a}}
	//   "a?" "a?" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 3;   2*	alt -> 1, 3;   3	match
	// "a{2}": rep{2,2 lit{a}}
	//   "a{2}" "aa" cap=0 [""] prefix="aa",true cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	match
	// "a{2,3}": rep{2,3 lit{a}}
	//   "a{2,3}" "aaa?" cap=0 [""] prefix="aa",false cond=0 n=6
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 4;   3	rune1 "a" -> 5;   4	alt -> 3, 5;   5	match
	// "a{2,}": rep{2,-1 lit{a}}
	//   "a{2,}" "aa+" cap=0 [""] prefix="aa",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	alt -> 2, 4;   4	match
	// "a*?": nstar{lit{a}}
	//   "a*?" "a*?" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 2;   2*	alt -> 3, 1;   3	match
	// "a+?": nplus{lit{a}}
	//   "a+?" "a+?" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 3, 1;   3	match
	// "a??": nque{lit{a}}
	//   "a??" "a??" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 3;   2*	alt -> 3, 1;   3	match
	// "a{2}?": nrep{2,2 lit{a}}
	//   "a{2}?" "aa" cap=0 [""] prefix="aa",true cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	match
	// "a{2,3}?": nrep{2,3 lit{a}}
	//   "a{2,3}?" "aaa??" cap=0 [""] prefix="aa",false cond=0 n=6
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 4;   3	rune1 "a" -> 5;   4	alt -> 5, 3;   5	match
	// "a{2,}?": nrep{2,-1 lit{a}}
	//   "a{2,}?" "aa+?" cap=0 [""] prefix="aa",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	alt -> 4, 2;   4	match
	// "x{1001": str{x{1001}
	//   "x\\{1001" "x\\{1001" cap=0 [""] prefix="x{1001",true cond=0 n=8
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "{" -> 3;   3	rune1 "1" -> 4;   4	rune1 "0" -> 5;   5	rune1 "0" -> 6;   6	rune1 "1" -> 7;   7	match
	// "x{9876543210": str{x{9876543210}
	//   "x\\{9876543210" "x\\{9876543210" cap=0 [""] prefix="x{9876543210",true cond=0 n=14
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "{" -> 3;   3	rune1 "9" -> 4;   4	rune1 "8" -> 5;   5	rune1 "7" -> 6;   6	rune1 "6" -> 7;   7	rune1 "5" -> 8;   8	rune1...(264 bytes)
	// "x{9876543210,": str{x{9876543210,}
	//   "x\\{9876543210," "x\\{9876543210," cap=0 [""] prefix="x{9876543210,",true cond=0 n=15
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "{" -> 3;   3	rune1 "9" -> 4;   4	rune1 "8" -> 5;   5	rune1 "7" -> 6;   6	rune1 "6" -> 7;   7	rune1 "5" -> 8;   8	rune1...(285 bytes)
	// "x{2,1": str{x{2,1}
	//   "x\\{2,1" "x\\{2,1" cap=0 [""] prefix="x{2,1",true cond=0 n=7
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "{" -> 3;   3	rune1 "2" -> 4;   4	rune1 "," -> 5;   5	rune1 "1" -> 6;   6	match
	// "x{1,9876543210": str{x{1,9876543210}
	//   "x\\{1,9876543210" "x\\{1,9876543210" cap=0 [""] prefix="x{1,9876543210",true cond=0 n=16
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "{" -> 3;   3	rune1 "1" -> 4;   4	rune1 "," -> 5;   5	rune1 "9" -> 6;   6	rune1 "8" -> 7;   7	rune1 "7" -> 8;   8	rune1...(306 bytes)
	// "": emp{}
	//   "(?:)" "(?:)" cap=0 [""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "|": emp{}
	//   "(?:)" "(?:)" cap=0 [""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "|x|": alt{emp{}lit{x}emp{}}
	//   "(?:)|x|(?:)" "(?:)|x|(?:)" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1	nop -> 6;   2	rune1 "x" -> 6;   3	alt -> 1, 2;   4	nop -> 6;   5*	alt -> 3, 4;   6	match
	// ".": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "^": bol{}
	//   "(?m:^)" "(?m:^)" cap=0 [""] prefix="",false cond=1 n=3
	//     0	fail;   1*	empty 1 -> 2;   2	match
	// "$": eol{}
	//   "(?m:$)" "(?m:$)" cap=0 [""] prefix="",false cond=2 n=3
	//     0	fail;   1*	empty 2 -> 2;   2	match
	// "\\|": lit{|}
	//   "\\|" "\\|" cap=0 [""] prefix="|",true cond=0 n=3
	//     0	fail;   1*	rune1 "|" -> 2;   2	match
	// "\\(": lit{(}
	//   "\\(" "\\(" cap=0 [""] prefix="(",true cond=0 n=3
	//     0	fail;   1*	rune1 "(" -> 2;   2	match
	// "\\)": lit{)}
	//   "\\)" "\\)" cap=0 [""] prefix=")",true cond=0 n=3
	//     0	fail;   1*	rune1 ")" -> 2;   2	match
	// "\\*": lit{*}
	//   "\\*" "\\*" cap=0 [""] prefix="*",true cond=0 n=3
	//     0	fail;   1*	rune1 "*" -> 2;   2	match
	// "\\+": lit{+}
	//   "\\+" "\\+" cap=0 [""] prefix="+",true cond=0 n=3
	//     0	fail;   1*	rune1 "+" -> 2;   2	match
	// "\\?": lit{?}
	//   "\\?" "\\?" cap=0 [""] prefix="?",true cond=0 n=3
	//     0	fail;   1*	rune1 "?" -> 2;   2	match
	// "{": lit{{}
	//   "\\{" "\\{" cap=0 [""] prefix="{",true cond=0 n=3
	//     0	fail;   1*	rune1 "{" -> 2;   2	match
	// "}": lit{}}
	//   "\\}" "\\}" cap=0 [""] prefix="}",true cond=0 n=3
	//     0	fail;   1*	rune1 "}" -> 2;   2	match
	// "\\.": lit{.}
	//   "\\." "\\." cap=0 [""] prefix=".",true cond=0 n=3
	//     0	fail;   1*	rune1 "." -> 2;   2	match
	// "\\^": lit{^}
	//   "\\^" "\\^" cap=0 [""] prefix="^",true cond=0 n=3
	//     0	fail;   1*	rune1 "^" -> 2;   2	match
	// "\\$": lit{$}
	//   "\\$" "\\$" cap=0 [""] prefix="$",true cond=0 n=3
	//     0	fail;   1*	rune1 "$" -> 2;   2	match
	// "\\\\": lit{\}
	//   "\\\\" "\\\\" cap=0 [""] prefix="\\",true cond=0 n=3
	//     0	fail;   1*	rune1 "\\" -> 2;   2	match
	// "[ace]": cc{0x61 0x63 0x65}
	//   "[ace]" "[ace]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "aaccee" -> 2;   2	match
	// "[abc]": cc{0x61-0x63}
	//   "[a-c]" "[a-c]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ac" -> 2;   2	match
	// "[a-z]": cc{0x61-0x7a}
	//   "[a-z]" "[a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "az" -> 2;   2	match
	// "[a]": lit{a}
	//   "a" "a" cap=0 [""] prefix="a",true cond=0 n=3
	//     0	fail;   1*	rune1 "a" -> 2;   2	match
	// "\\-": lit{-}
	//   "-" "-" cap=0 [""] prefix="-",true cond=0 n=3
	//     0	fail;   1*	rune1 "-" -> 2;   2	match
	// "-": lit{-}
	//   "-" "-" cap=0 [""] prefix="-",true cond=0 n=3
	//     0	fail;   1*	rune1 "-" -> 2;   2	match
	// "\\_": lit{_}
	//   "_" "_" cap=0 [""] prefix="_",true cond=0 n=3
	//     0	fail;   1*	rune1 "_" -> 2;   2	match
	// "abc": str{abc}
	//   "abc" "abc" cap=0 [""] prefix="abc",true cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 4;   4	match
	// "abc|def": alt{str{abc}str{def}}
	//   "abc|def" "abc|def" cap=0 [""] prefix="",false cond=0 n=9
	//     0	fail;   1	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 8;   4	rune1 "d" -> 5;   5	rune1 "e" -> 6;   6	rune1 "f" -> 8;   7*	alt -> 1, 4;   8	match
	// "abc|def|ghi": alt{str{abc}str{def}str{ghi}}
	//   "abc|def|ghi" "abc|def|ghi" cap=0 [""] prefix="",false cond=0 n=13
	//     0	fail;   1	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 12;   4	rune1 "d" -> 5;   5	rune1 "e" -> 6;   6	rune1 "f" -> 12;   7	alt -> 1, 4;   8	rune1 "...(238 bytes)
	// "[[:lower:]]": cc{0x61-0x7a}
	//   "[a-z]" "[a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "az" -> 2;   2	match
	// "[a-z]": cc{0x61-0x7a}
	//   "[a-z]" "[a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "az" -> 2;   2	match
	// "[^[:lower:]]": cc{0x0-0x60 0x7b-0x10ffff}
	//   "[^a-z]" "[^a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00`{\U0010ffff" -> 2;   2	match
	// "[[:^lower:]]": cc{0x0-0x60 0x7b-0x10ffff}
	//   "[^a-z]" "[^a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00`{\U0010ffff" -> 2;   2	match
	// "(?i)[[:lower:]]": cc{0x41-0x5a 0x61-0x7a 0x17f 0x212a}
	//   "[A-Za-zſK]" "[A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "(?i)[a-z]": cc{0x41-0x5a 0x61-0x7a 0x17f 0x212a}
	//   "[A-Za-zſK]" "[A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "(?i)[^[:lower:]]": cc{0x0-0x40 0x5b-0x60 0x7b-0x17e 0x180-0x2129 0x212b-0x10ffff}
	//   "[^A-Za-zſK]" "[^A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00@[`{\u017e\u0180\u2129\u212b\U0010ffff" -> 2;   2	match
	// "(?i)[[:^lower:]]": cc{0x0-0x40 0x5b-0x60 0x7b-0x17e 0x180-0x2129 0x212b-0x10ffff}
	//   "[^A-Za-zſK]" "[^A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00@[`{\u017e\u0180\u2129\u212b\U0010ffff" -> 2;   2	match
	// "\\d": cc{0x30-0x39}
	//   "[0-9]" "[0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09" -> 2;   2	match
	// "\\D": cc{0x0-0x2f 0x3a-0x10ffff}
	//   "[^0-9]" "[^0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:\U0010ffff" -> 2;   2	match
	// "\\s": cc{0x9-0xa 0xc-0xd 0x20}
	//   "[\\t\\n\\f\\r ]" "[\\t\\n\\f\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\t\n\f\r  " -> 2;   2	match
	// "\\S": cc{0x0-0x8 0xb 0xe-0x1f 0x21-0x10ffff}
	//   "[^\\t\\n\\f\\r ]" "[^\\t\\n\\f\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\b\v\v\x0e\x1f!\U0010ffff" -> 2;   2	match
	// "\\w": cc{0x30-0x39 0x41-0x5a 0x5f 0x61-0x7a}
	//   "[0-9A-Z_a-z]" "[0-9A-Z_a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09AZ__az" -> 2;   2	match
	// "\\W": cc{0x0-0x2f 0x3a-0x40 0x5b-0x5e 0x60 0x7b-0x10ffff}
	//   "[^0-9A-Z_a-z]" "[^0-9A-Z_a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:@[^``{\U0010ffff" -> 2;   2	match
	// "(?i)\\w": cc{0x30-0x39 0x41-0x5a 0x5f 0x61-0x7a 0x17f 0x212a}
	//   "[0-9A-Z_a-zſK]" "[0-9A-Z_a-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09AZ__az\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "(?i)\\W": cc{0x0-0x2f 0x3a-0x40 0x5b-0x5e 0x60 0x7b-0x17e 0x180-0x2129 0x212b-0x10ffff}
	//   "[^0-9A-Z_a-zſK]" "[^0-9A-Z_a-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:@[^``{\u017e\u0180\u2129\u212b\U0010ffff" -> 2;   2	match
	// "[^\\\\]": cc{0x0-0x5b 0x5d-0x10ffff}
	//   "[^\\\\]" "[^\\\\]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00[]\U0010ffff" -> 2;   2	match
	// "\\p{Braille}": cc{0x2800-0x28ff}
	//   "[⠀-⣿]" "[⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u2800\u28ff" -> 2;   2	match
	// "\\P{Braille}": cc{0x0-0x27ff 0x2900-0x10ffff}
	//   "[^⠀-⣿]" "[^⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\u27ff\u2900\U0010ffff" -> 2;   2	match
	// "\\p{^Braille}": cc{0x0-0x27ff 0x2900-0x10ffff}
	//   "[^⠀-⣿]" "[^⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\u27ff\u2900\U0010ffff" -> 2;   2	match
	// "\\P{^Braille}": cc{0x2800-0x28ff}
	//   "[⠀-⣿]" "[⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u2800\u28ff" -> 2;   2	match
	// "\\pZ": cc{0x20 0xa0 0x1680 0x2000-0x200a 0x2028-0x2029 0x202f 0x205f 0x3000}
	//   "[ \\xa0\\x{1680}\\x{2000}-\\x{200a}\\x{2028}\\x{2029}\\x{202f}\\x{205f}\\x{3000}]" "[ \\xa0\\x{1680}\\x{2000}-\\x{200a}\\x{2028}\\x{2029}\\x{202f}\\x{205f}\\x{3000}]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "  \u00a0\u00a0\u1680\u1680\u2000\u200a\u2028\u2029\u202f\u202f\u205f\u205f\u3000\u3000" -> 2;   2	match
	// "[\\p{Braille}]": cc{0x2800-0x28ff}
	//   "[⠀-⣿]" "[⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u2800\u28ff" -> 2;   2	match
	// "[\\P{Braille}]": cc{0x0-0x27ff 0x2900-0x10ffff}
	//   "[^⠀-⣿]" "[^⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\u27ff\u2900\U0010ffff" -> 2;   2	match
	// "[\\p{^Braille}]": cc{0x0-0x27ff 0x2900-0x10ffff}
	//   "[^⠀-⣿]" "[^⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\u27ff\u2900\U0010ffff" -> 2;   2	match
	// "[\\P{^Braille}]": cc{0x2800-0x28ff}
	//   "[⠀-⣿]" "[⠀-⣿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u2800\u28ff" -> 2;   2	match
	// "[\\pZ]": cc{0x20 0xa0 0x1680 0x2000-0x200a 0x2028-0x2029 0x202f 0x205f 0x3000}
	//   "[ \\xa0\\x{1680}\\x{2000}-\\x{200a}\\x{2028}\\x{2029}\\x{202f}\\x{205f}\\x{3000}]" "[ \\xa0\\x{1680}\\x{2000}-\\x{200a}\\x{2028}\\x{2029}\\x{202f}\\x{205f}\\x{3000}]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "  \u00a0\u00a0\u1680\u1680\u2000\u200a\u2028\u2029\u202f\u202f\u205f\u205f\u3000\u3000" -> 2;   2	match
	// "\\p{Lu}": cc{0x41-0x5a 0xc0-0xd6 0xd8-0xde 0x100 0x102 0x104 0x106 0x108 0x10a 0x10c 0x10e 0x110 0x112 0x114 0x116 0x118 0x11a 0x11c 0x11e 0x120 0x122 0x124 0x126 0x128 0...(5056 bytes)
	//   "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZ\u00c0\u00d6\u00d8\u00de\u0100\u0100\u0102\u0102\u0104\u0104\u0106\u0106\u0108\u0108\u010a\u010a\u010c\u010c\u010e\u010e\u0110\u0110\u011...(8232 bytes)
	// "\\p{Uppercase_Letter}": cc{0x41-0x5a 0xc0-0xd6 0xd8-0xde 0x100 0x102 0x104 0x106 0x108 0x10a 0x10c 0x10e 0x110 0x112 0x114 0x116 0x118 0x11a 0x11c 0x11e 0x120 0x122 0x124 0x126 0x128 0...(5056 bytes)
	//   "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZ\u00c0\u00d6\u00d8\u00de\u0100\u0100\u0102\u0102\u0104\u0104\u0106\u0106\u0108\u0108\u010a\u010a\u010c\u010c\u010e\u010e\u0110\u0110\u011...(8232 bytes)
	// "\\p{upper case-let ter}": cc{0x41-0x5a 0xc0-0xd6 0xd8-0xde 0x100 0x102 0x104 0x106 0x108 0x10a 0x10c 0x10e 0x110 0x112 0x114 0x116 0x118 0x11a 0x11c 0x11e 0x120 0x122 0x124 0x126 0x128 0...(5056 bytes)
	//   "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZ\u00c0\u00d6\u00d8\u00de\u0100\u0100\u0102\u0102\u0104\u0104\u0106\u0106\u0108\u0108\u010a\u010a\u010c\u010c\u010e\u010e\u0110\u0110\u011...(8232 bytes)
	// "\\p{__upper case-let ter}": cc{0x41-0x5a 0xc0-0xd6 0xd8-0xde 0x100 0x102 0x104 0x106 0x108 0x10a 0x10c 0x10e 0x110 0x112 0x114 0x116 0x118 0x11a 0x11c 0x11e 0x120 0x122 0x124 0x126 0x128 0...(5056 bytes)
	//   "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZ\u00c0\u00d6\u00d8\u00de\u0100\u0100\u0102\u0102\u0104\u0104\u0106\u0106\u0108\u0108\u010a\u010a\u010c\u010c\u010e\u010e\u0110\u0110\u011...(8232 bytes)
	// "\\p{Canadian_Aboriginal}": cc{0x1400-0x167f 0x18b0-0x18f5 0x11ab0-0x11abf}
	//   "[᐀-ᙿᢰ-ᣵ𑪰-𑪿]" "[᐀-ᙿᢰ-ᣵ𑪰-𑪿]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u1400\u167f\u18b0\u18f5\U00011ab0\U00011abf" -> 2;   2	match
	// "[\\p{Lu}]": cc{0x41-0x5a 0xc0-0xd6 0xd8-0xde 0x100 0x102 0x104 0x106 0x108 0x10a 0x10c 0x10e 0x110 0x112 0x114 0x116 0x118 0x11a 0x11c 0x11e 0x120 0x122 0x124 0x126 0x128 0...(5056 bytes)
	//   "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" "[A-ZÀ-ÖØ-ÞĀĂĄĆĈĊČĎĐĒĔĖĘĚĜĞĠĢĤĦĨĪĬĮİĲĴĶĹĻĽĿŁŃŅŇŊŌŎŐŒŔŖŘŚŜŞŠŢŤŦŨŪŬŮŰŲŴŶŸŹŻŽƁƂƄƆƇƉ-ƋƎ-Ƒ...(2120 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZ\u00c0\u00d6\u00d8\u00de\u0100\u0100\u0102\u0102\u0104\u0104\u0106\u0106\u0108\u0108\u010a\u010a\u010c\u010c\u010e\u010e\u0110\u0110\u011...(8232 bytes)
	// "(?i)[\\p{Lu}]": cc{0x41-0x5a 0x61-0x7a 0xb5 0xc0-0xd6 0xd8-0xf6 0xf8-0x130 0x132-0x137 0x139-0x148 0x14a-0x18c 0x18e-0x1a9 0x1ac-0x1b9 0x1bc-0x1bd 0x1bf 0x1c4-0x1ef 0x1f1-0x220...(2168 bytes)
	//   "[A-Za-zµÀ-ÖØ-öø-İĲ-ķĹ-ňŊ-ƌƎ-ƩƬ-ƹƼƽƿǄ-ǯǱ-ȠȢ-ȳȺ-ɔɖɗəɛɜɠɡɣ-ɦɨ-ɬɯɱɲɵɽʀʂʃʇ-ʌʒʝʞͅͰ-ͳͶͷͻ-ͽͿΆΈ-ΊΌΎΏΑ-...(1046 bytes)" "[A-Za-zµÀ-ÖØ-öø-İĲ-ķĹ-ňŊ-ƌƎ-ƩƬ-ƹƼƽƿǄ-ǯǱ-ȠȢ-ȳȺ-ɔɖɗəɛɜɠɡɣ-ɦɨ-ɬɯɱɲɵɽʀʂʃʇ-ʌʒʝʞͅͰ-ͳͶͷͻ-ͽͿΆΈ-ΊΌΎΏΑ-...(1046 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz\u00b5\u00b5\u00c0\u00d6\u00d8\u00f6\u00f8\u0130\u0132\u0137\u0139\u0148\u014a\u018c\u018e\u01a9\u01ac\u01b9\u01bc\u01bd\u01bf\u01bf\u0...(2538 bytes)
	// "\\p{Any}": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "\\p{^Any}": cc{}
	//   "[^\\x00-\\x{10FFFF}]" "[^\\x00-\\x{10FFFF}]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "" -> 2;   2	match
	// "(?i)\\p{ascii}": cc{0x0-0x7f 0x17f 0x212a}
	//   "[\\x00-\\x7fſK]" "[\\x00-\\x7fſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\x7f\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "\\p{Assigned}": cc{0x0-0x377 0x37a-0x37f 0x384-0x38a 0x38c 0x38e-0x3a1 0x3a3-0x52f 0x531-0x556 0x559-0x58a 0x58d-0x58f 0x591-0x5c7 0x5d0-0x5ea 0x5ef-0x5f4 0x600-0x70d 0x70f-0x7...(10271 bytes)
	//   "[\\x00-ͷͺ-Ϳ΄-ΊΌΎ-ΡΣ-ԯԱ-Ֆՙ-֊֍-֏֑-ׇא-תׯ-״\\x{600}-܍\\x{70f}-݊ݍ-ޱ߀-ߺ߽-࠭࠰-࠾ࡀ-࡛࡞ࡠ-ࡪࡰ-\\x{891}ࢗ-ঃঅ-ঌএঐও-ন...(5639 bytes)" "[\\x00-ͷͺ-Ϳ΄-ΊΌΎ-ΡΣ-ԯԱ-Ֆՙ-֊֍-֏֑-ׇא-תׯ-״\\x{600}-܍\\x{70f}-݊ݍ-ޱ߀-ߺ߽-࠭࠰-࠾ࡀ-࡛࡞ࡠ-ࡪࡰ-\\x{891}ࢗ-ঃঅ-ঌএঐও-ন...(5639 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\u0377\u037a\u037f\u0384\u038a\u038c\u038c\u038e\u03a1\u03a3\u052f\u0531\u0556\u0559\u058a\u058d\u058f\u0591\u05c7\u05d0\u05ea\u05ef\u0...(12096 bytes)
	// "\\p{^Assigned}": cc{0x378-0x379 0x380-0x383 0x38b 0x38d 0x3a2 0x530 0x557-0x558 0x58b-0x58c 0x590 0x5c8-0x5cf 0x5eb-0x5ee 0x5f5-0x5ff 0x70e 0x74b-0x74c 0x7b2-0x7bf 0x7fb-0x7fc 0...(9007 bytes)
	//   "[\\x{378}\\x{379}\\x{380}-\\x{383}\\x{38b}\\x{38d}\\x{3a2}\\x{530}\\x{557}\\x{558}\\x{58b}\\x{58c}\\x{590}\\x{5c8}-\\x{5cf}\\x{5eb}-\\x{5ee}\\x{5f5}-\\x{5ff}\\x{70e}\\x{74b}\\x{74c}\\...(10588 bytes)" "[\\x{378}\\x{379}\\x{380}-\\x{383}\\x{38b}\\x{38d}\\x{3a2}\\x{530}\\x{557}\\x{558}\\x{58b}\\x{58c}\\x{590}\\x{5c8}-\\x{5cf}\\x{5eb}-\\x{5ee}\\x{5f5}-\\x{5ff}\\x{70e}\\x{74b}\\x{74c}\\...(10588 bytes)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u0378\u0379\u0380\u0383\u038b\u038b\u038d\u038d\u03a2\u03a2\u0530\u0530\u0557\u0558\u058b\u058c\u0590\u0590\u05c8\u05cf\u05eb\u05ee\u05f5\...(12098 bytes)
	// "[\\012-\\234]\\141": cat{cc{0xa-0x9c}lit{a}}
	//   "[\\n-\\x9c]a" "[\\n-\\x9c]a" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	rune "\n\u009c" -> 2;   2	rune1 "a" -> 3;   3	match
	// "[\\x{41}-\\x7a]\\x61": cat{cc{0x41-0x7a}lit{a}}
	//   "[A-z]a" "[A-z]a" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	rune "Az" -> 2;   2	rune1 "a" -> 3;   3	match
	// "a{,2}": str{a{,2}}
	//   "a\\{,2\\}" "a\\{,2\\}" cap=0 [""] prefix="a{,2}",true cond=0 n=7
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "{" -> 3;   3	rune1 "," -> 4;   4	rune1 "2" -> 5;   5	rune1 "}" -> 6;   6	match
	// "\\.\\^\\$\\\\": str{.^$\}
	//   "\\.\\^\\$\\\\" "\\.\\^\\$\\\\" cap=0 [""] prefix=".^$\\",true cond=0 n=6
	//     0	fail;   1*	rune1 "." -> 2;   2	rune1 "^" -> 3;   3	rune1 "$" -> 4;   4	rune1 "\\" -> 5;   5	match
	// "[a-zABC]": cc{0x41-0x43 0x61-0x7a}
	//   "[A-Ca-z]" "[A-Ca-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ACaz" -> 2;   2	match
	// "[^a]": cc{0x0-0x60 0x62-0x10ffff}
	//   "[^a]" "[^a]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00`b\U0010ffff" -> 2;   2	match
	// "[α-ε☺]": cc{0x3b1-0x3b5 0x263a}
	//   "[α-ε☺]" "[α-ε☺]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u03b1\u03b5\u263a\u263a" -> 2;   2	match
	// "a*{": cat{star{lit{a}}lit{{}}
	//   "a*\\{" "a*\\{" cap=0 [""] prefix="",false cond=0 n=5
	//     0	fail;   1	rune1 "a" -> 2;   2*	alt -> 1, 3;   3	rune1 "{" -> 4;   4	match
	// "(?:ab)*": star{str{ab}}
	//   "(?:ab)*" "(?:ab)*" cap=0 [""] prefix="",false cond=0 n=5
	//     0	fail;   1	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3*	alt -> 1, 4;   4	match
	// "(ab)*": star{cap{str{ab}}}
	//   "(ab)*" "(ab)*" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1	cap 2 -> 2;   2	rune1 "a" -> 3;   3	rune1 "b" -> 4;   4	cap 3 -> 5;   5*	alt -> 1, 6;   6	match
	// "ab|cd": alt{str{ab}str{cd}}
	//   "ab|cd" "ab|cd" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1	rune1 "a" -> 2;   2	rune1 "b" -> 6;   3	rune1 "c" -> 4;   4	rune1 "d" -> 6;   5*	alt -> 1, 3;   6	match
	// "a(b|c)d": cat{lit{a}cap{cc{0x62-0x63}}lit{d}}
	//   "a([bc])d" "a([bc])d" cap=1 ["" ""] prefix="a",false cond=0 n=7
	//     0	fail;   1*	rune1 "a" -> 2;   2	cap 2 -> 3;   3	rune "bc" -> 4;   4	cap 3 -> 5;   5	rune1 "d" -> 6;   6	match
	// "(?:a)": lit{a}
	//   "a" "a" cap=0 [""] prefix="a",true cond=0 n=3
	//     0	fail;   1*	rune1 "a" -> 2;   2	match
	// "(?:ab)(?:cd)": str{abcd}
	//   "abcd" "abcd" cap=0 [""] prefix="abcd",true cond=0 n=6
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 4;   4	rune1 "d" -> 5;   5	match
	// "(?:a+b+)(?:c+d+)": cat{plus{lit{a}}plus{lit{b}}plus{lit{c}}plus{lit{d}}}
	//   "a+b+c+d+" "a+b+c+d+" cap=0 [""] prefix="a",false cond=0 n=10
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	rune1 "b" -> 4;   4	alt -> 3, 5;   5	rune1 "c" -> 6;   6	alt -> 5, 7;   7	rune1 "d" -> 8;   8	alt -> 7, 9;  ...(168 bytes)
	// "(?:a+|b+)|(?:c+|d+)": alt{plus{lit{a}}plus{lit{b}}plus{lit{c}}plus{lit{d}}}
	//   "a+|b+|c+|d+" "a+|b+|c+|d+" cap=0 [""] prefix="",false cond=0 n=13
	//     0	fail;   1	rune1 "a" -> 2;   2	alt -> 1, 12;   3	rune1 "b" -> 4;   4	alt -> 3, 12;   5	alt -> 1, 3;   6	rune1 "c" -> 7;   7	alt -> 6, 12;   8	alt -> 5, 6;   ...(224 bytes)
	// "(?:a|b)|(?:c|d)": cc{0x61-0x64}
	//   "[a-d]" "[a-d]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ad" -> 2;   2	match
	// "a|.": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// ".|a": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "(?:[abc]|A|Z|hello|world)": alt{cc{0x41 0x5a 0x61-0x63}str{hello}str{world}}
	//   "[AZa-c]|hello|world" "[AZa-c]|hello|world" cap=0 [""] prefix="",false cond=0 n=15
	//     0	fail;   1	rune "AAZZac" -> 14;   2	rune1 "h" -> 3;   3	rune1 "e" -> 4;   4	rune1 "l" -> 5;   5	rune1 "l" -> 6;   6	rune1 "o" -> 14;   7	alt -> 1, 2;   8	run...(284 bytes)
	// "(?:[abc]|A|Z)": cc{0x41 0x5a 0x61-0x63}
	//   "[AZa-c]" "[AZa-c]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AAZZac" -> 2;   2	match
	// "\\Q+|*?{[\\E": str{+|*?{[}
	//   "\\+\\|\\*\\?\\{\\[" "\\+\\|\\*\\?\\{\\[" cap=0 [""] prefix="+|*?{[",true cond=0 n=8
	//     0	fail;   1*	rune1 "+" -> 2;   2	rune1 "|" -> 3;   3	rune1 "*" -> 4;   4	rune1 "?" -> 5;   5	rune1 "{" -> 6;   6	rune1 "[" -> 7;   7	match
	// "\\Q+\\E+": plus{lit{+}}
	//   "\\++" "\\++" cap=0 [""] prefix="+",false cond=0 n=4
	//     0	fail;   1*	rune1 "+" -> 2;   2	alt -> 1, 3;   3	match
	// "\\Qab\\E+": cat{lit{a}plus{lit{b}}}
	//   "ab+" "ab+" cap=0 [""] prefix="ab",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	alt -> 2, 4;   4	match
	// "\\Q\\\\E": lit{\}
	//   "\\\\" "\\\\" cap=0 [""] prefix="\\",true cond=0 n=3
	//     0	fail;   1*	rune1 "\\" -> 2;   2	match
	// "\\Q\\\\\\E": str{\\}
	//   "\\\\\\\\" "\\\\\\\\" cap=0 [""] prefix="\\\\",true cond=0 n=4
	//     0	fail;   1*	rune1 "\\" -> 2;   2	rune1 "\\" -> 3;   3	match
	// "(?m)^": bol{}
	//   "(?m:^)" "(?m:^)" cap=0 [""] prefix="",false cond=1 n=3
	//     0	fail;   1*	empty 1 -> 2;   2	match
	// "(?m)$": eol{}
	//   "(?m:$)" "(?m:$)" cap=0 [""] prefix="",false cond=2 n=3
	//     0	fail;   1*	empty 2 -> 2;   2	match
	// "(?-m)^": bot{}
	//   "\\A" "\\A" cap=0 [""] prefix="",false cond=4 n=3
	//     0	fail;   1*	empty 4 -> 2;   2	match
	// "(?-m)$": eot{}
	//   "(?-m:$)" "(?-m:$)" cap=0 [""] prefix="",false cond=8 n=3
	//     0	fail;   1*	empty 8 -> 2;   2	match
	// "(?m)\\A": bot{}
	//   "\\A" "\\A" cap=0 [""] prefix="",false cond=4 n=3
	//     0	fail;   1*	empty 4 -> 2;   2	match
	// "(?m)\\z": eot{\z}
	//   "\\z" "\\z" cap=0 [""] prefix="",false cond=8 n=3
	//     0	fail;   1*	empty 8 -> 2;   2	match
	// "(?-m)\\A": bot{}
	//   "\\A" "\\A" cap=0 [""] prefix="",false cond=4 n=3
	//     0	fail;   1*	empty 4 -> 2;   2	match
	// "(?-m)\\z": eot{\z}
	//   "\\z" "\\z" cap=0 [""] prefix="",false cond=8 n=3
	//     0	fail;   1*	empty 8 -> 2;   2	match
	// "(?P<name>a)": cap{name:lit{a}}
	//   "(?P<name>a)" "(?P<name>a)" cap=1 ["" "name"] prefix="a",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 4;   4	match
	// "(?<name>a)": cap{name:lit{a}}
	//   "(?P<name>a)" "(?P<name>a)" cap=1 ["" "name"] prefix="a",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 4;   4	match
	// "[Aa]": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "[\\x{100}\\x{101}]": litfold{Ā}
	//   "(?i:Ā)" "(?i:Ā)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u0100"/i -> 2;   2	match
	// "[Δδ]": litfold{Δ}
	//   "(?i:Δ)" "(?i:Δ)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\u0394"/i -> 2;   2	match
	// "abcde": str{abcde}
	//   "abcde" "abcde" cap=0 [""] prefix="abcde",true cond=0 n=7
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 4;   4	rune1 "d" -> 5;   5	rune1 "e" -> 6;   6	match
	// "[Aa][Bb]cd": cat{strfold{AB}str{cd}}
	//   "(?i:AB)cd" "(?i:AB)cd" cap=0 [""] prefix="",false cond=0 n=6
	//     0	fail;   1*	rune "A"/i -> 2;   2	rune "B"/i -> 3;   3	rune1 "c" -> 4;   4	rune1 "d" -> 5;   5	match
	// "abc|abd|aef|bcx|bcy": alt{cat{lit{a}alt{cat{lit{b}cc{0x63-0x64}}str{ef}}}cat{str{bc}cc{0x78-0x79}}}
	//   "a(?:b[cd]|ef)|bc[xy]" "a(?:b[cd]|ef)|bc[xy]" cap=0 [""] prefix="",false cond=0 n=12
	//     0	fail;   1	rune1 "a" -> 6;   2	rune1 "b" -> 3;   3	rune "cd" -> 11;   4	rune1 "e" -> 5;   5	rune1 "f" -> 11;   6	alt -> 2, 4;   7	rune1 "b" -> 8;   8	rune1 "...(217 bytes)
	// "ax+y|ax+z|ay+w": cat{lit{a}alt{cat{plus{lit{x}}lit{y}}cat{plus{lit{x}}lit{z}}cat{plus{lit{y}}lit{w}}}}
	//   "a(?:x+y|x+z|y+w)" "a(?:x+y|x+z|y+w)" cap=0 [""] prefix="a",false cond=0 n=14
	//     0	fail;   1*	rune1 "a" -> 12;   2	rune1 "x" -> 3;   3	alt -> 2, 4;   4	rune1 "y" -> 13;   5	rune1 "x" -> 6;   6	alt -> 5, 7;   7	rune1 "z" -> 13;   8	alt -> 2...(251 bytes)
	// "(?:.)": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "(?:x|(?:xa))": cat{lit{x}alt{emp{}lit{a}}}
	//   "x(?:(?:)|a)" "x(?:(?:)|a)" cap=0 [""] prefix="x",false cond=0 n=6
	//     0	fail;   1*	rune1 "x" -> 4;   2	nop -> 5;   3	rune1 "a" -> 5;   4	alt -> 2, 3;   5	match
	// "(?:.|(?:.a))": cat{dot{}alt{emp{}lit{a}}}
	//   "(?s:.(?:(?:)|a))" "(?s:.(?:(?:)|a))" cap=0 [""] prefix="",false cond=0 n=6
	//     0	fail;   1*	any -> 4;   2	nop -> 5;   3	rune1 "a" -> 5;   4	alt -> 2, 3;   5	match
	// "(?:A(?:A|a))": cat{lit{A}litfold{A}}
	//   "A(?i:A)" "A(?i:A)" cap=0 [""] prefix="A",false cond=0 n=4
	//     0	fail;   1*	rune1 "A" -> 2;   2	rune "A"/i -> 3;   3	match
	// "(?:A|a)": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "A|(?:A|a)": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "(?s).": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "(?-s).": dnl{}
	//   "(?-s:.)" "(?-s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	anynotnl -> 2;   2	match
	// "(?:(?:^).)": cat{bol{}dot{}}
	//   "(?ms:^.)" "(?ms:^.)" cap=0 [""] prefix="",false cond=1 n=4
	//     0	fail;   1*	empty 1 -> 2;   2	any -> 3;   3	match
	// "(?-s)(?:(?:^).)": cat{bol{}dnl{}}
	//   "(?m-s:^.)" "(?m-s:^.)" cap=0 [""] prefix="",false cond=1 n=4
	//     0	fail;   1*	empty 1 -> 2;   2	anynotnl -> 3;   3	match
	// "[\\s\\S]a": cat{cc{0x0-0x10ffff}lit{a}}
	//   "[\\x00-\\x{10ffff}]a" "[\\x00-\\x{10ffff}]a" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	any -> 2;   2	rune1 "a" -> 3;   3	match
	// "abc|abd": cat{str{ab}cc{0x63-0x64}}
	//   "ab[cd]" "ab[cd]" cap=0 [""] prefix="ab",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune "cd" -> 4;   4	match
	// "a(?:b)c|abd": cat{str{ab}cc{0x63-0x64}}
	//   "ab[cd]" "ab[cd]" cap=0 [""] prefix="ab",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune "cd" -> 4;   4	match
	// "abc|abd|aef|bcx|bcy": alt{cat{lit{a}alt{cat{lit{b}cc{0x63-0x64}}str{ef}}}cat{str{bc}cc{0x78-0x79}}}
	//   "a(?:b[cd]|ef)|bc[xy]" "a(?:b[cd]|ef)|bc[xy]" cap=0 [""] prefix="",false cond=0 n=12
	//     0	fail;   1	rune1 "a" -> 6;   2	rune1 "b" -> 3;   3	rune "cd" -> 11;   4	rune1 "e" -> 5;   5	rune1 "f" -> 11;   6	alt -> 2, 4;   7	rune1 "b" -> 8;   8	rune1 "...(217 bytes)
	// "abc|x|abd": alt{str{abc}lit{x}str{abd}}
	//   "abc|x|abd" "abc|x|abd" cap=0 [""] prefix="",false cond=0 n=11
	//     0	fail;   1	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	rune1 "c" -> 10;   4	rune1 "x" -> 10;   5	alt -> 1, 4;   6	rune1 "a" -> 7;   7	rune1 "b" -> 8;   8	rune1 "...(197 bytes)
	// "(?i)abc|ABD": cat{strfold{AB}cc{0x43-0x44 0x63-0x64}}
	//   "(?i:AB[CDcd])" "(?i:AB[CDcd])" cap=0 [""] prefix="",false cond=0 n=5
	//     0	fail;   1*	rune "A"/i -> 2;   2	rune "B"/i -> 3;   3	rune "CDcd" -> 4;   4	match
	// "[ab]c|[ab]d": cat{cc{0x61-0x62}cc{0x63-0x64}}
	//   "[ab][cd]" "[ab][cd]" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	rune "ab" -> 2;   2	rune "cd" -> 3;   3	match
	// ".c|.d": cat{dot{}cc{0x63-0x64}}
	//   "(?s:.[cd])" "(?s:.[cd])" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	any -> 2;   2	rune "cd" -> 3;   3	match
	// "x{2}|x{2}[0-9]": cat{rep{2,2 lit{x}}alt{emp{}cc{0x30-0x39}}}
	//   "x{2}(?:(?:)|[0-9])" "xx(?:(?:)|[0-9])" cap=0 [""] prefix="xx",false cond=0 n=7
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "x" -> 5;   3	nop -> 6;   4	rune "09" -> 6;   5	alt -> 3, 4;   6	match
	// "x{2}y|x{2}[0-9]y": cat{rep{2,2 lit{x}}alt{lit{y}cat{cc{0x30-0x39}lit{y}}}}
	//   "x{2}(?:y|[0-9]y)" "xx(?:y|[0-9]y)" cap=0 [""] prefix="xx",false cond=0 n=8
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune1 "x" -> 6;   3	rune1 "y" -> 7;   4	rune "09" -> 5;   5	rune1 "y" -> 7;   6	alt -> 3, 4;   7	match
	// "a.*?c|a.*?b": cat{lit{a}alt{cat{nstar{dot{}}lit{c}}cat{nstar{dot{}}lit{b}}}}
	//   "(?s:a(?:.*?c|.*?b))" "(?s:a(?:.*?c|.*?b))" cap=0 [""] prefix="a",false cond=0 n=10
	//     0	fail;   1*	rune1 "a" -> 8;   2	any -> 3;   3	alt -> 4, 2;   4	rune1 "c" -> 9;   5	any -> 6;   6	alt -> 7, 5;   7	rune1 "b" -> 9;   8	alt -> 3, 6;   9	match
	// "((((((((((x{2}){2}){2}){2}){2}){2}){2}){2}){2}))": cap{cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 lit{x}}}}}}}}}}}}}}}}}}}}
	//   "((((((((((x{2}){2}){2}){2}){2}){2}){2}){2}){2}))" "((((((((((xx)(xx))((xx)(xx)))(((xx)(xx))((xx)(xx))))((((xx)(xx))((xx)(xx)))(((xx)(xx))((xx)(xx)))))(((((xx)(xx))((xx)(xx)))(((xx)(xx))((xx)(xx))))((((xx)(xx))((...(1536 bytes)" cap=10 ["" "" "" "" "" "" "" "" "" "" ""] prefix="xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",true cond=0 n=1538
	//     0	fail;   1*	cap 2 -> 2;   2	cap 4 -> 3;   3	cap 6 -> 4;   4	cap 8 -> 5;   5	cap 10 -> 6;   6	cap 12 -> 7;   7	cap 14 -> 8;   8	cap 16 -> 9;   9	cap 18 -> 10;...(31694 bytes)
	// "((((((((((x{1}){2}){2}){2}){2}){2}){2}){2}){2}){2})": cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{2,2 cap{rep{1,1 lit{x}}}}}}}}}}}}}}}}}}}}}
	//   "((((((((((x{1}){2}){2}){2}){2}){2}){2}){2}){2}){2})" "((((((((((x)(x))((x)(x)))(((x)(x))((x)(x))))((((x)(x))((x)(x)))(((x)(x))((x)(x)))))(((((x)(x))((x)(x)))(((x)(x))((x)(x))))((((x)(x))((x)(x)))(((x)(x))((x)(x))))...(2558 bytes)" cap=10 ["" "" "" "" "" "" "" "" "" "" ""] prefix="xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",true cond=0 n=2560
	//     0	fail;   1*	cap 2 -> 2;   2	cap 4 -> 3;   3	cap 6 -> 4;   4	cap 8 -> 5;   5	cap 10 -> 6;   6	cap 12 -> 7;   7	cap 14 -> 8;   8	cap 16 -> 9;   9	cap 18 -> 10;...(53142 bytes)
	// "(((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((())))))))))))))))))))))))))))))))))))))))...(240 bytes)": cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{cap{...(605 bytes)
	//   "(((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((())))))))))))))))))))))))))))))))))))))))...(240 bytes)" "(((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((())))))))))))))))))))))))))))))))))))))))...(240 bytes)" cap=120 ["" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" "" ""] prefix="",true cond=0 n=243
	//     0	fail;   1*	cap 2 -> 2;   2	cap 4 -> 3;   3	cap 6 -> 4;   4	cap 8 -> 5;   5	cap 10 -> 6;   6	cap 12 -> 7;   7	cap 14 -> 8;   8	cap 16 -> 9;   9	cap 18 -> 10;...(4624 bytes)
	// "(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(...(600 bytes)": star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{star{...(725 bytes)
	//   "(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(...(600 bytes)" "(?:)" cap=0 [""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "(|||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||...(12347 bytes)": cap{emp{}}
	//   "()" "()" cap=1 ["" ""] prefix="",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	match
}

func ExampleParse_flags() {
	showAll(foldcasePats, syntax.FoldCase)
	showAll(literalPats, syntax.Literal)
	showAll(matchnlPats, syntax.MatchNL)
	showAll(nomatchnlPats, 0)
	showAll(stringPats, syntax.Perl)
	showAll(simplifyPats, syntax.MatchNL|syntax.Perl&^syntax.OneLine)
	showAll(compilePats, syntax.Perl)
	show(`a.b`, syntax.POSIX)
	show(`(?i)k`, syntax.Perl)
	show(`[[:word:]]x{3,}y{0}z{,2}`, syntax.Perl|syntax.NonGreedy)
	show(`\p{Greek}\P{Lu}\pN\p{^Han}`, syntax.Perl)
	// Output:
	// "AbCdE": strfold{ABCDE}
	//   "(?i:ABCDE)" "(?i:ABCDE)" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1*	rune "A"/i -> 2;   2	rune "B"/i -> 3;   3	rune "C"/i -> 4;   4	rune "D"/i -> 5;   5	rune "E"/i -> 6;   6	match
	// "[Aa]": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "a": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "A[F-g]": cat{litfold{A}cc{0x41-0x7a 0x17f 0x212a}}
	//   "(?i:A[A-zſK])" "(?i:A[A-zſK])" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	rune "A"/i -> 2;   2	rune "Az\u017f\u017f\u212a\u212a" -> 3;   3	match
	// "[[:upper:]]": cc{0x41-0x5a 0x61-0x7a 0x17f 0x212a}
	//   "[A-Za-zſK]" "[A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "[[:lower:]]": cc{0x41-0x5a 0x61-0x7a 0x17f 0x212a}
	//   "[A-Za-zſK]" "[A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "(|)^$.[*+?]{5,10},\\": str{(|)^$.[*+?]{5,10},\}
	//   "\\(\\|\\)\\^\\$\\.\\[\\*\\+\\?\\]\\{5,10\\},\\\\" "\\(\\|\\)\\^\\$\\.\\[\\*\\+\\?\\]\\{5,10\\},\\\\" cap=0 [""] prefix="(|)^$.[*+?]{5,10},\\",true cond=0 n=21
	//     0	fail;   1*	rune1 "(" -> 2;   2	rune1 "|" -> 3;   3	rune1 ")" -> 4;   4	rune1 "^" -> 5;   5	rune1 "$" -> 6;   6	rune1 "." -> 7;   7	rune1 "[" -> 8;   8	rune1...(412 bytes)
	// ".": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "\n": lit{
	// }
	//   "\\n" "\\n" cap=0 [""] prefix="\n",true cond=0 n=3
	//     0	fail;   1*	rune1 "\n" -> 2;   2	match
	// "[^a]": cc{0x0-0x60 0x62-0x10ffff}
	//   "[^a]" "[^a]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00`b\U0010ffff" -> 2;   2	match
	// "[a\\n]": cc{0xa 0x61}
	//   "[\\na]" "[\\na]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\n\naa" -> 2;   2	match
	// ".": dnl{}
	//   "(?-s:.)" "(?-s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	anynotnl -> 2;   2	match
	// "\n": lit{
	// }
	//   "\\n" "\\n" cap=0 [""] prefix="\n",true cond=0 n=3
	//     0	fail;   1*	rune1 "\n" -> 2;   2	match
	// "[^a]": cc{0x0-0x9 0xb-0x60 0x62-0x10ffff}
	//   "[^\\na]" "[^\\na]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\t\v`b\U0010ffff" -> 2;   2	match
	// "[a\\n]": cc{0xa 0x61}
	//   "[\\na]" "[\\na]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\n\naa" -> 2;   2	match
	// "x(?i:ab*c|d?e)1": cat{lit{x}alt{cat{litfold{A}star{litfold{B}}litfold{C}}cat{que{litfold{D}}litfold{E}}}lit{1}}
	//   "x(?i:AB*C|D?E)1" "x(?i:AB*C|D?E)1" cap=0 [""] prefix="x",false cond=0 n=12
	//     0	fail;   1*	rune1 "x" -> 9;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 10;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "...(219 bytes)
	// "x(?i:ab*cd?e)1": cat{lit{x}litfold{A}star{litfold{B}}litfold{C}que{litfold{D}}litfold{E}lit{1}}
	//   "x(?i:AB*CD?E)1" "x(?i:AB*CD?E)1" cap=0 [""] prefix="x",false cond=0 n=11
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 7;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "E...(200 bytes)
	// "0(?i:ab*c|d?e)1": cat{lit{0}alt{cat{litfold{A}star{litfold{B}}litfold{C}}cat{que{litfold{D}}litfold{E}}}lit{1}}
	//   "(?i:0(?:AB*C|D?E)1)" "(?i:0(?:AB*C|D?E)1)" cap=0 [""] prefix="0",false cond=0 n=12
	//     0	fail;   1*	rune1 "0" -> 9;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 10;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "...(219 bytes)
	// "0(?i:ab*cd?e)1": cat{lit{0}litfold{A}star{litfold{B}}litfold{C}que{litfold{D}}litfold{E}lit{1}}
	//   "(?i:0AB*CD?E1)" "(?i:0AB*CD?E1)" cap=0 [""] prefix="0",false cond=0 n=11
	//     0	fail;   1*	rune1 "0" -> 2;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 7;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "E...(200 bytes)
	// "x(?i:ab*c|d?e)": cat{lit{x}alt{cat{litfold{A}star{litfold{B}}litfold{C}}cat{que{litfold{D}}litfold{E}}}}
	//   "x(?i:AB*C|D?E)" "x(?i:AB*C|D?E)" cap=0 [""] prefix="x",false cond=0 n=11
	//     0	fail;   1*	rune1 "x" -> 9;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 10;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "...(198 bytes)
	// "x(?i:ab*cd?e)": cat{lit{x}litfold{A}star{litfold{B}}litfold{C}que{litfold{D}}litfold{E}}
	//   "x(?i:AB*CD?E)" "x(?i:AB*CD?E)" cap=0 [""] prefix="x",false cond=0 n=10
	//     0	fail;   1*	rune1 "x" -> 2;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 7;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "E...(179 bytes)
	// "0(?i:ab*c|d?e)": cat{lit{0}alt{cat{litfold{A}star{litfold{B}}litfold{C}}cat{que{litfold{D}}litfold{E}}}}
	//   "(?i:0(?:AB*C|D?E))" "(?i:0(?:AB*C|D?E))" cap=0 [""] prefix="0",false cond=0 n=11
	//     0	fail;   1*	rune1 "0" -> 9;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 10;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "...(198 bytes)
	// "0(?i:ab*cd?e)": cat{lit{0}litfold{A}star{litfold{B}}litfold{C}que{litfold{D}}litfold{E}}
	//   "(?i:0AB*CD?E)" "(?i:0AB*CD?E)" cap=0 [""] prefix="0",false cond=0 n=10
	//     0	fail;   1*	rune1 "0" -> 2;   2	rune "A"/i -> 4;   3	rune "B"/i -> 4;   4	alt -> 3, 5;   5	rune "C"/i -> 7;   6	rune "D"/i -> 8;   7	alt -> 6, 8;   8	rune "E...(179 bytes)
	// "(?i:ab*c|d?e)1": cat{alt{cat{litfold{A}star{litfold{B}}litfold{C}}cat{que{litfold{D}}litfold{E}}}lit{1}}
	//   "(?i:(?:AB*C|D?E)1)" "(?i:(?:AB*C|D?E)1)" cap=0 [""] prefix="",false cond=0 n=11
	//     0	fail;   1	rune "A"/i -> 3;   2	rune "B"/i -> 3;   3	alt -> 2, 4;   4	rune "C"/i -> 9;   5	rune "D"/i -> 7;   6	alt -> 5, 7;   7	rune "E"/i -> 9;   8*	alt ->...(197 bytes)
	// "(?i:ab*cd?e)1": cat{litfold{A}star{litfold{B}}litfold{C}que{litfold{D}}litfold{E}lit{1}}
	//   "(?i:AB*CD?E1)" "(?i:AB*CD?E1)" cap=0 [""] prefix="",false cond=0 n=10
	//     0	fail;   1*	rune "A"/i -> 3;   2	rune "B"/i -> 3;   3	alt -> 2, 4;   4	rune "C"/i -> 6;   5	rune "D"/i -> 7;   6	alt -> 5, 7;   7	rune "E"/i -> 8;   8	rune1 ...(179 bytes)
	// "(?i:ab)[123](?i:cd)": cat{strfold{AB}cc{0x31-0x33}strfold{CD}}
	//   "(?i:AB[1-3]CD)" "(?i:AB[1-3]CD)" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1*	rune "A"/i -> 2;   2	rune "B"/i -> 3;   3	rune "13" -> 4;   4	rune "C"/i -> 5;   5	rune "D"/i -> 6;   6	match
	// "(?i:ab*c|d?e)": alt{cat{litfold{A}star{litfold{B}}litfold{C}}cat{que{litfold{D}}litfold{E}}}
	//   "(?i:AB*C|D?E)" "(?i:AB*C|D?E)" cap=0 [""] prefix="",false cond=0 n=10
	//     0	fail;   1	rune "A"/i -> 3;   2	rune "B"/i -> 3;   3	alt -> 2, 4;   4	rune "C"/i -> 9;   5	rune "D"/i -> 7;   6	alt -> 5, 7;   7	rune "E"/i -> 9;   8*	alt ->...(176 bytes)
	// "[Aa][Bb]": strfold{AB}
	//   "(?i:AB)" "(?i:AB)" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	rune "A"/i -> 2;   2	rune "B"/i -> 3;   3	match
	// "[Aa][Bb]*[Cc]": cat{litfold{A}star{litfold{B}}litfold{C}}
	//   "(?i:AB*C)" "(?i:AB*C)" cap=0 [""] prefix="",false cond=0 n=6
	//     0	fail;   1*	rune "A"/i -> 3;   2	rune "B"/i -> 3;   3	alt -> 2, 4;   4	rune "C"/i -> 5;   5	match
	// "A(?:[Bb][Cc]|[Dd])[Zz]": cat{lit{A}alt{strfold{BC}litfold{D}}litfold{Z}}
	//   "A(?i:(?:BC|D)Z)" "A(?i:(?:BC|D)Z)" cap=0 [""] prefix="A",false cond=0 n=8
	//     0	fail;   1*	rune1 "A" -> 5;   2	rune "B"/i -> 3;   3	rune "C"/i -> 6;   4	rune "D"/i -> 6;   5	alt -> 2, 4;   6	rune "Z"/i -> 7;   7	match
	// "[Aa](?:[Bb][Cc]|[Dd])Z": cat{litfold{A}alt{strfold{BC}litfold{D}}lit{Z}}
	//   "(?i:A(?:BC|D))Z" "(?i:A(?:BC|D))Z" cap=0 [""] prefix="",false cond=0 n=8
	//     0	fail;   1*	rune "A"/i -> 5;   2	rune "B"/i -> 3;   3	rune "C"/i -> 6;   4	rune "D"/i -> 6;   5	alt -> 2, 4;   6	rune1 "Z" -> 7;   7	match
	// "a": lit{a}
	//   "a" "a" cap=0 [""] prefix="a",true cond=0 n=3
	//     0	fail;   1*	rune1 "a" -> 2;   2	match
	// "ab": str{ab}
	//   "ab" "ab" cap=0 [""] prefix="ab",true cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	match
	// "a|b": cc{0x61-0x62}
	//   "[ab]" "[ab]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ab" -> 2;   2	match
	// "ab|cd": alt{str{ab}str{cd}}
	//   "ab|cd" "ab|cd" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1	rune1 "a" -> 2;   2	rune1 "b" -> 6;   3	rune1 "c" -> 4;   4	rune1 "d" -> 6;   5*	alt -> 1, 3;   6	match
	// "(ab)*": star{cap{str{ab}}}
	//   "(ab)*" "(ab)*" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1	cap 2 -> 2;   2	rune1 "a" -> 3;   3	rune1 "b" -> 4;   4	cap 3 -> 5;   5*	alt -> 1, 6;   6	match
	// "(ab)+": plus{cap{str{ab}}}
	//   "(ab)+" "(ab)+" cap=1 ["" ""] prefix="ab",false cond=0 n=7
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	rune1 "b" -> 4;   4	cap 3 -> 5;   5	alt -> 1, 6;   6	match
	// "(ab)?": que{cap{str{ab}}}
	//   "(ab)?" "(ab)?" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1	cap 2 -> 2;   2	rune1 "a" -> 3;   3	rune1 "b" -> 4;   4	cap 3 -> 6;   5*	alt -> 1, 6;   6	match
	// ".": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "^": bol{}
	//   "(?m:^)" "(?m:^)" cap=0 [""] prefix="",false cond=1 n=3
	//     0	fail;   1*	empty 1 -> 2;   2	match
	// "$": eol{}
	//   "(?m:$)" "(?m:$)" cap=0 [""] prefix="",false cond=2 n=3
	//     0	fail;   1*	empty 2 -> 2;   2	match
	// "[ac]": cc{0x61 0x63}
	//   "[ac]" "[ac]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "aacc" -> 2;   2	match
	// "[^ac]": cc{0x0-0x60 0x62 0x64-0x10ffff}
	//   "[^ac]" "[^ac]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00`bbd\U0010ffff" -> 2;   2	match
	// "[[:alnum:]]": cc{0x30-0x39 0x41-0x5a 0x61-0x7a}
	//   "[0-9A-Za-z]" "[0-9A-Za-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09AZaz" -> 2;   2	match
	// "[[:alpha:]]": cc{0x41-0x5a 0x61-0x7a}
	//   "[A-Za-z]" "[A-Za-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz" -> 2;   2	match
	// "[[:blank:]]": cc{0x9 0x20}
	//   "[\\t ]" "[\\t ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\t\t  " -> 2;   2	match
	// "[[:cntrl:]]": cc{0x0-0x1f 0x7f}
	//   "[\\x00-\\x1f\\x7f]" "[\\x00-\\x1f\\x7f]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\x1f\x7f\x7f" -> 2;   2	match
	// "[[:digit:]]": cc{0x30-0x39}
	//   "[0-9]" "[0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09" -> 2;   2	match
	// "[[:graph:]]": cc{0x21-0x7e}
	//   "[!-~]" "[!-~]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "!~" -> 2;   2	match
	// "[[:lower:]]": cc{0x61-0x7a}
	//   "[a-z]" "[a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "az" -> 2;   2	match
	// "[[:print:]]": cc{0x20-0x7e}
	//   "[ -~]" "[ -~]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune " ~" -> 2;   2	match
	// "[[:punct:]]": cc{0x21-0x2f 0x3a-0x40 0x5b-0x60 0x7b-0x7e}
	//   "[!-/:-@\\[-`\\{-~]" "[!-/:-@\\[-`\\{-~]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "!/:@[`{~" -> 2;   2	match
	// "[[:space:]]": cc{0x9-0xd 0x20}
	//   "[\\t-\\r ]" "[\\t-\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\t\r  " -> 2;   2	match
	// "[[:upper:]]": cc{0x41-0x5a}
	//   "[A-Z]" "[A-Z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZ" -> 2;   2	match
	// "[[:xdigit:]]": cc{0x30-0x39 0x41-0x46 0x61-0x66}
	//   "[0-9A-Fa-f]" "[0-9A-Fa-f]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09AFaf" -> 2;   2	match
	// "\\d": cc{0x30-0x39}
	//   "[0-9]" "[0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09" -> 2;   2	match
	// "\\s": cc{0x9-0xa 0xc-0xd 0x20}
	//   "[\\t\\n\\f\\r ]" "[\\t\\n\\f\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\t\n\f\r  " -> 2;   2	match
	// "\\w": cc{0x30-0x39 0x41-0x5a 0x5f 0x61-0x7a}
	//   "[0-9A-Z_a-z]" "[0-9A-Z_a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09AZ__az" -> 2;   2	match
	// "\\D": cc{0x0-0x2f 0x3a-0x10ffff}
	//   "[^0-9]" "[^0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:\U0010ffff" -> 2;   2	match
	// "\\S": cc{0x0-0x8 0xb 0xe-0x1f 0x21-0x10ffff}
	//   "[^\\t\\n\\f\\r ]" "[^\\t\\n\\f\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\b\v\v\x0e\x1f!\U0010ffff" -> 2;   2	match
	// "\\W": cc{0x0-0x2f 0x3a-0x40 0x5b-0x5e 0x60 0x7b-0x10ffff}
	//   "[^0-9A-Z_a-z]" "[^0-9A-Z_a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:@[^``{\U0010ffff" -> 2;   2	match
	// "[\\d]": cc{0x30-0x39}
	//   "[0-9]" "[0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09" -> 2;   2	match
	// "[\\s]": cc{0x9-0xa 0xc-0xd 0x20}
	//   "[\\t\\n\\f\\r ]" "[\\t\\n\\f\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\t\n\f\r  " -> 2;   2	match
	// "[\\w]": cc{0x30-0x39 0x41-0x5a 0x5f 0x61-0x7a}
	//   "[0-9A-Z_a-z]" "[0-9A-Z_a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "09AZ__az" -> 2;   2	match
	// "[\\D]": cc{0x0-0x2f 0x3a-0x10ffff}
	//   "[^0-9]" "[^0-9]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:\U0010ffff" -> 2;   2	match
	// "[\\S]": cc{0x0-0x8 0xb 0xe-0x1f 0x21-0x10ffff}
	//   "[^\\t\\n\\f\\r ]" "[^\\t\\n\\f\\r ]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\b\v\v\x0e\x1f!\U0010ffff" -> 2;   2	match
	// "[\\W]": cc{0x0-0x2f 0x3a-0x40 0x5b-0x5e 0x60 0x7b-0x10ffff}
	//   "[^0-9A-Z_a-z]" "[^0-9A-Z_a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00/:@[^``{\U0010ffff" -> 2;   2	match
	// "a{1}": rep{1,1 lit{a}}
	//   "a{1}" "a" cap=0 [""] prefix="a",true cond=0 n=3
	//     0	fail;   1*	rune1 "a" -> 2;   2	match
	// "a{2}": rep{2,2 lit{a}}
	//   "a{2}" "aa" cap=0 [""] prefix="aa",true cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	match
	// "a{5}": rep{5,5 lit{a}}
	//   "a{5}" "aaaaa" cap=0 [""] prefix="aaaaa",true cond=0 n=7
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	rune1 "a" -> 4;   4	rune1 "a" -> 5;   5	rune1 "a" -> 6;   6	match
	// "a{0,1}": rep{0,1 lit{a}}
	//   "a{0,1}" "a?" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 3;   2*	alt -> 1, 3;   3	match
	// "(a){0,2}": rep{0,2 cap{lit{a}}}
	//   "(a){0,2}" "(?:(a)(a)?)?" cap=1 ["" ""] prefix="",false cond=0 n=10
	//     0	fail;   1	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 7;   4	cap 2 -> 5;   5	rune1 "a" -> 6;   6	cap 3 -> 9;   7	alt -> 4, 9;   8*	alt -> 1, 9;   9	match
	// "(a){0,4}": rep{0,4 cap{lit{a}}}
	//   "(a){0,4}" "(?:(a)(?:(a)(?:(a)(a)?)?)?)?" cap=1 ["" ""] prefix="",false cond=0 n=18
	//     0	fail;   1	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 15;   4	cap 2 -> 5;   5	rune1 "a" -> 6;   6	cap 3 -> 14;   7	cap 2 -> 8;   8	rune1 "a" -> 9;   9	cap ...(307 bytes)
	// "(a){2,6}": rep{2,6 cap{lit{a}}}
	//   "(a){2,6}" "(a)(a)(?:(a)(?:(a)(?:(a)(a)?)?)?)?" cap=1 ["" ""] prefix="aa",false cond=0 n=24
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	cap 3 -> 4;   4	cap 2 -> 5;   5	rune1 "a" -> 6;   6	cap 3 -> 22;   7	cap 2 -> 8;   8	rune1 "a" -> 9;   9	cap ...(418 bytes)
	// "a{0,2}": rep{0,2 lit{a}}
	//   "a{0,2}" "(?:aa?)?" cap=0 [""] prefix="",false cond=0 n=6
	//     0	fail;   1	rune1 "a" -> 3;   2	rune1 "a" -> 5;   3	alt -> 2, 5;   4*	alt -> 1, 5;   5	match
	// "a{0,4}": rep{0,4 lit{a}}
	//   "a{0,4}" "(?:a(?:a(?:aa?)?)?)?" cap=0 [""] prefix="",false cond=0 n=10
	//     0	fail;   1	rune1 "a" -> 7;   2	rune1 "a" -> 6;   3	rune1 "a" -> 5;   4	rune1 "a" -> 9;   5	alt -> 4, 9;   6	alt -> 3, 9;   7	alt -> 2, 9;   8*	alt -> 1, 9;  ...(168 bytes)
	// "a{2,6}": rep{2,6 lit{a}}
	//   "a{2,6}" "aa(?:a(?:a(?:aa?)?)?)?" cap=0 [""] prefix="aa",false cond=0 n=12
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 10;   3	rune1 "a" -> 9;   4	rune1 "a" -> 8;   5	rune1 "a" -> 7;   6	rune1 "a" -> 11;   7	alt -> 6, 11;   8	alt -...(214 bytes)
	// "a{0,}": rep{0,-1 lit{a}}
	//   "a{0,}" "a*" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 2;   2*	alt -> 1, 3;   3	match
	// "a{1,}": rep{1,-1 lit{a}}
	//   "a{1,}" "a+" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	match
	// "a{2,}": rep{2,-1 lit{a}}
	//   "a{2,}" "aa+" cap=0 [""] prefix="aa",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	alt -> 2, 4;   4	match
	// "a{5,}": rep{5,-1 lit{a}}
	//   "a{5,}" "aaaaa+" cap=0 [""] prefix="aaaaa",false cond=0 n=8
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "a" -> 3;   3	rune1 "a" -> 4;   4	rune1 "a" -> 5;   5	rune1 "a" -> 6;   6	alt -> 5, 7;   7	match
	// "(?:a{1,}){1,}": rep{1,-1 rep{1,-1 lit{a}}}
	//   "(?:a{1,}){1,}" "a+" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	match
	// "(a{1,}b{1,})": cap{cat{rep{1,-1 lit{a}}rep{1,-1 lit{b}}}}
	//   "(a{1,}b{1,})" "(a+b+)" cap=1 ["" ""] prefix="a",false cond=0 n=8
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	alt -> 2, 4;   4	rune1 "b" -> 5;   5	alt -> 4, 6;   6	cap 3 -> 7;   7	match
	// "a{1,}|b{1,}": alt{rep{1,-1 lit{a}}rep{1,-1 lit{b}}}
	//   "a{1,}|b{1,}" "a+|b+" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1	rune1 "a" -> 2;   2	alt -> 1, 6;   3	rune1 "b" -> 4;   4	alt -> 3, 6;   5*	alt -> 1, 3;   6	match
	// "(?:a{1,})*": star{rep{1,-1 lit{a}}}
	//   "(?:a{1,})*" "(?:a+)*" cap=0 [""] prefix="",false cond=0 n=5
	//     0	fail;   1	rune1 "a" -> 2;   2	alt -> 1, 3;   3*	alt -> 1, 4;   4	match
	// "(?:a{1,})+": plus{rep{1,-1 lit{a}}}
	//   "(?:a{1,})+" "a+" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	match
	// "(?:a{1,})?": que{rep{1,-1 lit{a}}}
	//   "(?:a{1,})?" "(?:a+)?" cap=0 [""] prefix="",false cond=0 n=5
	//     0	fail;   1	rune1 "a" -> 2;   2	alt -> 1, 4;   3*	alt -> 1, 4;   4	match
	// "": emp{}
	//   "(?:)" "(?:)" cap=0 [""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "a{0}": rep{0,0 lit{a}}
	//   "a{0}" "(?:)" cap=0 [""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "[ab]": cc{0x61-0x62}
	//   "[ab]" "[ab]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ab" -> 2;   2	match
	// "[abc]": cc{0x61-0x63}
	//   "[a-c]" "[a-c]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "ac" -> 2;   2	match
	// "[a-za-za-z]": cc{0x61-0x7a}
	//   "[a-z]" "[a-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "az" -> 2;   2	match
	// "[A-Za-zA-Za-z]": cc{0x41-0x5a 0x61-0x7a}
	//   "[A-Za-z]" "[A-Za-z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz" -> 2;   2	match
	// "[ABCDEFGH]": cc{0x41-0x48}
	//   "[A-H]" "[A-H]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AH" -> 2;   2	match
	// "[AB-CD-EF-GH]": cc{0x41-0x48}
	//   "[A-H]" "[A-H]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AH" -> 2;   2	match
	// "[W-ZP-XE-R]": cc{0x45-0x5a}
	//   "[E-Z]" "[E-Z]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "EZ" -> 2;   2	match
	// "[a-ee-gg-m]": cc{0x61-0x6d}
	//   "[a-m]" "[a-m]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "am" -> 2;   2	match
	// "[a-ea-ha-m]": cc{0x61-0x6d}
	//   "[a-m]" "[a-m]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "am" -> 2;   2	match
	// "[a-ma-ha-e]": cc{0x61-0x6d}
	//   "[a-m]" "[a-m]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "am" -> 2;   2	match
	// "[a-zA-Z0-9 -~]": cc{0x20-0x7e}
	//   "[ -~]" "[ -~]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune " ~" -> 2;   2	match
	// "[^[:cntrl:][:^cntrl:]]": cc{}
	//   "[^\\x00-\\x{10FFFF}]" "[^\\x00-\\x{10FFFF}]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "" -> 2;   2	match
	// "[[:cntrl:][:^cntrl:]]": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "(?i)A": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "(?i)a": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "(?i)[A]": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "(?i)[a]": litfold{A}
	//   "(?i:A)" "(?i:A)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "A"/i -> 2;   2	match
	// "(?i)K": litfold{K}
	//   "(?i:K)" "(?i:K)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "K"/i -> 2;   2	match
	// "(?i)k": litfold{K}
	//   "(?i:K)" "(?i:K)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "K"/i -> 2;   2	match
	// "(?i)\\x{212a}": litfold{K}
	//   "(?i:K)" "(?i:K)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "K"/i -> 2;   2	match
	// "(?i)[K]": cc{0x4b 0x6b 0x212a}
	//   "[KkK]" "[KkK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "KKkk\u212a\u212a" -> 2;   2	match
	// "(?i)[k]": cc{0x4b 0x6b 0x212a}
	//   "[KkK]" "[KkK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "KKkk\u212a\u212a" -> 2;   2	match
	// "(?i)[\\x{212a}]": cc{0x4b 0x6b 0x212a}
	//   "[KkK]" "[KkK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "KKkk\u212a\u212a" -> 2;   2	match
	// "(?i)[a-z]": cc{0x41-0x5a 0x61-0x7a 0x17f 0x212a}
	//   "[A-Za-zſK]" "[A-Za-zſK]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "AZaz\u017f\u017f\u212a\u212a" -> 2;   2	match
	// "(?i)[\\x00-\\x{FFFD}]": cc{0x0-0xfffd}
	//   "[\\x00-�]" "[\\x00-�]" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "\x00\ufffd" -> 2;   2	match
	// "(?i)[\\x00-\\x{10FFFF}]": dot{}
	//   "(?s:.)" "(?s:.)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	any -> 2;   2	match
	// "(a|b|c|)": cap{alt{cc{0x61-0x63}emp{}}}
	//   "([a-c]|(?:))" "([a-c]|(?:))" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1*	cap 2 -> 4;   2	rune "ac" -> 5;   3	nop -> 5;   4	alt -> 2, 3;   5	cap 3 -> 6;   6	match
	// "(a|b|)": cap{alt{cc{0x61-0x62}emp{}}}
	//   "([ab]|(?:))" "([ab]|(?:))" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1*	cap 2 -> 4;   2	rune "ab" -> 5;   3	nop -> 5;   4	alt -> 2, 3;   5	cap 3 -> 6;   6	match
	// "(|)": cap{emp{}}
	//   "()" "()" cap=1 ["" ""] prefix="",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	match
	// "a()": cat{lit{a}cap{emp{}}}
	//   "a()" "a()" cap=1 ["" ""] prefix="a",true cond=0 n=6
	//     0	fail;   1*	rune1 "a" -> 2;   2	cap 2 -> 3;   3	nop -> 4;   4	cap 3 -> 5;   5	match
	// "(()|())": cap{alt{cap{emp{}}cap{emp{}}}}
	//   "(()|())" "(()|())" cap=3 ["" "" "" ""] prefix="",false cond=0 n=11
	//     0	fail;   1*	cap 2 -> 8;   2	cap 4 -> 3;   3	nop -> 4;   4	cap 5 -> 9;   5	cap 6 -> 6;   6	nop -> 7;   7	cap 7 -> 9;   8	alt -> 2, 5;   9	cap 3 -> 10;  10	mat...(162 bytes)
	// "(a|)": cap{alt{lit{a}emp{}}}
	//   "(a|(?:))" "(a|(?:))" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1*	cap 2 -> 4;   2	rune1 "a" -> 5;   3	nop -> 5;   4	alt -> 2, 3;   5	cap 3 -> 6;   6	match
	// "ab()cd()": cat{str{ab}cap{emp{}}str{cd}cap{emp{}}}
	//   "ab()cd()" "ab()cd()" cap=2 ["" "" ""] prefix="abcd",true cond=0 n=12
	//     0	fail;   1*	rune1 "a" -> 2;   2	rune1 "b" -> 3;   3	cap 2 -> 4;   4	nop -> 5;   5	cap 3 -> 6;   6	rune1 "c" -> 7;   7	rune1 "d" -> 8;   8	cap 4 -> 9;   9	nop...(194 bytes)
	// "()": cap{emp{}}
	//   "()" "()" cap=1 ["" ""] prefix="",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	match
	// "()*": star{cap{emp{}}}
	//   "()*" "()*" cap=1 ["" ""] prefix="",false cond=0 n=7
	//     0	fail;   1	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	alt -> 1, 6;   5*	alt -> 1, 6;   6	match
	// "()+": plus{cap{emp{}}}
	//   "()+" "()+" cap=1 ["" ""] prefix="",false cond=0 n=6
	//     0	fail;   1*	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	alt -> 1, 5;   5	match
	// "()?": que{cap{emp{}}}
	//   "()?" "()?" cap=1 ["" ""] prefix="",false cond=0 n=6
	//     0	fail;   1	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 5;   4*	alt -> 1, 5;   5	match
	// "(){0}": rep{0,0 cap{emp{}}}
	//   "(){0}" "(?:)" cap=1 ["" ""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "(){1}": rep{1,1 cap{emp{}}}
	//   "(){1}" "()" cap=1 ["" ""] prefix="",true cond=0 n=5
	//     0	fail;   1*	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	match
	// "(){1,}": rep{1,-1 cap{emp{}}}
	//   "(){1,}" "()+" cap=1 ["" ""] prefix="",false cond=0 n=6
	//     0	fail;   1*	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 4;   4	alt -> 1, 5;   5	match
	// "(){0,2}": rep{0,2 cap{emp{}}}
	//   "(){0,2}" "(?:()()?)?" cap=1 ["" ""] prefix="",false cond=0 n=10
	//     0	fail;   1	cap 2 -> 2;   2	nop -> 3;   3	cap 3 -> 7;   4	cap 2 -> 5;   5	nop -> 6;   6	cap 3 -> 9;   7	alt -> 4, 9;   8*	alt -> 1, 9;   9	match
	// "a": lit{a}
	//   "a" "a" cap=0 [""] prefix="a",true cond=0 n=3
	//     0	fail;   1*	rune1 "a" -> 2;   2	match
	// "[A-M][n-z]": cat{cc{0x41-0x4d}cc{0x6e-0x7a}}
	//   "[A-M][n-z]" "[A-M][n-z]" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1*	rune "AM" -> 2;   2	rune "nz" -> 3;   3	match
	// "": emp{}
	//   "(?:)" "(?:)" cap=0 [""] prefix="",true cond=0 n=3
	//     0	fail;   1*	nop -> 2;   2	match
	// "a?": que{lit{a}}
	//   "a?" "a?" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 3;   2*	alt -> 1, 3;   3	match
	// "a??": nque{lit{a}}
	//   "a??" "a??" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 3;   2*	alt -> 3, 1;   3	match
	// "a+": plus{lit{a}}
	//   "a+" "a+" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	match
	// "a+?": nplus{lit{a}}
	//   "a+?" "a+?" cap=0 [""] prefix="a",false cond=0 n=4
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 3, 1;   3	match
	// "a*": star{lit{a}}
	//   "a*" "a*" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 2;   2*	alt -> 1, 3;   3	match
	// "a*?": nstar{lit{a}}
	//   "a*?" "a*?" cap=0 [""] prefix="",false cond=0 n=4
	//     0	fail;   1	rune1 "a" -> 2;   2*	alt -> 3, 1;   3	match
	// "a+b+": cat{plus{lit{a}}plus{lit{b}}}
	//   "a+b+" "a+b+" cap=0 [""] prefix="a",false cond=0 n=6
	//     0	fail;   1*	rune1 "a" -> 2;   2	alt -> 1, 3;   3	rune1 "b" -> 4;   4	alt -> 3, 5;   5	match
	// "(a+)(b+)": cat{cap{plus{lit{a}}}cap{plus{lit{b}}}}
	//   "(a+)(b+)" "(a+)(b+)" cap=2 ["" "" ""] prefix="a",false cond=0 n=10
	//     0	fail;   1*	cap 2 -> 2;   2	rune1 "a" -> 3;   3	alt -> 2, 4;   4	cap 3 -> 5;   5	cap 4 -> 6;   6	rune1 "b" -> 7;   7	alt -> 6, 8;   8	cap 5 -> 9;   9	match
	// "a+|b+": alt{plus{lit{a}}plus{lit{b}}}
	//   "a+|b+" "a+|b+" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1	rune1 "a" -> 2;   2	alt -> 1, 6;   3	rune1 "b" -> 4;   4	alt -> 3, 6;   5*	alt -> 1, 3;   6	match
	// "A[Aa]": cat{lit{A}litfold{A}}
	//   "A(?i:A)" "A(?i:A)" cap=0 [""] prefix="A",false cond=0 n=4
	//     0	fail;   1*	rune1 "A" -> 2;   2	rune "A"/i -> 3;   3	match
	// "(?:(?:^).)": cat{bot{}dnl{}}
	//   "(?-s:\\A.)" "(?-s:\\A.)" cap=0 [""] prefix="",false cond=4 n=4
	//     0	fail;   1*	empty 4 -> 2;   2	anynotnl -> 3;   3	match
	// "(?:|a)+": plus{alt{emp{}lit{a}}}
	//   "(?:(?:)|a)+" "(?:(?:)|a)+" cap=0 [""] prefix="",false cond=0 n=6
	//     0	fail;   1	nop -> 4;   2	rune1 "a" -> 4;   3*	alt -> 1, 2;   4	alt -> 3, 5;   5	match
	// "(?:|a)*": star{alt{emp{}lit{a}}}
	//   "(?:(?:)|a)*" "(?:(?:)|a)*" cap=0 [""] prefix="",false cond=0 n=7
	//     0	fail;   1	nop -> 4;   2	rune1 "a" -> 4;   3	alt -> 1, 2;   4	alt -> 3, 6;   5*	alt -> 3, 6;   6	match
	// "a.b": cat{lit{a}dnl{}lit{b}}
	//   "(?-s:a.b)" "(?-s:a.b)" cap=0 [""] prefix="a",false cond=0 n=5
	//     0	fail;   1*	rune1 "a" -> 2;   2	anynotnl -> 3;   3	rune1 "b" -> 4;   4	match
	// "(?i)k": litfold{K}
	//   "(?i:K)" "(?i:K)" cap=0 [""] prefix="",false cond=0 n=3
	//     0	fail;   1*	rune "K"/i -> 2;   2	match
	// "[[:word:]]x{3,}y{0}z{,2}": cat{cc{0x30-0x39 0x41-0x5a 0x5f 0x61-0x7a}nrep{3,-1 lit{x}}nrep{0,0 lit{y}}str{z{,2}}}
	//   "[0-9A-Z_a-z]x{3,}?y{0}?z\\{,2\\}" "[0-9A-Z_a-z]xxx+?(?:)z\\{,2\\}" cap=0 [""] prefix="",false cond=0 n=13
	//     0	fail;   1*	rune "09AZ__az" -> 2;   2	rune1 "x" -> 3;   3	rune1 "x" -> 4;   4	rune1 "x" -> 5;   5	alt -> 6, 4;   6	nop -> 7;   7	rune1 "z" -> 8;   8	rune1 "{...(240 bytes)
	// "\\p{Greek}\\P{Lu}\\pN\\p{^Han}": cat{cc{0x370-0x373 0x375-0x377 0x37a-0x37d 0x37f 0x384 0x386 0x388-0x38a 0x38c 0x38e-0x3a1 0x3a3-0x3e1 0x3f0-0x3ff 0x1d26-0x1d2a 0x1d5d-0x1d61 0x1d66-0x1d6a 0x1...(8009 bytes)
	//   "[Ͱ-ͳ͵-ͷͺ-ͽͿ΄ΆΈ-ΊΌΎ-ΡΣ-ϡϰ-Ͽᴦ-ᴪᵝ-ᵡᵦ-ᵪᶿἀ-ἕἘ-Ἕἠ-ὅὈ-Ὅὐ-ὗὙὛὝὟ-ώᾀ-ᾴᾶ-ῄῆ-ΐῖ-Ί῝-`ῲ-...(3616 bytes)" "[Ͱ-ͳ͵-ͷͺ-ͽͿ΄ΆΈ-ΊΌΎ-ΡΣ-ϡϰ-Ͽᴦ-ᴪᵝ-ᵡᵦ-ᵪᶿἀ-ἕἘ-Ἕἠ-ὅὈ-Ὅὐ-ὗὙὛὝὟ-ώᾀ-ᾴᾶ-ῄῆ-ΐῖ-Ί῝-`ῲ-...(3616 bytes)" cap=0 [""] prefix="",false cond=0 n=6
	//     0	fail;   1*	rune "\u0370\u0373\u0375\u0377\u037a\u037d\u037f\u037f\u0384\u0384\u0386\u0386\u0388\u038a\u038c\u038c\u038e\u03a1\u03a3\u03e1\u03f0\u03ff\u1d26\...(11476 bytes)
}

func perr(pat string, flags syntax.Flags) string {
	_, err := syntax.Parse(pat, flags)
	if err == nil {
		return "ok"
	}
	var se *syntax.Error
	if !errors.As(err, &se) {
		return "not a *syntax.Error"
	}
	return strconv.Quote(short(se.Code.String() + ": " + se.Expr + " | " + err.Error()))
}

func ExampleError() {
	for _, tab := range [][]string{invalidPats, onlyPerlPats, onlyPOSIXPats} {
		for _, p := range tab {
			fmt.Printf("%q\n  perl: %s\n  posix: %s\n", short(p), perr(p, syntax.Perl), perr(p, syntax.POSIX))
		}
	}
	codes := []syntax.ErrorCode{syntax.ErrInternalError, syntax.ErrInvalidCharClass, syntax.ErrInvalidCharRange,
		syntax.ErrInvalidEscape, syntax.ErrInvalidNamedCapture, syntax.ErrInvalidPerlOp, syntax.ErrInvalidRepeatOp,
		syntax.ErrInvalidRepeatSize, syntax.ErrInvalidUTF8, syntax.ErrMissingBracket, syntax.ErrMissingParen,
		syntax.ErrMissingRepeatArgument, syntax.ErrTrailingBackslash, syntax.ErrUnexpectedParen,
		syntax.ErrNestingDepth, syntax.ErrLarge}
	for _, c := range codes {
		fmt.Println(c.String())
	}
	e := syntax.Error{Code: syntax.ErrMissingParen, Expr: "(x"}
	fmt.Println(e.Error())
	// Output:
	// "("
	//   perl: "missing closing ): ( | error parsing regexp: missing closing ): `(`"
	//   posix: "missing closing ): ( | error parsing regexp: missing closing ): `(`"
	// ")"
	//   perl: "unexpected ): ) | error parsing regexp: unexpected ): `)`"
	//   posix: "unexpected ): ) | error parsing regexp: unexpected ): `)`"
	// "(a"
	//   perl: "missing closing ): (a | error parsing regexp: missing closing ): `(a`"
	//   posix: "missing closing ): (a | error parsing regexp: missing closing ): `(a`"
	// "a)"
	//   perl: "unexpected ): a) | error parsing regexp: unexpected ): `a)`"
	//   posix: "unexpected ): a) | error parsing regexp: unexpected ): `a)`"
	// "(a))"
	//   perl: "unexpected ): (a)) | error parsing regexp: unexpected ): `(a))`"
	//   posix: "unexpected ): (a)) | error parsing regexp: unexpected ): `(a))`"
	// "(a|b|"
	//   perl: "missing closing ): (a|b| | error parsing regexp: missing closing ): `(a|b|`"
	//   posix: "missing closing ): (a|b| | error parsing regexp: missing closing ): `(a|b|`"
	// "a|b|)"
	//   perl: "unexpected ): a|b|) | error parsing regexp: unexpected ): `a|b|)`"
	//   posix: "unexpected ): a|b|) | error parsing regexp: unexpected ): `a|b|)`"
	// "(a|b|))"
	//   perl: "unexpected ): (a|b|)) | error parsing regexp: unexpected ): `(a|b|))`"
	//   posix: "unexpected ): (a|b|)) | error parsing regexp: unexpected ): `(a|b|))`"
	// "(a|b"
	//   perl: "missing closing ): (a|b | error parsing regexp: missing closing ): `(a|b`"
	//   posix: "missing closing ): (a|b | error parsing regexp: missing closing ): `(a|b`"
	// "a|b)"
	//   perl: "unexpected ): a|b) | error parsing regexp: unexpected ): `a|b)`"
	//   posix: "unexpected ): a|b) | error parsing regexp: unexpected ): `a|b)`"
	// "(a|b))"
	//   perl: "unexpected ): (a|b)) | error parsing regexp: unexpected ): `(a|b))`"
	//   posix: "unexpected ): (a|b)) | error parsing regexp: unexpected ): `(a|b))`"
	// "[a-z"
	//   perl: "missing closing ]: [a-z | error parsing regexp: missing closing ]: `[a-z`"
	//   posix: "missing closing ]: [a-z | error parsing regexp: missing closing ]: `[a-z`"
	// "([a-z)"
	//   perl: "missing closing ]: [a-z) | error parsing regexp: missing closing ]: `[a-z)`"
	//   posix: "missing closing ]: [a-z) | error parsing regexp: missing closing ]: `[a-z)`"
	// "[a-z)"
	//   perl: "missing closing ]: [a-z) | error parsing regexp: missing closing ]: `[a-z)`"
	//   posix: "missing closing ]: [a-z) | error parsing regexp: missing closing ]: `[a-z)`"
	// "([a-z]))"
	//   perl: "unexpected ): ([a-z])) | error parsing regexp: unexpected ): `([a-z]))`"
	//   posix: "unexpected ): ([a-z])) | error parsing regexp: unexpected ): `([a-z]))`"
	// "x{1001}"
	//   perl: "invalid repeat count: {1001} | error parsing regexp: invalid repeat count: `{1001}`"
	//   posix: "invalid repeat count: {1001} | error parsing regexp: invalid repeat count: `{1001}`"
	// "x{9876543210}"
	//   perl: "invalid repeat count: {9876543210} | error parsing regexp: invalid repeat count: `{9876543210}`"
	//   posix: "invalid repeat count: {9876543210} | error parsing regexp: invalid repeat count: `{9876543210}`"
	// "x{2,1}"
	//   perl: "invalid repeat count: {2,1} | error parsing regexp: invalid repeat count: `{2,1}`"
	//   posix: "invalid repeat count: {2,1} | error parsing regexp: invalid repeat count: `{2,1}`"
	// "x{1,9876543210}"
	//   perl: "invalid repeat count: {1,9876543210} | error parsing regexp: invalid repeat count: `{1,9876543210}`"
	//   posix: "invalid repeat count: {1,9876543210} | error parsing regexp: invalid repeat count: `{1,9876543210}`"
	// "\xff"
	//   perl: "invalid UTF-8: \xff | error parsing regexp: invalid UTF-8: `\xff`"
	//   posix: "invalid UTF-8: \xff | error parsing regexp: invalid UTF-8: `\xff`"
	// "[\xff]"
	//   perl: "invalid UTF-8: \xff] | error parsing regexp: invalid UTF-8: `\xff]`"
	//   posix: "invalid UTF-8: \xff] | error parsing regexp: invalid UTF-8: `\xff]`"
	// "[\\\xff]"
	//   perl: "invalid UTF-8: \xff] | error parsing regexp: invalid UTF-8: `\xff]`"
	//   posix: "invalid UTF-8: \xff] | error parsing regexp: invalid UTF-8: `\xff]`"
	// "\\\xff"
	//   perl: "invalid UTF-8: \xff | error parsing regexp: invalid UTF-8: `\xff`"
	//   posix: "invalid UTF-8: \xff | error parsing regexp: invalid UTF-8: `\xff`"
	// "(?P<name>a"
	//   perl: "missing closing ): (?P<name>a | error parsing regexp: missing closing ): `(?P<name>a`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?P<name>"
	//   perl: "missing closing ): (?P<name> | error parsing regexp: missing closing ): `(?P<name>`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?P<name"
	//   perl: "invalid named capture: (?P<name | error parsing regexp: invalid named capture: `(?P<name`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?P<x y>a)"
	//   perl: "invalid named capture: (?P<x y> | error parsing regexp: invalid named capture: `(?P<x y>`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?P<>a)"
	//   perl: "invalid named capture: (?P<> | error parsing regexp: invalid named capture: `(?P<>`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?<name>a"
	//   perl: "missing closing ): (?<name>a | error parsing regexp: missing closing ): `(?<name>a`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?<name>"
	//   perl: "missing closing ): (?<name> | error parsing regexp: missing closing ): `(?<name>`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?<name"
	//   perl: "invalid named capture: (?<name | error parsing regexp: invalid named capture: `(?<name`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?<x y>a)"
	//   perl: "invalid named capture: (?<x y> | error parsing regexp: invalid named capture: `(?<x y>`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?<>a)"
	//   perl: "invalid named capture: (?<> | error parsing regexp: invalid named capture: `(?<>`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "[a-Z]"
	//   perl: "invalid character class range: a-Z | error parsing regexp: invalid character class range: `a-Z`"
	//   posix: "invalid character class range: a-Z | error parsing regexp: invalid character class range: `a-Z`"
	// "(?i)[a-Z]"
	//   perl: "invalid character class range: a-Z | error parsing regexp: invalid character class range: `a-Z`"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "\\Q\\E*"
	//   perl: "missing argument to repetition operator: * | error parsing regexp: missing argument to repetition operator: `*`"
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "a{100000}"
	//   perl: "invalid repeat count: {100000} | error parsing regexp: invalid repeat count: `{100000}`"
	//   posix: "invalid repeat count: {100000} | error parsing regexp: invalid repeat count: `{100000}`"
	// "a{100000,}"
	//   perl: "invalid repeat count: {100000,} | error parsing regexp: invalid repeat count: `{100000,}`"
	//   posix: "invalid repeat count: {100000,} | error parsing regexp: invalid repeat count: `{100000,}`"
	// "((((((((((x{2}){2}){2}){2}){2}){2}){2}){2}){2}){2})"
	//   perl: "invalid repeat count: {2} | error parsing regexp: invalid repeat count: `{2}`"
	//   posix: "invalid repeat count: {2} | error parsing regexp: invalid repeat count: `{2}`"
	// "((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((...(2000 bytes)"
	//   perl: "expression nests too deeply: (((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((...(4085 bytes)"
	//   posix: "expression nests too deeply: (((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((...(4085 bytes)"
	// "(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(...(5000 bytes)"
	//   perl: "expression nests too deeply: (?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?:(?...(10085 bytes)"
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "((xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?...(5008 bytes)"
	//   perl: "expression too large: ((xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(x...(10087 bytes)"
	//   posix: "expression too large: ((xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(xx?)(x...(10087 bytes)"
	// "(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){...(11000 bytes)"
	//   perl: "expression too large: (xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){...(22071 bytes)"
	//   posix: "expression too large: (xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){1000}(xx?){...(22071 bytes)"
	// "\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\...(81000 bytes)"
	//   perl: "expression too large: \\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL\\pL...(162071 bytes)"
	//   posix: "invalid escape sequence: \\p | error parsing regexp: invalid escape sequence: `\\p`"
	// "[a-b-c]"
	//   perl: ok
	//   posix: "invalid character class range: -c | error parsing regexp: invalid character class range: `-c`"
	// "\\Qabc\\E"
	//   perl: ok
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "\\Q*+?{[\\E"
	//   perl: ok
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "\\Q\\\\E"
	//   perl: ok
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "\\Q\\\\\\E"
	//   perl: ok
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "\\Q\\\\\\\\E"
	//   perl: ok
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "\\Q\\\\\\\\\\E"
	//   perl: ok
	//   posix: "invalid escape sequence: \\Q | error parsing regexp: invalid escape sequence: `\\Q`"
	// "(?:a)"
	//   perl: ok
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "(?P<name>a)"
	//   perl: ok
	//   posix: "missing argument to repetition operator: ? | error parsing regexp: missing argument to repetition operator: `?`"
	// "a++"
	//   perl: "invalid nested repetition operator: ++ | error parsing regexp: invalid nested repetition operator: `++`"
	//   posix: ok
	// "a**"
	//   perl: "invalid nested repetition operator: ** | error parsing regexp: invalid nested repetition operator: `**`"
	//   posix: ok
	// "a?*"
	//   perl: "invalid nested repetition operator: ?* | error parsing regexp: invalid nested repetition operator: `?*`"
	//   posix: ok
	// "a+*"
	//   perl: "invalid nested repetition operator: +* | error parsing regexp: invalid nested repetition operator: `+*`"
	//   posix: ok
	// "a{1}*"
	//   perl: "invalid nested repetition operator: {1}* | error parsing regexp: invalid nested repetition operator: `{1}*`"
	//   posix: ok
	// ".{1}{2}.{3}"
	//   perl: "invalid nested repetition operator: {1}{2} | error parsing regexp: invalid nested repetition operator: `{1}{2}`"
	//   posix: ok
	// regexp/syntax: internal error
	// invalid character class
	// invalid character class range
	// invalid escape sequence
	// invalid named capture
	// invalid or unsupported Perl syntax
	// invalid nested repetition operator
	// invalid repeat count
	// invalid UTF-8
	// missing closing ]
	// missing closing )
	// missing argument to repetition operator
	// trailing backslash at end of expression
	// unexpected )
	// expression nests too deeply
	// expression too large
	// error parsing regexp: missing closing ): `(x`
}

func showInst(i int, in syntax.Inst) {
	fmt.Printf("%d %s %s out=%d arg=%d", i, in.Op.String(), in.String(), in.Out, in.Arg)
	switch in.Op {
	case syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
		for _, r := range []rune{'k', 'K', 0x212A, 'x', '5', 'z', '\n', 0x10FFFF} {
			fmt.Printf(" %v/%d", in.MatchRune(r), in.MatchRunePos(r))
		}
	case syntax.InstEmptyWidth:
		for _, p := range [][2]rune{{-1, 'a'}, {'a', -1}, {'\n', 'a'}, {'a', 'b'}, {' ', 'a'}, {'a', '\n'}} {
			fmt.Printf(" %v", in.MatchEmptyWidth(p[0], p[1]))
		}
	}
	fmt.Println("|")
}

func ExampleInst() {
	re, _ := syntax.Parse(`(?i)k|[0-9a-f]+$|\bx.|[^z]|a\B`, syntax.Perl)
	prog, _ := syntax.Compile(re.Simplify())
	fmt.Print(prog.String())
	for i := range prog.Inst {
		showInst(i, prog.Inst[i])
	}
	fmt.Println(prog.Start, prog.NumCap, prog.StartCond())
	for op := syntax.InstAlt; op <= syntax.InstRuneAnyNotNL+1; op++ {
		fmt.Printf("%q ", op.String())
	}
	fmt.Println("|")
	for op := syntax.Op(0); op <= syntax.OpAlternate+1; op++ {
		fmt.Printf("%s ", op.String())
	}
	fmt.Println(syntax.Op(128).String())
	for _, p := range [][2]rune{{-1, -1}, {-1, 'a'}, {'a', -1}, {'\n', '\n'}, {'a', 'b'}, {'a', ' '}, {' ', '_'}} {
		fmt.Print(syntax.EmptyOpContext(p[0], p[1]), " ")
	}
	fmt.Println("|")
	fmt.Println(syntax.EmptyBeginLine, syntax.EmptyEndLine, syntax.EmptyBeginText, syntax.EmptyEndText,
		syntax.EmptyWordBoundary, syntax.EmptyNoWordBoundary)
	for _, r := range []rune{'a', 'Z', '0', '_', '-', 0xE9, ' '} {
		fmt.Print(syntax.IsWordChar(r), " ")
	}
	fmt.Println("|")
	fmt.Println(syntax.FoldCase, syntax.Literal, syntax.ClassNL, syntax.DotNL, syntax.OneLine, syntax.NonGreedy,
		syntax.PerlX, syntax.UnicodeGroups, syntax.WasDollar, syntax.Simple, syntax.MatchNL, syntax.Perl, syntax.POSIX)
	// Output:
	// 0	fail
	//   1	rune "K"/i -> 15
	//   2	rune "09AFaf" -> 3
	//   3	alt -> 2, 4
	//   4	empty 8 -> 15
	//   5	alt -> 1, 2
	//   6	empty 16 -> 7
	//   7	rune "X"/i -> 8
	//   8	anynotnl -> 15
	//   9	alt -> 5, 6
	//  10	rune "\x00Y[y{\U0010ffff" -> 15
	//  11	alt -> 9, 10
	//  12	rune "A"/i -> 13
	//  13	empty 32 -> 15
	//  14*	alt -> 11, 12
	//  15	match
	// 0 InstFail fail out=0 arg=0|
	// 1 InstRune rune "K"/i -> 15 out=15 arg=1 true/0 true/0 true/0 false/-1 false/-1 false/-1 false/-1 false/-1|
	// 2 InstRune rune "09AFaf" -> 3 out=3 arg=0 false/-1 false/-1 false/-1 false/-1 true/0 false/-1 false/-1 false/-1|
	// 3 InstAlt alt -> 2, 4 out=2 arg=4|
	// 4 InstEmptyWidth empty 8 -> 15 out=15 arg=8 false true false false false false|
	// 5 InstAlt alt -> 1, 2 out=1 arg=2|
	// 6 InstEmptyWidth empty 16 -> 7 out=7 arg=16 true true true false true true|
	// 7 InstRune rune "X"/i -> 8 out=8 arg=1 false/-1 false/-1 false/-1 true/0 false/-1 false/-1 false/-1 false/-1|
	// 8 InstRuneAnyNotNL anynotnl -> 15 out=15 arg=0 true/1 true/1 true/1 true/1 true/1 true/1 false/-1 true/1|
	// 9 InstAlt alt -> 5, 6 out=5 arg=6|
	// 10 InstRune rune "\x00Y[y{\U0010ffff" -> 15 out=15 arg=0 true/1 true/0 true/2 true/1 true/0 false/-1 true/0 true/2|
	// 11 InstAlt alt -> 9, 10 out=9 arg=10|
	// 12 InstRune rune "A"/i -> 13 out=13 arg=1 false/-1 false/-1 false/-1 false/-1 false/-1 false/-1 false/-1 false/-1|
	// 13 InstEmptyWidth empty 32 -> 15 out=15 arg=32 false false false true false false|
	// 14 InstAlt alt -> 11, 12 out=11 arg=12|
	// 15 InstMatch match out=0 arg=0|
	// 14 2 0
	// "InstAlt" "InstAltMatch" "InstCapture" "InstEmptyWidth" "InstMatch" "InstFail" "InstNop" "InstRune" "InstRune1" "InstRuneAny" "InstRuneAnyNotNL" "" |
	// Op(0) NoMatch EmptyMatch Literal CharClass AnyCharNotNL AnyChar BeginLine EndLine BeginText EndText WordBoundary NoWordBoundary Capture Star Plus Quest Repeat Concat Alternate Op(20) opPseudo
	// 47 21 26 35 32 16 16 |
	// 1 2 4 8 16 32
	// true true true true false false false |
	// 1 2 4 8 16 32 64 128 256 512 12 212 0
}

func ExampleRegexp_Equal() {
	pats := []string{`a+b`, `a+b`, `(?:a+)b`, `a+?b`, `(a)`, `(?P<n>a)`, `a{2}`, `a{2,}`, `$`, `\z`, `[ab]`, `a|b`, `(?i)a`, `a`}
	for i := range pats {
		x, _ := syntax.Parse(pats[i], syntax.Perl)
		for j := range pats {
			y, _ := syntax.Parse(pats[j], syntax.Perl)
			if x.Equal(y) {
				fmt.Print("1")
			} else {
				fmt.Print("0")
			}
		}
		fmt.Println()
	}
	re, _ := syntax.Parse(`(a)(?P<x>b(c))`, syntax.Perl)
	fmt.Println(re.Op.String(), len(re.Sub), re.Sub[1].Name, re.Sub[1].Cap, re.Sub[0].Sub[0].Rune, re.Flags)
	rep, _ := syntax.Parse(`x{2,5}`, syntax.Perl)
	fmt.Println(rep.Op.String(), rep.Min, rep.Max, len(rep.Sub0), len(rep.Rune0))
	// Output:
	// 11100000000000
	// 11100000000000
	// 11100000000000
	// 00010000000000
	// 00001000000000
	// 00000100000000
	// 00000010000000
	// 00000001000000
	// 00000000100000
	// 00000000010000
	// 00000000001100
	// 00000000001100
	// 00000000000010
	// 00000000000001
	// Concat 2 x 2 [97] 0
	// Repeat 2 5 1 2
}

func Example_constants() {
	ops := []syntax.Op{syntax.OpNoMatch, syntax.OpEmptyMatch, syntax.OpLiteral, syntax.OpCharClass,
		syntax.OpAnyCharNotNL, syntax.OpAnyChar, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText,
		syntax.OpEndText, syntax.OpWordBoundary, syntax.OpNoWordBoundary, syntax.OpCapture, syntax.OpStar,
		syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat, syntax.OpConcat, syntax.OpAlternate}
	for _, op := range ops {
		fmt.Print(int(op), op.String(), " ")
	}
	fmt.Println("|")
	insts := []syntax.InstOp{syntax.InstAlt, syntax.InstAltMatch, syntax.InstCapture, syntax.InstEmptyWidth,
		syntax.InstMatch, syntax.InstFail, syntax.InstNop, syntax.InstRune, syntax.InstRune1,
		syntax.InstRuneAny, syntax.InstRuneAnyNotNL}
	for _, op := range insts {
		fmt.Print(int(op), op.String(), " ")
	}
	fmt.Println("|")
	var e syntax.EmptyOp = syntax.EmptyBeginLine | syntax.EmptyEndText
	var p syntax.Prog
	p.Start = 3
	fmt.Println(e, p.Start, p.NumCap, len(p.Inst))
	// Output:
	// 1NoMatch 2EmptyMatch 3Literal 4CharClass 5AnyCharNotNL 6AnyChar 7BeginLine 8EndLine 9BeginText 10EndText 11WordBoundary 12NoWordBoundary 13Capture 14Star 15Plus 16Quest 17Repeat 18Concat 19Alternate |
	// 0InstAlt 1InstAltMatch 2InstCapture 3InstEmptyWidth 4InstMatch 5InstFail 6InstNop 7InstRune 8InstRune1 9InstRuneAny 10InstRuneAnyNotNL |
	// 9 3 0 0
}

var parsePats = []string{
	`a`,
	`a.`,
	`a.b`,
	`ab`,
	`a.b.c`,
	`abc`,
	`a|^`,
	`a|b`,
	`(a)`,
	`(a)|b`,
	`a*`,
	`a+`,
	`a?`,
	`a{2}`,
	`a{2,3}`,
	`a{2,}`,
	`a*?`,
	`a+?`,
	`a??`,
	`a{2}?`,
	`a{2,3}?`,
	`a{2,}?`,
	`x{1001`,
	`x{9876543210`,
	`x{9876543210,`,
	`x{2,1`,
	`x{1,9876543210`,
	``,
	`|`,
	`|x|`,
	`.`,
	`^`,
	`$`,
	`\|`,
	`\(`,
	`\)`,
	`\*`,
	`\+`,
	`\?`,
	`{`,
	`}`,
	`\.`,
	`\^`,
	`\$`,
	`\\`,
	`[ace]`,
	`[abc]`,
	`[a-z]`,
	`[a]`,
	`\-`,
	`-`,
	`\_`,
	`abc`,
	`abc|def`,
	`abc|def|ghi`,
	`[[:lower:]]`,
	`[a-z]`,
	`[^[:lower:]]`,
	`[[:^lower:]]`,
	`(?i)[[:lower:]]`,
	`(?i)[a-z]`,
	`(?i)[^[:lower:]]`,
	`(?i)[[:^lower:]]`,
	`\d`,
	`\D`,
	`\s`,
	`\S`,
	`\w`,
	`\W`,
	`(?i)\w`,
	`(?i)\W`,
	`[^\\]`,
	`\p{Braille}`,
	`\P{Braille}`,
	`\p{^Braille}`,
	`\P{^Braille}`,
	`\pZ`,
	`[\p{Braille}]`,
	`[\P{Braille}]`,
	`[\p{^Braille}]`,
	`[\P{^Braille}]`,
	`[\pZ]`,
	`\p{Lu}`,
	`\p{Uppercase_Letter}`,
	`\p{upper case-let ter}`,
	`\p{__upper case-let ter}`,
	`\p{Canadian_Aboriginal}`,
	`[\p{Lu}]`,
	`(?i)[\p{Lu}]`,
	`\p{Any}`,
	`\p{^Any}`,
	`(?i)\p{ascii}`,
	`\p{Assigned}`,
	`\p{^Assigned}`,
	`[\012-\234]\141`,
	`[\x{41}-\x7a]\x61`,
	`a{,2}`,
	`\.\^\$\\`,
	`[a-zABC]`,
	`[^a]`,
	`[α-ε☺]`,
	`a*{`,
	`(?:ab)*`,
	`(ab)*`,
	`ab|cd`,
	`a(b|c)d`,
	`(?:a)`,
	`(?:ab)(?:cd)`,
	`(?:a+b+)(?:c+d+)`,
	`(?:a+|b+)|(?:c+|d+)`,
	`(?:a|b)|(?:c|d)`,
	`a|.`,
	`.|a`,
	`(?:[abc]|A|Z|hello|world)`,
	`(?:[abc]|A|Z)`,
	`\Q+|*?{[\E`,
	`\Q+\E+`,
	`\Qab\E+`,
	`\Q\\E`,
	`\Q\\\E`,
	`(?m)^`,
	`(?m)$`,
	`(?-m)^`,
	`(?-m)$`,
	`(?m)\A`,
	`(?m)\z`,
	`(?-m)\A`,
	`(?-m)\z`,
	`(?P<name>a)`,
	`(?<name>a)`,
	`[Aa]`,
	`[\x{100}\x{101}]`,
	`[Δδ]`,
	`abcde`,
	`[Aa][Bb]cd`,
	`abc|abd|aef|bcx|bcy`,
	`ax+y|ax+z|ay+w`,
	`(?:.)`,
	`(?:x|(?:xa))`,
	`(?:.|(?:.a))`,
	`(?:A(?:A|a))`,
	`(?:A|a)`,
	`A|(?:A|a)`,
	`(?s).`,
	`(?-s).`,
	`(?:(?:^).)`,
	`(?-s)(?:(?:^).)`,
	`[\s\S]a`,
	`abc|abd`,
	`a(?:b)c|abd`,
	`abc|abd|aef|bcx|bcy`,
	`abc|x|abd`,
	`(?i)abc|ABD`,
	`[ab]c|[ab]d`,
	`.c|.d`,
	`x{2}|x{2}[0-9]`,
	`x{2}y|x{2}[0-9]y`,
	`a.*?c|a.*?b`,
	`((((((((((x{2}){2}){2}){2}){2}){2}){2}){2}){2}))`,
	`((((((((((x{1}){2}){2}){2}){2}){2}){2}){2}){2}){2})`,
	// Go: 999 deep; goc parse trees nest at most 128 deep (maxHeight).
	strings.Repeat("(", 120) + strings.Repeat(")", 120),
	strings.Repeat("(?:", 120) + strings.Repeat(")*", 120),
	"(" + strings.Repeat("|", 12345) + ")",
}

var foldcasePats = []string{
	`AbCdE`,
	`[Aa]`,
	`a`,
	`A[F-g]`,
	`[[:upper:]]`,
	`[[:lower:]]`,
}

var literalPats = []string{
	"(|)^$.[*+?]{5,10},\\",
}

var matchnlPats = []string{
	`.`,
	"\n",
	`[^a]`,
	`[a\n]`,
}

var nomatchnlPats = []string{
	`.`,
	"\n",
	`[^a]`,
	`[a\n]`,
}

var invalidPats = []string{
	`(`,
	`)`,
	`(a`,
	`a)`,
	`(a))`,
	`(a|b|`,
	`a|b|)`,
	`(a|b|))`,
	`(a|b`,
	`a|b)`,
	`(a|b))`,
	`[a-z`,
	`([a-z)`,
	`[a-z)`,
	`([a-z]))`,
	`x{1001}`,
	`x{9876543210}`,
	`x{2,1}`,
	`x{1,9876543210}`,
	"\xff",
	"[\xff]",
	"[\\\xff]",
	"\\\xff",
	`(?P<name>a`,
	`(?P<name>`,
	`(?P<name`,
	`(?P<x y>a)`,
	`(?P<>a)`,
	`(?<name>a`,
	`(?<name>`,
	`(?<name`,
	`(?<x y>a)`,
	`(?<>a)`,
	`[a-Z]`,
	`(?i)[a-Z]`,
	`\Q\E*`,
	`a{100000}`,
	`a{100000,}`,
	"((((((((((x{2}){2}){2}){2}){2}){2}){2}){2}){2}){2})",
	strings.Repeat("(", 1000) + strings.Repeat(")", 1000),
	strings.Repeat("(?:", 1000) + strings.Repeat(")*", 1000),
	"(" + strings.Repeat("(xx?)", 1000) + "){1000}",
	strings.Repeat("(xx?){1000}", 1000),
	strings.Repeat(`\pL`, 27000),
}

var onlyPerlPats = []string{
	`[a-b-c]`,
	`\Qabc\E`,
	`\Q*+?{[\E`,
	`\Q\\E`,
	`\Q\\\E`,
	`\Q\\\\E`,
	`\Q\\\\\E`,
	`(?:a)`,
	`(?P<name>a)`,
}

var onlyPOSIXPats = []string{
	"a++",
	"a**",
	"a?*",
	"a+*",
	"a{1}*",
	".{1}{2}.{3}",
}

var stringPats = []string{
	`x(?i:ab*c|d?e)1`,
	`x(?i:ab*cd?e)1`,
	`0(?i:ab*c|d?e)1`,
	`0(?i:ab*cd?e)1`,
	`x(?i:ab*c|d?e)`,
	`x(?i:ab*cd?e)`,
	`0(?i:ab*c|d?e)`,
	`0(?i:ab*cd?e)`,
	`(?i:ab*c|d?e)1`,
	`(?i:ab*cd?e)1`,
	`(?i:ab)[123](?i:cd)`,
	`(?i:ab*c|d?e)`,
	`[Aa][Bb]`,
	`[Aa][Bb]*[Cc]`,
	`A(?:[Bb][Cc]|[Dd])[Zz]`,
	`[Aa](?:[Bb][Cc]|[Dd])Z`,
}

var simplifyPats = []string{
	`a`,
	`ab`,
	`a|b`,
	`ab|cd`,
	`(ab)*`,
	`(ab)+`,
	`(ab)?`,
	`.`,
	`^`,
	`$`,
	`[ac]`,
	`[^ac]`,
	`[[:alnum:]]`,
	`[[:alpha:]]`,
	`[[:blank:]]`,
	`[[:cntrl:]]`,
	`[[:digit:]]`,
	`[[:graph:]]`,
	`[[:lower:]]`,
	`[[:print:]]`,
	`[[:punct:]]`,
	`[[:space:]]`,
	`[[:upper:]]`,
	`[[:xdigit:]]`,
	`\d`,
	`\s`,
	`\w`,
	`\D`,
	`\S`,
	`\W`,
	`[\d]`,
	`[\s]`,
	`[\w]`,
	`[\D]`,
	`[\S]`,
	`[\W]`,
	`a{1}`,
	`a{2}`,
	`a{5}`,
	`a{0,1}`,
	`(a){0,2}`,
	`(a){0,4}`,
	`(a){2,6}`,
	`a{0,2}`,
	`a{0,4}`,
	`a{2,6}`,
	`a{0,}`,
	`a{1,}`,
	`a{2,}`,
	`a{5,}`,
	`(?:a{1,}){1,}`,
	`(a{1,}b{1,})`,
	`a{1,}|b{1,}`,
	`(?:a{1,})*`,
	`(?:a{1,})+`,
	`(?:a{1,})?`,
	``,
	`a{0}`,
	`[ab]`,
	`[abc]`,
	`[a-za-za-z]`,
	`[A-Za-zA-Za-z]`,
	`[ABCDEFGH]`,
	`[AB-CD-EF-GH]`,
	`[W-ZP-XE-R]`,
	`[a-ee-gg-m]`,
	`[a-ea-ha-m]`,
	`[a-ma-ha-e]`,
	`[a-zA-Z0-9 -~]`,
	`[^[:cntrl:][:^cntrl:]]`,
	`[[:cntrl:][:^cntrl:]]`,
	`(?i)A`,
	`(?i)a`,
	`(?i)[A]`,
	`(?i)[a]`,
	`(?i)K`,
	`(?i)k`,
	`(?i)\x{212a}`,
	`(?i)[K]`,
	`(?i)[k]`,
	`(?i)[\x{212a}]`,
	`(?i)[a-z]`,
	`(?i)[\x00-\x{FFFD}]`,
	`(?i)[\x00-\x{10FFFF}]`,
	`(a|b|c|)`,
	`(a|b|)`,
	`(|)`,
	`a()`,
	`(()|())`,
	`(a|)`,
	`ab()cd()`,
	`()`,
	`()*`,
	`()+`,
	`()?`,
	`(){0}`,
	`(){1}`,
	`(){1,}`,
	`(){0,2}`,
}

var compilePats = []string{
	"a",
	"[A-M][n-z]",
	"",
	"a?",
	"a??",
	"a+",
	"a+?",
	"a*",
	"a*?",
	"a+b+",
	"(a+)(b+)",
	"a+|b+",
	"A[Aa]",
	"(?:(?:^).)",
	"(?:|a)+",
	"(?:|a)*",
}

