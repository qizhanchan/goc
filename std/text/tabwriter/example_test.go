package tabwriter_test

import (
	"fmt"
	"strings"
	"testing"
	"text/tabwriter"
)

func ExampleWriter_Init() {
	var out strings.Builder
	w := new(tabwriter.Writer)

	// Format in tab-separated columns with a tab stop of 8.
	w.Init(&out, 0, 8, 0, '\t', 0)
	fmt.Fprintln(w, "a\tb\tc\td\t.")
	fmt.Fprintln(w, "123\t12345\t1234567\t123456789\t.")
	fmt.Fprintln(w)
	w.Flush()

	// Format right-aligned in space-separated columns of minimal width 5
	// and at least one blank of padding (so wider column entries do not
	// touch each other).
	w.Init(&out, 5, 0, 1, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "a\tb\tc\td\t.")
	fmt.Fprintln(w, "123\t12345\t1234567\t123456789\t.")
	fmt.Fprintln(w)
	w.Flush()
	fmt.Print(out.String())
	// Output:
	// a	b	c	d		.
	// 123	12345	1234567	123456789	.
	//
	//     a     b       c         d.
	//   123 12345 1234567 123456789.
}

func Example_elastic() {
	var out strings.Builder
	// Observe how the b's and the d's, despite appearing in the
	// second cell of each line, belong to different columns.
	w := tabwriter.NewWriter(&out, 0, 0, 1, '.', tabwriter.AlignRight|tabwriter.Debug)
	fmt.Fprintln(w, "a\tb\tc")
	fmt.Fprintln(w, "aa\tbb\tcc")
	fmt.Fprintln(w, "aaa\t") // trailing tab
	fmt.Fprintln(w, "aaaa\tdddd\teeee")
	w.Flush()
	fmt.Print(out.String())
	// Output:
	// ....a|..b|c
	// ...aa|.bb|cc
	// ..aaa|
	// .aaaa|.dddd|eeee
}

func Example_trailingTab() {
	var out strings.Builder
	// Observe that the third line has no trailing tab,
	// so its final cell is not part of an aligned column.
	const padding = 3
	w := tabwriter.NewWriter(&out, 0, 0, padding, '-', tabwriter.AlignRight|tabwriter.Debug)
	fmt.Fprintln(w, "a\tb\taligned\t")
	fmt.Fprintln(w, "aa\tbb\taligned\t")
	fmt.Fprintln(w, "aaa\tbbb\tunaligned") // no trailing tab
	fmt.Fprintln(w, "aaaa\tbbbb\taligned\t")
	w.Flush()
	fmt.Print(out.String())
	// Output:
	// ------a|------b|---aligned|
	// -----aa|-----bb|---aligned|
	// ----aaa|----bbb|unaligned
	// ---aaaa|---bbbb|---aligned|
}

func Example_flags() {
	var out strings.Builder
	w := tabwriter.NewWriter(&out, 4, 8, 2, ' ', tabwriter.DiscardEmptyColumns|tabwriter.FilterHTML)
	fmt.Fprintln(w, "x\t\ty")
	fmt.Fprintln(w, "<b>bold</b>\t&amp;\tz")
	fmt.Fprintln(w, "日本語\tü\tend")
	w.Flush()
	w2 := tabwriter.NewWriter(&out, 0, 4, 1, '.', tabwriter.TabIndent|tabwriter.StripEscape)
	fmt.Fprintln(w2, "\t\tindented\tcol")
	fmt.Fprintln(w2, "\tone\t\xff\tescaped\t\xff\tcol")
	fmt.Fprintf(w2, "section\fnext\tline\n")
	w2.Write([]byte("written\tdirectly\n"))
	w2.Flush()
	w3 := tabwriter.NewWriter(&out, 0, 8, 1, ' ', tabwriter.Debug)
	fmt.Fprintln(w3, "a\tb")
	fmt.Fprintf(w3, "c\td\f")
	fmt.Fprintln(w3, "e\tf")
	w3.Flush()
	fmt.Printf("%q\n", out.String())
	fmt.Println(string(tabwriter.Escape) == "\xff")
	// Output:
	// "x         y\n<b>bold</b>  &amp;   z\n日本語   ü   end\n\t\tindented..col\n\tone.\tescaped\t.col\nsection\nnext....line\nwritten.directly\na |b\nc |d\n---\ne |f\n"
	// false
}

func BenchmarkTable(b *testing.B) {
	line := []byte("alpha\tbeta\tgamma\tdelta\n")
	for i := 0; i < b.N; i++ {
		var out strings.Builder
		w := tabwriter.NewWriter(&out, 0, 8, 1, ' ', 0)
		for j := 0; j < 20; j++ {
			w.Write(line)
		}
		w.Flush()
	}
}
