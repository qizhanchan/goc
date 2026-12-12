package mail_test

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"strings"
	"testing"
)

// Each example runs alone in scripts/example_output.py.
var _ = errors.New
var _ = io.ReadAll
var _ = strings.NewReader
var _ = mime.BEncoding

func ExampleParseAddress() {
	for _, s := range []string{
		"Alice <alice@example.com>",
		"alice@example.com",
		"\"Joe Q. Public\" <john.q.public@example.com>",
		"<jdoe@machine.example>",
		"Mary Smith <mary@x.test>",
		"jdoe@example.org (John Doe)",
		"\"Giant; \\\"Big\\\" Box\" <sysservices@example.net>",
		"Pete(A nice \\) chap) <pete(his account)@silly.test(his host)>",
		"=?iso-8859-1?q?J=F6rg_Doe?= <joerg@example.com>",
		"=?utf-8?q?J=C3=B6rg?=  =?utf-8?q?Doe?= <joerg@example.com>",
		"=?utf-8?b?SsO2cmc=?= <joerg@example.com>",
		"=?us-ascii?q?J=E4rg?= <j@example.com>",
		"=?UTF-8?Q?Andr=C3=A9?= Pirard <PIRARD@vm1.ulg.ac.be>",
		"=?ISO-8859-2?Q?x?= <x@example.com>",
		"=?utf-8?b?invalid*?= <x@example.com>",
		"jdoe@[192.168.0.1]",
		"jdoe@[IPv6:::1]",
		"jdoe@[IPv6:1.2.3.4]",
		"jdoe@[::1]",
		"jdoe@[300.1.1.1]",
		"jdoe@[1.2.3.4",
		"\"\"@example.com",
		"\"quoted local\"@example.com",
		"john..doe@example.com",
		".john@example.com",
		"john.@example.com",
		"no-at-sign",
		"Full Name",
		"Name <addr@x",
		"a@b, c@d",
		"",
		"  ",
		"group: a@b;",
		"empty group:;",
		"Alice <alice@example.com> trailing",
		"\"unclosed <a@b>",
		"\"bad\x01char\" <a@b>",
		"a@b (unclosed comment",
		"jdoe@example.com (=?utf-8?q?J=C3=B6rg?= Doe)",
		"Böb <bob@example.com>",
		"bøb@exämple.com",
		"\xff@example.com",
	} {
		a, err := mail.ParseAddress(s)
		if err != nil {
			fmt.Printf("%q: error: %v\n", s, err)
			continue
		}
		fmt.Printf("%q: name=%q addr=%q string=%q\n", s, a.Name, a.Address, a.String())
	}
	// Output:
	// "Alice <alice@example.com>": name="Alice" addr="alice@example.com" string="\"Alice\" <alice@example.com>"
	// "alice@example.com": name="" addr="alice@example.com" string="<alice@example.com>"
	// "\"Joe Q. Public\" <john.q.public@example.com>": name="Joe Q. Public" addr="john.q.public@example.com" string="\"Joe Q. Public\" <john.q.public@example.com>"
	// "<jdoe@machine.example>": name="" addr="jdoe@machine.example" string="<jdoe@machine.example>"
	// "Mary Smith <mary@x.test>": name="Mary Smith" addr="mary@x.test" string="\"Mary Smith\" <mary@x.test>"
	// "jdoe@example.org (John Doe)": name="John Doe" addr="jdoe@example.org" string="\"John Doe\" <jdoe@example.org>"
	// "\"Giant; \\\"Big\\\" Box\" <sysservices@example.net>": name="Giant; \"Big\" Box" addr="sysservices@example.net" string="\"Giant; \\\"Big\\\" Box\" <sysservices@example.net>"
	// "Pete(A nice \\) chap) <pete(his account)@silly.test(his host)>": error: mail: missing @ in addr-spec
	// "=?iso-8859-1?q?J=F6rg_Doe?= <joerg@example.com>": name="Jörg Doe" addr="joerg@example.com" string="=?utf-8?q?J=C3=B6rg_Doe?= <joerg@example.com>"
	// "=?utf-8?q?J=C3=B6rg?=  =?utf-8?q?Doe?= <joerg@example.com>": name="JörgDoe" addr="joerg@example.com" string="=?utf-8?q?J=C3=B6rgDoe?= <joerg@example.com>"
	// "=?utf-8?b?SsO2cmc=?= <joerg@example.com>": name="Jörg" addr="joerg@example.com" string="=?utf-8?q?J=C3=B6rg?= <joerg@example.com>"
	// "=?us-ascii?q?J=E4rg?= <j@example.com>": name="J�rg" addr="j@example.com" string="=?utf-8?q?J=EF=BF=BDrg?= <j@example.com>"
	// "=?UTF-8?Q?Andr=C3=A9?= Pirard <PIRARD@vm1.ulg.ac.be>": name="André Pirard" addr="PIRARD@vm1.ulg.ac.be" string="=?utf-8?q?Andr=C3=A9_Pirard?= <PIRARD@vm1.ulg.ac.be>"
	// "=?ISO-8859-2?Q?x?= <x@example.com>": error: mail: missing word in phrase: charset not supported: "iso-8859-2"
	// "=?utf-8?b?invalid*?= <x@example.com>": name="=?utf-8?b?invalid*?=" addr="x@example.com" string="\"=?utf-8?b?invalid*?=\" <x@example.com>"
	// "jdoe@[192.168.0.1]": name="" addr="jdoe@[192.168.0.1]" string="<jdoe@[192.168.0.1]>"
	// "jdoe@[IPv6:::1]": name="" addr="jdoe@[IPv6:::1]" string="<jdoe@[IPv6:::1]>"
	// "jdoe@[IPv6:1.2.3.4]": name="" addr="jdoe@[IPv6:1.2.3.4]" string="<jdoe@[IPv6:1.2.3.4]>"
	// "jdoe@[::1]": error: mail: missing '@' or angle-addr
	// "jdoe@[300.1.1.1]": error: mail: missing '@' or angle-addr
	// "jdoe@[1.2.3.4": error: mail: missing '@' or angle-addr
	// "\"\"@example.com": error: mail: missing '@' or angle-addr
	// "\"quoted local\"@example.com": name="" addr="quoted local@example.com" string="<\"quoted local\"@example.com>"
	// "john..doe@example.com": error: mail: missing '@' or angle-addr
	// ".john@example.com": error: mail: missing '@' or angle-addr
	// "john.@example.com": error: mail: missing '@' or angle-addr
	// "no-at-sign": error: mail: missing '@' or angle-addr
	// "Full Name": error: mail: no angle-addr
	// "Name <addr@x": error: mail: unclosed angle-addr
	// "a@b, c@d": error: mail: expected single address, got ", c@d"
	// "": error: mail: no address
	// "  ": error: mail: no address
	// "group: a@b;": name="" addr="a@b" string="<a@b>"
	// "empty group:;": error: mail: empty group
	// "Alice <alice@example.com> trailing": error: mail: expected single address, got "trailing"
	// "\"unclosed <a@b>": error: mail: missing word in phrase: mail: unclosed quoted-string
	// "\"bad\x01char\" <a@b>": error: mail: missing word in phrase: mail: bad character in quoted-string: '\x01'
	// "a@b (unclosed comment": error: mail: misformatted parenthetical comment
	// "jdoe@example.com (=?utf-8?q?J=C3=B6rg?= Doe)": name="Jörg Doe" addr="jdoe@example.com" string="=?utf-8?q?J=C3=B6rg_Doe?= <jdoe@example.com>"
	// "Böb <bob@example.com>": name="Böb" addr="bob@example.com" string="=?utf-8?q?B=C3=B6b?= <bob@example.com>"
	// "bøb@exämple.com": name="" addr="bøb@exämple.com" string="<bøb@exämple.com>"
	// "\xff@example.com": error: mail: missing word in phrase: mail: invalid utf-8 in address: "\xff@example.com"
}

func ExampleParseAddressList() {
	for _, s := range []string{
		"Alice <alice@example.com>, Bob <bob@example.com>, Eve <eve@example.com>",
		"a@b,,c@d , ,",
		"Group: a@b, \"C D\" <c@d>; e@f",
		"undisclosed-recipients:;",
		"a@b c@d",
		"a@b, (comment) c@d",
		"Group: a@b",
		"Group: a@b, : c@d;",
		"a@b,",
		"",
	} {
		list, err := mail.ParseAddressList(s)
		fmt.Printf("%q: %d %v\n", s, len(list), err)
		for _, a := range list {
			fmt.Printf("  %q %q %q\n", a.Name, a.Address, a.String())
		}
	}
	// Output:
	// "Alice <alice@example.com>, Bob <bob@example.com>, Eve <eve@example.com>": 3 <nil>
	//   "Alice" "alice@example.com" "\"Alice\" <alice@example.com>"
	//   "Bob" "bob@example.com" "\"Bob\" <bob@example.com>"
	//   "Eve" "eve@example.com" "\"Eve\" <eve@example.com>"
	// "a@b,,c@d , ,": 2 <nil>
	//   "" "a@b" "<a@b>"
	//   "" "c@d" "<c@d>"
	// "Group: a@b, \"C D\" <c@d>; e@f": 0 mail: expected comma
	// "undisclosed-recipients:;": 0 <nil>
	// "a@b c@d": 0 mail: expected comma
	// "a@b, (comment) c@d": 0 mail: missing word in phrase: mail: invalid string
	// "Group: a@b": 0 mail: expected comma
	// "Group: a@b, : c@d;": 0 mail: missing word in phrase: mail: invalid string
	// "a@b,": 1 <nil>
	//   "" "a@b" "<a@b>"
	// "": 0 mail: no address
}

func ExampleAddress_String() {
	for _, a := range []mail.Address{
		{Name: "Bob", Address: "bob@example.com"},
		{Name: "", Address: "bob@example.com"},
		{Name: "Bob \"the\" Builder", Address: "bob@example.com"},
		{Name: "Böb", Address: "bob@example.com"},
		{Name: "Böb Jacöb", Address: "bob@example.com"},
		{Name: "Böb, Jacöb", Address: "bob@example.com"},
		{Name: "Rob", Address: ""},
		{Name: "", Address: "noat"},
		{Name: "", Address: "a b@example.com"},
		{Name: "", Address: "a.b@example.com"},
		{Name: "", Address: "a..b@example.com"},
		{Name: "", Address: ".ab@example.com"},
		{Name: "", Address: "ab.@example.com"},
		{Name: "", Address: "\"q\"@example.com"},
		{Name: "", Address: "bøb@example.com"},
		{Name: "Tab\there", Address: "t@example.com"},
		{Name: "Ctl\x01", Address: "c@example.com"},
		{Name: "日本語の名前はとても長いのでエンコードされた単語を分割する必要があります", Address: "long@example.com"},
		{Name: "日本語の名前は、とても長いのでエンコードされた単語を分割する必要があります", Address: "long@example.com"},
		{Name: "a=b?c_d é", Address: "q@example.com"},
	} {
		fmt.Printf("%q\n", a.String())
	}
	// Output:
	// "\"Bob\" <bob@example.com>"
	// "<bob@example.com>"
	// "\"Bob \\\"the\\\" Builder\" <bob@example.com>"
	// "=?utf-8?q?B=C3=B6b?= <bob@example.com>"
	// "=?utf-8?q?B=C3=B6b_Jac=C3=B6b?= <bob@example.com>"
	// "=?utf-8?b?QsO2YiwgSmFjw7Zi?= <bob@example.com>"
	// "\"Rob\" <@>"
	// "<noat@>"
	// "<\"a b\"@example.com>"
	// "<a.b@example.com>"
	// "<\"a..b\"@example.com>"
	// "<\".ab\"@example.com>"
	// "<\"ab.\"@example.com>"
	// "<\"\\\"q\\\"\"@example.com>"
	// "<bøb@example.com>"
	// "\"Tab\there\" <t@example.com>"
	// "=?utf-8?q?Ctl=01?= <c@example.com>"
	// "=?utf-8?q?=E6=97=A5=E6=9C=AC=E8=AA=9E=E3=81=AE=E5=90=8D=E5=89=8D=E3=81=AF?= =?utf-8?q?=E3=81=A8=E3=81=A6=E3=82=82=E9=95=B7=E3=81=84=E3=81=AE=E3=81=A7?= =?utf-8?q?=E3=82=A8=E3=83=B3=E3=82=B3=E3=83=BC=E3=83=89=E3=81=95=E3=82=8C?= =?utf-8?q?=E3=81=9F=E5=8D=98=E8=AA=9E=E3=82=92=E5=88=86=E5=89=B2=E3=81=99?= =?utf-8?q?=E3=82=8B=E5=BF=85=E8=A6=81=E3=81=8C=E3=81=82=E3=82=8A=E3=81=BE?= =?utf-8?q?=E3=81=99?= <long@example.com>"
	// "=?utf-8?q?=E6=97=A5=E6=9C=AC=E8=AA=9E=E3=81=AE=E5=90=8D=E5=89=8D=E3=81=AF?= =?utf-8?q?=E3=80=81=E3=81=A8=E3=81=A6=E3=82=82=E9=95=B7=E3=81=84=E3=81=AE?= =?utf-8?q?=E3=81=A7=E3=82=A8=E3=83=B3=E3=82=B3=E3=83=BC=E3=83=89=E3=81=95?= =?utf-8?q?=E3=82=8C=E3=81=9F=E5=8D=98=E8=AA=9E=E3=82=92=E5=88=86=E5=89=B2?= =?utf-8?q?=E3=81=99=E3=82=8B=E5=BF=85=E8=A6=81=E3=81=8C=E3=81=82=E3=82=8A?= =?utf-8?q?=E3=81=BE=E3=81=99?= <long@example.com>"
	// "=?utf-8?q?a=3Db=3Fc=5Fd_=C3=A9?= <q@example.com>"
}

func ExampleAddressParser() {
	p := mail.AddressParser{WordDecoder: &mime.WordDecoder{CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
		if charset == "x-bad" {
			return nil, errors.New("cannot convert " + charset)
		}
		b, _ := io.ReadAll(input)
		return strings.NewReader(strings.ToUpper(charset + ":" + string(b))), nil
	}}}
	for _, s := range []string{"=?X-Upper?q?hello_world?= <a@b>", "=?x-bad?q?x?= <a@b>", "=?utf-8?q?ok?= <a@b>", "c@d (=?x-upper?b?aGk=?=)"} {
		a, err := p.Parse(s)
		if err != nil {
			fmt.Printf("%q: error %v\n", s, err)
			continue
		}
		fmt.Printf("%q: %q %q\n", s, a.Name, a.Address)
	}
	list, err := p.ParseList("=?x-up?q?one?= <a@b>, two <c@d>")
	fmt.Println(len(list), err)
	for _, a := range list {
		fmt.Printf("  %q %q\n", a.Name, a.Address)
	}
	var d mail.AddressParser
	fmt.Println(p.WordDecoder != nil, d.WordDecoder == nil)
	_, err = d.Parse("=?x-up?q?one?= <a@b>")
	fmt.Println(err)
	a, err := d.Parse("one <a@b>")
	fmt.Printf("%q %v\n", a.Address, err)
	l2, err := d.ParseList("x@y, z@w")
	fmt.Println(len(l2), err)
	// Output:
	// "=?X-Upper?q?hello_world?= <a@b>": "X-UPPER:HELLO WORLD" "a@b"
	// "=?x-bad?q?x?= <a@b>": error mail: missing word in phrase: cannot convert x-bad
	// "=?utf-8?q?ok?= <a@b>": "ok" "a@b"
	// "c@d (=?x-upper?b?aGk=?=)": "X-UPPER:HI" "c@d"
	// 2 <nil>
	//   "X-UP:ONE" "a@b"
	//   "two" "c@d"
	// true true
	// mail: missing word in phrase: charset not supported: "x-up"
	// "a@b" <nil>
	// 2 <nil>
}

func ExampleReadMessage() {
	msg := "Date: Mon, 23 Jun 2015 11:40:36 -0400\r\n" +
		"From: Gopher <from@example.com>\r\n" +
		"To: Another Gopher <to@example.com>, third@example.com\r\n" +
		"Subject: Gophers at Gophercon\r\n" +
		"X-Long: first\r\n second\r\n" +
		"x-multi: 1\r\n" +
		"X-Multi: 2\r\n" +
		"\r\n" +
		"Message body\r\nline 2\r\n"
	m, err := mail.ReadMessage(strings.NewReader(msg))
	fmt.Println(err)
	var mp *mail.Message = m
	h := mp.Header
	fmt.Println("Date:", h.Get("Date"))
	fmt.Println("From:", h.Get("From"))
	fmt.Println("Subject:", h.Get("subject"))
	fmt.Println("X-Long:", h.Get("X-Long"), len(h["X-Multi"]), h.Get("x-multi"), h.Get("Nope") == "")
	to, err := h.AddressList("To")
	fmt.Println(len(to), err)
	for _, a := range to {
		fmt.Println(" ", a.String())
	}
	cc, err := h.AddressList("Cc")
	fmt.Println(len(cc), err, err == mail.ErrHeaderNotPresent)
	body, err := io.ReadAll(m.Body)
	fmt.Printf("%q %v\n", string(body), err)
	for _, s := range []string{" bad: initial\r\n\r\n", "NoColon\r\n\r\n", "A: 1\r\nB: 2", ": empty key\r\nK: v\r\n\r\n", ""} {
		m2, err := mail.ReadMessage(strings.NewReader(s))
		if err != nil {
			fmt.Printf("%q: error %v\n", s, err)
			continue
		}
		fmt.Printf("%q: %d %q\n", s, len(m2.Header), m2.Header.Get("A")+m2.Header.Get("B")+m2.Header.Get("K"))
	}
	// Output:
	// <nil>
	// Date: Mon, 23 Jun 2015 11:40:36 -0400
	// From: Gopher <from@example.com>
	// Subject: Gophers at Gophercon
	// X-Long: first second 2 1 true
	// 2 <nil>
	//   "Another Gopher" <to@example.com>
	//   <third@example.com>
	// 0 mail: header not in message true
	// "Message body\r\nline 2\r\n" <nil>
	// " bad: initial\r\n\r\n": error malformed initial line: " bad: initial"
	// "NoColon\r\n\r\n": error malformed header line: "NoColon"
	// "A: 1\r\nB: 2": 2 "12"
	// ": empty key\r\nK: v\r\n\r\n": 1 "v"
	// "": error EOF
}

func ExampleParseDate() {
	for _, s := range []string{
		"Mon, 23 Jun 2015 11:40:36 -0400",
		"23 Jun 2015 11:40:36 +0200",
		"Fri, 21 Nov 1997 09:55:06 -0600",
		"Tue, 1 Jul 2003 10:52:37 +0200",
		"21 Nov 97 09:55:06 GMT",
		"Wed, 18 Feb 2015 23:16 +0000",
		"Mon, 02 Jan 06 15:04:05 -0700 (MST)",
		"Thu, 20 Nov 1997 09:55:06 -0600 (comment)",
		"Fri, 21 Nov 1997 09:55:06 UT",
		"Mon, 23 Jun 2015 11:40:36 -0400\r\n",
		"Mon, 23 Jun 2015 11:40:36\r -0400",
		"Mon, 23 Jun 2015 11:40:36 -0400 (unclosed",
		"Fri, 21 Nov 1997",
		"not a date",
	} {
		t, err := mail.ParseDate(s)
		if err != nil {
			fmt.Printf("%q: error %v\n", s, err)
			continue
		}
		fmt.Printf("%q: %s %d\n", s, t.Format("2006-01-02T15:04:05-07:00"), t.Unix())
	}
	h := mail.Header{}
	_, err := h.Date()
	fmt.Println(err)
	h["Date"] = []string{"Sat, 1 Jan 2000 00:00:00 +0000"}
	t, err := h.Date()
	fmt.Println(t.Unix(), err)
	// Output:
	// "Mon, 23 Jun 2015 11:40:36 -0400": 2015-06-23T11:40:36-04:00 1435074036
	// "23 Jun 2015 11:40:36 +0200": 2015-06-23T11:40:36+02:00 1435052436
	// "Fri, 21 Nov 1997 09:55:06 -0600": 1997-11-21T09:55:06-06:00 880127706
	// "Tue, 1 Jul 2003 10:52:37 +0200": 2003-07-01T10:52:37+02:00 1057049557
	// "21 Nov 97 09:55:06 GMT": 1997-11-21T09:55:06+00:00 880106106
	// "Wed, 18 Feb 2015 23:16 +0000": 2015-02-18T23:16:00+00:00 1424301360
	// "Mon, 02 Jan 06 15:04:05 -0700 (MST)": 2006-01-02T15:04:05-07:00 1136239445
	// "Thu, 20 Nov 1997 09:55:06 -0600 (comment)": 1997-11-20T09:55:06-06:00 880041306
	// "Fri, 21 Nov 1997 09:55:06 UT": 1997-11-21T09:55:06+00:00 880106106
	// "Mon, 23 Jun 2015 11:40:36 -0400\r\n": 2015-06-23T11:40:36-04:00 1435074036
	// "Mon, 23 Jun 2015 11:40:36\r -0400": error mail: header has a CR without LF
	// "Mon, 23 Jun 2015 11:40:36 -0400 (unclosed": error mail: misformatted parenthetical comment
	// "Fri, 21 Nov 1997": error mail: header could not be parsed
	// "not a date": error mail: header could not be parsed
	// mail: header not in message
	// 946684800 <nil>
}

var sink int

func BenchmarkParseAddressList(b *testing.B) {
	for i := 0; i < b.N; i++ {
		l, _ := mail.ParseAddressList("Alice <alice@example.com>, \"Bob B.\" <bob@example.com>, =?utf-8?q?J=C3=B6rg?= <j@x.org>")
		sink += len(l)
	}
}
