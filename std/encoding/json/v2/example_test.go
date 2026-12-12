package json_test

import (
	"bytes"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
)

var _ = bytes.MinRead
var _ = jsonv1.Valid
var _ = jsontext.KindNull
var _ = errors.New
var _ = strings.NewReader

type Item struct {
	Name     string            `json:"name"`
	Count    int               `json:"count,omitzero"`
	Price    float64           `json:"price,string"`
	Tags     []string          `json:"tags,omitempty"`
	Attrs    map[string]string `json:"attrs"`
	Note     *string           `json:"note"`
	FullName string            `json:"full_name"`
}

func ExampleMarshal() {
	it := Item{Name: "pen", Price: 1.5, Attrs: map[string]string{"z": "1", "a": "<2>"}}
	b, err := json.Marshal(&it, json.Deterministic(true))
	fmt.Println(string(b), err)
	b, err = json.Marshal(&it, json.Deterministic(true), json.StringifyNumbers(true), jsontext.EscapeForHTML(true))
	fmt.Println(string(b), err)
	it.Count = 3
	it.Tags = []string{"x"}
	b, err = json.Marshal(&it, json.Deterministic(true), jsontext.Multiline(true), jsontext.WithIndent("  "))
	fmt.Println(string(b), err)
	b, err = json.Marshal(&it, json.Deterministic(true), json.OmitZeroStructFields(true), jsontext.SpaceAfterComma(true))
	fmt.Println(string(b), err)
	// Output:
	// {"name":"pen","price":"1.5","attrs":{"a":"<2>","z":"1"},"note":null,"full_name":""} <nil>
	// {"name":"pen","price":"1.5","attrs":{"a":"\u003c2\u003e","z":"1"},"note":null,"full_name":""} <nil>
	// {
	//   "name": "pen",
	//   "count": 3,
	//   "price": "1.5",
	//   "tags": [
	//     "x"
	//   ],
	//   "attrs": {
	//     "a": "<2>",
	//     "z": "1"
	//   },
	//   "note": null,
	//   "full_name": ""
	// } <nil>
	// {"name":"pen", "count":3, "price":"1.5", "tags":["x"], "attrs":{"a":"<2>", "z":"1"}} <nil>
}

func ExampleUnmarshal() {
	var it Item
	err := json.Unmarshal([]byte(`{"name":"ink","NAME":"x","price":"2.25","note":"hi","full_name":"Ink Pot"}`), &it)
	fmt.Println(err, it.Name, it.Price, *it.Note, it.FullName)
	var it2 Item
	err = json.Unmarshal([]byte(`{"NAME":"case","FullName":"F"}`), &it2, json.MatchCaseInsensitiveNames(true))
	fmt.Println(err, it2.Name, it2.FullName)
	var it3 Item
	err = json.Unmarshal([]byte(`{"name":"a","bogus":1}`), &it3, json.RejectUnknownMembers(true))
	var se *json.SemanticError
	ok := errors.As(err, &se)
	fmt.Println(se != nil && se.Err == json.ErrUnknownName, ok)
	fmt.Println(se.JSONPointer, se.JSONKind.String(), se.ByteOffset, se.Unwrap() == json.ErrUnknownName)
	var n int
	err = json.Unmarshal([]byte(`"12"`), &n)
	errors.As(err, &se)
	fmt.Println(se.JSONKind.String(), string(se.JSONValue), se.Err, se.GoType)
	fmt.Println(len(se.Error()) > 0)
	err = json.Unmarshal([]byte(`"12"`), &n, json.StringifyNumbers(true))
	fmt.Println(n, err)
	err = json.Unmarshal([]byte(`{"a":1,"a":2}`), &it3)
	var sy *jsontext.SyntacticError
	fmt.Println(errors.As(err, &sy), sy)
	// Output:
	// <nil> ink 2.25 hi Ink Pot
	// <nil> case F
	// true true
	// /bogus string 12 true
	// string  <nil> int
	// true
	// 12 <nil>
	// true jsontext: duplicate object member name "a"
}

func ExampleMarshalWrite() {
	var buf bytes.Buffer
	m := map[string]int{"b": 2, "a": 1}
	err := json.MarshalWrite(&buf, &m, json.Deterministic(true))
	fmt.Println(buf.String(), err)

	buf.Reset()
	enc := jsontext.NewEncoder(&buf)
	enc.WriteToken(jsontext.BeginArray)
	for i := 1; i <= 3; i++ {
		v := []int{i, i * i}
		json.MarshalEncode(enc, &v)
	}
	enc.WriteToken(jsontext.EndArray)
	fmt.Print(buf.String())
	// Output:
	// {"a":1,"b":2} <nil>
	// [[1,1],[2,4],[3,9]]
}

func ExampleUnmarshalRead() {
	var m map[string][]int
	err := json.UnmarshalRead(strings.NewReader(`{"x": [1, 2], "y": []}`), &m)
	fmt.Println(m["x"], len(m["y"]), err)

	dec := jsontext.NewDecoder(strings.NewReader(`{"name":"a"} {"name":"b"} {"name":"c"}`))
	for {
		var it Item
		if err := json.UnmarshalDecode(dec, &it); err != nil {
			fmt.Println(err)
			break
		}
		fmt.Println(it.Name)
	}
	// Output:
	// [1 2] 0 <nil>
	// a
	// b
	// c
	// EOF
}

func ExampleGetOption() {
	opts := json.JoinOptions(json.Deterministic(true), jsontext.WithIndent("\t"), json.StringifyNumbers(false))
	v, ok := json.GetOption(opts, json.Deterministic)
	fmt.Println(v, ok)
	v, ok = json.GetOption(opts, json.StringifyNumbers)
	fmt.Println(v, ok)
	v, ok = json.GetOption(opts, json.RejectUnknownMembers)
	fmt.Println(v, ok)
	s, ok := json.GetOption(opts, jsontext.WithIndent)
	fmt.Printf("%q %v\n", s, ok)
	v, ok = json.GetOption(json.DefaultOptionsV2(), jsonv1.FormatByteArrayAsArray)
	fmt.Println(v, ok)
	v, ok = json.GetOption(jsonv1.DefaultOptionsV1(), jsonv1.FormatByteArrayAsArray)
	fmt.Println(v, ok)
	v, ok = json.GetOption(json.JoinOptions(json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(false)), json.FormatNilSliceAsNull)
	fmt.Println(v, ok)
	v, ok = json.GetOption(json.FormatNilMapAsNull(false), json.FormatNilMapAsNull)
	fmt.Println(v, ok)
	// Output:
	// true true
	// false true
	// false false
	// "\t" true
	// false true
	// true true
	// true true
	// false true
}

func ExampleMarshalerTo() {
	var mt json.MarshalerTo = jsonv1.Number("12")
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	fmt.Println(mt.MarshalJSONTo(enc), strings.TrimSpace(buf.String()))
	var n jsonv1.Number
	var uf json.UnmarshalerFrom = &n
	dec := jsontext.NewDecoder(strings.NewReader(`3.5`))
	fmt.Println(uf.UnmarshalJSONFrom(dec), n)
	var m json.Marshaler = jsonv1.RawMessage(`[true]`)
	b, err := m.MarshalJSON()
	fmt.Println(string(b), err)
	var r jsonv1.RawMessage
	var u json.Unmarshaler = &r
	fmt.Println(u.UnmarshalJSON([]byte(`{}`)), string(r))
	// Output:
	// <nil> 12
	// <nil> 3.5
	// [true] <nil>
	// <nil> {}
}
