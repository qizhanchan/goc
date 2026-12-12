package io_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Keep every import used when an example runs alone (scripts/example_output.py).
var _ = bytes.MinRead
var _ = errors.New
var _ = os.Stdout

// memFile is an in-memory file: Read, Write, Seek, Close, ReadAt, WriteAt.
type memFile struct {
	data   []byte
	off    int64
	closed bool
}

func (f *memFile) Read(p []byte) (int, error) {
	if f.off >= int64(len(f.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.data[f.off:])
	f.off += int64(n)
	return n, nil
}

func (f *memFile) Write(p []byte) (int, error) {
	n, err := f.WriteAt(p, f.off)
	f.off += int64(n)
	return n, err
}

func (f *memFile) WriteAt(p []byte, off int64) (int, error) {
	for int64(len(f.data)) < off+int64(len(p)) {
		f.data = append(f.data, '.')
	}
	copy(f.data[off:], p)
	return len(p), nil
}

func (f *memFile) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(f.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (f *memFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += f.off
	case io.SeekEnd:
		offset += int64(len(f.data))
	}
	f.off = offset
	return offset, nil
}

func (f *memFile) Close() error {
	f.closed = true
	return nil
}

func readSome(r io.Reader, n int) string {
	buf := make([]byte, n)
	k, err := r.Read(buf)
	return fmt.Sprintf("%q %v", buf[:k], err)
}

func ExampleCopy() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	n, err := io.Copy(os.Stdout, r)
	fmt.Println(n, err)
	// Output:
	// some io.Reader stream to be read
	// 33 <nil>
}

func ExampleCopyBuffer() {
	r1 := strings.NewReader("first reader\n")
	r2 := strings.NewReader("second reader\n")
	buf := make([]byte, 8)
	if _, err := io.CopyBuffer(os.Stdout, r1, buf); err != nil {
		fmt.Println(err)
	}
	if _, err := io.CopyBuffer(os.Stdout, r2, buf); err != nil {
		fmt.Println(err)
	}
	// Output:
	// first reader
	// second reader
}

func ExampleCopyN() {
	r := strings.NewReader("some io.Reader stream to be read")
	var b strings.Builder
	n, err := io.CopyN(&b, r, 4)
	fmt.Println(b.String())
	fmt.Println(n, err)
	n, err = io.CopyN(&b, r, 100)
	fmt.Println(b.String())
	fmt.Println(n, err, err == io.EOF)
	// Output:
	// some
	// 4 <nil>
	// some io.Reader stream to be read
	// 28 EOF true
}

func ExampleReadAtLeast() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	buf := make([]byte, 14)
	n, err := io.ReadAtLeast(r, buf, 4)
	fmt.Printf("%d %v %s\n", n, err, buf[:n])
	shortBuf := make([]byte, 3)
	_, err = io.ReadAtLeast(r, shortBuf, 4)
	fmt.Println("error:", err, err == io.ErrShortBuffer)
	longBuf := make([]byte, 64)
	n, err = io.ReadAtLeast(r, longBuf, 64)
	fmt.Println("error:", n, err, err == io.ErrUnexpectedEOF)
	n, err = io.ReadAtLeast(r, longBuf, 1)
	fmt.Println("error:", n, err)
	// Output:
	// 14 <nil> some io.Reader
	// error: short buffer true
	// error: 19 unexpected EOF true
	// error: 0 EOF
}

func ExampleReadFull() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	buf := make([]byte, 4)
	n, err := io.ReadFull(r, buf)
	fmt.Printf("%d %v %s\n", n, err, buf)
	longBuf := make([]byte, 64)
	n, err = io.ReadFull(r, longBuf)
	fmt.Println("error:", n, err)
	// Output:
	// 4 <nil> some
	// error: 29 unexpected EOF
}

func ExampleWriteString() {
	n, err := io.WriteString(os.Stdout, "Hello Stdout\n")
	fmt.Println(n, err)
	var b bytes.Buffer
	n, err = io.WriteString(&b, "Hello World")
	fmt.Println(n, err, b.String())
	// Output:
	// Hello Stdout
	// 13 <nil>
	// 11 <nil> Hello World
}

func ExampleLimitReader() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	lr := io.LimitReader(r, 4)
	n, err := io.Copy(os.Stdout, lr)
	fmt.Println()
	fmt.Println(n, err)
	l := io.LimitedReader{R: r, N: 6}
	fmt.Println(readSome(&l, 4), l.N)
	fmt.Println(readSome(&l, 4), l.N)
	fmt.Println(readSome(&l, 4), l.N)
	fmt.Println(readSome(l.R, 3))
	// Output:
	// some
	// 4 <nil>
	// " io." <nil> 2
	// "Re" <nil> 0
	// "" EOF 0
	// "ade" <nil>
}

func ExampleMultiReader() {
	r1 := strings.NewReader("first reader ")
	r2 := strings.NewReader("second reader ")
	r3 := strings.NewReader("third reader\n")
	r := io.MultiReader(r1, r2, r3)
	n, err := io.Copy(os.Stdout, r)
	fmt.Println(n, err)
	e := io.MultiReader()
	fmt.Println(readSome(e, 4))
	// Output:
	// first reader second reader third reader
	// 40 <nil>
	// "" EOF
}

func ExampleTeeReader() {
	var r io.Reader = strings.NewReader("some io.Reader stream to be read\n")
	var buf bytes.Buffer
	r = io.TeeReader(r, &buf)
	b, err := io.ReadAll(r)
	fmt.Printf("%q %v\n", b, err)
	fmt.Printf("%q\n", buf.String())
	// Output:
	// "some io.Reader stream to be read\n" <nil>
	// "some io.Reader stream to be read\n"
}

func ExampleSectionReader() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	s := io.NewSectionReader(r, 5, 17)
	var b strings.Builder
	n, err := io.Copy(&b, s)
	fmt.Printf("%q\n", b.String())
	fmt.Println(n, err, s.Size())
	// Output:
	// "io.Reader stream "
	// 17 <nil> 17
}

func ExampleSectionReader_Read() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	s := io.NewSectionReader(r, 5, 17)
	buf := make([]byte, 9)
	n, err := s.Read(buf)
	fmt.Printf("%s %d %v\n", buf[:n], n, err)
	n, err = s.Read(buf)
	fmt.Printf("%s %d %v\n", buf[:n], n, err)
	n, err = s.Read(buf)
	fmt.Printf("%s %d %v\n", buf[:n], n, err)
	// Output:
	// io.Reader 9 <nil>
	//  stream  8 <nil>
	//  0 EOF
}

func ExampleSectionReader_ReadAt() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	s := io.NewSectionReader(r, 5, 17)
	buf := make([]byte, 6)
	n, err := s.ReadAt(buf, 10)
	fmt.Printf("%s %d %v\n", buf[:n], n, err)
	n, err = s.ReadAt(buf, 14)
	fmt.Printf("%s %d %v\n", buf[:n], n, err)
	n, err = s.ReadAt(buf, 20)
	fmt.Printf("%s %d %v\n", buf[:n], n, err)
	// Output:
	// stream 6 <nil>
	// am  3 EOF
	//  0 EOF
}

func ExampleSectionReader_Seek() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	s := io.NewSectionReader(r, 5, 17)
	pos, err := s.Seek(10, io.SeekStart)
	fmt.Println(pos, err)
	fmt.Println(readSome(s, 100))
	pos, err = s.Seek(-4, io.SeekCurrent)
	fmt.Println(pos, err)
	pos, err = s.Seek(-3, io.SeekEnd)
	fmt.Println(pos, err)
	fmt.Println(readSome(s, 100))
	_, err = s.Seek(-1, io.SeekStart)
	fmt.Println(err)
	_, err = s.Seek(0, 7)
	fmt.Println(err)
	// Output:
	// 10 <nil>
	// "stream " <nil>
	// 13 <nil>
	// 14 <nil>
	// "am " <nil>
	// Seek: invalid offset
	// Seek: invalid whence
}

func ExampleSectionReader_Size() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	s := io.NewSectionReader(r, 5, 17)
	fmt.Println(s.Size())
	_, off, n := s.Outer()
	fmt.Println(off, n)
	inner := io.NewSectionReader(s, 2, 100)
	fmt.Println(inner.Size(), readSome(inner, 100))
	// Output:
	// 17
	// 5 17
	// 100 ".Reader stream " EOF
}

func ExampleOffsetWriter() {
	f := &memFile{data: []byte("0123456789")}
	w := io.NewOffsetWriter(f, 3)
	n, err := w.Write([]byte("ab"))
	fmt.Println(n, err)
	n, err = w.WriteAt([]byte("XY"), 4)
	fmt.Println(n, err)
	pos, err := w.Seek(1, io.SeekCurrent)
	fmt.Println(pos, err)
	n, err = w.Write([]byte("!"))
	fmt.Println(n, err)
	pos, err = w.Seek(0, io.SeekStart)
	fmt.Println(pos, err)
	_, err = w.Seek(0, io.SeekEnd)
	fmt.Println(err)
	_, err = w.WriteAt([]byte("z"), -1)
	fmt.Println(err)
	n, err = w.WriteAt([]byte("tail"), 9)
	fmt.Println(n, err)
	fmt.Println(string(f.data))
	// Output:
	// 2 <nil>
	// 2 <nil>
	// 3 <nil>
	// 1 <nil>
	// 0 <nil>
	// Seek: invalid whence
	// Seek: invalid offset
	// 4 <nil>
	// 012ab5!XY9..tail
}

func ExampleMultiWriter() {
	r := strings.NewReader("some io.Reader stream to be read\n")
	var buf1, buf2 bytes.Buffer
	w := io.MultiWriter(&buf1, &buf2)
	n, err := io.Copy(w, r)
	fmt.Println(n, err)
	k, err := io.WriteString(w, "more\n")
	fmt.Println(k, err)
	fmt.Print(buf1.String())
	fmt.Print(buf2.String())
	// Output:
	// 33 <nil>
	// 5 <nil>
	// some io.Reader stream to be read
	// more
	// some io.Reader stream to be read
	// more
}

func ExamplePipe() {
	r, w := io.Pipe()
	go func() {
		fmt.Fprint(w, "some io.Reader stream to be read\n")
		w.Close()
	}()
	n, err := io.Copy(os.Stdout, r)
	fmt.Println(n, err)
	// Output:
	// some io.Reader stream to be read
	// 33 <nil>
}

func ExamplePipe_errors() {
	r, w := io.Pipe()
	done := make(chan bool)
	go func() {
		w.Write([]byte("abc"))
		w.CloseWithError(errors.New("boom"))
		w.CloseWithError(errors.New("ignored"))
		done <- true
	}()
	buf := make([]byte, 2)
	for {
		n, err := r.Read(buf)
		fmt.Printf("%q %v\n", buf[:n], err)
		if err != nil {
			break
		}
	}
	<-done
	r.Close()
	_, err := w.Write([]byte("x"))
	fmt.Println(err, err == io.ErrClosedPipe)

	r2, w2 := io.Pipe()
	r2.CloseWithError(errors.New("reader gone"))
	_, err = w2.Write([]byte("x"))
	fmt.Println(err)
	_, err = r2.Read(buf)
	fmt.Println(err)
	w2.Close()
	r3, w3 := io.Pipe()
	w3.Close()
	_, err = r3.Read(buf)
	fmt.Println(err)
	_, err = w3.Write([]byte("x"))
	fmt.Println(err)
	// Output:
	// "ab" <nil>
	// "c" <nil>
	// "" boom
	// io: read/write on closed pipe true
	// reader gone
	// io: read/write on closed pipe
	// EOF
	// io: read/write on closed pipe
}

func ExampleReadAll() {
	r := strings.NewReader("Go is a general-purpose language designed with systems programming in mind.")
	b, err := io.ReadAll(r)
	fmt.Printf("%s %v\n", b, err)
	big := strings.NewReader(strings.Repeat("0123456789", 1000))
	b, err = io.ReadAll(big)
	fmt.Println(len(b), err, string(b[9990:]))
	// Output:
	// Go is a general-purpose language designed with systems programming in mind. <nil>
	// 10000 <nil> 0123456789
}

func ExampleNopCloser() {
	r := strings.NewReader("nop closer")
	rc := io.NopCloser(r)
	fmt.Println(readSome(rc, 3))
	fmt.Println(rc.Close())
	// Output:
	// "nop" <nil>
	// <nil>
}

func ExampleDiscard() {
	r := strings.NewReader("discarded data")
	n, err := io.Copy(io.Discard, r)
	fmt.Println(n, err)
	k, err := io.WriteString(io.Discard, "abc")
	fmt.Println(k, err)
	k, err = io.Discard.Write([]byte("hello"))
	fmt.Println(k, err)
	// Output:
	// 14 <nil>
	// 3 <nil>
	// 5 <nil>
}

func Example_errors() {
	fmt.Println(io.EOF)
	fmt.Println(io.ErrUnexpectedEOF)
	fmt.Println(io.ErrShortWrite)
	fmt.Println(io.ErrShortBuffer)
	fmt.Println(io.ErrNoProgress)
	fmt.Println(io.ErrClosedPipe)
	fmt.Println(io.SeekStart, io.SeekCurrent, io.SeekEnd)
	// Output:
	// EOF
	// unexpected EOF
	// short write
	// short buffer
	// multiple Read calls return no data or error
	// io: read/write on closed pipe
	// 0 1 2
}

// The interfaces, each used through a function taking it.

func useByteScanner(r io.ByteScanner) {
	c, err := r.ReadByte()
	fmt.Println(c, err)
	fmt.Println(r.UnreadByte())
	c, err = r.ReadByte()
	fmt.Println(c, err)
}

func useByteReader(r io.ByteReader) {
	c, err := r.ReadByte()
	fmt.Println(c, err)
}

func useRuneScanner(r io.RuneScanner) {
	c, size, err := r.ReadRune()
	fmt.Println(string(c), size, err)
	fmt.Println(r.UnreadRune())
}

func useRuneReader(r io.RuneReader) {
	c, size, err := r.ReadRune()
	fmt.Println(string(c), size, err)
}

func useByteWriter(w io.ByteWriter) {
	fmt.Println(w.WriteByte('!'))
}

func useStringWriter(w io.StringWriter) {
	n, err := w.WriteString("str")
	fmt.Println(n, err)
}

func useReaderAt(r io.ReaderAt) {
	buf := make([]byte, 3)
	n, err := r.ReadAt(buf, 2)
	fmt.Println(string(buf[:n]), err)
}

func useWriterAt(w io.WriterAt) {
	n, err := w.WriteAt([]byte("AT"), 1)
	fmt.Println(n, err)
}

func useWriterTo(w io.WriterTo) {
	var b strings.Builder
	n, err := w.WriteTo(&b)
	fmt.Println(b.String())
	fmt.Println(n, err)
}

func useReaderFrom(r io.ReaderFrom) {
	n, err := r.ReadFrom(strings.NewReader("from"))
	fmt.Println(n, err)
}

func useSeeker(s io.Seeker) {
	pos, err := s.Seek(1, io.SeekStart)
	fmt.Println(pos, err)
}

func useCloser(c io.Closer) {
	fmt.Println(c.Close())
}

func useReadWriter(rw io.ReadWriter) {
	rw.Write([]byte("rw"))
	fmt.Println(readSome(rw, 10))
}

func useReadCloser(rc io.ReadCloser) {
	fmt.Println(readSome(rc, 2), rc.Close())
}

func useWriteCloser(wc io.WriteCloser) {
	n, err := wc.Write([]byte("wc"))
	fmt.Println(n, err, wc.Close())
}

func useReadWriteCloser(rwc io.ReadWriteCloser) {
	rwc.Write([]byte("+"))
	fmt.Println(readSome(rwc, 2), rwc.Close())
}

func useReadSeeker(rs io.ReadSeeker) {
	rs.Seek(0, io.SeekStart)
	fmt.Println(readSome(rs, 3))
}

func useReadSeekCloser(rsc io.ReadSeekCloser) {
	rsc.Seek(-2, io.SeekEnd)
	fmt.Println(readSome(rsc, 3), rsc.Close())
}

func useWriteSeeker(ws io.WriteSeeker) {
	ws.Seek(0, io.SeekEnd)
	n, err := ws.Write([]byte("ws"))
	fmt.Println(n, err)
}

func useReadWriteSeeker(rws io.ReadWriteSeeker) {
	rws.Seek(0, io.SeekStart)
	rws.Write([]byte("R"))
	fmt.Println(readSome(rws, 3))
}

func ExampleReader() {
	sr := strings.NewReader("hhéllo")
	useByteScanner(sr)
	useByteReader(sr)
	useRuneScanner(sr)
	useRuneReader(sr)
	useReaderAt(sr)
	useSeeker(sr)
	useWriterTo(sr)
	var b bytes.Buffer
	useByteWriter(&b)
	useStringWriter(&b)
	useReaderFrom(&b)
	useReadWriter(&b)
	fmt.Println(b.String())
	f := &memFile{data: []byte("0123456789")}
	useWriterAt(f)
	useCloser(f)
	useReadCloser(f)
	useWriteCloser(f)
	useReadWriteCloser(f)
	useReadSeeker(f)
	useReadSeekCloser(f)
	useWriteSeeker(f)
	useReadWriteSeeker(f)
	fmt.Println(string(f.data), f.closed)
	// Output:
	// 104 <nil>
	// <nil>
	// 104 <nil>
	// 104 <nil>
	// é 2 <nil>
	// <nil>
	// é 2 <nil>
	// él <nil>
	// 1 <nil>
	// héllo
	// 6 <nil>
	// <nil>
	// 3 <nil>
	// 4 <nil>
	// "!strfromrw" <nil>
	//
	// 2 <nil>
	// <nil>
	// "0A" <nil> <nil>
	// 2 <nil> <nil>
	// "56" <nil> <nil>
	// "0Aw" <nil>
	// "89" <nil> <nil>
	// 2 <nil>
	// "Awc" <nil>
	// RAwc+56789ws true
}

func sectionSize(s *io.SectionReader) int64 { return s.Size() }

func offsetSeek(o *io.OffsetWriter) int64 {
	pos, _ := o.Seek(2, io.SeekStart)
	return pos
}

func closePipe(r *io.PipeReader, w *io.PipeWriter) {
	fmt.Println(w.Close(), r.Close())
}

func writeTo(w io.Writer, s string) {
	n, err := w.Write([]byte(s))
	fmt.Println(n, err)
}

func Example_types() {
	var b bytes.Buffer
	writeTo(&b, "via io.Writer")
	fmt.Println(b.String())
	r := strings.NewReader("0123456789")
	s := io.NewSectionReader(r, 2, 5)
	fmt.Println(sectionSize(s))
	f := &memFile{data: []byte("abcdef")}
	o := io.NewOffsetWriter(f, 1)
	fmt.Println(offsetSeek(o))
	pr, pw := io.Pipe()
	closePipe(pr, pw)
	// Output:
	// 13 <nil>
	// via io.Writer
	// 5
	// 2
	// <nil> <nil>
}
