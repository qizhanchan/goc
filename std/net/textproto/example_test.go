package textproto_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"
)

// Each example runs alone in scripts/example_output.py.
var _ = errors.Is
var _ = strings.NewReader
var _ = bytes.NewReader
var _ = bufio.NewReader
var _ = io.ReadFull
var _ = net.Dial

func ExampleCanonicalMIMEHeaderKey() {
	for _, k := range []string{"accept-encoding", "CONTENT-TYPE", "x-forwarded-for", "Host", "foo bar",
		"user_agent", "a-b-c", "-x", "ÿ-x", "", "content-id", "WWW-AUTHENTICATE"} {
		fmt.Printf("%q -> %q\n", k, textproto.CanonicalMIMEHeaderKey(k))
	}
	fmt.Printf("%q %q\n", textproto.TrimString(" \t a b \r\n"), string(textproto.TrimBytes([]byte("\n x \t"))))
	// Output:
	// "accept-encoding" -> "Accept-Encoding"
	// "CONTENT-TYPE" -> "Content-Type"
	// "x-forwarded-for" -> "X-Forwarded-For"
	// "Host" -> "Host"
	// "foo bar" -> "foo bar"
	// "user_agent" -> "User_agent"
	// "a-b-c" -> "A-B-C"
	// "-x" -> "-X"
	// "ÿ-x" -> "ÿ-x"
	// "" -> ""
	// "content-id" -> "Content-Id"
	// "WWW-AUTHENTICATE" -> "Www-Authenticate"
	// "a b" "x"
}

func ExampleMIMEHeader() {
	h := textproto.MIMEHeader{}
	h.Add("content-type", "text/plain")
	h.Add("X-Custom", "a")
	h.Add("x-custom", "b")
	h.Set("Subject", "hello")
	fmt.Println(h.Get("Content-Type"), h.Get("x-CUSTOM"), h.Get("subject"), h.Get("missing") == "")
	fmt.Println(h.Values("X-Custom"), len(h.Values("nope")), len(h))
	h.Set("x-custom", "c")
	fmt.Println(h.Values("X-Custom"))
	h.Del("X-CUSTOM")
	fmt.Println(h.Values("X-Custom"), len(h))
	// Output:
	// text/plain a hello true
	// [a b] 0 3
	// [c]
	// [] 2
}

func ExampleReader_ReadMIMEHeader() {
	src := "My-Key: Value 1\r\nLong-Key: Even\r\n       Longer Value\r\nmy-key: Value 2\r\nfoo bar: baz\r\nEmpty:\r\n\r\nbody line\r\n"
	tp := textproto.NewReader(bufio.NewReader(strings.NewReader(src)))
	var tr *textproto.Reader = tp
	fmt.Println(tr.R.Buffered())
	h, err := tp.ReadMIMEHeader()
	fmt.Println(h.Values("My-Key"), h.Get("Long-Key"), h.Get("foo bar"), len(h.Values("Empty")), len(h), err)
	line, err := tp.ReadLine()
	fmt.Printf("%q %v\n", line, err)
	for _, s := range []string{" leading: space\r\n\r\n", "Bad Line\r\n\r\n", "Key: v\x01x\r\n\r\n", "A: 1\r\nB: 2", "K\x7f: v\r\n\r\n", ": empty\r\n\r\n"} {
		tp2 := textproto.NewReader(bufio.NewReader(strings.NewReader(s)))
		h2, err := tp2.ReadMIMEHeader()
		fmt.Printf("%q: %d %q %v\n", s, len(h2), h2.Get("A")+h2.Get("B"), err)
	}
	// Output:
	// 0
	// [Value 1 Value 2] Even Longer Value baz 1 4 <nil>
	// "body line" <nil>
	// " leading: space\r\n\r\n": 0 "" malformed MIME header initial line: " leading: space"
	// "Bad Line\r\n\r\n": 0 "" malformed MIME header: missing colon: "Bad Line"
	// "Key: v\x01x\r\n\r\n": 0 "" malformed MIME header line: "Key: v\x01x"
	// "A: 1\r\nB: 2": 2 "12" EOF
	// "K\x7f: v\r\n\r\n": 0 "" malformed MIME header line: "K\x7f: v"
	// ": empty\r\n\r\n": 0 "" malformed MIME header line: ": empty"
}

func ExampleReader_ReadContinuedLine() {
	src := "Line 1\r\n  continued...\r\n\tmore\r\nLine 2\r\n\r\nLine 3 \t\r\n x\nlast"
	tp := textproto.NewReader(bufio.NewReader(strings.NewReader(src)))
	for i := 0; i < 3; i++ {
		s, err := tp.ReadContinuedLine()
		fmt.Printf("%q %v\n", s, err)
	}
	b, err := tp.ReadContinuedLineBytes()
	fmt.Printf("%q %v\n", string(b), err)
	lb, err := tp.ReadLineBytes()
	fmt.Printf("%q %v\n", string(lb), err)
	lb, err = tp.ReadLineBytes()
	fmt.Printf("%q %v\n", string(lb), err)
	// Output:
	// "Line 1 continued... more" <nil>
	// "Line 2" <nil>
	// "" <nil>
	// "Line 3 x" <nil>
	// "last" <nil>
	// "" EOF
}

func ExampleReader_ReadResponse() {
	src := "220 plan9.bell-labs.com ESMTP\r\n" +
		"230-Line one\r\n230-Line two\r\n230 Line three\r\n" +
		"250-First\r\nsecond line\r\n250 Done\r\n" +
		"550 no such user\r\n" +
		"123-multi\r\n" +
		"x\r\n" +
		"999 Bye\r\n" +
		"451-a\r\n451 b\r\n"
	tp := textproto.NewReader(bufio.NewReader(strings.NewReader(src)))
	code, msg, err := tp.ReadCodeLine(220)
	fmt.Printf("%d %q %v\n", code, msg, err)
	code, msg, err = tp.ReadResponse(23)
	fmt.Printf("%d %q %v\n", code, msg, err)
	code, msg, err = tp.ReadResponse(2)
	fmt.Printf("%d %q %v\n", code, msg, err)
	code, msg, err = tp.ReadCodeLine(250)
	fmt.Printf("%d %q %v\n", code, msg, err)
	var e *textproto.Error
	if errors.As(err, &e) {
		fmt.Println("Error", e.Code, e.Msg)
	}
	code, msg, err = tp.ReadCodeLine(0)
	fmt.Printf("%d %q %v\n", code, msg, err)
	code, msg, err = tp.ReadCodeLine(0)
	fmt.Printf("%d %q %v\n", code, msg, err)
	var pe textproto.ProtocolError
	if errors.As(err, &pe) {
		fmt.Println("ProtocolError", string(pe))
	}
	code, msg, err = tp.ReadCodeLine(9)
	fmt.Printf("%d %q %v\n", code, msg, err)
	code, msg, err = tp.ReadResponse(400)
	fmt.Printf("%d %q %v\n", code, msg, err)
	code, msg, err = tp.ReadResponse(0)
	fmt.Printf("%d %q %v\n", code, msg, err)
	var e1 error = &textproto.Error{Code: 7, Msg: "oops \"x\""}
	var e2 error = textproto.ProtocolError("bad")
	fmt.Println(e1, e2)
	// Output:
	// 220 "plan9.bell-labs.com ESMTP" <nil>
	// 230 "Line one\nLine two\nLine three" <nil>
	// 250 "First\nsecond line\nDone" <nil>
	// 550 "no such user" 550 "no such user"
	// Error 550 no such user
	// 123 "multi" unexpected multi-line response: "multi"
	// 0 "" short response: "x"
	// ProtocolError short response: "x"
	// 999 "Bye" <nil>
	// 451 "a\nb" 451 "a\nb"
	// 0 "" EOF
	// 007 "oops \"x\"" bad
}

func ExampleReader_DotReader() {
	src := "line 1\r\n..dotted\r\n.\r\nafter\r\nl1\r\nl2\r\n..x\r\n.\r\nnext\r\nabc\r\ndef\r\n.\r\ntail\r\nunterminated\r\n"
	tp := textproto.NewReader(bufio.NewReader(strings.NewReader(src)))
	b, err := tp.ReadDotBytes()
	fmt.Printf("%q %v\n", string(b), err)
	s, err := tp.ReadLine()
	fmt.Printf("%q %v\n", s, err)
	lines, err := tp.ReadDotLines()
	fmt.Printf("%q %v\n", lines, err)
	s, err = tp.ReadLine()
	fmt.Printf("%q %v\n", s, err)
	{
		d := tp.DotReader()
		buf := make([]byte, 4)
		n, err := d.Read(buf)
		fmt.Printf("%q %v\n", string(buf[:n]), err)
	}
	// The unfinished DotReader is drained by the next call.
	s, err = tp.ReadLine()
	fmt.Printf("%q %v\n", s, err)
	b, err = tp.ReadDotBytes()
	fmt.Printf("%q %v\n", string(b), err)
	lines, err = tp.ReadDotLines()
	fmt.Printf("%q %v\n", lines, err)
	// Output:
	// "line 1\n.dotted\n" <nil>
	// "after" <nil>
	// ["l1" "l2" ".x"] <nil>
	// "next" <nil>
	// "abc\n" <nil>
	// "tail" <nil>
	// "unterminated\n" unexpected EOF
	// [] unexpected EOF
}

func ExampleWriter() {
	var out bytes.Buffer
	{
		bw := bufio.NewWriter(&out)
		w := textproto.NewWriter(bw)
		var tw *textproto.Writer = w
		fmt.Println(tw.W.Buffered())
		fmt.Println(w.PrintfLine("HELO %s %d", "example.com", 25))
		{
			d := w.DotWriter()
			d.Write([]byte("line one\n.leading dot\nno newline"))
			fmt.Println(d.Close())
		}
		{
			d := w.DotWriter()
			d.Write([]byte("crlf\r\nends\n"))
			fmt.Println(d.Close())
		}
		{
			d := w.DotWriter()
			d.Write([]byte("cr only\r"))
		}
		fmt.Println(w.PrintfLine("QUIT"))
		{
			d := w.DotWriter()
			fmt.Println(d.Close())
		}
	}
	fmt.Printf("%q\n", out.String())
	// Output:
	// 0
	// <nil>
	// <nil>
	// <nil>
	// <nil>
	// <nil>
	// "HELO example.com 25\r\nline one\r\n..leading dot\r\nno newline\r\n.\r\ncrlf\r\nends\r\n.\r\ncr only\r\n.\r\nQUIT\r\n\r\n.\r\n"
}

func ExamplePipeline() {
	var p textproto.Pipeline
	for i := 0; i < 3; i++ {
		id := p.Next()
		p.StartRequest(id)
		p.EndRequest(id)
		p.StartResponse(id)
		p.EndResponse(id)
		fmt.Println("done", id)
	}
	// Output:
	// done 0
	// done 1
	// done 2
}

// serveConn is the server side of ExampleConn. It returns what the read
// after the client's last line gets (EOF, once the client closes); the
// example prints it after both sides are done, so the order is fixed.
func serveConn(srv *textproto.Conn) error {
	line, _ := srv.ReadLine()
	srv.PrintfLine("250-hi %s", line)
	srv.PrintfLine("250 ok")
	line, _ = srv.ReadLine()
	lines, err := srv.ReadDotLines()
	srv.PrintfLine("%s", fmt.Sprintf("354 %s %q %v", line, lines, err))
	h, err := srv.ReadMIMEHeader()
	srv.PrintfLine("%s", fmt.Sprintf("250 %d %q %q %v", len(h), h.Get("Subject"), h.Get("X-Long"), err))
	w := srv.DotWriter()
	w.Write([]byte("first\n.second\n"))
	w.Close()
	srv.PrintfLine("plain line")
	srv.PrintfLine("cont: a")
	srv.PrintfLine("  b")
	srv.PrintfLine("cont2: c")
	srv.PrintfLine("\td")
	d := srv.DotWriter()
	d.Write([]byte("x\ny"))
	d.Close()
	srv.PrintfLine("220 bye")
	line, err = srv.ReadLine()
	srv.PrintfLine("%s", fmt.Sprintf("got %q %v", line, err))
	_, err = srv.ReadLine()
	srv.Close()
	return err
}

func ExampleConn() {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan bool)
	var serverErr error
	go func() {
		defer close(done)
		s, err := ln.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		srv := textproto.NewConn(s)
		serverErr = serveConn(srv)
	}()
	c, err := textproto.Dial("tcp", ln.Addr().String())
	fmt.Println(err)
	id, err := c.Cmd("HELO %s", "client")
	fmt.Println(id, err)
	c.StartResponse(id)
	code, msg, err := c.ReadResponse(250)
	c.EndResponse(id)
	fmt.Printf("%d %q %v\n", code, msg, err)

	id = c.Next()
	c.StartRequest(id)
	fmt.Println(c.PrintfLine("DATA"))
	dw := c.DotWriter()
	dw.Write([]byte("one\n.two\nthree"))
	fmt.Println(dw.Close())
	c.EndRequest(id)
	c.StartResponse(id)
	code, msg, err = c.ReadCodeLine(354)
	c.EndResponse(id)
	fmt.Printf("%d %q %v\n", code, msg, err)

	c.PrintfLine("Subject: test")
	c.PrintfLine("X-Long: a")
	c.PrintfLine("  b")
	c.PrintfLine("")
	code, msg, err = c.ReadCodeLine(250)
	fmt.Printf("%d %q %v\n", code, msg, err)

	dr := c.DotReader()
	buf := make([]byte, 64)
	n, err := io.ReadFull(dr, buf[:])
	fmt.Printf("%q %v\n", string(buf[:n]), err)
	s, err := c.ReadLine()
	fmt.Printf("%q %v\n", s, err)
	lb, err := c.ReadContinuedLineBytes()
	fmt.Printf("%q %v\n", string(lb), err)
	s, err = c.ReadContinuedLine()
	fmt.Printf("%q %v\n", s, err)
	db, err := c.ReadDotBytes()
	fmt.Printf("%q %v\n", string(db), err)
	code, msg, err = c.ReadCodeLine(220)
	fmt.Printf("%d %q %v\n", code, msg, err)
	c.PrintfLine("last")
	b, err := c.ReadLineBytes()
	fmt.Printf("%q %v\n", string(b), err)
	fmt.Println(c.Reader.R.Buffered())
	_ = &c.Writer
	_ = &c.Pipeline
	fmt.Println(c.Close())
	<-done
	fmt.Println("server:", serverErr)
	_, err = textproto.Dial("tcp", "127.0.0.1:1")
	fmt.Println(err != nil)
	ln.Close()
	// Output:
	// <nil>
	// 0 <nil>
	// 250 "hi HELO client\nok" <nil>
	// <nil>
	// <nil>
	// 354 "DATA [\"one\" \".two\" \"three\"] <nil>" <nil>
	// 250 "2 \"test\" \"a b\" <nil>" <nil>
	// "first\n.second\n" unexpected EOF
	// "plain line" <nil>
	// "cont: a b" <nil>
	// "cont2: c d" <nil>
	// "x\ny\n" <nil>
	// 220 "bye" <nil>
	// "got \"last\" <nil>" <nil>
	// 0
	// <nil>
	// server: EOF
	// true
}
