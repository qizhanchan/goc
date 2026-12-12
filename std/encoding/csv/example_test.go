package csv_test

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
)

type bufW struct {
	b []byte
}

func (w *bufW) Write(p []byte) (int, error) {
	for _, c := range p {
		w.b = append(w.b, c)
	}
	return len(p), nil
}

type strReader struct {
	s   string
	pos int
}

func (r *strReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) && n < 11 && r.pos < len(r.s) {
		p[n] = r.s[r.pos]
		n++
		r.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func isEOF(err error) bool {
	return err != nil && err.Error() == "EOF"
}

func printRec(rec []string) {
	fmt.Print(len(rec), " [")
	for i, f := range rec {
		if i > 0 {
			fmt.Print("|")
		}
		fmt.Printf("%q", f)
	}
	fmt.Println("]")
}

func readEach(name string, in string, comma rune, comment rune, lazy bool, trim bool, fields int) {
	fmt.Println("==", name)
	src := strReader{s: in}
	var r *csv.Reader = csv.NewReader(&src)
	r.Comma = comma
	r.Comment = comment
	r.LazyQuotes = lazy
	r.TrimLeadingSpace = trim
	r.FieldsPerRecord = fields
	r.ReuseRecord = true
	r.TrailingComma = false
	for {
		rec, err := r.Read()
		if isEOF(err) {
			fmt.Println("EOF at offset", r.InputOffset())
			break
		}
		printRec(rec[:])
		for i := 0; i < len(rec); i++ {
			l, c := r.FieldPos(i)
			fmt.Print(" ", l, ":", c)
		}
		fmt.Println(" off", r.InputOffset())
		if err != nil {
			fmt.Println("error:", err)
			fmt.Println(" bare", errors.Is(err, csv.ErrBareQuote), "quote", errors.Is(err, csv.ErrQuote),
				"count", errors.Is(err, csv.ErrFieldCount), "trailing", errors.Is(err, csv.ErrTrailingComma))
			if pe, ok := errors.AsType[*csv.ParseError](err); ok {
				p := *pe
				fmt.Println(" parse error", p.StartLine, p.Line, p.Column, p.Err, p.Unwrap() == p.Err, p.Error() == err.Error())
			}
			if !errors.Is(err, csv.ErrFieldCount) {
				break
			}
		}
	}
}

func Example() {
	readEach("basic", "a,b,c\n1,2,3\r\n\n\"x,y\",\"he said \"\"hi\"\"\",z\nlast,line,here", ',', 0, false, false, 0)
	readEach("multiline", "\"multi\nline\r\nfield\",2\n\"end\"\"\",x\r", ',', 0, false, false, -1)
	readEach("comment+semicolon", "# skip\na;b\n#also\nc;d;e\n", ';', '#', false, false, -1)
	readEach("fieldcount", "a,b\nc\nd,e\n", ',', 0, false, false, 0)
	readEach("bare quote", "a,b\"c,d\n", ',', 0, false, false, 0)
	readEach("bare quote lazy", "a,b\"c,d\n\"x\"y\",z\n", ',', 0, true, false, 0)
	readEach("bad quote", "a,\"b\"c,d\n", ',', 0, false, false, 0)
	readEach("unterminated", "a,\"b\nc,d\n", ',', 0, false, false, 0)
	readEach("trim", "  a,\t b, \"c\"\n   \n", ',', 0, false, true, -1)
	readEach("unicode comma", "α§β§γ\n§§\n", '§', 0, false, false, -1)
	readEach("invalid delim", "a,b\n", '\n', 0, false, false, -1)

	src := strReader{s: "name,age\nann,7\nbob,\"12\"\n"}
	r := csv.NewReader(&src)
	all, err := r.ReadAll()
	fmt.Println(len(all), err)
	for _, rec := range all {
		printRec(rec[:])
	}
	src2 := strReader{s: "a,b\nc\n"}
	r2 := csv.NewReader(&src2)
	all2, err := r2.ReadAll()
	fmt.Println(len(all2), err)

	var w bufW
	{
		var cw *csv.Writer = csv.NewWriter(&w)
		fmt.Println(cw.Write([]string{"plain", "with,comma", "with \"quote\"", " lead", "multi\nline", "", `\.`, "cr\rx"}))
		cw.Comma = '\t'
		fmt.Println(cw.Write([]string{"tab\tsep", "x"}))
		cw.Comma = '§'
		fmt.Println(cw.Write([]string{"a§b", "c"}))
		cw.Comma = '"'
		fmt.Println(cw.Write([]string{"bad"}))
		cw.Comma = ','
		cw.UseCRLF = true
		fmt.Println(cw.Write([]string{"crlf\nfield", "y\r\nz"}))
		cw.Flush()
		fmt.Println(cw.Error())
		recs := [][]string{}
		recs = append(recs, []string{"1", "2"})
		recs = append(recs, []string{"3", "4"})
		fmt.Println(cw.WriteAll(recs[:]))
	}
	fmt.Printf("%q\n", string(w.b))

	var big bufW
	{
		cw := csv.NewWriter(&big)
		for i := 0; i < 20000; i++ {
			cw.Write([]string{fmt.Sprint(i), "name \"" + fmt.Sprint(i*7) + "\"", "x,y", "plain field"})
		}
		cw.Flush()
	}
	bsrc := strReader{s: string(big.b)}
	br := csv.NewReader(&bsrc)
	recs, err := br.ReadAll()
	total := 0
	for _, rec := range recs {
		total += len(rec[1]) + len(rec[0])
	}
	fmt.Println("big", len(big.b), len(recs), total, err)
	// Output:
	// == basic
	// 3 ["a"|"b"|"c"]
	//  1:1 1:3 1:5 off 6
	// 3 ["1"|"2"|"3"]
	//  2:1 2:3 2:5 off 13
	// 3 ["x,y"|"he said \"hi\""|"z"]
	//  4:1 4:7 4:24 off 39
	// 3 ["last"|"line"|"here"]
	//  5:1 5:6 5:11 off 53
	// EOF at offset 53
	// == multiline
	// 2 ["multi\nline\nfield"|"2"]
	//  1:1 3:8 off 22
	// 2 ["end\""|"x"]
	//  4:1 4:9 off 32
	// EOF at offset 32
	// == comment+semicolon
	// 2 ["a"|"b"]
	//  2:1 2:3 off 11
	// 3 ["c"|"d"|"e"]
	//  4:1 4:3 4:5 off 23
	// EOF at offset 23
	// == fieldcount
	// 2 ["a"|"b"]
	//  1:1 1:3 off 4
	// 1 ["c"]
	//  2:1 off 6
	// error: record on line 2: wrong number of fields
	//  bare false quote false count true trailing false
	//  parse error 2 2 1 wrong number of fields true true
	// 2 ["d"|"e"]
	//  3:1 3:3 off 10
	// EOF at offset 10
	// == bare quote
	// 1 ["a"]
	//  1:1 off 8
	// error: parse error on line 1, column 4: bare " in non-quoted-field
	//  bare true quote false count false trailing false
	//  parse error 1 1 4 bare " in non-quoted-field true true
	// == bare quote lazy
	// 3 ["a"|"b\"c"|"d"]
	//  1:1 1:3 1:7 off 8
	// 2 ["x\"y"|"z"]
	//  2:1 2:7 off 16
	// error: record on line 2: wrong number of fields
	//  bare false quote false count true trailing false
	//  parse error 2 2 1 wrong number of fields true true
	// EOF at offset 16
	// == bad quote
	// 1 ["a"]
	//  1:1 off 9
	// error: parse error on line 1, column 5: extraneous or missing " in quoted-field
	//  bare false quote true count false trailing false
	//  parse error 1 1 5 extraneous or missing " in quoted-field true true
	// == unterminated
	// 1 ["a"]
	//  1:1 off 9
	// error: record on line 1; parse error on line 2, column 5: extraneous or missing " in quoted-field
	//  bare false quote true count false trailing false
	//  parse error 1 2 5 extraneous or missing " in quoted-field true true
	// == trim
	// 3 ["a"|"b"|"c"]
	//  1:3 1:7 1:10 off 13
	// 1 [""]
	//  2:4 off 17
	// EOF at offset 17
	// == unicode comma
	// 3 ["α"|"β"|"γ"]
	//  1:1 1:5 1:9 off 11
	// 3 [""|""|""]
	//  2:1 2:3 2:5 off 16
	// EOF at offset 16
	// == invalid delim
	// 0 []
	//  off 0
	// error: csv: invalid field or comment delimiter
	//  bare false quote false count false trailing false
	// 3 <nil>
	// 2 ["name"|"age"]
	// 2 ["ann"|"7"]
	// 2 ["bob"|"12"]
	// 0 record on line 2: wrong number of fields
	// <nil>
	// <nil>
	// <nil>
	// csv: invalid field or comment delimiter
	// <nil>
	// <nil>
	// <nil>
	// "plain,\"with,comma\",\"with \"\"quote\"\"\",\" lead\",\"multi\nline\",,\"\\.\",\"cr\rx\"\n\"tab\tsep\"\tx\n\"a§b\"§c\n\"crlf\r\nfield\",\"y\r\nz\"\r\n1,2\r\n3,4\r\n"
	// big 813015 20000 333015 <nil>
}
