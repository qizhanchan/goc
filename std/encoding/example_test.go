package encoding_test

import (
	"encoding"
	"errors"
	"fmt"
)

type Point struct {
	X, Y byte
}

func (p *Point) MarshalBinary() ([]byte, error) {
	return []byte{p.X, p.Y}, nil
}

func (p *Point) UnmarshalBinary(data []byte) error {
	if len(data) != 2 {
		return errors.New("point: bad length")
	}
	p.X = data[0]
	p.Y = data[1]
	return nil
}

func (p *Point) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, p.X)
	b = append(b, p.Y)
	return b, nil
}

func (p *Point) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("(%d,%d)", p.X, p.Y)), nil
}

func (p *Point) UnmarshalText(text []byte) error {
	if len(text) != 5 {
		return errors.New("point: bad text")
	}
	p.X = text[1] - '0'
	p.Y = text[3] - '0'
	return nil
}

func (p *Point) AppendText(b []byte) ([]byte, error) {
	t, _ := p.MarshalText()
	for _, c := range t {
		b = append(b, c)
	}
	return b, nil
}

func roundTrip(m encoding.BinaryMarshaler, u encoding.BinaryUnmarshaler) {
	data, err := m.MarshalBinary()
	fmt.Println("binary", data, err)
	fmt.Println(u.UnmarshalBinary(data[:]), u.UnmarshalBinary([]byte("xyz")))
}

func text(m encoding.TextMarshaler, u encoding.TextUnmarshaler) {
	data, err := m.MarshalText()
	fmt.Println("text", string(data), err)
	fmt.Println(u.UnmarshalText([]byte("(7,8)")), u.UnmarshalText([]byte("?")))
}

func appenders(a encoding.BinaryAppender, t encoding.TextAppender) {
	b, _ := a.AppendBinary([]byte{9})
	fmt.Println("append binary", b)
	s, _ := t.AppendText([]byte("p="))
	fmt.Println("append text", string(s))
}

func Example() {
	p := Point{X: 3, Y: 4}
	var q Point
	roundTrip(&p, &q)
	fmt.Println(q.X, q.Y)
	text(&p, &q)
	fmt.Println(q.X, q.Y)
	r := p
	appenders(&p, &r)
	// Output:
	// binary [3 4] <nil>
	// <nil> point: bad length
	// 3 4
	// text (3,4) <nil>
	// <nil> point: bad text
	// 7 8
	// append binary [9 3 4]
	// append text p=(3,4)
}
