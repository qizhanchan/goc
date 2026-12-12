// Runs goc vet's checks (compiler/goc_vet.goc, which is also Go) over trees of Go
// files and prints file:line: message for each finding. Run by
// scripts/vet_check.sh.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// goc's Vec[T], as far as vet.goc uses it.
type Vec[T any] = []T

func main() {
	files := []string{}
	for _, root := range os.Args[1:] {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && strings.HasSuffix(p, ".go") && !strings.Contains(p, "testdata") {
				files = append(files, p)
			}
			return nil
		})
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		for _, x := range Vet(string(b)) {
			fmt.Printf("%s:%d: %s\n", f, x.Line, x.Message)
		}
	}
}
