package xml_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
)

var _ = bytes.MinRead
var _ = errors.New
var _ = io.EOF
var _ = os.Stdout
var _ = reflect.TypeFor[int]
var _ = strconv.Itoa
var _ = strings.NewReader

type Person struct {
	XMLName   xml.Name `xml:"person"`
	Id        int      `xml:"id,attr"`
	FirstName string   `xml:"name>first"`
	LastName  string   `xml:"name>last"`
	Age       int      `xml:"age"`
	Height    float32  `xml:"height,omitempty"`
	Married   bool
	City      string `xml:"address>city"`
	State     string `xml:"address>state"`
	Comment   string `xml:",comment"`
}

type Email struct {
	Where string `xml:"where,attr"`
	Addr  string
}

type Result struct {
	XMLName xml.Name `xml:"Person"`
	Name    string   `xml:"FullName"`
	Phone   string
	Email   []Email
	Groups  []string `xml:"Group>Value"`
	City    string   `xml:"Address>City"`
	State   string   `xml:"Address>State"`
}

type Note struct {
	XMLName xml.Name `xml:"note"`
	Lang    string   `xml:"lang,attr,omitempty"`
	Body    string   `xml:",chardata"`
	Raw     string   `xml:",innerxml"`
}

type Doc struct {
	XMLName xml.Name `xml:"doc"`
	Title   string   `xml:"title"`
	Code    string   `xml:",cdata"`
	Tags    []string `xml:"tag"`
	Nick    *string  `xml:"nick"`
	Count   uint8    `xml:"count,attr"`
	Ratio   float64  `xml:"ratio"`
	Skip    string   `xml:"-"`
	Data    []byte   `xml:"data"`
}

func tokenString(t xml.Token) string {
	switch v := t.(type) {
	case xml.StartElement:
		s := "start " + v.Name.Space + ":" + v.Name.Local
		for _, a := range v.Attr {
			s += fmt.Sprintf(" %s:%s=%q", a.Name.Space, a.Name.Local, a.Value)
		}
		return s
	case xml.EndElement:
		return "end " + v.Name.Space + ":" + v.Name.Local
	case xml.CharData:
		return fmt.Sprintf("chardata %q", string(v))
	case xml.Comment:
		return fmt.Sprintf("comment %q", string(v))
	case xml.ProcInst:
		return fmt.Sprintf("procinst %s %q", v.Target, string(v.Inst))
	case xml.Directive:
		return fmt.Sprintf("directive %q", string(v))
	}
	return "?"
}

func ExampleMarshalIndent() {
	v := &Person{Id: 13, FirstName: "John", LastName: "Doe", Age: 42}
	v.Comment = " Need more details. "
	v.City = "Hanga Roa"
	v.State = "Easter Island"

	output, err := xml.MarshalIndent(v, "  ", "    ")
	if err != nil {
		fmt.Printf("error: %v\n", err)
	}

	os.Stdout.Write(output)
	fmt.Println()
	// Output:
	// <person id="13">
	//       <name>
	//           <first>John</first>
	//           <last>Doe</last>
	//       </name>
	//       <age>42</age>
	//       <Married>false</Married>
	//       <address>
	//           <city>Hanga Roa</city>
	//           <state>Easter Island</state>
	//       </address>
	//       <!-- Need more details. -->
	//   </person>
}

func ExampleEncoder() {
	v := &Person{Id: 13, FirstName: "John", LastName: "Doe", Age: 42, Height: 1.75, Married: true}
	v.Comment = " Need more details. "
	v.City = "Hanga Roa"
	v.State = "Easter Island"

	enc := xml.NewEncoder(os.Stdout)
	enc.Indent("  ", "    ")
	if err := enc.Encode(v); err != nil {
		fmt.Printf("error: %v\n", err)
	}
	fmt.Println()
	// Output:
	// <person id="13">
	//       <name>
	//           <first>John</first>
	//           <last>Doe</last>
	//       </name>
	//       <age>42</age>
	//       <height>1.75</height>
	//       <Married>true</Married>
	//       <address>
	//           <city>Hanga Roa</city>
	//           <state>Easter Island</state>
	//       </address>
	//       <!-- Need more details. -->
	//   </person>
}

func ExampleUnmarshal() {
	v := Result{Name: "none", Phone: "none"}

	data := `
		<Person>
			<FullName>Grace R. Emlin</FullName>
			<Company>Example Inc.</Company>
			<Email where="home">
				<Addr>gre@example.com</Addr>
			</Email>
			<Email where='work'>
				<Addr>gre@work.com</Addr>
			</Email>
			<Group>
				<Value>Friends</Value>
				<Value>Squash</Value>
			</Group>
			<Address>
				<City>Hanga Roa</City>
				<State>Easter Island</State>
			</Address>
		</Person>
	`
	err := xml.Unmarshal([]byte(data), &v)
	if err != nil {
		fmt.Printf("error: %v", err)
		return
	}
	fmt.Printf("XMLName: %q\n", v.XMLName.Local)
	fmt.Printf("Name: %q\n", v.Name)
	fmt.Printf("Phone: %q\n", v.Phone)
	for _, e := range v.Email {
		fmt.Printf("Email: %q %q\n", e.Where, e.Addr)
	}
	fmt.Printf("Groups: %v\n", v.Groups)
	fmt.Printf("Address: %q %q\n", v.City, v.State)
	// Output:
	// XMLName: "Person"
	// Name: "Grace R. Emlin"
	// Phone: "none"
	// Email: "home" "gre@example.com"
	// Email: "work" "gre@work.com"
	// Groups: [Friends Squash]
	// Address: "Hanga Roa" "Easter Island"
}

func ExampleDecoder() {
	in := `<?xml version="1.0"?>
<!DOCTYPE note [<!ENTITY who "World"><!-- c -->]>
<root xmlns="urn:a" xmlns:b="urn:b" b:k='v&amp;w'><!-- hi --><b:x>1 &lt; 2 &#65;&#x42; &who;</b:x><![CDATA[<raw>]]><e/></root>`
	d := xml.NewDecoder(strings.NewReader(in))
	d.Entity = map[string]string{"who": "World"}
	for {
		tok, err := d.Token()
		if err != nil {
			fmt.Println(err)
			break
		}
		line, col := d.InputPos()
		fmt.Printf("%s @%d %d:%d\n", tokenString(xml.CopyToken(tok)), d.InputOffset(), line, col)
	}
	d2 := xml.NewDecoder(strings.NewReader(`<a x:y="1"><b>t</b></a>`))
	for {
		tok, err := d2.RawToken()
		if err != nil {
			fmt.Println(err)
			break
		}
		fmt.Println(tokenString(tok))
	}
	// Output:
	// procinst xml "version=\"1.0\"" @21 1:22
	// chardata "\n" @22 2:1
	// directive "DOCTYPE note [<!ENTITY who \"World\"> ]" @71 2:50
	// chardata "\n" @72 3:1
	// start urn:a:root :xmlns="urn:a" xmlns:b="urn:b" urn:b:k="v&w" @122 3:51
	// comment " hi " @133 3:62
	// start urn:b:x @138 3:67
	// chardata "1 < 2 AB World" @164 3:93
	// end urn:b:x @170 3:99
	// chardata "<raw>" @187 3:116
	// start urn:a:e @191 3:120
	// end urn:a:e @191 3:120
	// end urn:a:root @198 3:127
	// EOF
	// start :a x:y="1"
	// start :b
	// chardata "t"
	// end :b
	// end :a
	// EOF
}

func ExampleDecoder_errors() {
	for _, in := range []string{`<a>`, `<a></b>`, `<a b=c/>`, `<a>&bogus;</a>`, `</a>`, `<a><!-x--></a>`, "<a>\x01</a>", `<?xml version="2.0"?><a/>`} {
		d := xml.NewDecoder(strings.NewReader(in))
		var err error
		for err == nil {
			_, err = d.Token()
		}
		var se *xml.SyntaxError
		if errors.As(err, &se) {
			fmt.Printf("%q: %v | %q %d\n", in, err, se.Msg, se.Line)
		} else {
			fmt.Printf("%q: %v\n", in, err)
		}
	}
	d := xml.NewDecoder(strings.NewReader(`<p><br><i>x</i></p>`))
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	for {
		tok, err := d.Token()
		if err != nil {
			fmt.Println(err)
			break
		}
		fmt.Println(tokenString(tok))
	}
	fmt.Println(len(xml.HTMLEntity), xml.HTMLEntity["eacute"])
	// Output:
	// "<a>": XML syntax error on line 1: unexpected EOF | "unexpected EOF" 1
	// "<a></b>": XML syntax error on line 1: element <a> closed by </b> | "element <a> closed by </b>" 1
	// "<a b=c/>": XML syntax error on line 1: unquoted or missing attribute value in element | "unquoted or missing attribute value in element" 1
	// "<a>&bogus;</a>": XML syntax error on line 1: invalid character entity &bogus; | "invalid character entity &bogus;" 1
	// "</a>": XML syntax error on line 1: unexpected end element </a> | "unexpected end element </a>" 1
	// "<a><!-x--></a>": XML syntax error on line 1: invalid sequence <!- not part of <!-- | "invalid sequence <!- not part of <!--" 1
	// "<a>\x01</a>": XML syntax error on line 1: illegal character code U+0001 | "illegal character code U+0001" 1
	// "<?xml version=\"2.0\"?><a/>": xml: unsupported version "2.0"; only version 1.0 is supported
	// start :p
	// start :br
	// end :br
	// start :i
	// chardata "x"
	// end :i
	// end :p
	// EOF
	// 252 é
}

func ExampleEncoder_EncodeToken() {
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	start := xml.StartElement{Name: xml.Name{Local: "item"}, Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: "7"}, {Name: xml.Name{Space: "urn:x", Local: "k"}, Value: "a<b"}}}
	toks := []xml.Token{
		xml.ProcInst{Target: "xml", Inst: []byte(`version="1.0"`)},
		start,
		xml.Comment(" c "),
		xml.CharData("x & y"),
		xml.Directive("DOCTYPE x"),
		start.End(),
	}
	for _, t := range toks {
		if err := enc.EncodeToken(t); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: "item"}}))
	fmt.Println(enc.EncodeToken(xml.Comment("a-->b")))
	fmt.Println(enc.EncodeToken(xml.ProcInst{Target: "xml"}))
	fmt.Println(enc.EncodeToken(xml.Directive("<")))
	enc.Flush()
	fmt.Println(buf.String())
	enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: "open"}})
	fmt.Println(enc.Close())
	sc := start.Copy()
	fmt.Println(sc.Name.Local, len(sc.Attr), string(xml.CharData("q").Copy()), string(xml.Comment("c").Copy()), string(xml.Directive("d").Copy()), xml.ProcInst{Target: "t", Inst: []byte("i")}.Copy().Target)
	// Output:
	// xml: end tag </item> without start tag
	// xml: EncodeToken of Comment containing --> marker
	// xml: EncodeToken of ProcInst xml target only valid for xml declaration, first token encoded
	// xml: EncodeToken of Directive containing wrong < or > markers
	// <?xml version="1.0"?><item id="7" xmlns:_="urn:x" _:k="a&lt;b"><!-- c -->x &amp; y<!DOCTYPE x></item>
	// unclosed tag <open>
	// item 2 q c d t
}

func ExampleMarshal() {
	nick := "Gopher"
	d := Doc{Title: "a < b", Code: "x]]>y", Tags: []string{"go", "xml"}, Nick: &nick, Count: 3, Ratio: 0.5, Skip: "no", Data: []byte("raw")}
	b, err := xml.Marshal(&d)
	fmt.Println(string(b), err)
	var back Doc
	err = xml.Unmarshal(b, &back)
	fmt.Println(err, back.Title, back.Code, back.Tags, *back.Nick, back.Count, back.Ratio, back.Skip == "", string(back.Data))

	n := Note{Lang: "en", Body: "hello"}
	b, err = xml.Marshal(&n)
	fmt.Println(string(b), err)
	var n2 Note
	err = xml.Unmarshal([]byte(`<note lang="fr">bonjour <b>tout</b> le monde</note>`), &n2)
	fmt.Printf("%v %q %q %q\n", err, n2.Lang, n2.Body, n2.Raw)
	err = xml.Unmarshal([]byte(`<other/>`), &n2)
	fmt.Println(err)
	var count int
	err = xml.Unmarshal([]byte(`<n> x </n>`), &count)
	fmt.Println(err, count)
	fmt.Print(xml.Header)

	var buf bytes.Buffer
	xml.EscapeText(&buf, []byte("<a href=\"x\">'&'\n</a>"))
	xml.Escape(&buf, []byte("\t\r"))
	fmt.Println(buf.String())
	enc := xml.NewEncoder(&buf)
	buf.Reset()
	err = enc.EncodeElement(&count, xml.StartElement{Name: xml.Name{Local: "num"}})
	fmt.Println(buf.String(), err)
	fmt.Println((&xml.UnsupportedTypeError{Type: reflect.TypeFor[complex64]()}).Error(), xml.UnmarshalError("bad").Error())
	fmt.Println((&xml.TagPathError{Struct: reflect.TypeFor[int](), Field1: "A", Tag1: "x>y", Field2: "B", Tag2: "x"}).Error())
	// Output:
	// <doc count="3"><title>a &lt; b</title><![CDATA[x]]]]><![CDATA[>y]]><tag>go</tag><tag>xml</tag><nick>Gopher</nick><ratio>0.5</ratio><data>raw</data></doc> <nil>
	// <nil> a < b x]]>y [go xml] Gopher 3 0.5 true raw
	// <note lang="en">hello</note> <nil>
	// <nil> "fr" "bonjour  le monde" "bonjour <b>tout</b> le monde"
	// expected element type <note> but have <other>
	// strconv.ParseInt: parsing "x": invalid syntax 0
	// <?xml version="1.0" encoding="UTF-8"?>
	// &lt;a href=&#34;x&#34;&gt;&#39;&amp;&#39;&#xA;&lt;/a&gt;&#x9;&#xD;
	// <num>0</num> <nil>
	// xml: unsupported type: complex64 bad
	// int field "A" with tag "x>y" conflicts with field "B" with tag "x"
}

func ExampleDecoder_DecodeElement() {
	d := xml.NewDecoder(strings.NewReader(`<list><e where="w"><Addr>a1</Addr></e><e><Addr>a2</Addr></e><skip><x/></skip></list>`))
	for {
		tok, err := d.Token()
		if err != nil {
			fmt.Println(err)
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "e":
				var e Email
				err := d.DecodeElement(&e, &se)
				fmt.Println("email", e.Where, e.Addr, err)
			case "skip":
				fmt.Println("skip", d.Skip())
			}
		}
	}
	d2 := xml.NewDecoder(strings.NewReader(`<Email where="x"><Addr>z</Addr></Email>`))
	var e Email
	err := d2.Decode(&e)
	fmt.Println(err, e.Where, e.Addr)
	// Output:
	// email w a1 <nil>
	// email  a2 <nil>
	// skip <nil>
	// EOF
	// <nil> x z
}

type sliceTokens struct {
	toks []xml.Token
	i    int
}

func (s *sliceTokens) Token() (xml.Token, error) {
	if s.i >= len(s.toks) {
		return nil, io.EOF
	}
	t := xml.CopyToken(s.toks[s.i])
	s.i++
	return t, nil
}

type Celsius float64

func (c Celsius) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	s := strconv.FormatFloat(float64(c), 'f', 1, 64) + "C"
	return e.EncodeElement(&s, start)
}

func (c *Celsius) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var s string
	if err := d.DecodeElement(&s, &start); err != nil {
		return err
	}
	f, _ := strconv.ParseFloat(strings.TrimSuffix(s, "C"), 64)
	*c = Celsius(f)
	return nil
}

func (c Celsius) MarshalXMLAttr(name xml.Name) (xml.Attr, error) {
	return xml.Attr{Name: name, Value: strconv.FormatFloat(float64(c), 'f', 0, 64)}, nil
}

func (c *Celsius) UnmarshalXMLAttr(attr xml.Attr) error {
	f, _ := strconv.ParseFloat(attr.Value, 64)
	*c = Celsius(f)
	return nil
}

func newTokenDecoder(tr xml.TokenReader) *xml.Decoder { return xml.NewTokenDecoder(tr) }

func encodeTo(enc *xml.Encoder, v *Celsius) error {
	var m xml.Marshaler = *v
	return m.MarshalXML(enc, xml.StartElement{Name: xml.Name{Local: "temp"}})
}

func ExampleNewTokenDecoder() {
	st := &sliceTokens{toks: []xml.Token{xml.StartElement{Name: xml.Name{Local: "Email"}, Attr: []xml.Attr{{Name: xml.Name{Local: "where"}, Value: "tok"}}}, xml.StartElement{Name: xml.Name{Local: "Addr"}}, xml.CharData("t@x"), xml.EndElement{Name: xml.Name{Local: "Addr"}}, xml.EndElement{Name: xml.Name{Local: "Email"}}}}
	d := newTokenDecoder(st)
	var e Email
	err := d.Decode(&e)
	fmt.Println(err, e.Where, e.Addr)

	d2 := xml.NewDecoder(strings.NewReader(`<?xml version="1.0" encoding="latin1"?><a>x</a>`))
	_, err = d2.Token()
	fmt.Println(err)
	d3 := xml.NewDecoder(strings.NewReader(`<?xml version="1.0" encoding="latin1"?><a>x</a>`))
	d3.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) { return input, nil }
	d3.DefaultSpace = "urn:default"
	for {
		tok, err := d3.Token()
		if err != nil {
			fmt.Println(err)
			break
		}
		fmt.Println(tokenString(tok))
	}

	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	c := Celsius(21.5)
	fmt.Println(encodeTo(enc, &c))
	enc.Flush()
	fmt.Println(buf.String())
	var ma xml.MarshalerAttr = c
	a, err := ma.MarshalXMLAttr(xml.Name{Local: "t"})
	fmt.Println(a.Name.Local, a.Value, err)
	var back Celsius
	var ua xml.UnmarshalerAttr = &back
	fmt.Println(ua.UnmarshalXMLAttr(xml.Attr{Value: "30"}), back)
	var u xml.Unmarshaler = &back
	d4 := xml.NewDecoder(strings.NewReader(`<temp>12.5C</temp>`))
	tok, _ := d4.Token()
	se := tok.(xml.StartElement)
	fmt.Println(u.UnmarshalXML(d4, se), back)

	tpe := &xml.TagPathError{Struct: reflect.TypeFor[int](), Field1: "A", Tag1: "x>y", Field2: "B", Tag2: "x"}
	fmt.Println(tpe.Struct, tpe.Field1, tpe.Tag1, tpe.Field2, tpe.Tag2)
	ute := &xml.UnsupportedTypeError{Type: reflect.TypeFor[complex64]()}
	fmt.Println(ute.Type)
	// Output:
	// <nil> tok t@x
	// xml: encoding "latin1" declared but Decoder.CharsetReader is nil
	// procinst xml "version=\"1.0\" encoding=\"latin1\""
	// start urn:default:a
	// chardata "x"
	// end urn:default:a
	// EOF
	// <nil>
	// <temp>21.5C</temp>
	// t 22 <nil>
	// <nil> 30
	// <nil> 12.5
	// int A x>y B x
	// complex64
}
