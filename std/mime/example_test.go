package mime_test

import (
	"bytes"
	"fmt"
	"io"
	"mime"
)

var _ = bytes.ToUpper
var _ = io.EOF

func ExampleWordEncoder_Encode() {
	fmt.Println(mime.QEncoding.Encode("utf-8", "¡Hola, señor!"))
	fmt.Println(mime.QEncoding.Encode("utf-8", "Hello!"))
	fmt.Println(mime.BEncoding.Encode("UTF-8", "¡Hola, señor!"))
	fmt.Println(mime.QEncoding.Encode("ISO-8859-1", "Caf\xE9"))
	long := "Ünïcödé text that is long enough to need splitting into several encoded words, ok?_="
	fmt.Println(mime.QEncoding.Encode("UTF-8", long))
	fmt.Println(mime.BEncoding.Encode("utf-8", long))
	fmt.Println(mime.BEncoding.Encode("iso-8859-1", long))
	var e mime.WordEncoder = mime.QEncoding
	fmt.Println(e.Encode("utf-8", "tab\tok"), e.Encode("utf-8", "nl\n"))
	// Output:
	// =?utf-8?q?=C2=A1Hola,_se=C3=B1or!?=
	// Hello!
	// =?UTF-8?b?wqFIb2xhLCBzZcOxb3Ih?=
	// =?ISO-8859-1?q?Caf=E9?=
	// =?UTF-8?q?=C3=9Cn=C3=AFc=C3=B6d=C3=A9_text_that_is_long_enough_to_need_sp?= =?UTF-8?q?litting_into_several_encoded_words,_ok=3F=5F=3D?=
	// =?utf-8?b?w5xuw69jw7Zkw6kgdGV4dCB0aGF0IGlzIGxvbmcgZW5vdWdoIHRvIG5lZWQg?= =?utf-8?b?c3BsaXR0aW5nIGludG8gc2V2ZXJhbCBlbmNvZGVkIHdvcmRzLCBvaz9fPQ==?=
	// =?iso-8859-1?b?w5xuw69jw7Zkw6kgdGV4dCB0aGF0IGlzIGxvbmcgZW5vdWdoIHRvIG5lZWQgc3BsaXR0aW5nIGludG8gc2V2ZXJhbCBlbmNvZGVkIHdvcmRzLCBvaz9fPQ==?=
	// tab	ok =?utf-8?q?nl=0A?=
}

func upperCharset(charset string, input io.Reader) (io.Reader, error) {
	switch charset {
	case "x-case":
		content, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		return bytes.NewReader(bytes.ToUpper(content)), nil
	default:
		return nil, fmt.Errorf("unhandled charset %q", charset)
	}
}

func ExampleWordDecoder_Decode() {
	dec := new(mime.WordDecoder)
	header, err := dec.Decode("=?utf-8?q?=C2=A1Hola,_se=C3=B1or!?=")
	fmt.Println(header, err)
	for _, w := range []string{
		"=?x-case?q?hello!?=",
		"=?ISO-8859-1?Q?Caf=E9?=",
		"=?us-ascii?b?" + "SGkg/w==" + "?=",
		"=?UTF-8?B?wqFIb2xhLCBzZcOxb3Ih?=",
		"=?utf-8?q?bad=ZZ?=",
		"=?utf-8?x?abc?=",
		"=?utf-8?q?a=?=",
		"=??q?abc?=",
		"=?utf-8?qq?abc?=",
		"plain",
		"=?utf-8?q?ctl\x01?=",
		"=?utf-8?b?!!!?=",
		"=?koi8-r?q?abc?=",
	} {
		header, err = dec.Decode(w)
		fmt.Printf("%q %v\n", header, err)
	}
	dec.CharsetReader = upperCharset
	header, err = dec.Decode("=?x-case?q?hello!?=")
	fmt.Println(header, err)
	header, err = dec.Decode("=?other?q?hello!?=")
	fmt.Println(header, err)
	// Output:
	// ¡Hola, señor! <nil>
	// "" mime: unhandled charset "x-case"
	// "Café" <nil>
	// "Hi �" <nil>
	// "¡Hola, señor!" <nil>
	// "" mime: invalid hex byte 0x5a
	// "" mime: invalid RFC 2047 encoded-word
	// "" mime: invalid RFC 2047 encoded-word
	// "" mime: invalid RFC 2047 encoded-word
	// "" mime: invalid RFC 2047 encoded-word
	// "" mime: invalid RFC 2047 encoded-word
	// "" mime: invalid RFC 2047 encoded-word
	// "" illegal base64 data at input byte 0
	// "" mime: unhandled charset "koi8-r"
	// HELLO! <nil>
	//  unhandled charset "other"
}

func ExampleWordDecoder_DecodeHeader() {
	dec := new(mime.WordDecoder)
	for _, h := range []string{
		"=?utf-8?q?=C3=89ric?= <eric@example.org>, =?utf-8?q?Ana=C3=AFs?= <anais@example.org>",
		"=?utf-8?q?=C2=A1Hola,?= =?utf-8?q?_se=C3=B1or!?=",
		"no words here",
		"a =?utf-8?q?bad=ZZ?= b =?utf-8?q?ok?=",
		"=?utf-8?q?x?= \r\n =?utf-8?q?y?= z",
		"=?broken",
		"=?utf-8?",
		"=?utf-8?qabc",
		"=?utf-8?q?unterminated",
		"=?unknown?q?x?=",
	} {
		header, err := dec.DecodeHeader(h)
		fmt.Printf("%q %v\n", header, err)
	}
	dec.CharsetReader = upperCharset
	header, err := dec.DecodeHeader("=?x-case?q?hello_?= =?x-case?q?world!?=")
	fmt.Println(header, err)
	// Output:
	// "Éric <eric@example.org>, Anaïs <anais@example.org>" <nil>
	// "¡Hola, señor!" <nil>
	// "no words here" <nil>
	// "a =?utf-8?q?bad=ZZ?= b ok" <nil>
	// "xy z" <nil>
	// "=?broken" <nil>
	// "=?utf-8?" <nil>
	// "=?utf-8?qabc" <nil>
	// "=?utf-8?q?unterminated" <nil>
	// "" mime: unhandled charset "unknown"
	// HELLO WORLD! <nil>
}

func ExampleFormatMediaType() {
	fmt.Println("result:", mime.FormatMediaType("text/html", map[string]string{"charset": "utf-8"}))
	fmt.Println(mime.FormatMediaType("attachment", map[string]string{"filename": "naïve file.txt", "size": "10"}))
	fmt.Println(mime.FormatMediaType("Text/Plain", map[string]string{"A": "with space", "b": `q"uo\te`}))
	fmt.Printf("%q %q %q\n", mime.FormatMediaType("bad type", nil), mime.FormatMediaType("a/b c", nil), mime.FormatMediaType("a/b", map[string]string{"bad key": "v"}))
	// Output:
	// result: text/html; charset=utf-8
	// attachment; filename*=utf-8''na%C3%AFve%20file.txt; size=10
	// text/plain; a="with space"; b="q\"uo\\te"
	// "" "" ""
}

func ExampleParseMediaType() {
	mediatype, params, err := mime.ParseMediaType("text/html; charset=utf-8")
	fmt.Println("type:", mediatype)
	fmt.Println("charset:", params["charset"], err)
	for _, s := range []string{
		`form-data; name="field1"; filename="C:\dev\go\foo.txt"`,
		`attachment; filename*=UTF-8''na%C3%AFve%20file.txt`,
		`message/external-body; access-type=URL; URL*0="ftp://"; URL*1="cs.utk.edu/pub/moore/bulk-mailer/bulk-mailer.tar"`,
		`application/x-stuff; title*0*=us-ascii'en'This%20is%20even%20more%20; title*1*=%2A%2A%2Afun%2A%2A%2A%20; title*2="isn't it!"`,
		` TEXT/Plain ; Format=Flowed ;`,
		`text/plain; charset=utf-8; charset=utf-8`,
		`text/plain; a=1; a=2`,
		`text/plain; ;`,
		`text/plain; bad`,
		`text/plain; a="unterminated`,
		``,
		`text`,
		`text/`,
		`text/plain extra`,
		`text plain`,
		`a/b; x*=bogus'en'v`,
		`a/b; x*=utf-8'en'bad%zz`,
	} {
		mt, p, err := mime.ParseMediaType(s)
		fmt.Printf("%q %d %v", mt, len(p), err)
		for _, k := range []string{"name", "filename", "url", "title", "format", "charset", "a", "x"} {
			if v, ok := p[k]; ok {
				fmt.Printf(" %s=%q", k, v)
			}
		}
		fmt.Println()
	}
	fmt.Println(mime.ErrInvalidMediaParameter)
	// Output:
	// type: text/html
	// charset: utf-8 <nil>
	// "form-data" 2 <nil> name="field1" filename="C:\\dev\\go\\foo.txt"
	// "attachment" 1 <nil> filename="naïve file.txt"
	// "message/external-body" 2 <nil> url="ftp://cs.utk.edu/pub/moore/bulk-mailer/bulk-mailer.tar"
	// "application/x-stuff" 1 <nil> title="This is even more ***fun*** isn't it!"
	// "text/plain" 1 <nil> format="Flowed"
	// "text/plain" 1 <nil> charset="utf-8"
	// "" 0 mime: duplicate parameter name
	// "text/plain" 0 mime: invalid media parameter
	// "text/plain" 0 mime: invalid media parameter
	// "text/plain" 0 mime: invalid media parameter
	// "" 0 mime: no media type
	// "text" 0 <nil>
	// "" 0 mime: expected token after slash
	// "" 0 mime: unexpected content after media subtype
	// "" 0 mime: expected slash after first token
	// "a/b" 0 <nil>
	// "a/b" 0 <nil>
	// mime: invalid media parameter
}

func ExampleTypeByExtension() {
	for _, ext := range []string{".html", ".HTML", ".png", ".json", ".unknownext", ".txt", ".Jpg", ".svg", ".wasm"} {
		fmt.Printf("%s %q\n", ext, mime.TypeByExtension(ext))
	}
	exts, err := mime.ExtensionsByType("image/png")
	fmt.Println(exts, err)
	exts, err = mime.ExtensionsByType("text/html; charset=utf-8")
	fmt.Println(exts, err)
	exts, err = mime.ExtensionsByType("application/x-nothing-like-this")
	fmt.Println(len(exts), err)
	_, err = mime.ExtensionsByType("bad type")
	fmt.Println(err)

	fmt.Println(mime.AddExtensionType("goc", "text/x-goc"))
	fmt.Println(mime.AddExtensionType(".goc", "text/x-goc"))
	fmt.Println(mime.AddExtensionType(".GOCX", "application/x-goc; v=1"))
	fmt.Println(mime.AddExtensionType(".bad", "bad type"))
	fmt.Println(mime.TypeByExtension(".goc"), mime.TypeByExtension(".GOC"), mime.TypeByExtension(".gocx"), mime.TypeByExtension(".GOCX"))
	exts, err = mime.ExtensionsByType("text/x-goc")
	fmt.Println(exts, err)
	exts, err = mime.ExtensionsByType("application/x-goc")
	fmt.Println(exts, err)
	// Output:
	// .html "text/html; charset=utf-8"
	// .HTML "text/html; charset=utf-8"
	// .png "image/png"
	// .json "application/json"
	// .unknownext ""
	// .txt "text/plain; charset=utf-8"
	// .Jpg "image/jpeg"
	// .svg "image/svg+xml"
	// .wasm "application/wasm"
	// [.png] <nil>
	// [.ehtml .htm .html .shtml] <nil>
	// 0 <nil>
	// mime: expected slash after first token
	// mime: extension "goc" missing leading dot
	// <nil>
	// <nil>
	// mime: expected slash after first token
	// text/x-goc; charset=utf-8 text/x-goc; charset=utf-8 application/x-goc; v=1 application/x-goc; v=1
	// [.goc] <nil>
	// [.gocx] <nil>
}
