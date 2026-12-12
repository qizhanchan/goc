package bufio_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Keep every import used when an example runs alone (scripts/example_output.py).
var _ = bytes.MinRead
var _ = errors.New
var _ = io.EOF
var _ = os.Stdout
var _ = strconv.Itoa
var _ = strings.NewReader

// failWriter accepts limit bytes, then fails.
type failWriter struct {
	limit int
	got   []byte
}

func (w *failWriter) Write(p []byte) (int, error) {
	if len(w.got)+len(p) > w.limit {
		n := w.limit - len(w.got)
		w.got = append(w.got, p[:n]...)
		return n, errors.New("disk full")
	}
	w.got = append(w.got, p...)
	return len(p), nil
}

func ExampleWriter() {
	w := bufio.NewWriter(os.Stdout)
	fmt.Fprint(w, "Hello, ")
	fmt.Fprint(w, "world!")
	w.Flush() // Don't forget to flush!
	// Output:
	// Hello, world!
}

func ExampleWriter_ReadFrom() {
	var buf bytes.Buffer
	writer := bufio.NewWriter(&buf)
	data := "Hello, world!\nThis is a ReadFrom example."
	reader := strings.NewReader(data)
	n, err := writer.ReadFrom(reader)
	if err != nil {
		fmt.Println("ReadFrom Error:", err)
		return
	}
	if err = writer.Flush(); err != nil {
		fmt.Println("Flush Error:", err)
		return
	}
	fmt.Println("Bytes written:", n)
	fmt.Println("Buffer contents:", buf.String())
	// Output:
	// Bytes written: 41
	// Buffer contents: Hello, world!
	// This is a ReadFrom example.
}

func ExampleNewWriterSize() {
	var buf bytes.Buffer
	w := bufio.NewWriterSize(&buf, 16)
	fmt.Println(w.Size(), w.Available(), w.Buffered())
	n, err := w.WriteString("hello, ")
	fmt.Println(n, err, w.Available(), w.Buffered())
	fmt.Println(w.WriteByte('w'))
	n, err = w.WriteRune('ö')
	fmt.Println(n, err)
	n, err = w.WriteRune('r')
	fmt.Println(n, err)
	n, err = w.Write([]byte("ld, and a long tail that does not fit"))
	fmt.Println(n, err, w.Buffered())
	fmt.Println(len(w.AvailableBuffer()))
	fmt.Println(w.Flush(), w.Buffered(), w.Available())
	var other bytes.Buffer
	w.WriteString("dropped")
	w.Reset(&other)
	w.WriteString("to other")
	w.Flush()
	fmt.Println(buf.String())
	fmt.Println(other.String())
	small := bufio.NewWriterSize(&other, 0)
	fmt.Println(small.Size())
	// Output:
	// 16 16 0
	// 7 <nil> 9 7
	// <nil>
	// 2 <nil>
	// 1 <nil>
	// 37 <nil> 0
	// 0
	// <nil> 0 16
	// hello, wörld, and a long tail that does not fit
	// to other
	// 4096
}

func ExampleWriter_errors() {
	fw := &failWriter{limit: 10}
	w := bufio.NewWriterSize(fw, 8)
	n, err := w.WriteString("0123456")
	fmt.Println(n, err)
	n, err = w.WriteString("789abcdef")
	fmt.Println(n, err)
	fmt.Println(w.Flush())
	fmt.Println(w.WriteByte('x'))
	n, err = w.WriteRune('y')
	fmt.Println(n, err)
	m, err := w.ReadFrom(strings.NewReader("more"))
	fmt.Println(m, err)
	fmt.Println(string(fw.got))
	// Output:
	// 7 <nil>
	// 9 <nil>
	// disk full
	// disk full
	// 0 disk full
	// 0 disk full
	// 0123456789
}

func ExampleReader() {
	r := bufio.NewReaderSize(strings.NewReader("héllo, world\nline two\r\nline three"), 16)
	fmt.Println(r.Size(), r.Buffered())
	p, err := r.Peek(3)
	fmt.Printf("%q %v %d\n", p, err, r.Buffered())
	c, err := r.ReadByte()
	fmt.Println(c, err)
	fmt.Println(r.UnreadByte())
	fmt.Println(r.UnreadByte() == bufio.ErrInvalidUnreadByte)
	c, err = r.ReadByte()
	fmt.Println(c, err)
	ru, size, err := r.ReadRune()
	fmt.Println(string(ru), size, err)
	fmt.Println(r.UnreadRune())
	fmt.Println(r.UnreadRune() == bufio.ErrInvalidUnreadRune)
	ru, size, err = r.ReadRune()
	fmt.Println(string(ru), size, err)
	d, err := r.Discard(2)
	fmt.Println(d, err)
	buf := make([]byte, 4)
	n, err := r.Read(buf)
	fmt.Printf("%q %v\n", buf[:n], err)
	line, err := r.ReadSlice('\n')
	fmt.Printf("%q %v\n", line, err)
	l, isPrefix, err := r.ReadLine()
	fmt.Printf("%q %v %v\n", l, isPrefix, err)
	s, err := r.ReadString('\n')
	fmt.Printf("%q %v\n", s, err)
	s, err = r.ReadString('\n')
	fmt.Printf("%q %v\n", s, err)
	_, err = r.Peek(-1)
	fmt.Println(err)
	_, err = r.Discard(-1)
	fmt.Println(err)
	// Output:
	// 16 0
	// "hé" <nil> 16
	// 104 <nil>
	// <nil>
	// true
	// 104 <nil>
	// é 2 <nil>
	// <nil>
	// true
	// é 2 <nil>
	// 2 <nil>
	// "o, w" <nil>
	// "orld\n" <nil>
	// "line two" false <nil>
	// "line three" EOF
	// "" EOF
	// bufio: negative count
	// bufio: negative count
}

func ExampleReader_Peek() {
	r := bufio.NewReaderSize(strings.NewReader("0123456789abcdefghijklmnopqrstuvwxyz"), 16)
	p, err := r.Peek(20)
	fmt.Printf("%q %v\n", p, err)
	r.Discard(30)
	p, err = r.Peek(10)
	fmt.Printf("%q %v\n", p, err)
	p, err = r.Peek(10)
	fmt.Printf("%q %v\n", p, err)
	d, err := r.Discard(10)
	fmt.Println(d, err)
	// Output:
	// "0123456789abcdef" bufio: buffer full
	// "uvwxyz" EOF
	// "uvwxyz" EOF
	// 6 EOF
}

func ExampleReader_ReadLine() {
	input := "short\nthis line is longer than the buffer\r\nlast"
	r := bufio.NewReaderSize(strings.NewReader(input), 16)
	for {
		line, isPrefix, err := r.ReadLine()
		if err != nil {
			fmt.Println(err)
			break
		}
		fmt.Printf("%q %v\n", line, isPrefix)
	}
	// Output:
	// "short" false
	// "this line is lon" true
	// "ger than the buf" true
	// "fer" false
	// "last" false
	// EOF
}

func ExampleReader_ReadSlice() {
	r := bufio.NewReaderSize(strings.NewReader("a,bb,this field is too long for the buffer,end"), 16)
	for {
		f, err := r.ReadSlice(',')
		fmt.Printf("%q %v\n", f, err)
		if err != nil && err != bufio.ErrBufferFull {
			break
		}
	}
	// Output:
	// "a," <nil>
	// "bb," <nil>
	// "this field is to" bufio: buffer full
	// "o long for the b" bufio: buffer full
	// "uffer," <nil>
	// "end" EOF
}

func ExampleReader_ReadBytes() {
	r := bufio.NewReaderSize(strings.NewReader("first;a second field that spans buffers;tail"), 16)
	for {
		b, err := r.ReadBytes(';')
		fmt.Printf("%q %v\n", b, err)
		if err != nil {
			break
		}
	}
	r2 := bufio.NewReaderSize(strings.NewReader("one long string field longer than 16;x"), 16)
	s, err := r2.ReadString(';')
	fmt.Printf("%q %v\n", s, err)
	// Output:
	// "first;" <nil>
	// "a second field that spans buffers;" <nil>
	// "tail" EOF
	// "one long string field longer than 16;" <nil>
}

func ExampleReader_WriteTo() {
	r := bufio.NewReaderSize(strings.NewReader("buffered then the rest of the input, longer than the buffer"), 16)
	p, _ := r.Peek(8)
	fmt.Printf("%q\n", p)
	var b bytes.Buffer
	n, err := r.WriteTo(&b)
	fmt.Println(n, err)
	fmt.Println(b.String())
	// Output:
	// "buffered"
	// 59 <nil>
	// buffered then the rest of the input, longer than the buffer
}

func ExampleReader_Reset() {
	first := strings.NewReader("first input")
	r := bufio.NewReader(first)
	s, err := r.ReadString(' ')
	fmt.Printf("%q %v\n", s, err)
	second := strings.NewReader("second input")
	r.Reset(second)
	s, err = r.ReadString('\n')
	fmt.Printf("%q %v\n", s, err)
	big := make([]byte, 5000)
	for i := range big {
		big[i] = byte('a' + i%26)
	}
	r.Reset(bytes.NewReader(big))
	buf := make([]byte, 4096)
	n, err := r.Read(buf)
	fmt.Println(n, err, string(buf[:3]))
	n, err = r.Read(buf)
	fmt.Println(n, err, string(buf[:3]))
	n, err = r.Read(buf)
	fmt.Println(n, err)
	n, err = r.Read(buf[:0])
	fmt.Println(n, err)
	// Output:
	// "first " <nil>
	// "second input" EOF
	// 4096 <nil> abc
	// 904 <nil> opq
	// 0 EOF
	// 0 <nil>
}

func ExampleReadWriter() {
	in := strings.NewReader("request line\nrest")
	var out bytes.Buffer
	br := bufio.NewReader(in)
	bw := bufio.NewWriter(&out)
	rw := bufio.NewReadWriter(br, bw)
	line, err := rw.ReadString('\n')
	fmt.Printf("%q %v\n", line, err)
	rw.WriteString("got: ")
	rw.Write([]byte(line))
	rw.WriteByte('[')
	rw.WriteRune('✓')
	rw.WriteByte(']')
	fmt.Println(rw.Available() < 4096, len(rw.AvailableBuffer()))
	p, err := rw.Peek(2)
	fmt.Printf("%q %v\n", p, err)
	c, _ := rw.ReadByte()
	fmt.Println(c, rw.UnreadByte())
	ru, _, _ := rw.ReadRune()
	fmt.Println(string(ru), rw.UnreadRune())
	d, err := rw.Discard(1)
	fmt.Println(d, err)
	sl, err := rw.ReadSlice('s')
	fmt.Printf("%q %v\n", sl, err)
	buf := make([]byte, 1)
	n, err := rw.Read(buf)
	fmt.Printf("%q %d %v\n", buf[:n], n, err)
	l, isPrefix, err := rw.ReadLine()
	fmt.Printf("%q %v %v\n", l, isPrefix, err)
	b, err := rw.ReadBytes('\n')
	fmt.Printf("%q %v\n", b, err)
	var rest bytes.Buffer
	m, err := rw.WriteTo(&rest)
	fmt.Println(m, err)
	m, err = rw.ReadFrom(strings.NewReader(" (end)"))
	fmt.Println(m, err)
	fmt.Println(rw.Flush())
	fmt.Println(rw.Reader.Size() == 4096, rw.Writer.Size() == 4096)
	fmt.Println(out.String())
	// Output:
	// "request line\n" <nil>
	// true 0
	// "re" <nil>
	// 114 <nil>
	// r <nil>
	// 1 <nil>
	// "es" <nil>
	// "t" 1 <nil>
	// "" false EOF
	// "" EOF
	// 0 <nil>
	// 6 <nil>
	// <nil>
	// true true
	// got: request line
	// [✓] (end)
}

func ExampleScanner_Bytes() {
	scanner := bufio.NewScanner(strings.NewReader("gopher"))
	for scanner.Scan() {
		fmt.Println(len(scanner.Bytes()) == 6, string(scanner.Bytes()))
	}
	if err := scanner.Err(); err != nil {
		fmt.Println("shouldn't see an error scanning a string")
	}
	// Output:
	// true gopher
}

func ExampleScanner_lines() {
	scanner := bufio.NewScanner(strings.NewReader("one\ntwo\r\n\nfour"))
	for scanner.Scan() {
		fmt.Printf("%q\n", scanner.Text())
	}
	fmt.Println(scanner.Err())
	// Output:
	// "one"
	// "two"
	// ""
	// "four"
	// <nil>
}

func ExampleScanner_words() {
	const input = "Now is the winter of our discontent,\nMade glorious summer by this sun of York.\n"
	scanner := bufio.NewScanner(strings.NewReader(input))
	scanner.Split(bufio.ScanWords)
	count := 0
	for scanner.Scan() {
		count++
	}
	if err := scanner.Err(); err != nil {
		fmt.Println("reading input:", err)
	}
	fmt.Printf("%d\n", count)
	ws := bufio.NewScanner(strings.NewReader("  tab\tand em　space "))
	ws.Split(bufio.ScanWords)
	for ws.Scan() {
		fmt.Printf("%q\n", ws.Text())
	}
	// Output:
	// 15
	// "tab"
	// "and"
	// "em"
	// "space"
}

func ExampleScanner_runes() {
	scanner := bufio.NewScanner(strings.NewReader("aé世\xffz"))
	scanner.Split(bufio.ScanRunes)
	for scanner.Scan() {
		fmt.Printf("%q,", scanner.Text())
	}
	fmt.Println()
	bs := bufio.NewScanner(strings.NewReader("ab"))
	bs.Split(bufio.ScanBytes)
	for bs.Scan() {
		fmt.Printf("%q,", bs.Text())
	}
	fmt.Println()
	// Output:
	// "a","é","世","�","z",
	// "a","b",
}

func ExampleScanner_custom() {
	const input = "1234 5678 1234567901234567890"
	scanner := bufio.NewScanner(strings.NewReader(input))
	split := func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		advance, token, err = bufio.ScanWords(data, atEOF)
		if err == nil && token != nil {
			_, err = strconv.ParseInt(string(token), 10, 32)
		}
		return
	}
	scanner.Split(split)
	for scanner.Scan() {
		fmt.Printf("%s\n", scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		fmt.Printf("Invalid input: %s\n", err)
	}
	// Output:
	// 1234
	// 5678
	// Invalid input: strconv.ParseInt: parsing "1234567901234567890": value out of range
}

func ExampleScanner_emptyFinalToken() {
	const input = "1,2,3,4,"
	scanner := bufio.NewScanner(strings.NewReader(input))
	onComma := func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		for i := 0; i < len(data); i++ {
			if data[i] == ',' {
				return i + 1, data[:i], nil
			}
		}
		if !atEOF {
			return 0, nil, nil
		}
		return 0, data, bufio.ErrFinalToken
	}
	scanner.Split(onComma)
	for scanner.Scan() {
		fmt.Printf("%q ", scanner.Text())
	}
	fmt.Println(scanner.Err())
	// Output:
	// "1" "2" "3" "4" "" <nil>
}

func ExampleScanner_earlyStop() {
	onComma := func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		i := bytes.IndexByte(data, ',')
		if i == -1 {
			if !atEOF {
				return 0, nil, nil
			}
			return 0, data, bufio.ErrFinalToken
		}
		if string(data[:i]) == "STOP" {
			return i + 1, nil, bufio.ErrFinalToken
		}
		return i + 1, data[:i], nil
	}
	const input = "1,2,STOP,4,"
	scanner := bufio.NewScanner(strings.NewReader(input))
	scanner.Split(onComma)
	for scanner.Scan() {
		fmt.Printf("Got a token %q\n", scanner.Text())
	}
	fmt.Println(scanner.Err(), scanner.Scan())
	// Output:
	// Got a token "1"
	// Got a token "2"
	// <nil> false
}

func ExampleScanner_Buffer() {
	long := strings.Repeat("x", 100) + "\nok\n"
	scanner := bufio.NewScanner(strings.NewReader(long))
	scanner.Buffer(make([]byte, 0, 16), 64)
	for scanner.Scan() {
		fmt.Println(scanner.Text())
	}
	fmt.Println(scanner.Err(), scanner.Err() == bufio.ErrTooLong)
	fits := bufio.NewScanner(strings.NewReader(long))
	fits.Buffer(make([]byte, 8), 200)
	for fits.Scan() {
		fmt.Println(len(fits.Text()))
	}
	fmt.Println(fits.Err(), bufio.MaxScanTokenSize)
	// Output:
	// bufio.Scanner: token too long true
	// 100
	// 2
	// <nil> 65536
}

func ExampleScanner_errors() {
	neg := bufio.NewScanner(strings.NewReader("abc"))
	neg.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		return -1, data, nil
	})
	fmt.Println(neg.Scan(), neg.Err())
	far := bufio.NewScanner(strings.NewReader("abc"))
	far.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		return len(data) + 1, data, nil
	})
	fmt.Println(far.Scan(), far.Err())
	bad := bufio.NewScanner(strings.NewReader("abc"))
	bad.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		return 0, nil, errors.New("custom split error")
	})
	fmt.Println(bad.Scan(), bad.Err())
	fmt.Println(bufio.ErrBadReadCount)
	fmt.Println(bufio.ErrBufferFull, bufio.ErrNegativeCount)
	fmt.Println(bufio.ErrNegativeAdvance == neg.Err(), bufio.ErrAdvanceTooFar == far.Err())
	// Output:
	// false bufio.Scanner: SplitFunc returns negative advance count
	// false bufio.Scanner: SplitFunc returns advance count beyond input
	// false custom split error
	// bufio.Scanner: Read returned impossible count
	// bufio: buffer full bufio: negative count
	// true true
}

func peekByte(r *bufio.Reader) byte {
	p, _ := r.Peek(1)
	return p[0]
}

func writeTwice(w *bufio.Writer, s string) {
	w.WriteString(s)
	w.WriteString(s)
}

func echoLine(rw *bufio.ReadWriter) {
	line, _ := rw.ReadString('\n')
	rw.WriteString(line)
	rw.Flush()
}

func Example_types() {
	var split bufio.SplitFunc = bufio.ScanLines
	sr := strings.NewReader("a\nb\n")
	sc := bufio.NewScanner(sr)
	sc.Split(split)
	for sc.Scan() {
		fmt.Print(sc.Text(), ";")
	}
	fmt.Println()
	adv, tok, err := bufio.ScanLines([]byte("x\r\ny"), false)
	fmt.Printf("%d %q %v\n", adv, tok, err)
	adv, tok, err = bufio.ScanLines([]byte("partial"), false)
	fmt.Println(adv, tok == nil, err)
	pr := strings.NewReader("peek")
	r := bufio.NewReader(pr)
	fmt.Println(peekByte(r))
	var b bytes.Buffer
	w := bufio.NewWriter(&b)
	writeTwice(w, "ab")
	w.Flush()
	fmt.Println(b.String())
	in := strings.NewReader("echo me\n")
	var out bytes.Buffer
	rw := bufio.NewReadWriter(bufio.NewReader(in), bufio.NewWriter(&out))
	echoLine(rw)
	fmt.Print(out.String())
	// Output:
	// a;b;
	// 3 "x" <nil>
	// 0 true <nil>
	// 112
	// abab
	// echo me
}

var sink int

func BenchmarkScannerLines(b *testing.B) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog\n", 2000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sc := bufio.NewScanner(strings.NewReader(text))
		for sc.Scan() {
			sink += len(sc.Bytes())
		}
	}
}

func BenchmarkReaderReadString(b *testing.B) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog\n", 2000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := bufio.NewReader(strings.NewReader(text))
		for {
			s, err := r.ReadString('\n')
			sink += len(s)
			if err != nil {
				break
			}
		}
	}
}

func BenchmarkWriterWriteString(b *testing.B) {
	for i := 0; i < b.N; i++ {
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		for j := 0; j < 2000; j++ {
			w.WriteString("the quick brown fox jumps over the lazy dog\n")
		}
		w.Flush()
		sink += out.Len()
	}
}
