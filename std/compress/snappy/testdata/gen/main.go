// Command gen writes the golden blocks the goc snappy tests read, and checks
// the blocks the goc tests write:
//
//	go run .          writes ../go/*.snappy with github.com/golang/snappy
//	go run . -verify  decodes ../goc/*.snappy with github.com/golang/snappy
//
// Each file is <input>.snappy, one raw Snappy block; the inputs are
// generated (inputs.go).
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/golang/snappy"
)

func main() {
	verify := flag.Bool("verify", false, "decode ../goc/*.snappy and compare with the inputs")
	flag.Parse()
	if *verify {
		os.Exit(verifyGoc())
	}
	write()
}

func write() {
	dir := filepath.Join("..", "go")
	must(os.MkdirAll(dir, 0o755))
	for _, in := range inputs() {
		must(os.WriteFile(filepath.Join(dir, in.name+".snappy"), snappy.Encode(nil, in.data), 0o644))
	}
}

func verifyGoc() int {
	files, err := filepath.Glob(filepath.Join("..", "goc", "*.snappy"))
	must(err)
	sort.Strings(files)
	if len(files) == 0 {
		fmt.Println("no ../goc/*.snappy: run the goc tests with SNAPPY_WRITE_GOLDEN=1 first")
		return 1
	}
	bad := 0
	for _, f := range files {
		comp, err := os.ReadFile(f)
		must(err)
		base := filepath.Base(f)
		want := inputByName(base[:strings.IndexByte(base, '.')])
		got, err := snappy.Decode(nil, comp)
		switch {
		case err != nil:
			fmt.Printf("FAIL %s: %v\n", base, err)
			bad++
		case !bytes.Equal(got, want):
			fmt.Printf("FAIL %s: decoded %d bytes, want %d\n", base, len(got), len(want))
			bad++
		case !bytes.Equal(comp, snappy.Encode(nil, want)):
			fmt.Printf("FAIL %s: decodes, but golang/snappy encodes it differently\n", base)
			bad++
		default:
			fmt.Printf("ok   %s (%d -> %d bytes)\n", base, len(want), len(comp))
		}
	}
	if bad > 0 {
		return 1
	}
	return 0
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
