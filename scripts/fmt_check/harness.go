// Checks goc fmt (compiler/goc_format.goc, which is also Go) against gofmt on a
// tree of gofmt-formatted Go files: "same" formats each file and expects no
// change; "scramble" strips each file's indentation, adds trailing spaces
// and blank lines, and expects the formatter to give the original back. Run
// by scripts/fmt_check.sh.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// goc's Vec[T], as far as format.goc uses it.
type Vec[T any] = []T

// The share of files allowed to differ, in percent: what gofmt decides from
// the syntax tree (indentation by operator precedence, comments' intent).
var limits = map[string]float64{"same": 1, "scramble": 3}

func scramble(src string) string {
	lex := lexCode
	var b strings.Builder
	lines := strings.Split(src, "\n")
	for i, t := range lines {
		l := fmtScan(t, &lex)
		if !l.verbatim {
			t = strings.TrimLeft(t, " \t")
			if i%7 == 3 {
				t = t + "  "
			}
		}
		b.WriteString(t)
		if i < len(lines)-1 {
			b.WriteString("\n")
		}
		if i%11 == 5 && !l.verbatim && lex == lexCode && l.blank {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func firstDiff(a, b string) string {
	al := strings.Split(a, "\n")
	bl := strings.Split(b, "\n")
	for i := 0; i < len(al) && i < len(bl); i++ {
		if al[i] != bl[i] {
			lo := i - 2
			if lo < 0 {
				lo = 0
			}
			s := ""
			for k := lo; k <= i; k++ {
				s += fmt.Sprintf("  want %q\n", al[k])
			}
			return s + fmt.Sprintf("  got  %q\n", bl[i])
		}
	}
	return fmt.Sprintf("  lengths %d %d\n", len(al), len(bl))
}

func main() {
	mode := os.Args[1]
	files := []string{}
	for _, root := range os.Args[2:] {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && strings.HasSuffix(p, ".go") && !strings.Contains(p, "testdata") {
				files = append(files, p)
			}
			return nil
		})
	}
	bad := 0
	shown := 0
	for _, f := range files {
		b, _ := os.ReadFile(f)
		src := string(b)
		in := src
		if mode == "scramble" {
			in = scramble(src)
		}
		got := Format(in)
		if got != src {
			bad++
			if shown < 10 {
				shown++
				fmt.Printf("%s\n%s", f, firstDiff(src, got))
			}
		}
	}
	share := 100 * float64(bad) / float64(len(files))
	fmt.Printf("%s: %d/%d files differ (%.1f%%, limit %.0f%%)\n", mode, bad, len(files), share, limits[mode])
	if share > limits[mode] {
		os.Exit(1)
	}
}
