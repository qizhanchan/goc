package multipart_test

import (
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
)

var _ = io.EOF
var _ = mime.ParseMediaType
var _ = textproto.MIMEHeader{}

func dumpParts(body, boundary string, raw bool) {
	mr := multipart.NewReader(strings.NewReader(body), boundary)
	for {
		var p *multipart.Part
		var err error
		if raw {
			p, err = mr.NextRawPart()
		} else {
			p, err = mr.NextPart()
		}
		if err != nil {
			fmt.Println("end:", err)
			return
		}
		slurp, err := io.ReadAll(p)
		fmt.Printf("part %q %q %q %q %q %v\n", p.Header.Get("Foo"), p.FormName(), p.FileName(), p.Header.Get("Content-Transfer-Encoding"), slurp, err)
	}
}

func ExampleNewReader() {
	mediaType, params, err := mime.ParseMediaType("multipart/mixed; boundary=foo")
	fmt.Println(mediaType, err)
	mr := multipart.NewReader(strings.NewReader(
		"--foo\r\nFoo: one\r\n\r\nA section\r\n"+
			"--foo\r\nFoo: two\r\n\r\nAnd another\r\n"+
			"--foo--\r\n"), params["boundary"])
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println(err)
			break
		}
		slurp, err := io.ReadAll(p)
		fmt.Printf("Part %q: %q %v\n", p.Header.Get("Foo"), slurp, err)
	}
	dumpParts("preamble\r\n--b\r\nContent-Disposition: form-data; name=\"f\"; filename=\"dir/a.txt\"\r\n\r\nfile body\r\n--b\r\nContent-Disposition: attachment; name=x\r\n\r\n\r\n--b--", "b", false)
	dumpParts("--b\nFoo: lf\n\nline one\nline two\n--b\nFoo: second\n\nx\n--b--\n", "b", false)
	dumpParts("--b\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\ncaf=C3=A9 soft=\r\nbreak\r\n--b--\r\n", "b", false)
	dumpParts("--b\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\ncaf=C3=A9\r\n--b--\r\n", "b", true)
	dumpParts("--b\r\nFoo: x\r\n\r\nunterminated", "b", false)
	dumpParts("--b\r\nFoo: x\r\n\r\n--bogus not a boundary\r\n--b--\r\n", "b", false)
	dumpParts("--b\r\n\r\nskip me\r\n--b\r\nFoo: kept\r\n\r\nkept\r\n--b--\r\n", "b", false)
	dumpParts("--b\r\nFoo: x\r\n\r\nbody\r\n--b--junk\r\n", "b", false)
	dumpParts("no boundary here", "b", false)
	dumpParts("--\r\n", "", false)
	// Output:
	// multipart/mixed <nil>
	// Part "one": "A section" <nil>
	// Part "two": "And another" <nil>
	// part "" "f" "a.txt" "" "file body" <nil>
	// part "" "" "" "" "" <nil>
	// end: EOF
	// part "lf" "" "" "" "line one\nline two" <nil>
	// part "second" "" "" "" "x" <nil>
	// end: EOF
	// part "" "" "" "" "café softbreak" <nil>
	// end: EOF
	// part "" "" "" "quoted-printable" "caf=C3=A9" <nil>
	// end: EOF
	// part "x" "" "" "" "unterminated" unexpected EOF
	// end: multipart: NextPart: EOF
	// part "x" "" "" "" "--bogus not a boundary" <nil>
	// end: EOF
	// part "" "" "" "" "skip me" <nil>
	// part "kept" "" "" "" "kept" <nil>
	// end: EOF
	// part "x" "" "" "" "body" <nil>
	// end: multipart: expecting a new Part; got line "--b--junk\r\n"
	// end: multipart: NextPart: EOF
	// end: multipart: boundary is empty
}

func ExamplePart_Close() {
	body := "--zz\r\nFoo: 1\r\n\r\nunread data\r\n--zz\r\nFoo: 2\r\n\r\nsecond\r\n--zz--\r\n"
	mr := multipart.NewReader(strings.NewReader(body), "zz")
	p, err := mr.NextPart()
	fmt.Println(p.Header.Get("Foo"), err)
	buf := make([]byte, 3)
	n, err := p.Read(buf)
	fmt.Printf("%q %v\n", buf[:n], err)
	fmt.Println(p.Close())
	p, err = mr.NextPart()
	b, _ := io.ReadAll(p)
	fmt.Printf("%s %q %v\n", p.Header.Get("Foo"), b, err)
	p, err = mr.NextPart()
	fmt.Println(p == nil, err)
	// Output:
	// 1 <nil>
	// "unr" <nil>
	// <nil>
	// 2 "second" <nil>
	// true EOF
}

func ExampleNewWriter() {
	var sb strings.Builder
	w := multipart.NewWriter(&sb)
	fmt.Println(len(w.Boundary()))
	fmt.Println(w.SetBoundary(""), w.SetBoundary("bad\x01"), w.SetBoundary("trailing "), w.SetBoundary(strings.Repeat("x", 71)))
	fmt.Println(w.SetBoundary("my boundary:1"))
	fmt.Println(w.Boundary(), w.FormDataContentType())
	fmt.Println(w.WriteField("name", "gopher"))
	fw, err := w.CreateFormFile("upload", "dir/hello \"q\".txt")
	fmt.Println(err)
	fw.Write([]byte("hello\r\nworld"))
	h := make(textproto.MIMEHeader)
	h.Set("Content-Type", "text/plain")
	h.Set("X-Custom", "1")
	pw, err := w.CreatePart(h)
	pw.Write([]byte("custom"))
	fmt.Println(err)
	ff, err := w.CreateFormField("line\nbreak")
	ff.Write([]byte("v"))
	fmt.Println(err, w.SetBoundary("late"))
	fmt.Println(w.Close())
	fmt.Printf("%q\n", sb.String())
	fmt.Println(multipart.FileContentDisposition("a\"b", "c\\d"))

	var sb2 strings.Builder
	w2 := multipart.NewWriter(&sb2)
	w2.SetBoundary("simple")
	fmt.Println(w2.FormDataContentType())
	w2.Close()
	fmt.Printf("%q\n", sb2.String())
	// Output:
	// 60
	// mime: invalid boundary length mime: invalid boundary character mime: invalid boundary character mime: invalid boundary length
	// <nil>
	// my boundary:1 multipart/form-data; boundary="my boundary:1"
	// <nil>
	// <nil>
	// <nil>
	// <nil> mime: SetBoundary called after write
	// <nil>
	// "--my boundary:1\r\nContent-Disposition: form-data; name=\"name\"\r\n\r\ngopher\r\n--my boundary:1\r\nContent-Disposition: form-data; name=\"upload\"; filename=\"dir/hello \\\"q\\\".txt\"\r\nContent-Type: application/octet-stream\r\n\r\nhello\r\nworld\r\n--my boundary:1\r\nContent-Type: text/plain\r\nX-Custom: 1\r\n\r\ncustom\r\n--my boundary:1\r\nContent-Disposition: form-data; name=\"line%0Abreak\"\r\n\r\nv\r\n--my boundary:1--\r\n"
	// form-data; name="a\"b"; filename="c\\d"
	// multipart/form-data; boundary=simple
	// "\r\n--simple--\r\n"
}

func ExampleReader_ReadForm() {
	body := "--B\r\n" +
		"Content-Disposition: form-data; name=\"a\"\r\n\r\nvalue1\r\n--B\r\n" +
		"Content-Disposition: form-data; name=\"a\"\r\n\r\nvalue2\r\n--B\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"/tmp/x/data.bin\"\r\nContent-Type: application/octet-stream\r\n\r\n0123456789\r\n--B\r\n" +
		"Content-Disposition: form-data; name=\"big\"; filename=\"big.txt\"\r\n\r\n" + strings.Repeat("z", 50) + "\r\n--B\r\n" +
		"Content-Disposition: attachment\r\n\r\nignored\r\n--B--\r\n"
	mr := multipart.NewReader(strings.NewReader(body), "B")
	form, err := mr.ReadForm(20)
	fmt.Println(err, form.Value["a"], len(form.File))
	for _, name := range []string{"file", "big"} {
		for _, fh := range form.File[name] {
			fmt.Printf("%s %s %d %q\n", name, fh.Filename, fh.Size, fh.Header.Get("Content-Type"))
			f, err := fh.Open()
			fmt.Println(err)
			var file multipart.File = f
			buf := make([]byte, 4)
			n, err := file.ReadAt(buf, 2)
			fmt.Printf("%q %v\n", buf[:n], err)
			off, err := file.Seek(-3, io.SeekEnd)
			fmt.Println(off, err)
			rest, err := io.ReadAll(file)
			fmt.Printf("%q %v\n", rest, err)
			n, err = file.Read(buf)
			fmt.Println(n, err, file.Close())
		}
	}
	fmt.Println(form.RemoveAll())

	big := "--B\r\nContent-Disposition: form-data; name=\"v\"\r\n\r\n" + strings.Repeat("x", 11<<20) + "\r\n--B--\r\n"
	_, err = multipart.NewReader(strings.NewReader(big), "B").ReadForm(0)
	fmt.Println(err, err == multipart.ErrMessageTooLarge)
	_, err = multipart.NewReader(strings.NewReader("--B\r\nbad header\r\n\r\n"), "B").ReadForm(100)
	fmt.Println(err)
	// Output:
	// <nil> [value1 value2] 2
	// file data.bin 10 "application/octet-stream"
	// <nil>
	// "2345" <nil>
	// 7 <nil>
	// "789" <nil>
	// 0 EOF <nil>
	// big big.txt 50 ""
	// <nil>
	// "zzzz" <nil>
	// 47 <nil>
	// "zzz" <nil>
	// 0 EOF <nil>
	// <nil>
	// multipart: message too large true
	// malformed MIME header: missing colon: "bad header"
}

func ExampleForm() {
	var mr *multipart.Reader = multipart.NewReader(strings.NewReader("--B\r\nContent-Disposition: form-data; name=\"k\"; filename=\"f\"\r\n\r\nv\r\n--B--\r\n"), "B")
	var form *multipart.Form
	form, _ = mr.ReadForm(100)
	var fh multipart.FileHeader = *form.File["k"][0]
	fmt.Println(fh.Filename, fh.Size)
	var sb strings.Builder
	var w *multipart.Writer = multipart.NewWriter(&sb)
	w.SetBoundary("x")
	w.Close()
	fmt.Printf("%q\n", sb.String())
	// Output:
	// f 1
	// "\r\n--x--\r\n"
}
