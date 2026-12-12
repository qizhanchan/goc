package smtp_test

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
)

// typeNames mentions the types the examples only reach through constructors.
func typeNames(c *smtp.Client, a smtp.Auth) {}

// serveSMTP is a minimal SMTP server for the examples. It prints what it
// receives before it answers, so the output is deterministic.
func serveSMTP(c *textproto.Conn, ehlo bool) {
	c.PrintfLine("220 mx.test ESMTP ready")
	for {
		line, err := c.ReadLine()
		if err != nil {
			return
		}
		fmt.Println("C:", line)
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO":
			if !ehlo {
				c.PrintfLine("502 5.5.2 EHLO not supported")
				continue
			}
			c.PrintfLine("250-mx.test greets %s", arg)
			c.PrintfLine("250-8BITMIME")
			c.PrintfLine("250-SMTPUTF8")
			c.PrintfLine("250-AUTH PLAIN CRAM-MD5")
			c.PrintfLine("250 SIZE 35882577")
		case "HELO":
			c.PrintfLine("250 mx.test")
		case "AUTH":
			mech, ir, _ := strings.Cut(arg, " ")
			if mech == "PLAIN" {
				b, _ := base64.StdEncoding.DecodeString(ir)
				fmt.Printf("S: plain %q\n", string(b))
				c.PrintfLine("235 2.7.0 Authentication successful")
				continue
			}
			c.PrintfLine("334 %s", base64.StdEncoding.EncodeToString([]byte("<1896.697170952@mx.test>")))
			resp, _ := c.ReadLine()
			b, _ := base64.StdEncoding.DecodeString(resp)
			fmt.Printf("S: cram %q\n", string(b))
			c.PrintfLine("235 2.7.0 Authentication successful")
		case "MAIL":
			c.PrintfLine("250 2.1.0 Ok")
		case "RCPT":
			if strings.Contains(arg, "bad") {
				c.PrintfLine("550 5.1.1 No such user")
				continue
			}
			c.PrintfLine("250 2.1.5 Ok")
		case "DATA":
			c.PrintfLine("354 End data with <CR><LF>.<CR><LF>")
			lines, _ := c.ReadDotLines()
			fmt.Printf("S: data %q\n", lines)
			c.PrintfLine("250 2.0.0 Ok: queued")
		case "VRFY":
			if strings.Contains(arg, "@") {
				c.PrintfLine("252 2.0.0 Cannot verify")
				continue
			}
			c.PrintfLine("550 5.1.1 Unknown user")
		case "RSET", "NOOP":
			c.PrintfLine("250 2.0.0 Ok")
		case "QUIT":
			c.PrintfLine("221 2.0.0 Bye")
			c.Close()
			return
		default:
			c.PrintfLine("500 5.5.2 Error: command not recognized")
		}
	}
}

// withServer runs body with the address of a server answering n
// connections, one after the other.
func withServer(n int, ehlo bool, body func(addr string)) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan bool)
	go func() {
		defer close(done)
		for i := 0; i < n; i++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			serveSMTP(textproto.NewConn(conn), ehlo)
		}
	}()
	body(ln.Addr().String())
	<-done
	ln.Close()
}

func Example() {
	withServer(1, true, func(addr string) {
		// Connect to the remote SMTP server.
		c, err := smtp.Dial(addr)
		fmt.Println(err)
		fmt.Println(c.Hello("client.test"))
		fmt.Println(c.Hello("again"))
		if ok, param := c.Extension("auth"); true {
			fmt.Printf("%v %q\n", ok, param)
		}
		if ok, param := c.Extension("8BITMIME"); true {
			fmt.Printf("%v %q\n", ok, param)
		}
		if ok, param := c.Extension("STARTTLS"); true {
			fmt.Printf("%v %q\n", ok, param)
		}
		auth := smtp.CRAMMD5Auth("user", "secret")
		fmt.Println(c.Auth(auth))
		fmt.Println(c.Verify("user@example.com"))
		fmt.Println(c.Verify("nobody"))

		// Set the sender and recipient first
		fmt.Println(c.Mail("sender@example.org"))
		fmt.Println(c.Rcpt("bad@example.net"))
		fmt.Println(c.Rcpt("recipient@example.net"))
		fmt.Println(c.Rcpt("a\r\nb"))

		// Send the email body.
		wc, err := c.Data()
		fmt.Println(err)
		_, err = wc.Write([]byte("This is the email body.\n.dot line\nlast"))
		fmt.Println(err)
		fmt.Println(wc.Close())

		fmt.Println(c.Reset())
		fmt.Println(c.Noop())
		id, err := c.Text.Cmd("XYZZY")
		c.Text.StartResponse(id)
		code, msg, err2 := c.Text.ReadResponse(250)
		c.Text.EndResponse(id)
		fmt.Println(err, code, msg, err2)

		// Send the QUIT command and close the connection.
		fmt.Println(c.Quit())
	})
	// Output:
	// <nil>
	// C: EHLO client.test
	// <nil>
	// smtp: Hello called after other methods
	// true "PLAIN CRAM-MD5"
	// true ""
	// false ""
	// C: AUTH CRAM-MD5
	// S: cram "user f3b7128d76b140b1b32ca3ca8bae4883"
	// <nil>
	// C: VRFY user@example.com
	// 252 "2.0.0 Cannot verify"
	// C: VRFY nobody
	// 550 "5.1.1 Unknown user"
	// C: MAIL FROM:<sender@example.org> BODY=8BITMIME SMTPUTF8
	// <nil>
	// C: RCPT TO:<bad@example.net>
	// 550 "5.1.1 No such user"
	// C: RCPT TO:<recipient@example.net>
	// <nil>
	// smtp: A line must not contain CR or LF
	// C: DATA
	// <nil>
	// <nil>
	// S: data ["This is the email body." ".dot line" "last"]
	// <nil>
	// C: RSET
	// <nil>
	// C: NOOP
	// <nil>
	// C: XYZZY
	// <nil> 500 5.5.2 Error: command not recognized 500 "5.5.2 Error: command not recognized"
	// C: QUIT
	// <nil>
}

func ExampleNewClient() {
	withServer(1, false, func(addr string) {
		conn, err := net.Dial("tcp", addr)
		fmt.Println(err)
		c, err := smtp.NewClient(conn, "127.0.0.1")
		fmt.Println(err)
		if ok, param := c.Extension("8BITMIME"); true {
			fmt.Printf("%v %q\n", ok, param)
		}
		fmt.Println(c.Mail("sender@example.org"))
		fmt.Println(c.Quit())
		fmt.Println(c.Close() != nil)
	})
	// Output:
	// <nil>
	// <nil>
	// C: EHLO localhost
	// C: HELO localhost
	// false ""
	// C: MAIL FROM:<sender@example.org>
	// <nil>
	// C: QUIT
	// <nil>
	// true
}

func ExampleSendMail() {
	withServer(3, true, func(addr string) {
		// Set up authentication information.
		auth := smtp.PlainAuth("", "user@example.com", "password", "127.0.0.1")
		to := []string{"recipient@example.net", "other@example.net"}
		msg := []byte("To: recipient@example.net\r\n" +
			"Subject: discount Gophers!\r\n" +
			"\r\n" +
			"This is the email body.\r\n")
		fmt.Println(smtp.SendMail(addr, auth, "sender@example.org", to[:], msg))
		bad := []string{"bad@example.net"}
		fmt.Println(smtp.SendMail(addr, nil, "sender@example.org", bad[:], msg))
		fmt.Println(smtp.SendMail(addr, nil, "sender@example.org\n", to[:], msg))
		wrong := smtp.PlainAuth("", "user@example.com", "password", "mail.example.com")
		fmt.Println(smtp.SendMail(addr, wrong, "sender@example.org", to[:], msg))
	})
	// Output:
	// C: EHLO localhost
	// C: AUTH PLAIN AHVzZXJAZXhhbXBsZS5jb20AcGFzc3dvcmQ=
	// S: plain "\x00user@example.com\x00password"
	// C: MAIL FROM:<sender@example.org> BODY=8BITMIME SMTPUTF8
	// C: RCPT TO:<recipient@example.net>
	// C: RCPT TO:<other@example.net>
	// C: DATA
	// S: data ["To: recipient@example.net" "Subject: discount Gophers!" "" "This is the email body."]
	// C: QUIT
	// <nil>
	// C: EHLO localhost
	// C: MAIL FROM:<sender@example.org> BODY=8BITMIME SMTPUTF8
	// C: RCPT TO:<bad@example.net>
	// 550 "5.1.1 No such user"
	// smtp: A line must not contain CR or LF
	// C: EHLO localhost
	// C: QUIT
	// wrong host name
}

func ExamplePlainAuth() {
	auth := smtp.PlainAuth("", "user@example.com", "password", "mail.example.com")
	info := smtp.ServerInfo{Name: "mail.example.com", TLS: false, Auth: []string{"PLAIN"}}
	proto, resp, err := auth.Start(&info)
	fmt.Printf("%q %q %v\n", proto, string(resp[:]), err)
	info.TLS = true
	proto, resp, err = auth.Start(&info)
	fmt.Printf("%q %q %v %v\n", proto, string(resp[:]), err, info.Auth)
	info.Name = "other.example.com"
	_, _, err = auth.Start(&info)
	fmt.Println(err)
	next, err := auth.Next([]byte("challenge"), true)
	fmt.Println(next == nil, err)
	next, err = auth.Next([]byte(""), false)
	fmt.Println(next == nil, err)

	cram := smtp.CRAMMD5Auth("user", "secret")
	proto, resp, err = cram.Start(&info)
	fmt.Println(proto, len(resp), err)
	next, err = cram.Next([]byte("<1896.697170952@postoffice.example.net>"), true)
	if next != nil {
		fmt.Printf("%q %v\n", string(next[:]), err)
	}
	next, err = cram.Next([]byte("ok"), false)
	fmt.Println(next == nil, err)
	// Output:
	// "" "" unencrypted connection
	// "PLAIN" "\x00user@example.com\x00password" <nil> [PLAIN]
	// wrong host name
	// true unexpected server challenge
	// true <nil>
	// CRAM-MD5 0 <nil>
	// "user abb7de49c58da1416866bbc566b7e585" <nil>
	// true <nil>
}
