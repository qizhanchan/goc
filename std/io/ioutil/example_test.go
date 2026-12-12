package ioutil_test

import (
	"fmt"
	"io/ioutil"
	"os"
	"strings"
)

// Keep every import used when an example runs alone (scripts/example_output.py).
var _ = os.Remove
var _ = strings.HasPrefix

func ExampleReadAll() {
	r := strings.NewReader("Go is a general-purpose language designed with systems programming in mind.")
	b, err := ioutil.ReadAll(r)
	fmt.Printf("%s %v\n", b, err)
	// Output:
	// Go is a general-purpose language designed with systems programming in mind. <nil>
}

func ExampleNopCloser() {
	r := strings.NewReader("nop")
	rc := ioutil.NopCloser(r)
	b, err := ioutil.ReadAll(rc)
	fmt.Println(string(b), err, rc.Close())
	// Output:
	// nop <nil> <nil>
}

func ExampleDiscard() {
	n, err := ioutil.Discard.Write([]byte("discarded"))
	fmt.Println(n, err)
	// Output:
	// 9 <nil>
}

func ExampleTempDir() {
	dir, err := ioutil.TempDir("", "ioutil-example")
	fmt.Println(err)
	defer os.RemoveAll(dir)
	name := dir + "/data.txt"
	err = ioutil.WriteFile(name, []byte("file contents\n"), 0644)
	fmt.Println(err)
	b, err := ioutil.ReadFile(name)
	fmt.Printf("%q %v\n", b, err)
	_, err = ioutil.ReadFile(dir + "/missing")
	fmt.Println(err != nil)
	ioutil.WriteFile(dir+"/b.txt", []byte("bb"), 0644)
	os.MkdirAll(dir+"/sub", 0755)
	list, err := ioutil.ReadDir(dir)
	fmt.Println(len(list), err)
	for _, fi := range list {
		fmt.Println(fi.Name(), fi.IsDir(), fi.Mode().IsDir(), fi.IsDir() || fi.Size() > 0)
	}
	_, err = ioutil.ReadDir(dir + "/missing")
	fmt.Println(err != nil)
	// Output:
	// <nil>
	// <nil>
	// "file contents\n" <nil>
	// true
	// 3 <nil>
	// b.txt false false true
	// data.txt false false true
	// sub true true true
	// true
}

func ExampleTempFile() {
	dir, err := ioutil.TempDir("", "ioutil-tempfile")
	fmt.Println(err)
	defer os.RemoveAll(dir)
	f, err := ioutil.TempFile(dir, "example.*.txt")
	fmt.Println(err)
	n, err := f.Write([]byte("temporary"))
	fmt.Println(n, err)
	f.Close()
	list, _ := ioutil.ReadDir(dir)
	for _, fi := range list {
		fmt.Println(strings.HasPrefix(fi.Name(), "example."), strings.HasSuffix(fi.Name(), ".txt"), fi.Size())
	}
	_, err = ioutil.TempFile(dir+"/missing", "x")
	fmt.Println(err != nil)
	// Output:
	// <nil>
	// <nil>
	// 9 <nil>
	// true true 9
	// true
}
