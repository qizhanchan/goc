package asn1_test

import (
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

var _ = errors.New
var _ = time.UTC

type Inner struct {
	Raw  asn1.RawContent
	A    int
	Name string `asn1:"utf8"`
}

type Record struct {
	Version  int `asn1:"optional,explicit,default:1,tag:0"`
	Serial   int64
	Name     string
	Email    string `asn1:"ia5"`
	Digits   string `asn1:"numeric"`
	Unicode  string
	OID      asn1.ObjectIdentifier
	Bits     asn1.BitString
	Kind     asn1.Enumerated
	Ok       bool
	Flag     asn1.Flag `asn1:"optional,tag:1"`
	When     time.Time
	Later    time.Time `asn1:"generalized"`
	Data     []byte
	Nums     []int
	Set      []int `asn1:"set"`
	Impl     int   `asn1:"tag:2"`
	App      int   `asn1:"application,tag:3"`
	Priv     int   `asn1:"private,explicit,tag:4"`
	Missing  int   `asn1:"optional"`
	Empty    []int `asn1:"omitempty"`
	Sub      Inner
	Any      asn1.RawValue
}

func ExampleMarshal() {
	r := Record{
		Version: 1,
		Serial:  -129,
		Name:    "Gopher Co",
		Email:   "g@example.com",
		Digits:  "123 456",
		Unicode: "héllo",
		OID:     asn1.ObjectIdentifier{1, 2, 840, 113549, 1},
		Bits:    asn1.BitString{Bytes: []byte{0xb0}, BitLength: 4},
		Kind:    3,
		Ok:      true,
		Flag:    true,
		When:    time.Date(2023, 5, 6, 7, 8, 9, 0, time.UTC),
		Later:   time.Date(2071, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 5400)),
		Data:    []byte("raw"),
		Nums:    []int{1, 1000, -1},
		Set:     []int{300, 2, 1},
		Impl:    5,
		App:     6,
		Priv:    7,
		Sub:     Inner{A: 9, Name: "in"},
		Any:     asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 9, Bytes: []byte{1, 2}},
	}
	b, err := asn1.Marshal(r)
	fmt.Println(hex.EncodeToString(b), err)

	var back Record
	rest, err := asn1.Unmarshal(append(b, 0xde, 0xad), &back)
	fmt.Println(hex.EncodeToString(rest), err)
	fmt.Println(back.Version, back.Serial, back.Name, back.Email, back.Digits, back.Unicode, back.OID.String(), back.OID.Equal(r.OID))
	fmt.Println(hex.EncodeToString(back.Bits.Bytes), back.Bits.BitLength, back.Bits.At(0), back.Bits.At(1), back.Bits.At(9), hex.EncodeToString(back.Bits.RightAlign()))
	fmt.Println(back.Kind, back.Ok, back.Flag, back.When.Format(time.RFC3339), back.Later.Format(time.RFC3339), string(back.Data), back.Nums, back.Set)
	fmt.Println(back.Impl, back.App, back.Priv, back.Missing, len(back.Empty), back.Sub.A, back.Sub.Name, hex.EncodeToString(back.Sub.Raw), ".")
	fmt.Println(back.Any.Class, back.Any.Tag, back.Any.IsCompound, hex.EncodeToString(back.Any.Bytes), hex.EncodeToString(back.Any.FullBytes))
	// Output:
	// 30819d0202ff7f1309476f7068657220436f160d67406578616d706c652e636f6d1207313233203435360c0668c3a96c6c6f06072a864886f70d01030204b00a01030101ff8100170d3233303530363037303830395a181332303731303130323033303430352b303133300403726177300a020101020203e80201ff310a0201010201020202012c820105430106e40302010730070201090c02696e89020102 <nil>
	//  asn1: structure error: explicitly tagged member didn't match
	// 1 -129 Gopher Co g@example.com 123 456 héllo 1.2.840.113549.1 true
	// b0 4 1 0 0 0b
	// 3 true true 2023-05-06T07:08:09Z 2071-01-02T03:04:05+01:30 raw [1 1000 -1] [1 2 300]
	// 5 6 0 0 0 0   .
	// 0 0 false
}

func ExampleMarshalWithParams() {
	n := 42
	b, err := asn1.MarshalWithParams(n, "explicit,tag:5")
	fmt.Println(hex.EncodeToString(b), err)
	var m int
	_, err = asn1.UnmarshalWithParams(b, &m, "explicit,tag:5")
	fmt.Println(m, err)
	s := "*not printable*"
	b, err = asn1.MarshalWithParams(s, "printable")
	fmt.Println(hex.EncodeToString(b), err)
	b, err = asn1.Marshal(s)
	fmt.Println(hex.EncodeToString(b), err)
	oid := asn1.ObjectIdentifier{3, 1}
	_, err = asn1.Marshal(oid)
	fmt.Println(err)
	fmt.Println(hex.EncodeToString(asn1.NullBytes), asn1.NullRawValue.Tag, asn1.NullRawValue.Class)
	b, err = asn1.Marshal(asn1.NullRawValue)
	fmt.Println(hex.EncodeToString(b), err)
	fmt.Println(asn1.TagBoolean, asn1.TagInteger, asn1.TagBitString, asn1.TagOctetString, asn1.TagNull, asn1.TagOID, asn1.TagEnum, asn1.TagUTF8String, asn1.TagSequence, asn1.TagSet)
	fmt.Println(asn1.TagNumericString, asn1.TagPrintableString, asn1.TagT61String, asn1.TagIA5String, asn1.TagUTCTime, asn1.TagGeneralizedTime, asn1.TagGeneralString, asn1.TagBMPString)
	fmt.Println(asn1.ClassUniversal, asn1.ClassApplication, asn1.ClassContextSpecific, asn1.ClassPrivate)
	// Output:
	// a50302012a <nil>
	// 42 <nil>
	// 130f2a6e6f74207072696e7461626c652a <nil>
	// 0c0f2a6e6f74207072696e7461626c652a <nil>
	// asn1: structure error: invalid object identifier
	// 0500 5 0
	// 0500 <nil>
	// 1 2 3 4 5 6 10 12 16 17
	// 18 19 20 22 23 24 27 30
	// 0 1 2 3
}

func ExampleUnmarshal() {
	var i int
	for _, in := range []string{"0201", "020200ff", "0209010203040506070809", "0400", "0101", "3000", "02810100", "1f0001", "020100"} {
		data, _ := hex.DecodeString(in)
		_, err := asn1.Unmarshal(data, &i)
		var se asn1.SyntaxError
		var st asn1.StructuralError
		switch {
		case errors.As(err, &se):
			fmt.Printf("%s: syntax %q | %v\n", in, se.Msg, err)
		case errors.As(err, &st):
			fmt.Printf("%s: structural %q | %v\n", in, st.Msg, err)
		default:
			fmt.Printf("%s: %v %d\n", in, err, i)
		}
	}
	var s string
	for _, in := range []string{"0c03e282ac", "1e0400480069", "14026162", "1603616263", "1203313233", "130161"} {
		data, _ := hex.DecodeString(in)
		_, err := asn1.Unmarshal(data, &s)
		fmt.Printf("%s: %q %v\n", in, s, err)
	}
	var t time.Time
	for _, in := range []string{"170d3233303530363037303830395a", "180f32303233303530363037303830395a", "170b393931323331323335395a"} {
		data, _ := hex.DecodeString(in)
		_, err := asn1.Unmarshal(data, &t)
		fmt.Println(t.Format(time.RFC3339), err)
	}
	var bs asn1.BitString
	data, _ := hex.DecodeString("030201ff")
	_, err := asn1.Unmarshal(data, &bs)
	fmt.Println(err)
	var e asn1.Enumerated
	data, _ = hex.DecodeString("0a0102")
	_, err = asn1.Unmarshal(data, &e)
	fmt.Println(e, err)
	// Output:
	// 0201: syntax "data truncated" | asn1: syntax error: data truncated
	// 020200ff: <nil> 255
	// 0209010203040506070809: structural "integer too large" | asn1: structure error: integer too large
	// 0400: structural "tags don't match (2 vs {class:0 tag:4 length:0 isCompound:false}) {optional:false explicit:false application:false private:false defaultValue:<nil> tag:<nil> stringType:0 timeType:0 set:false omitEmpty:false} int @2" | asn1: structure error: tags don't match (2 vs {class:0 tag:4 length:0 isCompound:false}) {optional:false explicit:false application:false private:false defaultValue:<nil> tag:<nil> stringType:0 timeType:0 set:false omitEmpty:false} int @2
	// 0101: structural "tags don't match (2 vs {class:0 tag:1 length:1 isCompound:false}) {optional:false explicit:false application:false private:false defaultValue:<nil> tag:<nil> stringType:0 timeType:0 set:false omitEmpty:false} int @2" | asn1: structure error: tags don't match (2 vs {class:0 tag:1 length:1 isCompound:false}) {optional:false explicit:false application:false private:false defaultValue:<nil> tag:<nil> stringType:0 timeType:0 set:false omitEmpty:false} int @2
	// 3000: structural "tags don't match (2 vs {class:0 tag:16 length:0 isCompound:true}) {optional:false explicit:false application:false private:false defaultValue:<nil> tag:<nil> stringType:0 timeType:0 set:false omitEmpty:false} int @2" | asn1: structure error: tags don't match (2 vs {class:0 tag:16 length:0 isCompound:true}) {optional:false explicit:false application:false private:false defaultValue:<nil> tag:<nil> stringType:0 timeType:0 set:false omitEmpty:false} int @2
	// 02810100: structural "non-minimal length" | asn1: structure error: non-minimal length
	// 1f0001: syntax "non-minimal tag" | asn1: syntax error: non-minimal tag
	// 020100: <nil> 0
	// 0c03e282ac: "€" <nil>
	// 1e0400480069: "Hi" <nil>
	// 14026162: "ab" <nil>
	// 1603616263: "abc" <nil>
	// 1203313233: "123" <nil>
	// 130161: "a" <nil>
	// 2023-05-06T07:08:09Z <nil>
	// 2023-05-06T07:08:09Z <nil>
	// 1999-12-31T23:59:00Z <nil>
	// asn1: syntax error: invalid padding bits in BIT STRING
	// 2 <nil>
}
