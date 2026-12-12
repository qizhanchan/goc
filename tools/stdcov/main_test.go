package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Comments and strings are not uses, a selector
// counts only for a type the file reaches, `_ = x` uses nothing, and stubs
// are not implemented.
const fooSrc = `package foo

import "errors"

var errNo = errors.New("foo: not supported")

// A is a type.
type A struct {
	Name string
	// Size (not implemented).
	Size int
}

type B struct{}

func NewA() *A { return &A{} }

func (a *A) Close() error { return nil }

func (b *B) Close() error { return nil }

func (b *B) Len() int { return 0 }

// Dial is not supported: goc has none. It returns an error.
func Dial() error { return errNo }

func Panics() { panic("todo") }

func Real() int {
	x := 1
	return x
}

const C = 1
`

const barSrc = `package bar

type Thing struct{}

func (t *Thing) Close() error { return nil }
`

const testSrc = `package foo_test

import (
	"bar"
	"foo"
)

// foo.Real() in a comment is not a use; neither is "foo.C" in a string.
var _ = foo.C

func ExampleA() {
	a := foo.NewA()
	a.Close()
	s := "B.Len foo.Real"
	_ = s
	var t bar.Thing
	t.Close()
	_ = foo.Dial()
}
`

func TestCounting(t *testing.T) {
	root := t.TempDir()
	write := func(rel, src string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("std/foo/foo.goc", fooSrc)
	write("std/bar/bar.goc", barSrc)
	write("std/foo/example_test.goc", testSrc)

	d := gocDecls(root, "foo")
	for _, k := range []string{"type A", "type B", "func NewA", "method A.Close", "method B.Close",
		"method B.Len", "field A.Name", "field A.Size", "func Dial", "func Panics", "func Real", "const C"} {
		if !d.have[k] {
			t.Errorf("not declared: %s", k)
		}
	}
	for k, want := range map[string]bool{
		"func Dial": true, "func Panics": true, "field A.Size": true,
		"func Real": false, "method A.Close": false, "field A.Name": false,
	} {
		if d.stub[k] != want {
			t.Errorf("stub[%s] = %v, want %v", k, d.stub[k], want)
		}
	}

	tested := map[string]bool{}
	for _, f := range testFiles(root) {
		testedKeys("foo", d, f.uses, tested)
	}
	for k, want := range map[string]bool{
		"func NewA":      true,  // called
		"method A.Close": true,  // .Close on an A (reached through NewA)
		"method B.Close": false, // .Close, but B is never reached
		"method B.Len":   false, // only in a string
		"func Real":      false, // only in a comment and a string
		"const C":        false, // var _ = foo.C
		"func Dial":      false, // _ = foo.Dial()
	} {
		if tested[k] != want {
			t.Errorf("tested[%s] = %v, want %v", k, tested[k], want)
		}
	}
}
