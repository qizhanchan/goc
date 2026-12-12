package path_test

import (
	"errors"
	"fmt"
	"path"
)

func Example() {
	for _, p := range []string{"", ".", "..", "/", "//", "abc", "abc/def", "a/b/c/", "/../abc", "a/../../b", "a//b/./c/..", "/a/b/../../..", "../../x/./y", "abc/./../def", "a/b/c/../../../..", "./a/./b/./"} {
		d, f := path.Split(p)
		fmt.Printf("%q clean=%q base=%q dir=%q ext=%q abs=%v split=(%q,%q)\n", p, path.Clean(p), path.Base(p), path.Dir(p), path.Ext(p), path.IsAbs(p), d, f)
	}
	fmt.Printf("%q %q %q %q %q\n", path.Join("a", "b", "c"), path.Join("a", "", "../b"), path.Join("", ""), path.Join("/", "x/", "/y"), path.Join())
	fmt.Println(path.Ext("file.tar.gz"), path.Ext("dir.d/file"), path.Ext(".hidden"))

	pats := []string{"abc", "*", "*c", "a*", "a*/b", "a*b*c*d*e*/f", "ab[c]", "ab[b-d]", "ab[^c]", "ab[^b-d]", "a?c", "a\\*b", "a[", "a[^", "[]a]", "[-]", "[x-]", "*x", "a*?", "[\\]]", "x[a-c]?y", "*[!]", "a\\", "[α-ω]x"}
	names := []string{"abc", "a/b", "xyz", "abxbbxdbxebxczzx/f", "a*b", "]", "-", "xby", "aaaaa", "βx", "a"}
	for _, p := range pats {
		fmt.Print(p, ":")
		for _, n := range names {
			ok, err := path.Match(p, n)
			if err != nil {
				fmt.Print(" ERR(", errors.Is(err, path.ErrBadPattern), ")")
				break
			}
			if ok {
				fmt.Print(" ", n)
			}
		}
		fmt.Println()
	}
	fmt.Println(path.ErrBadPattern)

	// Larger: clean many generated paths.
	total := 0
	for i := 0; i < 200000; i++ {
		p := "/usr//local/./lib/../share/" + fmt.Sprint(i%97) + "/x/../y.txt"
		total += len(path.Clean(p)) + len(path.Base(p)) + len(path.Ext(p))
	}
	fmt.Println("big", total)
	// Output:
	// "" clean="." base="." dir="." ext="" abs=false split=("","")
	// "." clean="." base="." dir="." ext="." abs=false split=("",".")
	// ".." clean=".." base=".." dir="." ext="." abs=false split=("","..")
	// "/" clean="/" base="/" dir="/" ext="" abs=true split=("/","")
	// "//" clean="/" base="/" dir="/" ext="" abs=true split=("//","")
	// "abc" clean="abc" base="abc" dir="." ext="" abs=false split=("","abc")
	// "abc/def" clean="abc/def" base="def" dir="abc" ext="" abs=false split=("abc/","def")
	// "a/b/c/" clean="a/b/c" base="c" dir="a/b/c" ext="" abs=false split=("a/b/c/","")
	// "/../abc" clean="/abc" base="abc" dir="/" ext="" abs=true split=("/../","abc")
	// "a/../../b" clean="../b" base="b" dir=".." ext="" abs=false split=("a/../../","b")
	// "a//b/./c/.." clean="a/b" base=".." dir="a/b/c" ext="." abs=false split=("a//b/./c/","..")
	// "/a/b/../../.." clean="/" base=".." dir="/" ext="." abs=true split=("/a/b/../../","..")
	// "../../x/./y" clean="../../x/y" base="y" dir="../../x" ext="" abs=false split=("../../x/./","y")
	// "abc/./../def" clean="def" base="def" dir="." ext="" abs=false split=("abc/./../","def")
	// "a/b/c/../../../.." clean=".." base=".." dir="." ext="." abs=false split=("a/b/c/../../../","..")
	// "./a/./b/./" clean="a/b" base="." dir="a/b" ext="" abs=false split=("./a/./b/./","")
	// "a/b/c" "b" "" "/x/y" ""
	// .gz  .hidden
	// abc: abc
	// *: abc xyz a*b ] - xby aaaaa βx a
	// *c: abc
	// a*: abc a*b aaaaa a
	// a*/b: a/b
	// a*b*c*d*e*/f:
	// ab[c]: abc
	// ab[b-d]: abc
	// ab[^c]:
	// ab[^b-d]:
	// a?c: abc
	// a\*b: a*b
	// a[: ERR(true)
	// a[^: ERR(true)
	// []a]: ERR(true)
	// [-]: ERR(true)
	// [x-]: ERR(true)
	// *x: βx
	// a*?: abc a*b aaaaa
	// [\]]: ]
	// x[a-c]?y:
	// *[!]:
	// a\: ERR(true)
	// [α-ω]x: βx
	// syntax error in pattern
	// big 6779380
}
