package quotedprintable_test

import (
	"fmt"
	"io"
	"mime/quotedprintable"
	"os"
	"strings"
)

var _ = io.EOF
var _ = os.Stdout
var _ = strings.NewReader

func ExampleNewReader() {
	for _, s := range []string{
		`=48=65=6C=6C=6F=2C=20=47=6F=70=68=65=72=73=21`,
		`invalid escape: <b style="font-size: 200%">hello</b>`,
		"Hello, Gophers! This symbol will be unescaped: =3D and this will be written in =\r\none line.",
		"soft =\nbreak and lower =3d=e9 end=",
		"line1\r\nline2  \nx",
		"bad =ZZ\r\n",
		"bad =\x01\r\n",
		"bad = x\r\n",
		"ctl \x01 byte",
		"hi=\n",
		"=4",
	} {
		r := quotedprintable.NewReader(strings.NewReader(s))
		b, err := io.ReadAll(r)
		fmt.Printf("%q %v\n", b, err)
	}
	// Output:
	// "Hello, Gophers!" <nil>
	// "invalid escape: <b style=\"font-size: 200%\">hello</b>" <nil>
	// "Hello, Gophers! This symbol will be unescaped: = and this will be written in one line." <nil>
	// "soft break and lower =\xe9 end" <nil>
	// "line1\r\nline2\nx" <nil>
	// "bad =ZZ\r\n" <nil>
	// "bad =" quotedprintable: invalid unescaped byte 0x01 in body
	// "bad = x\r\n" <nil>
	// "ctl " quotedprintable: invalid unescaped byte 0x01 in body
	// "hi" <nil>
	// "=4" <nil>
}

func ExampleNewWriter() {
	w := quotedprintable.NewWriter(os.Stdout)
	w.Write([]byte("These symbols will be escaped: = \t"))
	w.Close()
	fmt.Println()

	var sb strings.Builder
	w2 := quotedprintable.NewWriter(&sb)
	w2.Write([]byte("A long line that will need a soft line break because it is longer than seventy-six characters, with ünïcödé.\r\nNext line \t\nlast\rx"))
	w2.Close()
	fmt.Printf("%q\n", sb.String())

	var sb2 strings.Builder
	w3 := quotedprintable.NewWriter(&sb2)
	w3.Binary = true
	w3.Write([]byte("bin\r\n\x00\xff "))
	w3.Close()
	bin := w3.Binary
	fmt.Printf("%q %v\n", sb2.String(), bin)
	// Output:
	// These symbols will be escaped: =3D =09
	// "A long line that will need a soft line break because it is longer than seve=\r\nnty-six characters, with =C3=BCn=C3=AFc=C3=B6d=C3=A9.\r\nNext line =09\r\nlast\r\nx"
	// "bin=0D=0A=00=FF=20" true
}

func ExampleReader() {
	var r *quotedprintable.Reader = quotedprintable.NewReader(strings.NewReader("caf=C3=A9 =\r\nok"))
	buf := make([]byte, 4)
	for {
		n, err := r.Read(buf)
		fmt.Printf("%q %v\n", buf[:n], err)
		if err != nil {
			break
		}
	}
	var sb strings.Builder
	var w *quotedprintable.Writer = quotedprintable.NewWriter(&sb)
	w.Write([]byte("x=y"))
	w.Close()
	fmt.Println(sb.String())
	// Output:
	// "caf\xc3" <nil>
	// "\xa9 ok" <nil>
	// "" EOF
	// x=3Dy
}
