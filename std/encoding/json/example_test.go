package json_test

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

var _ = bytes.MinRead
var _ = jsonv2.Deterministic
var _ = jsontext.KindNull
var _ = errors.New
var _ = io.EOF
var _ = math.Pi
var _ = os.Stdout
var _ = reflect.TypeFor[int]
var _ = strings.NewReader
var _ = testing.Short

type ColorGroup struct {
	ID     int
	Name   string
	Colors []string
}

type Animal struct {
	Name  string
	Order string
}

type Message struct {
	Name, Text string
}

type Color struct {
	Space string
	Point json.RawMessage // delay parsing until we know the color space
}

type RGB struct {
	R uint8
	G uint8
	B uint8
}

type YCbCr struct {
	Y  uint8
	Cb int8
	Cr int8
}

type Header struct {
	Header *json.RawMessage `json:"header"`
	Body   string           `json:"body"`
}

type Road struct {
	Name   string
	Number int
}

type Tagged struct {
	Name    string         `json:"name"`
	Age     int            `json:"age,omitempty"`
	Nick    *string        `json:"nick,omitempty"`
	Count   int64          `json:",string"`
	Ratio   float64        `json:"ratio,omitzero"`
	Hidden  string         `json:"-"`
	Scores  map[int]string `json:"scores"`
	Data    []byte         `json:"data"`
	Grid    [2]int         `json:"grid"`
	F32     float32        `json:"f32"`
	Escaped string         `json:"escaped"`
}

type Person struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func tokenString(t json.Token) string {
	switch v := t.(type) {
	case json.Delim:
		return "json.Delim: " + v.String()
	case string:
		return "string: " + v
	case float64:
		return fmt.Sprintf("float64: %v", v)
	case json.Number:
		return "json.Number: " + v.String()
	case bool:
		return fmt.Sprintf("bool: %v", v)
	case nil:
		return "<nil>: <nil>"
	}
	return "?"
}

func ExampleMarshal() {
	group := ColorGroup{
		ID:     1,
		Name:   "Reds",
		Colors: []string{"Crimson", "Red", "Ruby", "Maroon"},
	}
	b, err := json.Marshal(&group)
	if err != nil {
		fmt.Println("error:", err)
	}
	os.Stdout.Write(b)
	fmt.Println()
	// Output:
	// {"ID":1,"Name":"Reds","Colors":["Crimson","Red","Ruby","Maroon"]}
}

func ExampleUnmarshal() {
	var jsonBlob = []byte(`[
	{"Name": "Platypus", "Order": "Monotremata"},
	{"Name": "Quoll",    "Order": "Dasyuromorphia"}
]`)
	var animals []Animal
	err := json.Unmarshal(jsonBlob, &animals)
	if err != nil {
		fmt.Println("error:", err)
	}
	for _, a := range animals {
		fmt.Printf("{Name:%s Order:%s}\n", a.Name, a.Order)
	}
	// Output:
	// {Name:Platypus Order:Monotremata}
	// {Name:Quoll Order:Dasyuromorphia}
}

// This example uses a Decoder to decode a stream of distinct JSON values.
func ExampleDecoder() {
	const jsonStream = `
	{"Name": "Ed", "Text": "Knock knock."}
	{"Name": "Sam", "Text": "Who's there?"}
	{"Name": "Ed", "Text": "Go fmt."}
	{"Name": "Sam", "Text": "Go fmt who?"}
	{"Name": "Ed", "Text": "Go fmt yourself!"}
`
	r := strings.NewReader(jsonStream)
	dec := json.NewDecoder(r)
	for {
		var m Message
		if err := dec.Decode(&m); err == io.EOF {
			break
		} else if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Printf("%s: %s\n", m.Name, m.Text)
	}
	// Output:
	// Ed: Knock knock.
	// Sam: Who's there?
	// Ed: Go fmt.
	// Sam: Go fmt who?
	// Ed: Go fmt yourself!
}

// This example uses a Decoder to decode a stream of distinct JSON values.
func ExampleDecoder_Token() {
	const jsonStream = `
	{"Message": "Hello", "Array": [1, 2, 3], "Null": null, "Number": 1.234, "OK": true}
`
	r := strings.NewReader(jsonStream)
	dec := json.NewDecoder(r)
	for {
		t, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Print(tokenString(t))
		if dec.More() {
			fmt.Printf(" (more)")
		}
		fmt.Printf(" @%d\n", dec.InputOffset())
	}
	// Output:
	// json.Delim: { (more) @3
	// string: Message (more) @12
	// string: Hello (more) @21
	// string: Array (more) @30
	// json.Delim: [ (more) @33
	// float64: 1 (more) @34
	// float64: 2 (more) @37
	// float64: 3 @40
	// json.Delim: ] (more) @41
	// string: Null (more) @49
	// <nil>: <nil> (more) @55
	// string: Number (more) @65
	// float64: 1.234 (more) @72
	// string: OK (more) @78
	// bool: true @84
	// json.Delim: } @85
}

// This example uses a Decoder to decode a streaming array of JSON objects.
func ExampleDecoder_Decode_stream() {
	const jsonStream = `
	[
		{"Name": "Ed", "Text": "Knock knock."},
		{"Name": "Sam", "Text": "Who's there?"},
		{"Name": "Ed", "Text": "Go fmt."},
		{"Name": "Sam", "Text": "Go fmt who?"},
		{"Name": "Ed", "Text": "Go fmt yourself!"}
	]
`
	r := strings.NewReader(jsonStream)
	dec := json.NewDecoder(r)

	// read open bracket
	t, err := dec.Token()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(tokenString(t))

	// while the array contains values
	for dec.More() {
		var m Message
		// decode an array value (Message)
		err := dec.Decode(&m)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Printf("%v: %v\n", m.Name, m.Text)
	}

	// read closing bracket
	t, err = dec.Token()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(tokenString(t))
	_, err = dec.Token()
	fmt.Println(err)
	// Output:
	// json.Delim: [
	// Ed: Knock knock.
	// Sam: Who's there?
	// Ed: Go fmt.
	// Sam: Go fmt who?
	// Ed: Go fmt yourself!
	// json.Delim: ]
	// EOF
}

// This example shows the remaining Decoder methods.
func ExampleDecoder_options() {
	r := strings.NewReader(`{"name": "Ann", "age": 7, "extra": 1} {"tail": true}`)
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var p Person
	err := dec.Decode(&p)
	fmt.Println(err)
	fmt.Println(p.Name, p.Age, dec.InputOffset())
	rest, _ := io.ReadAll(dec.Buffered())
	fmt.Printf("%q\n", rest)

	r2 := strings.NewReader(`[1, 2.5, 12345678901234567890]`)
	dec2 := json.NewDecoder(r2)
	dec2.UseNumber()
	for {
		t, err := dec2.Token()
		if err != nil {
			fmt.Println(err)
			break
		}
		fmt.Println(tokenString(t))
	}
	// Output:
	// json: unknown field "extra"
	// Ann 7 37
	// " {\"tail\": true}"
	// json.Delim: [
	// json.Number: 1
	// json.Number: 2.5
	// json.Number: 12345678901234567890
	// json.Delim: ]
	// EOF
}

// This example uses RawMessage to delay parsing part of a JSON message.
func ExampleRawMessage_unmarshal() {
	var j = []byte(`[
	{"Space": "YCbCr", "Point": {"Y": 255, "Cb": 0, "Cr": -10}},
	{"Space": "RGB",   "Point": {"R": 98, "G": 218, "B": 255}}
]`)
	var colors []Color
	err := json.Unmarshal(j, &colors)
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	for _, c := range colors {
		switch c.Space {
		case "RGB":
			var dst RGB
			err := json.Unmarshal(c.Point, &dst)
			fmt.Println(c.Space, dst.R, dst.G, dst.B, err)
		case "YCbCr":
			var dst YCbCr
			err := json.Unmarshal(c.Point, &dst)
			fmt.Println(c.Space, dst.Y, dst.Cb, dst.Cr, err)
		}
	}
	// Output:
	// YCbCr 255 0 -10 <nil>
	// RGB 98 218 255 <nil>
}

// This example uses RawMessage to use a precomputed JSON during marshal.
func ExampleRawMessage_marshal() {
	h := json.RawMessage(`{"precomputed": true}`)

	c := Header{Header: &h, Body: "Hello Gophers!"}

	b, err := json.MarshalIndent(&c, "", "\t")
	if err != nil {
		fmt.Println("error:", err)
	}
	os.Stdout.Write(b)
	fmt.Println()

	var m json.Marshaler = h
	mb, err := m.MarshalJSON()
	fmt.Println(string(mb), err)
	var back json.RawMessage
	var u json.Unmarshaler = &back
	err = u.UnmarshalJSON([]byte(`[1, 2]`))
	fmt.Println(string(back), err)
	bad := json.RawMessage(`{bad}`)
	_, err = json.Marshal(&bad)
	fmt.Println(err)
	// Output:
	// {
	// 	"header": {
	// 		"precomputed": true
	// 	},
	// 	"body": "Hello Gophers!"
	// }
	// {"precomputed": true} <nil>
	// [1, 2] <nil>
	// json: error calling MarshalJSON for type *jsontext.Value: invalid character 'b' looking for beginning of object key string
}

func ExampleIndent() {
	roads := []Road{
		{"Diamond Fork", 29},
		{"Sheep Creek", 51},
	}

	b, err := json.Marshal(&roads)
	if err != nil {
		fmt.Println(err)
		return
	}

	var out bytes.Buffer
	json.Indent(&out, b, "=", "\t")
	out.WriteTo(os.Stdout)
	fmt.Println()
	err = json.Indent(&out, []byte(`[1,`), "", " ")
	fmt.Println(err)
	// Output:
	// [
	// =	{
	// =		"Name": "Diamond Fork",
	// =		"Number": 29
	// =	},
	// =	{
	// =		"Name": "Sheep Creek",
	// =		"Number": 51
	// =	}
	// =]
	// unexpected end of JSON input
}

func ExampleMarshalIndent() {
	data := map[string]int{
		"a": 1,
		"b": 2,
	}

	b, err := json.MarshalIndent(&data, "<prefix>", "<indent>")
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(string(b))
	// Output:
	// {
	// <prefix><indent>"a": 1,
	// <prefix><indent>"b": 2
	// <prefix>}
}

func ExampleValid() {
	goodJSON := `{"example": 1}`
	badJSON := `{"example":2:]}}`

	fmt.Println(json.Valid([]byte(goodJSON)), json.Valid([]byte(badJSON)))
	// Output:
	// true false
}

func ExampleHTMLEscape() {
	var out bytes.Buffer
	json.HTMLEscape(&out, []byte(`{"Name":"<b>HTML content</b> & more`+"\u2028"+`"}`))
	out.WriteTo(os.Stdout)
	fmt.Println()
	// Output:
	// {"Name":"\u003cb\u003eHTML content\u003c/b\u003e \u0026 more\u2028"}
}

func ExampleCompact() {
	var out bytes.Buffer
	err := json.Compact(&out, []byte("{ \"a\" : [ 1 , 2 ] ,\n \"b\" : { } }"))
	fmt.Println(out.String(), err)
	out.Reset()
	err = json.Compact(&out, []byte(`[1 2]`))
	fmt.Println(out.String(), err)
	// Output:
	// {"a":[1,2],"b":{}} <nil>
	//  invalid character '2' after array value
}

func ExampleEncoder() {
	enc := json.NewEncoder(os.Stdout)
	p := Person{Name: "<Ann & Bob>", Age: 3}
	enc.Encode(&p)
	enc.SetEscapeHTML(false)
	enc.Encode(&p)
	enc.SetIndent(">", "  ")
	enc.Encode(&p)
	// Output:
	// {"name":"\u003cAnn \u0026 Bob\u003e","age":3}
	// {"name":"<Ann & Bob>","age":3}
	// {
	// >  "name": "<Ann & Bob>",
	// >  "age": 3
	// >}
}

func ExampleNumber() {
	var n json.Number
	err := json.Unmarshal([]byte(`12.5e3`), &n)
	fmt.Println(n.String(), err)
	f, err := n.Float64()
	fmt.Println(f, err)
	_, err = n.Int64()
	fmt.Println(err)
	i, err := json.Number("-42").Int64()
	fmt.Println(i, err)
	b, err := json.Marshal(&n)
	fmt.Println(string(b), err)

	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	enc.WriteToken(jsontext.BeginArray)
	fmt.Println(json.Number("7").MarshalJSONTo(enc))
	fmt.Println(json.Number("x").MarshalJSONTo(enc))
	enc.WriteToken(jsontext.EndArray)
	fmt.Print(buf.String())

	dec := jsontext.NewDecoder(strings.NewReader(`"99" 3.25`))
	var m json.Number
	fmt.Println(m.UnmarshalJSONFrom(dec), m)
	fmt.Println(m.UnmarshalJSONFrom(dec), m)
	// Output:
	// 12.5e3 <nil>
	// 12500 <nil>
	// strconv.ParseInt: parsing "12.5e3": invalid syntax
	// -42 <nil>
	// 12.5e3 <nil>
	// <nil>
	// cannot parse "x" as JSON number: invalid syntax
	// [7]
	// <nil> 99
	// <nil> 3.25
}

func ExampleMarshal_tags() {
	nick := "Al"
	t := Tagged{
		Name:    "Alice",
		Nick:    &nick,
		Count:   42,
		Hidden:  "secret",
		Scores:  map[int]string{10: "ten", 2: "two", -1: "neg"},
		Data:    []byte("hello"),
		Grid:    [2]int{3, 4},
		F32:     0.1,
		Escaped: "tab\t\"quote\" \x01 \u2028 é",
	}
	b, err := json.Marshal(&t)
	fmt.Println(string(b), err)

	var back Tagged
	err = json.Unmarshal(b, &back)
	fmt.Println(err, back.Name, back.Age, *back.Nick, back.Count, back.Hidden == "", back.Scores[10], string(back.Data), back.Grid[1], back.F32, back.Escaped == t.Escaped)

	var ci Person
	err = json.Unmarshal([]byte(`{"NAME": "case", "Age": 5}`), &ci)
	fmt.Println(ci.Name, ci.Age, err)
	// Output:
	// {"name":"Alice","nick":"Al","Count":"42","scores":{"-1":"neg","10":"ten","2":"two"},"data":"aGVsbG8=","grid":[3,4],"f32":0.1,"escaped":"tab\t\"quote\" \u0001 \u2028 é"} <nil>
	// <nil> Alice 0 Al 42 true ten hello 4 0.1 true
	// case 5 <nil>
}

func ExampleSyntaxError() {
	var v []int
	for _, s := range []string{`[1,2`, `[1 2]`, `{"a" 1}`, `tru`, `[1.x]`, `"\x"`, `[1] x`, `[01]`, `{"a":1,}`, ``} {
		err := json.Unmarshal([]byte(s), &v)
		var se *json.SyntaxError
		if errors.As(err, &se) {
			fmt.Printf("%q: %v (offset %d)\n", s, se, se.Offset)
		}
	}
	// Output:
	// "[1,2": unexpected end of JSON input (offset 4)
	// "[1 2]": invalid character '2' after array element (offset 4)
	// "{\"a\" 1}": invalid character '1' after object key (offset 6)
	// "tru": unexpected end of JSON input (offset 3)
	// "[1.x]": invalid character 'x' in numeric literal (offset 4)
	// "\"\\x\"": invalid escape sequence `\x` in string (offset 3)
	// "[1] x": invalid character 'x' after top-level value (offset 5)
	// "[01]": invalid character '1' after array element (offset 3)
	// "{\"a\":1,}": invalid character '}' looking for beginning of object key string (offset 8)
	// "": unexpected end of JSON input (offset 0)
}

func ExampleUnmarshalTypeError() {
	var i int
	err := json.Unmarshal([]byte(`"x"`), &i)
	fmt.Println(err)
	err = json.Unmarshal([]byte(`1.5`), &i)
	fmt.Println(err)
	var i8 int8
	err = json.Unmarshal([]byte(`300`), &i8)
	fmt.Println(err)
	var f float64
	err = json.Unmarshal([]byte(`1e400`), &f)
	fmt.Println(err)
	var m map[string]int
	err = json.Unmarshal([]byte(`{"a": 1, "b": true, "c": 3}`), &m)
	var ute *json.UnmarshalTypeError
	if errors.As(err, &ute) {
		fmt.Printf("%v | %q %v %d %q %v\n", ute, ute.Value, ute.Type, ute.Offset, ute.Field, ute.Unwrap())
	}
	fmt.Println(m["a"], m["c"])
	var xs []int
	err = json.Unmarshal([]byte(`[1, "2", 3]`), &xs)
	fmt.Println(err, xs)
	// Output:
	// json: cannot unmarshal string into Go value of type int
	// json: cannot unmarshal number 1.5 into Go value of type int
	// json: cannot unmarshal number 300 into Go value of type int8
	// json: cannot unmarshal number 1e400 into Go value of type float64
	// json: cannot unmarshal bool into Go struct field .b of type int | "bool" int 18 "b" <nil>
	// 1 3
	// json: cannot unmarshal string into .1 of type int [1 0 3]
}

func ExampleMarshal_errors() {
	f := math.NaN()
	_, err := json.Marshal(&f)
	fmt.Println(err)
	var uve *json.UnsupportedValueError
	fmt.Println(errors.As(err, &uve), uve.Str)
	inf := []float64{1, math.Inf(-1)}
	_, err = json.Marshal(&inf)
	fmt.Println(err)
	fmt.Println((&json.UnsupportedTypeError{Type: reflect.TypeFor[complex128]()}).Error())
	fmt.Println((&json.InvalidUnmarshalError{Type: reflect.TypeFor[*int]()}).Error())
	fmt.Println((&json.InvalidUTF8Error{S: "\xff"}).Error())
	fmt.Println((&json.UnmarshalFieldError{Key: "k", Type: reflect.TypeFor[int](), Field: reflect.StructField{Name: "f"}}).Error())
	me := &json.MarshalerError{Type: reflect.TypeFor[int](), Err: errors.New("boom")}
	fmt.Println(me.Error(), me.Unwrap())
	// Output:
	// json: unsupported value: NaN
	// true NaN
	// json: unsupported value: -Inf
	// json: unsupported type: complex128
	// json: Unmarshal(nil *int)
	// json: invalid UTF-8 in string: "\xff"
	// json: cannot unmarshal object key "k" into unexported field f of type int
	// json: error calling MarshalJSON for type int: boom boom
}

type Legacy struct {
	A    [3]byte
	N    int `json:",omitempty"`
	S    int `json:",string"`
	Grid [3]int
}

func newDecoder(r io.Reader) *json.Decoder { return json.NewDecoder(r) }

func newEncoder(w io.Writer) *json.Encoder { return json.NewEncoder(w) }

func ExampleDefaultOptionsV1() {
	l := Legacy{A: [3]byte{1, 2, 3}, S: 5}
	b, err := jsonv2.Marshal(&l)
	fmt.Println(string(b), err)
	b, err = jsonv2.Marshal(&l, json.FormatByteArrayAsArray(true), json.OmitEmptyWithLegacySemantics(true), json.StringifyWithLegacySemantics(true))
	fmt.Println(string(b), err)
	b, err = jsonv2.Marshal(&l, json.DefaultOptionsV1())
	fmt.Println(string(b), err)
	var back Legacy
	err = jsonv2.Unmarshal([]byte(`{"Grid":[7,8]}`), &back)
	fmt.Println(err != nil)
	err = jsonv2.Unmarshal([]byte(`{"Grid":[7,8]}`), &back, json.UnmarshalArrayFromAnyLength(true))
	fmt.Println(err, back.Grid)
	opts := json.DefaultOptionsV1()
	for _, f := range []func(bool) json.Options{json.CallMethodsWithLegacySemantics, json.FormatBytesWithLegacySemantics, json.FormatDurationAsNano, json.MatchCaseSensitiveDelimiter, json.MergeWithLegacySemantics, json.ParseBytesWithLooseRFC4648, json.ParseTimeWithLooseRFC3339, json.ReportErrorsWithLegacySemantics} {
		v, ok := jsonv2.GetOption(opts, f)
		v2, ok2 := jsonv2.GetOption(jsonv2.DefaultOptionsV2(), f)
		fmt.Printf("%v %v %v %v|", v, ok, v2, ok2)
	}
	fmt.Println()
	dec := newDecoder(strings.NewReader(`1`))
	var n int
	fmt.Println(dec.Decode(&n), n)
	enc := newEncoder(os.Stdout)
	enc.Encode(&n)
	fmt.Println((&json.InvalidUTF8Error{S: "x"}).S, (&json.UnmarshalFieldError{Key: "k"}).Key, (&json.UnmarshalTypeError{Struct: "T"}).Struct)
	// Output:
	// {"A":"AQID","N":0,"S":"5","Grid":[0,0,0]} <nil>
	// {"A":[1,2,3],"S":"5","Grid":[0,0,0]} <nil>
	// {"A":[1,2,3],"S":"5","Grid":[0,0,0]} <nil>
	// true
	// <nil> [7 8 0]
	// true true false true|true true false true|true true false true|true true false true|true true false true|true true false true|true true false true|true true false true|
	// <nil> 1
	// 1
	// x k T
}

var benchSink int

func BenchmarkMarshal(b *testing.B) {
	group := ColorGroup{ID: 1, Name: "Reds", Colors: []string{"Crimson", "Red", "Ruby", "Maroon"}}
	for i := 0; i < b.N; i++ {
		out, _ := json.Marshal(&group)
		benchSink += len(out)
	}
}

func BenchmarkUnmarshal(b *testing.B) {
	data := []byte(`[{"Name": "Platypus", "Order": "Monotremata"}, {"Name": "Quoll", "Order": "Dasyuromorphia"}]`)
	for i := 0; i < b.N; i++ {
		var animals []Animal
		json.Unmarshal(data, &animals)
		benchSink += len(animals)
	}
}

// compatKey is a map key with a text form.
type compatKey struct{ A, B int }

func (k compatKey) MarshalText() ([]byte, error) {
	if k.A < 0 {
		return []byte(""), errors.New("no key")
	}
	return []byte(fmt.Sprintf("%d-%d", k.A, k.B)), nil
}

func (k *compatKey) UnmarshalText(b []byte) error {
	if len(b) != 3 {
		return errors.New("bad key")
	}
	k.A, k.B = int(b[0]-'0'), int(b[2]-'0')
	return nil
}

// compatBad does not decode.
type compatBad struct{ X int }

func (b *compatBad) UnmarshalJSON([]byte) error { return errors.New("bad json") }

type compatDoc struct {
	Bad  compatBad         `json:"bad"`
	Name string            `json:"name"`
	N    int               `json:"n"`
	Q    int               `json:"q,string"`
	QF   float64           `json:"qf,string"`
	QB   bool              `json:"qb,string"`
	QS   string            `json:"qs,string"`
	M    map[string]int    `json:"m"`
	K    map[compatKey]int `json:"k"`
	Ar   [3]int            `json:"ar"`
	L    []int             `json:"l"`
	T    time.Time         `json:"t"`
}

// What the defaults are, in corners where a decoder can choose: the same as
// Go's encoding/json (example_test.go has the same example).
func Example_defaults() {
	for _, in := range []string{
		// A syntax error stores nothing, wherever it is.
		`{"name":"new","n":5,}`, `{"name":"new","n":5} x`, `{"name":"new"`, `{"name":"new","n":01}`,
		// Other errors: the first is reported, the rest is decoded.
		`{"name":1,"n":5}`, `{"bad":1,"n":5}`, `{"t":"x","n":5}`, `{"t":5,"n":5}`, `{"k":{"zzzz":1,"1-2":3},"n":5}`,
		// null clears a map, and leaves a number and a string.
		`{"name":null,"n":null,"m":null}`, `{"m":{"new":2}}`,
		// The string option takes strings only.
		`{"q":"12"}`, `{"q":12}`, `{"q":"x"}`, `{"qf":1.5}`, `{"qb":"x"}`, `{"qs":"\"a\""}`, `{"qs":" \"a\""}`, `{"qs":"\"a\" "}`, `{"qs":""}`,
		// Arrays of another length, names twice or in another case, not UTF-8.
		`{"ar":[1]}`, `{"ar":[1,2,3,4]}`, `{"n":1,"n":2}`, `{"NAME":"case"}`, "{\"name\":\"\xff\"}", `{"name":"\ud800"}`,
		`{"l":{}}`, `{"m":[1]}`,
	} {
		d := compatDoc{Name: "old", N: 7, M: map[string]int{"old": 1}}
		err := json.Unmarshal([]byte(in), &d)
		fmt.Printf("%q %d %d %v %v %q %d %d %v|%v\n", d.Name, d.N, d.Q, d.QF, d.QB, d.QS, len(d.M), len(d.K), d.Ar, err)
	}
	var fresh compatDoc
	err := json.Unmarshal([]byte(`{"name":"new","n":5,}`), &fresh)
	fmt.Printf("%q %d %v\n", fresh.Name, fresh.N, err)
	k := map[compatKey]int{compatKey{A: 3}: 1, compatKey{B: 1}: 2}
	b, err := json.Marshal(k)
	fmt.Println(string(b), err)
	// Output:
	// "old" 7 0 0 false "" 1 0 [0 0 0]|invalid character '}' looking for beginning of object key string
	// "old" 7 0 0 false "" 1 0 [0 0 0]|invalid character 'x' after top-level value
	// "old" 7 0 0 false "" 1 0 [0 0 0]|unexpected end of JSON input
	// "old" 7 0 0 false "" 1 0 [0 0 0]|invalid character '1' after object key:value pair
	// "old" 5 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal number into Go struct field compatDoc.name of type string
	// "old" 5 0 0 false "" 1 0 [0 0 0]|bad json
	// "old" 5 0 0 false "" 1 0 [0 0 0]|parsing time "x" as "2006-01-02T15:04:05Z07:00": cannot parse "x" as "2006"
	// "old" 5 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal number into Go struct field compatDoc.t of type time.Time
	// "old" 5 0 0 false "" 1 1 [0 0 0]|bad key
	// "old" 7 0 0 false "" 0 0 [0 0 0]|<nil>
	// "old" 7 0 0 false "" 2 0 [0 0 0]|<nil>
	// "old" 7 12 0 false "" 1 0 [0 0 0]|<nil>
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal number into Go struct field compatDoc.q of type int
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal number x into Go struct field compatDoc.q of type int
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal number into Go struct field compatDoc.qf of type float64
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal string "x" into Go struct field compatDoc.qb of type bool: invalid syntax
	// "old" 7 0 0 false "a" 1 0 [0 0 0]|<nil>
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal string into Go struct field compatDoc.qs of type string: invalid character ' ' looking for beginning of object key string
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal string into Go struct field compatDoc.qs of type string: invalid character ' ' after string value
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal string into Go struct field compatDoc.qs of type string: unexpected end of JSON input
	// "old" 7 0 0 false "" 1 0 [1 0 0]|<nil>
	// "old" 7 0 0 false "" 1 0 [1 2 3]|<nil>
	// "old" 2 0 0 false "" 1 0 [0 0 0]|<nil>
	// "case" 7 0 0 false "" 1 0 [0 0 0]|<nil>
	// "�" 7 0 0 false "" 1 0 [0 0 0]|<nil>
	// "�" 7 0 0 false "" 1 0 [0 0 0]|<nil>
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal object into Go struct field compatDoc.l of type []int
	// "old" 7 0 0 false "" 1 0 [0 0 0]|json: cannot unmarshal array into Go struct field compatDoc.m of type map[string]int
	// "" 0 invalid character '}' looking for beginning of object key string
	// {"0-1":2,"3-0":1} <nil>
}
