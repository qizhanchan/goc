package fs_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

// Keep every import used when an example runs alone (scripts/example_output.py).
var _ = errors.New
var _ = io.EOF
var _ = path.Join
var _ = strings.Compare

// memEntry is a file, directory or symlink of memFS.
type memEntry struct {
	name string // full path
	data string // contents, or a symlink's target
	mode fs.FileMode
}

// memInfo is a FileInfo and a DirEntry.
type memInfo struct {
	name string // base name
	size int64
	mode fs.FileMode
}

func (fi memInfo) Name() string       { return fi.name }
func (fi memInfo) Size() int64        { return fi.size }
func (fi memInfo) Mode() fs.FileMode  { return fi.mode }
func (fi memInfo) ModTime() time.Time { return time.Date(2024, time.January, 2, 3, 4, 5, 0, time.UTC) }
func (fi memInfo) IsDir() bool        { return fi.mode.IsDir() }
func (fi memInfo) Sys() any           { return nil }
func (fi memInfo) Type() fs.FileMode  { return fi.mode.Type() }
func (fi memInfo) Info() (fs.FileInfo, error) {
	return memInfo{name: fi.name, size: fi.size, mode: fi.mode}, nil
}

// memFile is an open file or directory of memFS.
type memFile struct {
	info     memInfo
	data     string
	off      int
	children []memInfo
	pos      int
	closed   bool
}

func (f *memFile) Stat() (fs.FileInfo, error) {
	return memInfo{name: f.info.name, size: f.info.size, mode: f.info.mode}, nil
}

func (f *memFile) Read(p []byte) (int, error) {
	if f.closed {
		return 0, fs.ErrClosed
	}
	if f.info.IsDir() {
		return 0, &fs.PathError{Op: "read", Path: f.info.name, Err: errors.New("is a directory")}
	}
	if f.off >= len(f.data) {
		return 0, io.EOF
	}
	n := copy(p, f.data[f.off:])
	f.off += n
	return n, nil
}

func (f *memFile) Close() error {
	if f.closed {
		return fs.ErrClosed
	}
	f.closed = true
	return nil
}

func (f *memFile) ReadDir(n int) ([]fs.DirEntry, error) {
	var list []fs.DirEntry
	for f.pos < len(f.children) && (n <= 0 || len(list) < n) {
		c := f.children[f.pos]
		list = append(list, memInfo{name: c.name, size: c.size, mode: c.mode})
		f.pos++
	}
	if n > 0 && len(list) == 0 {
		return list, io.EOF
	}
	return list, nil
}

// memFS is an in-memory file system: Open, ReadDir, Stat, ReadFile,
// ReadLink, Lstat.
type memFS struct {
	entries []memEntry
}

func newFS() memFS {
	return memFS{entries: []memEntry{
		{name: "a", mode: fs.ModeDir | 0755},
		{name: "a/b", mode: fs.ModeDir | 0700},
		{name: "a/b/deep.txt", data: "deep file", mode: 0600},
		{name: "a/x.go", data: "package x\n", mode: 0644},
		{name: "a/y.go", data: "package y\n", mode: 0644},
		{name: "hello.txt", data: "hello, world\n", mode: 0644},
		{name: "link", data: "hello.txt", mode: fs.ModeSymlink | 0777},
		{name: "z", mode: fs.ModeDir | 0755},
		{name: "z/skip.txt", data: "skipped", mode: 0644},
	}}
}

func base(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func (m memFS) find(name string) (memEntry, bool) {
	if name == "." {
		return memEntry{name: ".", mode: fs.ModeDir | 0755}, true
	}
	for _, e := range m.entries {
		if e.name == name {
			return e, true
		}
	}
	return memEntry{}, false
}

func (m memFS) children(dir string) []memInfo {
	var out []memInfo
	for _, e := range m.entries {
		parent := "."
		if i := strings.LastIndex(e.name, "/"); i >= 0 {
			parent = e.name[:i]
		}
		if parent == dir {
			out = append(out, memInfo{name: base(e.name), size: int64(len(e.data)), mode: e.mode})
		}
	}
	return out
}

func (m memFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	e, ok := m.find(name)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	if e.mode&fs.ModeSymlink != 0 {
		e, ok = m.find(e.data)
		if !ok {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
	}
	return m.openEntry(name, e), nil
}

func (m memFS) openEntry(name string, e memEntry) *memFile {
	f := &memFile{info: memInfo{name: base(name), size: int64(len(e.data)), mode: e.mode}, data: e.data}
	if e.mode.IsDir() {
		f.info.size = 0
		f.children = m.children(name)
	}
	return f
}

func (m memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	e, ok := m.find(name)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	if !e.mode.IsDir() {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	var list []fs.DirEntry
	for _, c := range m.children(name) {
		list = append(list, c)
	}
	return list, nil
}

func (m memFS) Stat(name string) (fs.FileInfo, error) {
	f, err := m.Open(name)
	if err != nil {
		return nil, err
	}
	return f.Stat()
}

func (m memFS) ReadFile(name string) ([]byte, error) {
	f, err := m.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func (m memFS) ReadLink(name string) (string, error) {
	e, ok := m.find(name)
	if !ok {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrNotExist}
	}
	if e.mode&fs.ModeSymlink == 0 {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	return e.data, nil
}

func (m memFS) Lstat(name string) (fs.FileInfo, error) {
	e, ok := m.find(name)
	if !ok {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
	}
	return memInfo{name: base(name), size: int64(len(e.data)), mode: e.mode}, nil
}

// fixedFS is a GlobFS and SubFS with nothing in it.
type fixedFS struct{}

func (fixedFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (fixedFS) Glob(pattern string) ([]string, error) { return []string{"fixed/" + pattern}, nil }

func (fixedFS) Sub(dir string) (fs.FS, error) { return fixedFS{}, nil }

func useStatFS(s fs.StatFS, name string) {
	fi, err := s.Stat(name)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(fs.FormatFileInfo(fi))
}

func useReadFileFS(r fs.ReadFileFS, name string) {
	b, err := r.ReadFile(name)
	fmt.Printf("%q %v\n", b, err)
}

func useReadDirFile(d fs.ReadDirFile) {
	for {
		list, err := d.ReadDir(2)
		for _, e := range list {
			fmt.Print(e.Name(), " ")
		}
		fmt.Println(len(list), err)
		if err != nil {
			break
		}
	}
	fi, _ := d.Stat()
	fmt.Println(fi.Name(), fi.IsDir(), d.Close())
}

func useFile(f fs.File) {
	buf := make([]byte, 5)
	n, err := f.Read(buf)
	fmt.Printf("%q %v\n", buf[:n], err)
	fmt.Println(f.Close(), f.Close())
}

func useGlobFS(g fs.GlobFS) {
	m, err := g.Glob("*.txt")
	fmt.Println(m, err)
}

func useSubFS(s fs.SubFS) {
	sub, err := s.Sub("dir")
	fmt.Println(err)
	_, err = sub.Open("x")
	fmt.Println(err)
}

func useFS(f fs.FS, name string) {
	file, err := f.Open(name)
	if err != nil {
		fmt.Println(err)
		return
	}
	useFile(file)
}

func useReadLinkFS(rl fs.ReadLinkFS) {
	t, _ := rl.ReadLink("link")
	fmt.Println(t)
}

func useReadDirFS(rd fs.ReadDirFS) {
	list, err := rd.ReadDir("a/b")
	fmt.Println(len(list), list[0].Name(), err)
}

func describe(e fs.DirEntry) {
	info, err := e.Info()
	fmt.Println(e.Name(), e.IsDir(), e.Type().String(), err, fs.FormatFileInfo(info))
}

func ExampleValidPath() {
	for _, p := range []string{".", "x", "x/y/z", "", "/x", "x/", "x//y", "x/./y", "x/../y", "..", "a\xffb"} {
		fmt.Printf("%q %v\n", p, fs.ValidPath(p))
	}
	// Output:
	// "." true
	// "x" true
	// "x/y/z" true
	// "" false
	// "/x" false
	// "x/" false
	// "x//y" false
	// "x/./y" false
	// "x/../y" false
	// ".." false
	// "a\xffb" false
}

func ExampleFileMode() {
	modes := []fs.FileMode{0, 0644, fs.ModeDir | 0755, fs.ModeSymlink | 0777, fs.ModeAppend | fs.ModeExclusive | fs.ModeTemporary,
		fs.ModeDevice | fs.ModeCharDevice | fs.ModeNamedPipe | fs.ModeSocket, fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky | fs.ModeIrregular | 0400}
	for _, m := range modes {
		fmt.Println(m.String(), m.IsDir(), m.IsRegular(), m.Perm().String(), m.Type().String(), uint32(m))
	}
	fmt.Println(fs.ModeType.String(), fs.ModePerm.String(), uint32(fs.ModeDir))
	// Output:
	// ---------- false true ---------- ---------- 0
	// -rw-r--r-- false true -rw-r--r-- ---------- 420
	// drwxr-xr-x true false -rwxr-xr-x d--------- 2147484141
	// Lrwxrwxrwx false false -rwxrwxrwx L--------- 134218239
	// alT--------- false true ---------- ---------- 1879048192
	// DpSc--------- false false ---------- DpSc--------- 119537664
	// ugt?r-------- false false -r-------- ?--------- 14156032
	// dLDpSc?--------- -rwxrwxrwx 2147483648
}

func ExamplePathError() {
	err := error(&fs.PathError{Op: "open", Path: "missing.txt", Err: fs.ErrNotExist})
	fmt.Println(err)
	fmt.Println(errors.Is(err.(*fs.PathError).Unwrap(), fs.ErrNotExist), errors.Is(err, fs.ErrExist))
	pe := &fs.PathError{Op: "stat", Path: "p", Err: fs.ErrPermission}
	fmt.Println(pe.Error(), pe.Unwrap() == fs.ErrPermission, pe.Timeout(), pe.Op, pe.Path, pe.Err)
	fmt.Println(fs.ErrInvalid, fs.ErrPermission, fs.ErrExist, fs.ErrNotExist, fs.ErrClosed)
	fmt.Println(fs.SkipDir, fs.SkipAll)
	// Output:
	// open missing.txt: file does not exist
	// true false
	// stat p: permission denied true false stat p permission denied
	// invalid argument permission denied file already exists file does not exist file already closed
	// skip this directory skip everything and stop the walk
}

func ExampleReadFile() {
	m := newFS()
	b, err := fs.ReadFile(m, "hello.txt")
	fmt.Printf("%q %v\n", b, err)
	b, err = fs.ReadFile(m, "link")
	fmt.Printf("%q %v\n", b, err)
	_, err = fs.ReadFile(m, "nope")
	fmt.Println(err)
	_, err = fs.ReadFile(m, "a/../hello.txt")
	fmt.Println(err)
	useReadFileFS(m, "a/x.go")
	// Output:
	// "hello, world\n" <nil>
	// "hello, world\n" <nil>
	// open nope: file does not exist
	// open a/../hello.txt: invalid argument
	// "package x\n" <nil>
}

func ExampleStat() {
	m := newFS()
	for _, name := range []string{".", "a", "a/x.go", "link", "missing"} {
		fi, err := fs.Stat(m, name)
		if err != nil {
			fmt.Println(err)
			continue
		}
		_ = fi.Sys()
		fmt.Println(fs.FormatFileInfo(fi), fi.Size(), fi.Mode().String(), fi.ModTime().Unix())
	}
	useStatFS(m, "a/b/deep.txt")
	useStatFS(m, "a/none")
	// Output:
	// drwxr-xr-x 0 2024-01-02 03:04:05 ./ 0 drwxr-xr-x 1704164645
	// drwxr-xr-x 0 2024-01-02 03:04:05 a/ 0 drwxr-xr-x 1704164645
	// -rw-r--r-- 10 2024-01-02 03:04:05 x.go 10 -rw-r--r-- 1704164645
	// -rw-r--r-- 13 2024-01-02 03:04:05 link 13 -rw-r--r-- 1704164645
	// open missing: file does not exist
	// -rw------- 9 2024-01-02 03:04:05 deep.txt
	// open a/none: file does not exist
}

func ExampleReadDir() {
	m := newFS()
	list, err := fs.ReadDir(m, ".")
	fmt.Println(len(list), err)
	for _, e := range list {
		fmt.Println(fs.FormatDirEntry(e))
	}
	list, err = fs.ReadDir(m, "a")
	for _, e := range list {
		describe(e)
	}
	_, err = fs.ReadDir(m, "hello.txt")
	fmt.Println(err)
	_, err = fs.ReadDir(m, "q")
	fmt.Println(err)
	// Output:
	// 4 <nil>
	// d a/
	// - hello.txt
	// L link
	// d z/
	// b true d--------- <nil> drwx------ 0 2024-01-02 03:04:05 b/
	// x.go false ---------- <nil> -rw-r--r-- 10 2024-01-02 03:04:05 x.go
	// y.go false ---------- <nil> -rw-r--r-- 10 2024-01-02 03:04:05 y.go
	// readdir hello.txt: not a directory
	// readdir q: file does not exist
}

func ExampleFileInfoToDirEntry() {
	m := newFS()
	fi, _ := fs.Stat(m, "a/y.go")
	d := fs.FileInfoToDirEntry(fi)
	describe(d)
	fmt.Println(fs.FormatDirEntry(d))
	di, _ := fs.Stat(m, "a")
	fmt.Println(fs.FormatDirEntry(fs.FileInfoToDirEntry(di)))
	// Output:
	// y.go false ---------- <nil> -rw-r--r-- 10 2024-01-02 03:04:05 y.go
	// - y.go
	// d a/
}

func ExampleFS() {
	m := newFS()
	useFS(m, "hello.txt")
	useFS(m, "a/missing")
	useFS(m, "/abs")
	f, _ := m.Open("a")
	useReadDirFile(f.(fs.ReadDirFile))
	d, _ := m.Open("a")
	_, err := d.Read(make([]byte, 1))
	fmt.Println(err)
	useGlobFS(fixedFS{})
	useSubFS(fixedFS{})
	// Output:
	// "hello" <nil>
	// <nil> file already closed
	// open a/missing: file does not exist
	// open /abs: invalid argument
	// b x.go 2 <nil>
	// y.go 1 <nil>
	// 0 EOF
	// a true <nil>
	// read a: is a directory
	// [fixed/*.txt] <nil>
	// <nil>
	// open x: file does not exist
}

func ExampleWalkDir() {
	m := newFS()
	err := fs.WalkDir(m, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == "z" {
			fmt.Println("skip", p)
			return fs.SkipDir
		}
		fmt.Println(p, d.IsDir(), d.Type().String())
		return nil
	})
	fmt.Println(err)
	err = fs.WalkDir(m, "a", func(p string, d fs.DirEntry, err error) error {
		fmt.Println(p)
		if p == "a/b/deep.txt" {
			return fs.SkipAll
		}
		return nil
	})
	fmt.Println(err)
	err = fs.WalkDir(m, "a", func(p string, d fs.DirEntry, err error) error {
		if p == "a/x.go" {
			return fs.SkipDir
		}
		fmt.Println(p)
		return nil
	})
	fmt.Println(err)
	err = fs.WalkDir(m, "missing", func(p string, d fs.DirEntry, err error) error {
		fmt.Println("visit", p, err)
		return err
	})
	fmt.Println(err)
	err = fs.WalkDir(m, ".", func(p string, d fs.DirEntry, err error) error {
		if p == "a/b" {
			return errors.New("stop at " + p)
		}
		return nil
	})
	fmt.Println(err)
	var fn fs.WalkDirFunc = func(p string, d fs.DirEntry, err error) error {
		fmt.Println("fn", p)
		return nil
	}
	fmt.Println(fs.WalkDir(m, "a/b", fn))
	// Output:
	// . true d---------
	// a true d---------
	// a/b true d---------
	// a/b/deep.txt false ----------
	// a/x.go false ----------
	// a/y.go false ----------
	// hello.txt false ----------
	// link false L---------
	// skip z
	// <nil>
	// a
	// a/b
	// a/b/deep.txt
	// <nil>
	// a
	// a/b
	// a/b/deep.txt
	// <nil>
	// visit missing open missing: file does not exist
	// open missing: file does not exist
	// stop at a/b
	// fn a/b
	// fn a/b/deep.txt
	// <nil>
}

func ExampleGlob() {
	m := newFS()
	for _, pat := range []string{"*.txt", "a/*.go", "*/*", "a/b/*", "hello.txt", "nothing*", "missing", "*/[xy].go", "[", "a/["} {
		matches, err := fs.Glob(m, pat)
		fmt.Println(pat, matches, len(matches), err)
	}
	// Output:
	// *.txt [hello.txt] 1 <nil>
	// a/*.go [a/x.go a/y.go] 2 <nil>
	// */* [a/b a/x.go a/y.go z/skip.txt] 4 <nil>
	// a/b/* [a/b/deep.txt] 1 <nil>
	// hello.txt [hello.txt] 1 <nil>
	// nothing* [] 0 <nil>
	// missing [] 0 <nil>
	// */[xy].go [a/x.go a/y.go] 2 <nil>
	// [ [] 0 syntax error in pattern
	// a/[ [] 0 syntax error in pattern
}

func ExampleSub() {
	m := newFS()
	sub, err := fs.Sub(m, "a")
	fmt.Println(err)
	f, err := sub.Open("x.go")
	fmt.Println(err)
	useFile(f)
	_, err = sub.Open("nope")
	fmt.Println(err)
	_, err = sub.Open("../hello.txt")
	fmt.Println(err)
	list, err := fs.ReadDir(sub, ".")
	for _, e := range list {
		fmt.Print(e.Name(), " ")
	}
	fmt.Println(err)
	b, err := fs.ReadFile(sub, "b/deep.txt")
	fmt.Printf("%q %v\n", b, err)
	fi, err := fs.Stat(sub, "b")
	fmt.Println(fi.Name(), fi.IsDir(), err)
	matches, err := fs.Glob(sub, "*.go")
	fmt.Println(matches, err)
	sub2, err := fs.Sub(sub, "b")
	fmt.Println(err)
	b, err = fs.ReadFile(sub2, "deep.txt")
	fmt.Printf("%q %v\n", b, err)
	_, err = fs.ReadFile(sub2, "gone")
	fmt.Println(err)
	_, err = fs.Sub(m, "/bad")
	fmt.Println(err)
	// Output:
	// <nil>
	// <nil>
	// "packa" <nil>
	// <nil> file already closed
	// open nope: file does not exist
	// open ../hello.txt: invalid argument
	// b x.go y.go <nil>
	// "deep file" <nil>
	// b true <nil>
	// [x.go y.go] <nil>
	// <nil>
	// "deep file" <nil>
	// open gone: file does not exist
	// sub /bad: invalid argument
}

func ExampleReadLink() {
	m := newFS()
	target, err := fs.ReadLink(m, "link")
	fmt.Println(target, err)
	_, err = fs.ReadLink(m, "hello.txt")
	fmt.Println(err)
	fi, err := fs.Lstat(m, "link")
	fmt.Println(fi.Name(), fi.Mode().String(), err)
	fi, err = fs.Lstat(m, "hello.txt")
	fmt.Println(fi.Name(), fi.Mode().String(), err)
	_, err = fs.Lstat(m, "none")
	fmt.Println(err)
	useReadLinkFS(m)
	// Output:
	// hello.txt <nil>
	// readlink hello.txt: invalid argument
	// link Lrwxrwxrwx <nil>
	// hello.txt -rw-r--r-- <nil>
	// lstat none: file does not exist
	// hello.txt
}

func ExampleReadDirFS() {
	useReadDirFS(newFS())
	// Output:
	// 1 deep.txt <nil>
}
