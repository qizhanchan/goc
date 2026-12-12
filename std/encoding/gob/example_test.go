package gob_test

import (
	"bytes"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
)

var _ = hex.EncodeToString
var _ = reflect.ValueOf
var _ bytes.Buffer

type Point struct {
	X, Y int
	Name string
}

type Shape struct {
	Name   string
	Dims   []int
	Tags   map[string]int
	Scale  float64
	Filled bool
	Center *Point
	Size   [2]uint8
	Count  uint
}

// Summary has a subset of Shape's fields plus one Shape does not send.
type Summary struct {
	Name   string
	Center *Point
	Count  uint
	Extra  int
}

type Upper string

func (u Upper) GobEncode() ([]byte, error) { return []byte(strings.ToUpper(string(u))), nil }

func (u *Upper) GobDecode(b []byte) error {
	*u = Upper(strings.ToLower(string(b)))
	return nil
}

func callGobEncode(g gob.GobEncoder) ([]byte, error) { return g.GobEncode() }

func callGobDecode(g gob.GobDecoder, b []byte) error { return g.GobDecode(b) }

// This example shows the basic usage of the package: Create an encoder,
// transmit some values, receive them with a decoder.
func Example_basic() {
	gob.RegisterName("main.Point", Point{})
	gob.RegisterName("main.Shape", Shape{})
	gob.Register(Upper(""))

	var network bytes.Buffer
	var enc *gob.Encoder = gob.NewEncoder(&network)
	sh := Shape{Name: "tri", Dims: []int{1, -3}, Tags: map[string]int{"k": -7}, Scale: 0.75, Filled: true, Center: &Point{X: 300}, Size: [2]uint8{9, 0}, Count: 3}
	if err := enc.Encode(sh); err != nil {
		fmt.Println("encode error:", err)
	}
	if err := enc.Encode(Shape{Name: "empty"}); err != nil {
		fmt.Println("encode error:", err)
	}
	fmt.Println(hex.EncodeToString(network.Bytes()))

	var dec *gob.Decoder = gob.NewDecoder(&network)
	var got Shape
	err := dec.Decode(&got)
	fmt.Println(err, got.Name, len(got.Dims), got.Dims[1], got.Tags["k"], got.Scale, got.Filled, got.Center.X, got.Size[0], got.Count)
	var sum Summary
	err = dec.DecodeValue(reflect.ValueOf(&sum))
	fmt.Println(err, sum.Name, sum.Center == nil, sum.Count, sum.Extra)
	err = dec.Decode(&sum)
	fmt.Println(err)

	// Values that are not structs.
	var buf bytes.Buffer
	enc2 := gob.NewEncoder(&buf)
	enc2.Encode(42)
	enc2.Encode("hi")
	enc2.EncodeValue(reflect.ValueOf(-1.5))
	enc2.Encode([]int{1, 2, 300})
	enc2.Encode(map[string]bool{"t": true})
	enc2.Encode([]byte("raw"))
	fmt.Println(hex.EncodeToString(buf.Bytes()))

	dec2 := gob.NewDecoder(&buf)
	var n int
	var s string
	var f float64
	var xs []int
	var m map[string]bool
	var b []byte
	fmt.Println(dec2.Decode(&n), dec2.Decode(&s), dec2.Decode(&f), dec2.Decode(&xs), dec2.Decode(&m), dec2.Decode(&b))
	fmt.Println(n, s, f, xs, m["t"], string(b))
	// Output:
	// 647f03010105536861706501ff8000010801044e616d65010c00010444696d7301ff820001045461677301ff840001055363616c65010800010646696c6c6564010200010643656e74657201ff8600010453697a6501ff88000105436f756e74010600000013ff81020101055b5d696e7401ff8200010400001eff830401010e6d61705b737472696e675d696e7401ff8400010c0104000028ff8503010105506f696e7401ff8600010301015801040001015901040001044e616d65010c00000018ff87010101085b325d75696e743801ff880001060104000023ff800103747269010202050101016b0d01fee83f01010101fe025800010209000103000eff800105656d7074790602000000
	// <nil> tri 2 -3 -7 0.75 true 300 9 3
	// <nil> empty true 0 0
	// EOF
	// 03040054050c00026869050800fef8bf13ff81020101055b5d696e7401ff82000104000009ff8200030204fe02580eff89040102ff8a00010c0102000007ff8a0001017401060a0003726177
	// <nil> <nil> <nil> <nil> <nil> <nil>
	// 42 hi -1.5 [1 2 300] true raw
}

// This example calls GobEncode and GobDecode through the interfaces.
func Example_gobEncoder() {
	b, err := callGobEncode(Upper("abc"))
	fmt.Println(string(b), err)
	var u Upper
	fmt.Println(callGobDecode(&u, []byte("XYZ")), u)
	ct := gob.CommonType{Name: "T", Id: 0}
	fmt.Println(ct.Name, ct.Id)
	// Output:
	// ABC <nil>
	// <nil> xyz
	// T 0
}

// Message lengths that are too big or longer than the stream are errors;
// the decoder does not allocate the announced length up front.
func Example_badLength() {
	for _, in := range []string{
		"\xf8\x7f\xff\xff\xff\xff\xff\xff\xff",
		"\xf8\x80\x00\x00\x00\x00\x00\x00\x00",
		"\xfc\x7f\xff\xff\xff\x01\x02",
		"\x09\xff",
	} {
		var p Point
		fmt.Println(gob.NewDecoder(strings.NewReader(in)).Decode(&p))
	}
	// Output:
	// invalid message length
	// invalid message length
	// unexpected EOF
	// unexpected EOF
}
