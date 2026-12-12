package filepath_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var _ = errors.New
var _ = fs.ModeDir
var _ = os.Getpid
var _ = strings.Join

func ExampleSplitList() {
	fmt.Println("On Unix:", filepath.SplitList("/a/b/c:/usr/bin"), len(filepath.SplitList("")))
	// Output:
	// On Unix: [/a/b/c /usr/bin] 0
}

func ExampleRel() {
	paths := []string{
		"/a/b/c",
		"/b/c",
		"./b/c",
		"/a",
		"/a/../a/x/y",
	}
	base := "/a"

	fmt.Println("On Unix:")
	for _, p := range paths {
		rel, err := filepath.Rel(base, p)
		fmt.Printf("%q: %q %v\n", p, rel, err)
	}
	rel, err := filepath.Rel("a/b", "a/c/d")
	fmt.Printf("%q %v\n", rel, err)
	// Output:
	// On Unix:
	// "/a/b/c": "b/c" <nil>
	// "/b/c": "../b/c" <nil>
	// "./b/c": "" Rel: can't make ./b/c relative to /a
	// "/a": "." <nil>
	// "/a/../a/x/y": "x/y" <nil>
	// "../c/d" <nil>
}

func ExampleSplit() {
	paths := []string{
		"/home/arnie/amelia.jpg",
		"/mnt/photos/",
		"rabbit.jpg",
		"/usr/local//go",
	}
	fmt.Println("On Unix:")
	for _, p := range paths {
		dir, file := filepath.Split(p)
		fmt.Printf("input: %q\n\tdir: %q\n\tfile: %q\n", p, dir, file)
	}
	// Output:
	// On Unix:
	// input: "/home/arnie/amelia.jpg"
	// 	dir: "/home/arnie/"
	// 	file: "amelia.jpg"
	// input: "/mnt/photos/"
	// 	dir: "/mnt/photos/"
	// 	file: ""
	// input: "rabbit.jpg"
	// 	dir: ""
	// 	file: "rabbit.jpg"
	// input: "/usr/local//go"
	// 	dir: "/usr/local//"
	// 	file: "go"
}

func ExampleJoin() {
	fmt.Println("On Unix:")
	fmt.Println(filepath.Join("a", "b", "c"))
	fmt.Println(filepath.Join("a", "b/c"))
	fmt.Println(filepath.Join("a/b", "c"))
	fmt.Println(filepath.Join("a/b", "/c"))
	fmt.Println(filepath.Join("a/b", "../../../xyz"))
	fmt.Printf("%q %q\n", filepath.Join(), filepath.Join("", ""))
	// Output:
	// On Unix:
	// a/b/c
	// a/b/c
	// a/b/c
	// a/b/c
	// ../xyz
	// "" ""
}

func ExampleMatch() {
	fmt.Println("On Unix:")
	pats := [][2]string{
		{"/home/catch/*", "/home/catch/foo"},
		{"/home/catch/*", "/home/catch/foo/bar"},
		{"/home/?opher", "/home/gopher"},
		{"/home/\\*", "/home/*"},
		{"[", "x"},
	}
	for _, p := range pats {
		ok, err := filepath.Match(p[0], p[1])
		fmt.Println(ok, err, err == filepath.ErrBadPattern)
	}
	// Output:
	// On Unix:
	// true <nil> false
	// false <nil> false
	// true <nil> false
	// true <nil> false
	// false syntax error in pattern true
}

func ExampleBase() {
	fmt.Println("On Unix:")
	fmt.Println(filepath.Base("/foo/bar/baz.js"))
	fmt.Println(filepath.Base("/foo/bar/baz"))
	fmt.Println(filepath.Base("/foo/bar/baz/"))
	fmt.Println(filepath.Base("dev.txt"))
	fmt.Println(filepath.Base("../todo.txt"))
	fmt.Println(filepath.Base(".."))
	fmt.Println(filepath.Base("."))
	fmt.Println(filepath.Base("/"))
	fmt.Println(filepath.Base(""))
	// Output:
	// On Unix:
	// baz.js
	// baz
	// baz
	// dev.txt
	// todo.txt
	// ..
	// .
	// /
	// .
}

func ExampleDir() {
	fmt.Println("On Unix:")
	fmt.Println(filepath.Dir("/foo/bar/baz.js"))
	fmt.Println(filepath.Dir("/foo/bar/baz"))
	fmt.Println(filepath.Dir("/foo/bar/baz/"))
	fmt.Println(filepath.Dir("/dirty//path///"))
	fmt.Println(filepath.Dir("dev.txt"))
	fmt.Println(filepath.Dir("../todo.txt"))
	fmt.Println(filepath.Dir(".."))
	fmt.Println(filepath.Dir("."))
	fmt.Println(filepath.Dir("/"))
	fmt.Println(filepath.Dir(""))
	// Output:
	// On Unix:
	// /foo/bar
	// /foo/bar
	// /foo/bar/baz
	// /dirty/path
	// .
	// ..
	// .
	// .
	// /
	// .
}

func ExampleIsAbs() {
	fmt.Println("On Unix:")
	fmt.Println(filepath.IsAbs("/home/gopher"))
	fmt.Println(filepath.IsAbs(".bashrc"))
	fmt.Println(filepath.IsAbs(".."))
	fmt.Println(filepath.IsAbs("."))
	fmt.Println(filepath.IsAbs("/"))
	fmt.Println(filepath.IsAbs(""))
	// Output:
	// On Unix:
	// true
	// false
	// false
	// false
	// true
	// false
}

func ExampleExt() {
	fmt.Printf("No dots: %q\n", filepath.Ext("index"))
	fmt.Printf("One dot: %q\n", filepath.Ext("index.js"))
	fmt.Printf("Two dots: %q\n", filepath.Ext("main.test.js"))
	// Output:
	// No dots: ""
	// One dot: ".js"
	// Two dots: ".js"
}

func ExampleClean() {
	for _, p := range []string{"", "a//b/./c/..", "/../x", "a/../../b", "./"} {
		fmt.Printf("%q -> %q\n", p, filepath.Clean(p))
	}
	fmt.Println(filepath.ToSlash("a/b"), filepath.FromSlash("a/b"), filepath.VolumeName("/x/y") == "")
	fmt.Println(filepath.HasPrefix("/usr/lib", "/usr"), filepath.Separator == '/', filepath.ListSeparator == ':')
	// Output:
	// "" -> "."
	// "a//b/./c/.." -> "a/b"
	// "/../x" -> "/x"
	// "a/../../b" -> "../b"
	// "./" -> "."
	// a/b a/b true
	// true true true
}

func ExampleIsLocal() {
	for _, p := range []string{"a", "a/b", "", "/a", "..", "../a", "a/../..", "a/../b", "./a"} {
		fmt.Printf("%q %v\n", p, filepath.IsLocal(p))
	}
	for _, p := range []string{"a/b", "a/../b", "/a", "a\x00b"} {
		s, err := filepath.Localize(p)
		fmt.Printf("%q %q %v\n", p, s, err)
	}
	// Output:
	// "a" true
	// "a/b" true
	// "" false
	// "/a" false
	// ".." false
	// "../a" false
	// "a/../.." false
	// "a/../b" true
	// "./a" true
	// "a/b" "a/b" <nil>
	// "a/../b" "" invalid path
	// "/a" "" invalid path
	// "a\x00b" "" invalid path
}

func ExampleAbs() {
	wd, _ := os.Getwd()
	a, err := filepath.Abs("x/../y")
	fmt.Println(a == filepath.Join(wd, "y"), err)
	b, _ := filepath.Abs("/p/./q/")
	fmt.Println(b)
	// Output:
	// true <nil>
	// /p/q
}

func ExampleWalk() {
	tmpDir, err := os.MkdirTemp("", "walk")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(tmpDir)
	os.MkdirAll(filepath.Join(tmpDir, "dir/to/walk/skip"), 0755)
	os.MkdirAll(filepath.Join(tmpDir, "dir/to/other"), 0755)
	os.WriteFile(filepath.Join(tmpDir, "dir/to/a.txt"), []byte("aaa"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "dir/to/walk/b.txt"), []byte("b"), 0644)
	os.Symlink("a.txt", filepath.Join(tmpDir, "dir/to/link"))

	subDirToSkip := "skip"
	fmt.Println("On Unix:")
	err = filepath.Walk(filepath.Join(tmpDir, "dir"), func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			fmt.Printf("prevent panic by handling failure accessing a path %q: %v\n", path, err)
			return err
		}
		rel, _ := filepath.Rel(tmpDir, path)
		if info.IsDir() && info.Name() == subDirToSkip {
			fmt.Printf("skipping a dir without errors: %v\n", info.Name())
			return filepath.SkipDir
		}
		fmt.Printf("visited file or dir: %q %v %v\n", rel, info.IsDir(), info.Mode().Type() == fs.ModeSymlink)
		return nil
	})
	fmt.Println(err)
	err = filepath.WalkDir(filepath.Join(tmpDir, "dir"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(tmpDir, path)
		fmt.Println("walkdir:", rel, d.Name(), d.IsDir(), d.Type().String())
		if d.Name() == "other" {
			return filepath.SkipAll
		}
		return nil
	})
	fmt.Println(err)
	var fn filepath.WalkFunc = func(path string, info fs.FileInfo, err error) error {
		fmt.Println("missing:", os.IsNotExist(err))
		return nil
	}
	err = filepath.Walk(filepath.Join(tmpDir, "missing"), fn)
	fmt.Println(err)
	err = filepath.WalkDir(filepath.Join(tmpDir, "missing"), func(path string, d fs.DirEntry, err error) error {
		fmt.Println("missing walkdir:", os.IsNotExist(err))
		return err
	})
	fmt.Println(os.IsNotExist(err))
	// Output:
	// On Unix:
	// visited file or dir: "dir" true false
	// visited file or dir: "dir/to" true false
	// visited file or dir: "dir/to/a.txt" false false
	// visited file or dir: "dir/to/link" false true
	// visited file or dir: "dir/to/other" true false
	// visited file or dir: "dir/to/walk" true false
	// visited file or dir: "dir/to/walk/b.txt" false false
	// skipping a dir without errors: skip
	// <nil>
	// walkdir: dir dir true d---------
	// walkdir: dir/to to true d---------
	// walkdir: dir/to/a.txt a.txt false ----------
	// walkdir: dir/to/link link false L---------
	// walkdir: dir/to/other other true d---------
	// <nil>
	// missing: true
	// <nil>
	// missing walkdir: true
	// true
}

func ExampleGlob() {
	tmpDir, _ := os.MkdirTemp("", "glob")
	defer os.RemoveAll(tmpDir)
	for _, n := range []string{"a.go", "b.go", "c.txt", "sub/d.go", "sub/e.txt", "other/f.go"} {
		os.MkdirAll(filepath.Dir(filepath.Join(tmpDir, n)), 0755)
		os.WriteFile(filepath.Join(tmpDir, n), []byte(n), 0644)
	}
	for _, pat := range []string{"*.go", "*/*.go", "s?b/*", "[a-b].*", "nope*", "c.txt", "missing.txt"} {
		m, err := filepath.Glob(filepath.Join(tmpDir, pat))
		rels := []string{}
		for _, x := range m {
			r, _ := filepath.Rel(tmpDir, x)
			rels = append(rels, r)
		}
		fmt.Println(pat, strings.Join(rels, ","), len(m), err)
	}
	_, err := filepath.Glob("[")
	fmt.Println(err)
	// Output:
	// *.go a.go,b.go 2 <nil>
	// */*.go other/f.go,sub/d.go 2 <nil>
	// s?b/* sub/d.go,sub/e.txt 2 <nil>
	// [a-b].* a.go,b.go 2 <nil>
	// nope*  0 <nil>
	// c.txt c.txt 1 <nil>
	// missing.txt  0 <nil>
	// syntax error in pattern
}

func ExampleEvalSymlinks() {
	tmpDir, _ := os.MkdirTemp("", "eval")
	defer os.RemoveAll(tmpDir)
	// The temp dir itself may sit behind a symlink (/var -> /private/var).
	real, _ := filepath.EvalSymlinks(tmpDir)
	os.MkdirAll(filepath.Join(real, "a/b"), 0755)
	os.WriteFile(filepath.Join(real, "a/b/f"), []byte("x"), 0644)
	os.Symlink("a/b", filepath.Join(real, "lnk"))
	os.Symlink(filepath.Join(real, "a"), filepath.Join(real, "abs"))
	for _, p := range []string{"lnk/f", "abs/b/f", "a/./b/../b/f", "lnk/../b"} {
		s, err := filepath.EvalSymlinks(filepath.Join(real, p))
		r, _ := filepath.Rel(real, s)
		fmt.Println(p, r, err == nil)
	}
	_, err := filepath.EvalSymlinks(filepath.Join(real, "missing"))
	fmt.Println(os.IsNotExist(err))
	// Output:
	// lnk/f a/b/f true
	// abs/b/f a/b/f true
	// a/./b/../b/f a/b/f true
	// lnk/../b  false
	// true
}
