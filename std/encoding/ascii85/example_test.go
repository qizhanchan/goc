package ascii85_test

import (
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
)

type bufW struct {
	b []byte
}

func (w *bufW) Write(p []byte) (int, error) {
	for _, c := range p {
		w.b = append(w.b, c)
	}
	return len(p), nil
}

type strReader struct {
	s   string
	pos int
}

func (r *strReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) && n < 6 && r.pos < len(r.s) {
		p[n] = r.s[r.pos]
		n++
		r.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// q quotes s like %q for ASCII, escaping other bytes as \xNN (fmt's %q
// differs for binary data, bugs/fmt-q-agentD.md).
func q(s string) string {
	const hx = "0123456789abcdef"
	out := "\""
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\\' {
			out += "\\" + string(rune(c))
		} else if c < 0x20 || c >= 0x7f {
			out += "\\x" + string(rune(hx[c>>4])) + string(rune(hx[c&15]))
		} else {
			out += string(rune(c))
		}
	}
	return out + "\""
}

func enc(s string) string {
	dst := make([]byte, ascii85.MaxEncodedLen(len(s)))
	n := ascii85.Encode(dst[:], []byte(s))
	return string(dst[:n])
}

func dec(s string, flush bool) {
	dst := make([]byte, len(s)+8)
	nd, ns, err := ascii85.Decode(dst[:], []byte(s), flush)
	fmt.Printf("decode %s flush=%v -> %s %d %d %v\n", q(s), flush, q(string(dst[:nd])), nd, ns, err)
	var e ascii85.CorruptInputError
	if errors.As(err, &e) {
		fmt.Println("  at", int64(e), e.Error())
	}
}

func decodeStream(s string) {
	r := strReader{s: s}
	d := ascii85.NewDecoder(&r)
	out, err := io.ReadAll(d)
	fmt.Printf("stream %s -> %s %v\n", q(s), q(string(out)), err)
}

func Example() {
	for _, s := range []string{"", "a", "ab", "abc", "abcd", "\x00\x00\x00\x00", "\x00\x00\x00", "Man is distinguished", "\xff\xff\xff\xff\xfe"} {
		e := enc(s)
		fmt.Printf("%s -> %s (max %d)\n", q(s), q(e), ascii85.MaxEncodedLen(len(s)))
	}
	dec("9jqo^BlbD-BleB1DJ+*+F(f,q", true)
	dec("9jqo^BlbD-BleB1DJ+*+F(f,q", false)
	dec("z9jqo^", true)
	dec("9jq o^\nBl", true)
	dec("9jqo^B", true)
	dec("9jqo~B", true)
	dec("zzz", false)

	var w bufW
	{
		e := ascii85.NewEncoder(&w)
		e.Write([]byte("Man is "))
		e.Write([]byte("distinguished"))
		k, err := e.Write([]byte(", not only by his reason\x00\x00\x00\x00!"))
		fmt.Println(k, err)
		fmt.Println(e.Close())
	}
	fmt.Println(string(w.b))
	decodeStream(string(w.b))
	decodeStream("87cURD]i,\"Ebo80")
	decodeStream("87cURD]i,\"Ebo8")
	decodeStream("87cURD]i,\"E~o80")
	decodeStream("87c URD]\ni,\"Ebo80  ")

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	sum := 0
	encBuf := make([]byte, ascii85.MaxEncodedLen(len(big)))
	decBuf := make([]byte, len(big)+8)
	for r := 0; r < 8; r++ {
		n := ascii85.Encode(encBuf[:], big[:])
		nd, _, err := ascii85.Decode(decBuf[:], encBuf[:n], true)
		if err != nil {
			fmt.Println(err)
		}
		for i := 0; i < nd; i += 4093 {
			sum += int(decBuf[i]) + int(encBuf[i])
		}
		sum += n + nd
	}
	fmt.Println("big", sum)
	// Output:
	// "" -> "" (max 0)
	// "a" -> "@/" (max 5)
	// "ab" -> "@:B" (max 5)
	// "abc" -> "@:E^" (max 5)
	// "abcd" -> "@:E_W" (max 5)
	// "\x00\x00\x00\x00" -> "z" (max 5)
	// "\x00\x00\x00" -> "!!!!" (max 5)
	// "Man is distinguished" -> "9jqo^BlbD-BleB1DJ+*+F(f,q" (max 25)
	// "\xff\xff\xff\xff\xfe" -> "s8W-!rV" (max 10)
	// decode "9jqo^BlbD-BleB1DJ+*+F(f,q" flush=true -> "Man is distinguished" 20 25 <nil>
	// decode "9jqo^BlbD-BleB1DJ+*+F(f,q" flush=false -> "Man is distinguished" 20 25 <nil>
	// decode "z9jqo^" flush=true -> "\x00\x00\x00\x00Man " 8 6 <nil>
	// decode "9jq o^\x0aBl" flush=true -> "Man i" 5 9 <nil>
	// decode "9jqo^B" flush=true -> "" 0 0 illegal ascii85 data at input byte 6
	//   at 6 illegal ascii85 data at input byte 6
	// decode "9jqo~B" flush=true -> "" 0 0 illegal ascii85 data at input byte 4
	//   at 4 illegal ascii85 data at input byte 4
	// decode "zzz" flush=false -> "\x00\x00\x00\x00\x00\x00\x00\x00" 8 2 <nil>
	// 29 <nil>
	// <nil>
	// 9jqo^BlbD-BleB1DJ+*+F(f,q/0JhKF<GL>Cj@.4Gp$d7F!,L7@<6@)z+T
	// stream "9jqo^BlbD-BleB1DJ+*+F(f,q/0JhKF<GL>Cj@.4Gp$d7F!,L7@<6@)z+T" -> "Man is distinguished, not only by his reason\x00\x00\x00\x00!" <nil>
	// stream "87cURD]i,\"Ebo80" -> "Hello World!" <nil>
	// stream "87cURD]i,\"Ebo8" -> "Hello World" <nil>
	// stream "87cURD]i,\"E~o80" -> "Hell" illegal ascii85 data at input byte 6
	// stream "87c URD]\x0ai,\"Ebo80  " -> "Hello World!" <nil>
	// big 19285664
}
