package jsontext_test

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

var _ = bytes.MinRead
var _ = errors.New
var _ = io.EOF
var _ = math.Pi
var _ = strings.NewReader
var _ = jsontext.Internal

var _ jsontext.Options = jsontext.Multiline(true)

func ExampleDecoder() {
	dec := jsontext.NewDecoder(strings.NewReader(`{"a": [1, true, null, "xé"], "b/c": {"d~e": false}} [2]`))
	for {
		k := dec.PeekKind()
		tok, err := dec.ReadToken()
		if err != nil {
			fmt.Println(k.String(), err == io.EOF)
			break
		}
		depth := dec.StackDepth()
		kk, n := dec.StackIndex(depth)
		fmt.Printf("%s %q depth=%d (%q,%d) ptr=%q off=%d\n", tok.Kind().String(), tok.String(), depth, byte(kk), n, dec.StackPointer(), dec.InputOffset())
	}
	dec.Reset(strings.NewReader(`{"x": [1, {"y": 2}], "z": 3}`), jsontext.AllowDuplicateNames(true))
	dec.ReadToken()
	dec.ReadToken()
	fmt.Println(dec.SkipValue(), dec.InputOffset())
	v, err := dec.ReadValue()
	fmt.Println(string(v), err)
	v, err = dec.ReadValue()
	fmt.Println(string(v), err, len(dec.UnreadBuffer()))
	opts := dec.Options()
	_ = opts
	// Output:
	// { "{" depth=1 ('{',0) ptr="" off=1
	// string "a" depth=1 ('{',1) ptr="/a" off=4
	// [ "[" depth=2 ('[',0) ptr="/a" off=7
	// number "1" depth=2 ('[',1) ptr="/a/0" off=8
	// true "true" depth=2 ('[',2) ptr="/a/1" off=14
	// null "null" depth=2 ('[',3) ptr="/a/2" off=20
	// string "xé" depth=2 ('[',4) ptr="/a/3" off=27
	// ] "]" depth=1 ('{',2) ptr="/a" off=28
	// string "b/c" depth=1 ('{',3) ptr="/b~1c" off=35
	// { "{" depth=2 ('{',0) ptr="/b~1c" off=38
	// string "d~e" depth=2 ('{',1) ptr="/b~1c/d~0e" off=43
	// false "false" depth=2 ('{',2) ptr="/b~1c/d~0e" off=50
	// } "}" depth=1 ('{',4) ptr="/b~1c" off=51
	// } "}" depth=0 ('\x00',1) ptr="" off=52
	// [ "[" depth=1 ('[',0) ptr="" off=54
	// number "2" depth=1 ('[',1) ptr="/0" off=55
	// ] "]" depth=0 ('\x00',2) ptr="" off=56
	// invalid true
	// <nil> 19
	// "z" <nil>
	// 3 <nil> 1
}

func ExampleDecoder_errors() {
	for _, in := range []string{`{"a":1,"a":2}`, `[1,2 3]`, `{"a" 1}`, `{1:2}`, `[tru]`, `"\x"`, "[\"a\x01\"]", `[1,]`, `{"a":{"b":[0,1,{"c":}]}}`, `]`, `[}`} {
		dec := jsontext.NewDecoder(strings.NewReader(in))
		_, err := dec.ReadValue()
		var se *jsontext.SyntacticError
		if errors.As(err, &se) {
			fmt.Printf("%q: %v | %d %q %v\n", in, se, se.ByteOffset, se.JSONPointer, se.Unwrap() == jsontext.ErrDuplicateName)
		}
	}
	enc := jsontext.NewEncoder(io.Discard)
	enc.WriteToken(jsontext.BeginObject)
	err := enc.WriteToken(jsontext.Int(1))
	fmt.Println(err, errors.Is(err, jsontext.ErrNonStringName))
	// Output:
	// "{\"a\":1,\"a\":2}": jsontext: duplicate object member name "a" | 7 "/a" true
	// "[1,2 3]": jsontext: invalid character '3' after array element (expecting ',' or ']') after offset 5 | 5 "" false
	// "{\"a\" 1}": jsontext: invalid character '1' after object name (expecting ':') within "/a" after offset 5 | 5 "/a" false
	// "{1:2}": jsontext: invalid character '1' at start of string (expecting '"') after offset 1 | 1 "" false
	// "[tru]": jsontext: invalid character ']' in literal true (expecting 'e') within "/0" after offset 4 | 4 "/0" false
	// "\"\\x\"": jsontext: invalid escape sequence `\x` in string after offset 1 | 1 "" false
	// "[\"a\x01\"]": jsontext: invalid character '\x01' in string (expecting non-control character) within "/0" after offset 3 | 3 "/0" false
	// "[1,]": jsontext: invalid character ']' at start of value within "/1" after offset 3 | 3 "/1" false
	// "{\"a\":{\"b\":[0,1,{\"c\":}]}}": jsontext: invalid character '}' at start of value within "/a/b/2/c" after offset 20 | 20 "/a/b/2/c" false
	// "]": jsontext: invalid character ']' at start of value | 0 "" false
	// "[}": jsontext: invalid character '}' at start of value within "/0" after offset 1 | 1 "/0" false
	// jsontext: object member name must be a string after offset 1 true
}

func ExampleEncoder() {
	var buf bytes.Buffer
	var buf2 bytes.Buffer
	var info string
	var avail int
	{
		enc := jsontext.NewEncoder(&buf, jsontext.Multiline(true), jsontext.WithIndentPrefix("\t"), jsontext.WithIndent("  "))
		enc.WriteToken(jsontext.BeginObject)
		enc.WriteToken(jsontext.String("name"))
		enc.WriteToken(jsontext.String("go<>&\u2028"))
		enc.WriteToken(jsontext.String("nums"))
		enc.WriteToken(jsontext.BeginArray)
		enc.WriteToken(jsontext.Int(-3))
		enc.WriteToken(jsontext.Uint(18446744073709551615))
		enc.WriteToken(jsontext.Float(0.1))
		enc.WriteToken(jsontext.Float32(0.1))
		enc.WriteToken(jsontext.Float(1e21))
		enc.WriteToken(jsontext.Float(math.Inf(1)))
		k, n := enc.StackIndex(2)
		info = fmt.Sprintf("%d %s %d %q %d", enc.StackDepth(), enc.StackPointer(), enc.OutputOffset(), byte(k), n)
		enc.WriteToken(jsontext.EndArray)
		enc.WriteToken(jsontext.String("raw"))
		enc.WriteValue(jsontext.Value(` { "b" : [ true , null ] , "a":false } `))
		enc.WriteToken(jsontext.EndObject)
		enc.Reset(&buf2, jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true), jsontext.SpaceAfterColon(true), jsontext.SpaceAfterComma(true))
		enc.WriteValue(jsontext.Value(`{"s":"<\u2028>","n":[1,2]}`))
		b := enc.AvailableBuffer()
		avail = len(b)
		opts := enc.Options()
		_ = opts
	}
	fmt.Println(info)
	fmt.Print(buf.String())
	fmt.Print(buf2.String())
	fmt.Println(avail)
	// Output:
	// 2 /nums/5 121 '[' 6
	// {
	// 	  "name": "go<>& ",
	// 	  "nums": [
	// 	    -3,
	// 	    18446744073709551615,
	// 	    0.1,
	// 	    0.1,
	// 	    1e+21,
	// 	    "Infinity"
	// 	  ],
	// 	  "raw": {
	// 	    "b": [
	// 	      true,
	// 	      null
	// 	    ],
	// 	    "a": false
	// 	  }
	// 	}
	// {"s": "\u003c\u2028\u003e", "n": [1, 2]}
	// 0
}

func ExampleToken() {
	toks := []jsontext.Token{jsontext.Null, jsontext.False, jsontext.True, jsontext.Bool(true), jsontext.String("hi"), jsontext.String(""),
		jsontext.Float(2.5), jsontext.Float32(1.25), jsontext.Int(-7), jsontext.Uint(7), jsontext.Float(math.NaN()),
		jsontext.BeginObject, jsontext.EndObject, jsontext.BeginArray, jsontext.EndArray}
	for _, t := range toks {
		t2 := t.Clone()
		fmt.Printf("%s %q\n", t2.Kind().String(), t2.String())
	}
	fmt.Println(jsontext.True.Bool(), jsontext.Bool(false).Bool())
	f, err := jsontext.Float(2.5).Float()
	fmt.Println(f, err)
	f32, err := jsontext.Float(1e300).Float32()
	fmt.Println(f32, err)
	i, err := jsontext.Float(2.5).Int()
	fmt.Println(i, err)
	i, err = jsontext.Uint(math.MaxUint64).Int()
	fmt.Println(i, err)
	u, err := jsontext.Int(-1).Uint()
	fmt.Println(u, err)
	u, err = jsontext.Int(5).Uint()
	fmt.Println(u, err)
	f, err = jsontext.String("Infinity").Float()
	fmt.Println(f, err)
	dec := jsontext.NewDecoder(strings.NewReader(`[12, -3.5, 1e400, 99999999999999999999]`))
	dec.ReadToken()
	for dec.PeekKind() == jsontext.KindNumber {
		t, _ := dec.ReadToken()
		i, ierr := t.Int()
		u, uerr := t.Uint()
		f, ferr := t.Float()
		fmt.Println(t.String(), i, ierr, u, uerr, f, ferr)
	}
	for _, k := range []jsontext.Kind{jsontext.KindInvalid, jsontext.KindNull, jsontext.KindFalse, jsontext.KindTrue, jsontext.KindString, jsontext.KindNumber, jsontext.KindBeginObject, jsontext.KindEndObject, jsontext.KindBeginArray, jsontext.KindEndArray, jsontext.Kind('x')} {
		fmt.Print(k.String(), " ")
	}
	fmt.Println()
	// Output:
	// null "null"
	// false "false"
	// true "true"
	// true "true"
	// string "hi"
	// string ""
	// number "2.5"
	// number "1.25"
	// number "-7"
	// number "7"
	// string "NaN"
	// { "{"
	// } "}"
	// [ "["
	// ] "]"
	// true false
	// 2.5 <nil>
	// +Inf jsontext.Token(1e+300).Float error: value out of range
	// 2 jsontext.Token(2.5).Int error: invalid syntax
	// 9223372036854775807 jsontext.Token(18446744073709551615).Int error: value out of range
	// 0 jsontext.Token(-1).Uint error: invalid syntax
	// 5 <nil>
	// +Inf <nil>
	// 12 12 <nil> 12 <nil> 12 <nil>
	// -3.5 -3 jsontext.Token(-3.5).Int error: invalid syntax 0 jsontext.Token(-3.5).Uint error: invalid syntax -3.5 <nil>
	// 1e400 9223372036854775807 jsontext.Token(1e400).Int error: invalid syntax 18446744073709551615 jsontext.Token(1e400).Uint error: invalid syntax +Inf jsontext.Token(1e400).Float error: value out of range
	// 99999999999999999999 9223372036854775807 jsontext.Token(99999999999999999999).Int error: value out of range 18446744073709551615 jsontext.Token(99999999999999999999).Uint error: value out of range 1e+20 <nil>
	// invalid null false true string number { } [ ] <invalid jsontext.Kind: 'x'>
}

func ExampleValue() {
	v := jsontext.Value(` {"b": [1, 2.50, 1e2], "a": "é\/", "c": {}} `)
	fmt.Println(v.IsValid(), v.Kind().String(), jsontext.Value(`{"a":1,"a":2}`).IsValid(), jsontext.Value(`{"a":1,"a":2}`).IsValid(jsontext.AllowDuplicateNames(true)))
	c := v.Clone()
	fmt.Println(c.Compact(), c.String())
	c = v.Clone()
	fmt.Println(c.Indent(), c.String())
	c = v.Clone()
	fmt.Println(c.Indent(jsontext.WithIndent("    ")), c.String())
	c = v.Clone()
	fmt.Println(c.Canonicalize(), c.String())
	c = v.Clone()
	fmt.Println(c.Format(jsontext.SpaceAfterComma(true)), c.String())
	c = v.Clone()
	fmt.Println(c.Format(jsontext.PreserveRawStrings(true), jsontext.CanonicalizeRawInts(true), jsontext.CanonicalizeRawFloats(true), jsontext.ReorderRawObjects(true)), c.String())
	bad := jsontext.Value(`[1,`)
	fmt.Println(bad.Compact())
	b, err := v.MarshalJSON()
	fmt.Println(string(b), err)
	var u jsontext.Value
	fmt.Println(u.UnmarshalJSON([]byte(`[3]`)), u.String())
	inv := jsontext.Value("\"\xff\"")
	fmt.Println(inv.IsValid(), inv.IsValid(jsontext.AllowInvalidUTF8(true)))
	// Output:
	// true { false true
	// <nil> {"b":[1,2.50,1e2],"a":"é\/","c":{}}
	// <nil> {
	// 	"b": [
	// 		1,
	// 		2.50,
	// 		1e2
	// 	],
	// 	"a": "é\/",
	// 	"c": {}
	// }
	// <nil> {
	//     "b": [
	//         1,
	//         2.50,
	//         1e2
	//     ],
	//     "a": "é\/",
	//     "c": {}
	// }
	// <nil> {"a":"é/","b":[1,2.5,100],"c":{}}
	// <nil> {"b":[1, 2.50, 1e2], "a":"é/", "c":{}}
	// <nil> {"a":"é\/","b":[1,2.5,100],"c":{}}
	// jsontext: unexpected EOF after offset 3
	//  {"b": [1, 2.50, 1e2], "a": "é\/", "c": {}}  <nil>
	// <nil> [3]
	// false true
}

func ExampleAppendQuote() {
	b, err := jsontext.AppendQuote(nil, "a\"b\\c\n\t<>& \x01é")
	fmt.Println(string(b), err)
	b, err = jsontext.AppendQuote(nil, "bad\xffx")
	fmt.Println(string(b), err)
	b, err = jsontext.AppendUnquote(nil, `"é😀\n"`)
	fmt.Printf("%q %v\n", b, err)
	b, err = jsontext.AppendUnquote(nil, `"abc`)
	fmt.Printf("%q %v\n", b, err)
	b = jsontext.AppendFloat(nil, 1e-7, 64)
	b = append(b, ' ')
	b = jsontext.AppendFloat(b, 123456789, 32)
	b = append(b, ' ')
	b = jsontext.AppendFloat(b, -0.0, 64)
	fmt.Println(string(b))
	b, err = jsontext.AppendFormat(nil, ` [ 1 , {"x" : true} ] `, jsontext.Multiline(true))
	fmt.Println(string(b), err)
	b, err = jsontext.AppendFormat(nil, `[1 2]`)
	fmt.Println(string(b), err)
	// Output:
	// "a\"b\\c\n\t<>& \u0001é" <nil>
	// "bad�x" jsontext: invalid UTF-8
	// "é😀\n" <nil>
	// "abc" jsontext: unexpected EOF
	// 1e-7 123456790 0
	// [
	// 	1,
	// 	{
	// 		"x": true
	// 	}
	// ] <nil>
	// [1 2] jsontext: invalid character '2' after array value (expecting ',' or ']') after offset 3
}

func ExamplePointer() {
	p := jsontext.Pointer("/a/b~1c/0/d~0e")
	fmt.Println(p.IsValid(), jsontext.Pointer("a").IsValid(), jsontext.Pointer("/a~2").IsValid())
	fmt.Println(p.Parent(), p.LastToken(), p.AppendToken("x/y~z"))
	fmt.Println(p.Contains("/a/b~1c/0/d~0e/f"), p.Contains("/a/b"), jsontext.Pointer("/a").Contains("/ab"))
	for tok := range p.Tokens() {
		fmt.Printf("%q ", tok)
	}
	fmt.Println()
	// Output:
	// true false false
	// /a/b~1c/0 d~e /a/b~1c/0/d~0e/x~1y~0z
	// true false false
	// "a" "b/c" "0" "d~e"
}
