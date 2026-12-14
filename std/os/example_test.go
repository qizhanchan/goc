package os_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"
)

var _ = errors.New
var _ = io.EOF
var _ = fs.ModeDir
var _ = sort.Strings
var _ = strings.Join
var _ = time.Second

// inTemp runs f in a new temporary directory, as the working directory, and
// removes the directory afterwards.
func inTemp(f func()) {
	old, _ := os.Getwd()
	dir, err := os.MkdirTemp("", "ostest")
	if err != nil {
		fmt.Println(err)
		return
	}
	os.Chdir(dir)
	f()
	os.Chdir(old)
	os.RemoveAll(dir)
}

func ExampleOpenFile() {
	inTemp(func() {
		f, err := os.OpenFile("notes.txt", os.O_RDWR|os.O_CREATE, 0644)
		fmt.Println(err)
		n, err := f.WriteString("hello world\n")
		fmt.Println(n, err, f.Name())
		fmt.Println(f.Close())
		fmt.Println(f.Close())

		// If the file doesn't exist, create it, or append to the file
		f, err = os.OpenFile("notes.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		fmt.Println(err)
		_, err = f.Write([]byte("appended some data\n"))
		fmt.Println(err)
		_, err = f.WriteAt([]byte("x"), 0)
		fmt.Println(err)
		f.Close()
		data, err := os.ReadFile("notes.txt")
		fmt.Printf("%q %v\n", data, err)

		_, err = os.OpenFile("notes.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		fmt.Println(err, os.IsExist(err), os.IsNotExist(err))
		_, err = os.Open("missing.txt")
		fmt.Println(err, os.IsNotExist(err), os.IsExist(err))
		_, err = os.Open("notes.txt/x")
		fmt.Println(err)
	})
	// Output:
	// <nil>
	// 12 <nil> notes.txt
	// <nil>
	// close notes.txt: file already closed
	// <nil>
	// <nil>
	// os: invalid use of WriteAt on file opened with O_APPEND
	// "hello world\nappended some data\n" <nil>
	// open notes.txt: file exists true false
	// open missing.txt: no such file or directory true false
	// open notes.txt/x: not a directory
}

func ExampleFile_ReadAt() {
	inTemp(func() {
		f, _ := os.Create("data.bin")
		f.WriteString("0123456789")
		n, err := f.WriteAt([]byte("ab"), 3)
		fmt.Println(n, err)
		buf := make([]byte, 4)
		n, err = f.ReadAt(buf, 2)
		fmt.Printf("%d %q %v\n", n, buf[:n], err)
		n, err = f.ReadAt(buf, 8)
		fmt.Printf("%d %q %v\n", n, buf[:n], err)
		_, err = f.ReadAt(buf, -1)
		fmt.Println(err)
		_, err = f.WriteAt(buf, -1)
		fmt.Println(err)
		off, err := f.Seek(1, io.SeekStart)
		fmt.Println(off, err)
		n, err = f.Read(buf)
		fmt.Printf("%d %q %v\n", n, buf[:n], err)
		off, _ = f.Seek(-2, os.SEEK_END)
		fmt.Println(off, os.SEEK_SET, os.SEEK_CUR)
		n, err = f.Read(buf)
		fmt.Printf("%d %q %v\n", n, buf[:n], err)
		n, err = f.Read(buf)
		fmt.Println(n, err)
		fmt.Println(f.Truncate(4), f.Sync())
		fi, _ := f.Stat()
		_ = fi.Sys()
		fmt.Println(fi.Name(), fi.Size(), fi.Mode().IsRegular(), fi.IsDir())
		fmt.Println(os.Truncate("data.bin", 2))
		fi, _ = os.Stat("data.bin")
		fmt.Println(fi.Size())
		fmt.Println(f.Fd() > 2)
		fmt.Println(f.SetDeadline(time.Now()), f.SetReadDeadline(time.Time{}), f.SetWriteDeadline(time.Time{}))
		raw, err := f.SyscallConn()
		fmt.Println(err)
		var fd uintptr
		raw.Control(func(x uintptr) { fd = x })
		fmt.Println(fd == f.Fd())
		f.Close()
		_, err = f.Read(buf)
		fmt.Println(err)
		_, err = f.Write(buf)
		fmt.Println(err)
		_, err = f.Stat()
		fmt.Println(err)
	})
	// Output:
	// 2 <nil>
	// 4 "2ab5" <nil>
	// 2 "89" EOF
	// readat data.bin: negative offset
	// writeat data.bin: negative offset
	// 1 <nil>
	// 4 "12ab" <nil>
	// 8 0 1
	// 2 "89" <nil>
	// 0 EOF
	// <nil> <nil>
	// data.bin 4 true false
	// <nil>
	// 2
	// true
	// file type does not support deadline file type does not support deadline file type does not support deadline
	// <nil>
	// true
	// read data.bin: file already closed
	// write data.bin: file already closed
	// stat data.bin: file already closed
}

func ExampleFile_ReadFrom() {
	inTemp(func() {
		f, _ := os.Create("copy.txt")
		n, err := f.ReadFrom(strings.NewReader("from a reader\n"))
		fmt.Println(n, err)
		f.Seek(0, 0)
		var sb strings.Builder
		m, err := f.WriteTo(&sb)
		fmt.Printf("%d %v %q\n", m, err, sb.String())
		f.Close()
	})
	// Output:
	// 14 <nil>
	// 14 <nil> "from a reader\n"
}

func ExampleChmod() {
	inTemp(func() {
		os.WriteFile("some-filename", []byte("x"), 0600)
		if err := os.Chmod("some-filename", 0644); err != nil {
			fmt.Println(err)
		}
		fi, _ := os.Stat("some-filename")
		fmt.Println(fi.Mode().String(), fi.Mode().Perm().String())
		f, _ := os.Open("some-filename")
		fmt.Println(f.Chmod(0640))
		fi, _ = f.Stat()
		fmt.Println(fi.Mode().String())
		fmt.Println(f.Chown(-1, -1), os.Chown("some-filename", -1, -1), os.Lchown("some-filename", -1, -1))
		f.Close()
		err := os.Chmod("missing", 0644)
		fmt.Println(err, os.IsNotExist(err))
		fmt.Println(os.Chown("missing", -1, -1))
		fmt.Println(os.Lchown("missing", -1, -1))
	})
	// Output:
	// -rw-r--r-- -rw-r--r--
	// <nil>
	// -rw-r-----
	// <nil> <nil> <nil>
	// chmod missing: no such file or directory true
	// chown missing: no such file or directory
	// lchown missing: no such file or directory
}

func ExampleChtimes() {
	inTemp(func() {
		os.WriteFile("some-filename", []byte("x"), 0644)
		mtime := time.Date(2006, time.February, 1, 3, 4, 5, 0, time.UTC)
		atime := time.Date(2007, time.March, 2, 4, 5, 6, 0, time.UTC)
		if err := os.Chtimes("some-filename", atime, mtime); err != nil {
			fmt.Println(err)
		}
		fi, _ := os.Stat("some-filename")
		fmt.Println(fi.ModTime().UTC().String())
		fmt.Println(os.Chtimes("some-filename", time.Time{}, time.Time{}))
		fi, _ = os.Stat("some-filename")
		fmt.Println(fi.ModTime().UTC().String())
		fmt.Println(os.Chtimes("missing", atime, mtime))
	})
	// Output:
	// 2006-02-01 03:04:05 +0000 UTC
	// <nil>
	// 2006-02-01 03:04:05 +0000 UTC
	// chtimes missing: no such file or directory
}

func ExampleFileMode() {
	inTemp(func() {
		os.WriteFile("file", []byte("abc"), 0644)
		os.Mkdir("dir", 0755)
		os.Symlink("file", "link")
		for _, name := range []string{"file", "dir", "link", os.DevNull} {
			fi, err := os.Lstat(name)
			if err != nil {
				fmt.Println(err)
				continue
			}
			mode := fi.Mode()
			if mode&os.ModeSymlink != 0 {
				// A link's own permissions are the OS's (0777 on Linux, the
				// umask's on darwin): its type only.
				fmt.Printf("%s type: %v\n", name, mode.Type().String())
			} else {
				fmt.Printf("%s permissions: %s %v\n", name, mode.Perm().String(), mode.String())
			}
			switch {
			case mode.IsRegular():
				fmt.Println("regular file")
			case mode.IsDir():
				fmt.Println("directory")
			case mode&os.ModeSymlink != 0:
				fmt.Println("symbolic link")
			case mode&os.ModeNamedPipe != 0:
				fmt.Println("named pipe")
			case mode&os.ModeCharDevice != 0:
				fmt.Println("char device", mode&os.ModeDevice != 0)
			}
		}
		fi, _ := os.Stat("link")
		fmt.Println(fi.Name(), fi.Mode().String(), fi.Size())
		fmt.Println(os.ModeAppend.String(), os.ModeExclusive.String(), os.ModeTemporary.String(), os.ModeSocket.String())
		fmt.Println(os.ModeSetuid.String(), os.ModeSetgid.String(), os.ModeSticky.String(), os.ModeIrregular.String())
		fmt.Println(os.ModeType.String(), os.ModePerm.String(), os.ModeDevice.String())
	})
	// Output:
	// file permissions: -rw-r--r-- -rw-r--r--
	// regular file
	// dir permissions: -rwxr-xr-x drwxr-xr-x
	// directory
	// link type: L---------
	// symbolic link
	// /dev/null permissions: -rw-rw-rw- Dcrw-rw-rw-
	// char device true
	// link -rw-r--r-- 3
	// a--------- l--------- T--------- S---------
	// u--------- g--------- t--------- ?---------
	// dLDpSc?--------- -rwxrwxrwx D---------
}

func ExampleErrNotExist() {
	inTemp(func() {
		filename := "a-nonexistent-file"
		if _, err := os.Stat(filename); os.IsNotExist(err) {
			fmt.Println("file does not exist")
		}
		_, err := os.Stat(filename)
		fmt.Println(err)
		fmt.Println(os.ErrInvalid, os.ErrPermission, os.ErrExist, os.ErrNotExist, os.ErrClosed)
		fmt.Println(os.ErrNoDeadline, os.ErrDeadlineExceeded, os.ErrProcessDone, os.ErrNoHandle)
		fmt.Println(os.IsNotExist(os.ErrNotExist), os.IsExist(os.ErrExist), os.IsPermission(os.ErrPermission))
		fmt.Println(os.IsNotExist(nil), os.IsExist(errors.New("x")), os.IsTimeout(os.ErrDeadlineExceeded), os.IsTimeout(err))
		wrapped := fmt.Errorf("wrap: %w", err)
		fmt.Println(os.IsNotExist(wrapped))
		os.WriteFile("ro", []byte("x"), 0400)
		_, err = os.OpenFile("ro", os.O_WRONLY, 0)
		fmt.Println(err, os.IsPermission(err) || os.Geteuid() == 0)
		os.Mkdir("d", 0755)
		os.WriteFile("d/f", []byte("x"), 0644)
		err = os.Remove("d")
		fmt.Println(err, os.IsExist(err))
	})
	// Output:
	// file does not exist
	// stat a-nonexistent-file: no such file or directory
	// invalid argument permission denied file already exists file does not exist file already closed
	// file type does not support deadline i/o timeout os: process already finished os: process handle unavailable
	// true true true
	// false false true false
	// false
	// open ro: permission denied true
	// remove d: directory not empty true
}

func ExamplePathError() {
	inTemp(func() {
		_, err := os.ReadFile("nope")
		var pe *fs.PathError
		if errors.As(err, &pe) {
			fmt.Println(pe.Op, pe.Path, pe.Err, pe.Timeout())
			fmt.Println(pe.Unwrap() == pe.Err)
		}
		err = os.Rename("nope", "other")
		var le *os.LinkError
		if errors.As(err, &le) {
			fmt.Println(le.Op, le.Old, le.New, le.Err, le.Unwrap() == le.Err)
			fmt.Println(le.Error())
		}
		fmt.Println(os.IsNotExist(err))
		err = os.NewSyscallError("getfoo", os.ErrInvalid)
		fmt.Println(err)
		var se *os.SyscallError
		if errors.As(err, &se) {
			fmt.Println(se.Syscall, se.Err, se.Unwrap() == os.ErrInvalid, se.Timeout())
		}
		fmt.Println(os.NewSyscallError("x", nil) == nil)
	})
	// Output:
	// open nope no such file or directory false
	// true
	// rename nope other no such file or directory true
	// rename nope other: no such file or directory
	// true
	// getfoo: invalid argument
	// getfoo invalid argument true false
	// true
}

func ExampleExpand() {
	mapper := func(placeholderName string) string {
		switch placeholderName {
		case "DAY_PART":
			return "morning"
		case "NAME":
			return "Gopher"
		}

		return ""
	}

	fmt.Println(os.Expand("Good ${DAY_PART}, $NAME!", mapper))
	fmt.Println(os.Expand("$ $1 ${} ${NAME x $$ ${*}", mapper))
	// Output:
	// Good morning, Gopher!
	// $
}

func ExampleExpandEnv() {
	os.Setenv("NAME", "gopher")
	os.Setenv("BURROW", "/usr/gopher")

	fmt.Println(os.ExpandEnv("$NAME lives in ${BURROW}."))
	// Output:
	// gopher lives in /usr/gopher.
}

func ExampleLookupEnv() {
	show := func(key string) {
		val, ok := os.LookupEnv(key)
		if !ok {
			fmt.Printf("%s not set\n", key)
		} else {
			fmt.Printf("%s=%s\n", key, val)
		}
	}

	os.Setenv("SOME_KEY", "value")
	os.Setenv("EMPTY_KEY", "")

	show("SOME_KEY")
	show("EMPTY_KEY")
	show("MISSING_KEY")
	// Output:
	// SOME_KEY=value
	// EMPTY_KEY=
	// MISSING_KEY not set
}

func ExampleGetenv() {
	os.Setenv("NAME", "gopher")
	os.Setenv("BURROW", "/usr/gopher")

	fmt.Printf("%s lives in %s.\n", os.Getenv("NAME"), os.Getenv("BURROW"))
	fmt.Println(os.Setenv("", "x"), os.Setenv("A=B", "x"))
	// Output:
	// gopher lives in /usr/gopher.
	// setenv: invalid argument setenv: invalid argument
}

func ExampleUnsetenv() {
	saved := os.Getenv("TMPDIR")
	os.Setenv("TMPDIR", "/my/tmp")
	fmt.Println(os.TempDir())
	os.Unsetenv("TMPDIR")
	fmt.Println(os.TempDir())
	if saved != "" {
		os.Setenv("TMPDIR", saved)
	}
	os.Setenv("GOC_EX_A", "1")
	found := false
	for _, kv := range os.Environ() {
		if kv == "GOC_EX_A=1" {
			found = true
		}
	}
	fmt.Println(found)
	// Output:
	// /my/tmp
	// /tmp
	// true
}

func ExampleClearenv() {
	saved := os.Environ()
	os.Clearenv()
	fmt.Println(len(os.Environ()), os.Getenv("PATH") == "")
	for _, kv := range saved {
		i := strings.Index(kv, "=")
		os.Setenv(kv[:i], kv[i+1:])
	}
	fmt.Println(len(os.Environ()) == len(saved))
	// Output:
	// 0 true
	// true
}

func ExampleReadDir() {
	inTemp(func() {
		os.Mkdir("sub", 0755)
		os.WriteFile("b.txt", []byte("bb"), 0644)
		os.WriteFile("a.txt", []byte("a"), 0644)
		os.Symlink("a.txt", "c.lnk")
		files, err := os.ReadDir(".")
		if err != nil {
			fmt.Println(err)
		}
		for _, file := range files {
			info, _ := file.Info()
			fmt.Println(file.Name(), file.IsDir(), file.Type().String(), info.Size() > 0, info.Name())
		}
		_, err = os.ReadDir("missing")
		fmt.Println(err)

		d, _ := os.Open(".")
		names, err := d.Readdirnames(-1)
		sort.Strings(names)
		fmt.Println(names, err)
		d.Close()
		d, _ = os.Open(".")
		total := 0
		for {
			ents, err := d.ReadDir(3)
			total += len(ents)
			if err != nil {
				fmt.Println(total, err)
				break
			}
		}
		d.Close()
		d, _ = os.Open(".")
		infos, err := d.Readdir(0)
		sizes := []string{}
		for _, fi := range infos {
			sizes = append(sizes, fmt.Sprint(fi.Name(), ":", fi.Mode().IsRegular()))
		}
		sort.Strings(sizes)
		fmt.Println(sizes, err)
		_, err = d.Readdir(1)
		fmt.Println(err)
		d.Close()
	})
	// Output:
	// a.txt false ---------- true a.txt
	// b.txt false ---------- true b.txt
	// c.lnk false L--------- true c.lnk
	// sub true d--------- true sub
	// open missing: no such file or directory
	// [a.txt b.txt c.lnk sub] <nil>
	// 4 EOF
	// [a.txt:true b.txt:true c.lnk:false sub:false] <nil>
	// EOF
}

func ExampleMkdirTemp() {
	dir, err := os.MkdirTemp("", "example")
	if err != nil {
		fmt.Println(err)
	}
	defer os.RemoveAll(dir) // clean up

	fi, err := os.Stat(dir)
	fmt.Println(fi.IsDir(), fi.Mode().Perm().String(), err, strings.HasPrefix(fi.Name(), "example"))
	d2, _ := os.MkdirTemp(dir, "x*y")
	fmt.Println(strings.HasPrefix(d2, dir+"/x"), strings.HasSuffix(d2, "y"))
	_, err = os.MkdirTemp(dir, "a/b")
	fmt.Println(err)
	_, err = os.MkdirTemp(dir+"/missing", "x")
	fmt.Println(os.IsNotExist(err))
	// Output:
	// true -rwx------ <nil> true
	// true true
	// mkdirtemp a/b: pattern contains path separator
	// true
}

func ExampleCreateTemp() {
	f, err := os.CreateTemp("", "example*.txt")
	if err != nil {
		fmt.Println(err)
	}
	defer os.Remove(f.Name()) // clean up

	if _, err := f.Write([]byte("content")); err != nil {
		fmt.Println(err)
	}
	fi, _ := f.Stat()
	fmt.Println(fi.Size(), fi.Mode().Perm().String(), strings.HasSuffix(f.Name(), ".txt"), strings.HasPrefix(f.Name(), os.TempDir()))
	if err := f.Close(); err != nil {
		fmt.Println(err)
	}
	_, err = os.CreateTemp("", "a/b")
	fmt.Println(err)
	// Output:
	// 7 -rw------- true true
	// createtemp a/b: pattern contains path separator
}

func ExampleMkdirAll() {
	inTemp(func() {
		err := os.MkdirAll("test/subdir", 0750)
		fmt.Println(err)
		fmt.Println(os.MkdirAll("test/subdir", 0750))
		err = os.WriteFile("test/subdir/testfile.txt", []byte("Hello, Gophers!"), 0660)
		fmt.Println(err)
		fmt.Println(os.MkdirAll("test/subdir/testfile.txt/x", 0750))
		fmt.Println(os.Mkdir("test", 0750))
		fmt.Println(os.Mkdir("nope/x", 0750))
		fmt.Println(os.RemoveAll("test"), os.RemoveAll("test"), os.RemoveAll("."))
		fmt.Println(os.Remove("test"))
	})
	// Output:
	// <nil>
	// <nil>
	// <nil>
	// mkdir test/subdir/testfile.txt: not a directory
	// mkdir test: file exists
	// mkdir nope/x: no such file or directory
	// <nil> <nil> RemoveAll .: invalid argument
	// remove test: no such file or directory
}

func ExampleReadlink() {
	inTemp(func() {
		os.WriteFile("target", []byte("t"), 0644)
		fmt.Println(os.Symlink("target", "lnk"))
		fmt.Println(os.Link("target", "hard"))
		dst, err := os.Readlink("lnk")
		fmt.Println(dst, err)
		_, err = os.Readlink("target")
		fmt.Println(err)
		fmt.Println(os.Symlink("target", "lnk"))
		fmt.Println(os.Link("missing", "h2"))
		a, _ := os.Stat("target")
		b, _ := os.Stat("hard")
		c, _ := os.Lstat("lnk")
		d, _ := os.Stat("lnk")
		fmt.Println(os.SameFile(a, b), os.SameFile(a, c), os.SameFile(a, d))
		fmt.Println(os.Rename("hard", "renamed"), os.Rename("renamed", "target"))
		os.Mkdir("dir", 0755)
		fmt.Println(os.Rename("target", "dir"))
	})
	// Output:
	// <nil>
	// <nil>
	// target <nil>
	// readlink target: invalid argument
	// symlink target lnk: file exists
	// link missing h2: no such file or directory
	// true false true
	// <nil> <nil>
	// rename target dir: file exists
}

func ExampleChdir() {
	inTemp(func() {
		os.Mkdir("inner", 0755)
		wd, _ := os.Getwd()
		fmt.Println(os.Chdir("inner"))
		wd2, _ := os.Getwd()
		fmt.Println(strings.TrimPrefix(wd2, wd))
		d, _ := os.Open("..")
		fmt.Println(d.Chdir())
		d.Close()
		wd3, _ := os.Getwd()
		fmt.Println(wd3 == wd)
		fmt.Println(os.Chdir("missing"))
	})
	// Output:
	// <nil>
	// /inner
	// <nil>
	// true
	// chdir missing: no such file or directory
}

func ExamplePipe() {
	r, w, err := os.Pipe()
	fmt.Println(err)
	w.WriteString("through the pipe")
	w.Close()
	b, err := io.ReadAll(r)
	fmt.Printf("%q %v\n", b, err)
	r.Close()
	f := os.NewFile(2, "stderr")
	fmt.Println(f.Name(), f.Fd())
	fmt.Println(os.Stderr.Name(), os.Stdin.Name())
	fmt.Println(os.IsPathSeparator('/'), os.IsPathSeparator('\\'), string(os.PathSeparator), string(os.PathListSeparator))
	// Output:
	// <nil>
	// "through the pipe" <nil>
	// stderr 2
	// /dev/stderr /dev/stdin
	// true false / :
}

func ExampleGetpid() {
	fmt.Println(os.Getpid() > 0, os.Getppid() > 0, os.Getpid() != os.Getppid())
	fmt.Println(os.Getuid() == os.Geteuid(), os.Getgid() == os.Getegid())
	groups, err := os.Getgroups()
	fmt.Println(len(groups) > 0, err)
	fmt.Println(os.Getpagesize() >= 4096)
	h, err := os.Hostname()
	fmt.Println(h != "", err)
	home, err := os.UserHomeDir()
	fmt.Println(home == os.Getenv("HOME"), err)
	c, err := os.UserCacheDir()
	fmt.Println(strings.HasPrefix(c, home), err)
	cf, err := os.UserConfigDir()
	fmt.Println(strings.HasPrefix(cf, home), err)
	exe, err := os.Executable()
	fmt.Println(exe != "", err)
	fmt.Println(len(os.Args) > 0)
	// Output:
	// true true true
	// true true
	// true <nil>
	// true
	// true <nil>
	// true <nil>
	// true <nil>
	// true <nil>
	// true <nil>
	// true
}

func ExampleStartProcess() {
	r, w, _ := os.Pipe()
	attr := &os.ProcAttr{Dir: "/", Files: []*os.File{os.Stdin, w, os.Stderr}}
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", "pwd; echo hi; exit 3"}, attr)
	fmt.Println(err, p.Pid > 0)
	w.Close()
	out, _ := io.ReadAll(r)
	r.Close()
	fmt.Printf("%q\n", out)
	st, err := p.Wait()
	fmt.Println(st.String(), st.ExitCode(), st.Exited(), st.Success(), st.Pid() == p.Pid, err)
	fmt.Println(st.UserTime() >= 0, st.SystemTime() >= 0, st.Sys() != nil)
	_ = st.SysUsage()
	fmt.Println(p.Signal(os.Kill), p.Release())

	attr2 := &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}}
	p2, _ := os.StartProcess("/bin/sleep", []string{"sleep", "5"}, attr2)
	q, err := os.FindProcess(p2.Pid)
	fmt.Println(q.Pid == p2.Pid, err)
	fmt.Println(q.Signal(os.Kill)) // SIGKILL: not lost if the child has not exec'd yet
	st2, _ := p2.Wait()
	fmt.Println(st2.String(), st2.ExitCode(), st2.Exited(), st2.Success())
	p3, _ := os.StartProcess("/bin/sleep", []string{"sleep", "5"}, attr2)
	fmt.Println(p3.Kill())
	st3, _ := p3.Wait()
	fmt.Println(st3.String(), os.Kill.String(), os.Interrupt.String())
	fmt.Println(p3.Kill())
	// Which error is the OS's: "process already finished" from a Linux
	// pidfd, "process handle unavailable" where there is none.
	fmt.Println(p3.WithHandle(func(h uintptr) {}) != nil)
	_, err = os.StartProcess("/no/such/prog", []string{"x"}, attr2)
	fmt.Println(err)
	_, err = os.StartProcess("/bin/sh", []string{"sh"}, &os.ProcAttr{Dir: "/no/such/dir"})
	fmt.Println(err)
	// Output:
	// <nil> true
	// "/\nhi\n"
	// exit status 3 3 true false true <nil>
	// true true true
	// os: process already finished <nil>
	// true <nil>
	// <nil>
	// signal: killed -1 false false
	// <nil>
	// signal: killed killed interrupt
	// os: process already finished
	// true
	// fork/exec /no/such/prog: no such file or directory
	// chdir /no/such/dir: no such file or directory
}

func ExampleRoot() {
	inTemp(func() {
		os.MkdirAll("root/sub", 0755)
		os.WriteFile("outside.txt", []byte("secret"), 0644)
		os.Symlink("../outside.txt", "root/escape")
		os.Symlink("sub", "root/inner")
		r, err := os.OpenRoot("root")
		fmt.Println(err, r.Name())
		fmt.Println(r.WriteFile("sub/a.txt", []byte("in root"), 0644))
		b, err := r.ReadFile("inner/a.txt")
		fmt.Printf("%q %v\n", b, err)
		_, err = r.ReadFile("escape")
		fmt.Println(err)
		_, err = r.Open("../outside.txt")
		fmt.Println(err)
		_, err = r.Open("/etc/hosts")
		fmt.Println(err)
		f, err := r.Create("new.txt")
		fmt.Println(err)
		f.WriteString("new")
		f.Close()
		f, err = r.OpenFile("new.txt", os.O_RDONLY, 0)
		fmt.Println(err)
		f.Close()
		fmt.Println(r.Mkdir("d1", 0755), r.MkdirAll("d2/x/y", 0755), r.Mkdir("d1", 0755))
		fi, err := r.Stat("d2/x")
		fmt.Println(fi.Name(), fi.IsDir(), err)
		fi, err = r.Lstat("inner")
		fmt.Println(fi.Mode()&os.ModeSymlink != 0, err)
		s, err := r.Readlink("inner")
		fmt.Println(s, err)
		fmt.Println(r.Chmod("new.txt", 0600), r.Chown("new.txt", -1, -1), r.Lchown("inner", -1, -1))
		fmt.Println(r.Chtimes("new.txt", time.Unix(1e9, 0), time.Unix(1e9, 0)))
		fmt.Println(r.Rename("new.txt", "sub/moved.txt"), r.Link("sub/moved.txt", "hard.txt"), r.Symlink("hard.txt", "soft"))
		fmt.Println(r.Remove("hard.txt"), r.Remove("missing"), r.RemoveAll("d2"), r.Remove("."))
		sub, err := r.OpenRoot("sub")
		fmt.Println(err, sub.Name())
		names := []string{}
		fs.WalkDir(r.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			names = append(names, path)
			return nil
		})
		fmt.Println(names)
		fmt.Println(sub.Close(), r.Close())
		_, err = r.Open("sub/a.txt")
		fmt.Println(err)
		f, err = os.OpenInRoot("root", "sub/a.txt")
		fmt.Println(err)
		f.Close()
		_, err = os.OpenInRoot("root", "../outside.txt")
		fmt.Println(err)
		_, err = os.OpenRoot("missing")
		fmt.Println(err)
	})
	// Output:
	// <nil> root
	// <nil>
	// "in root" <nil>
	// openat escape: path escapes from parent
	// openat ../outside.txt: path escapes from parent
	// openat /etc/hosts: path escapes from parent
	// <nil>
	// <nil>
	// <nil> <nil> mkdirat d1: file exists
	// x true <nil>
	// true <nil>
	// sub <nil>
	// <nil> <nil> <nil>
	// <nil>
	// <nil> <nil> <nil>
	// <nil> removeat missing: no such file or directory <nil> removeat .: invalid argument
	// <nil> root/sub
	// [. d1 escape inner soft sub sub/a.txt sub/moved.txt]
	// <nil> <nil>
	// openat sub/a.txt: file already closed
	// <nil>
	// openat ../outside.txt: path escapes from parent
	// open missing: no such file or directory
}

func ExampleDirFS() {
	inTemp(func() {
		os.MkdirAll("src/a/b", 0755)
		os.WriteFile("src/top.txt", []byte("top"), 0644)
		os.WriteFile("src/a/b/deep.txt", []byte("deep"), 0755)
		fsys := os.DirFS("src")
		b, err := fs.ReadFile(fsys, "a/b/deep.txt")
		fmt.Printf("%q %v\n", b, err)
		_, err = fsys.(fs.ReadFileFS).ReadFile("../x")
		fmt.Println(err)
		_, err = fs.ReadFile(fsys, "missing")
		fmt.Println(err)
		fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
			fmt.Println("walk:", path, d.IsDir())
			return nil
		})
		fmt.Println(os.CopyFS("dst", fsys))
		data, err := os.ReadFile("dst/a/b/deep.txt")
		fi, _ := os.Stat("dst/a/b/deep.txt")
		fmt.Printf("%q %v %v\n", data, err, fi.Mode()&0100 != 0)
		err = os.CopyFS("dst", fsys)
		fmt.Println(err != nil)
	})
	// Output:
	// "deep" <nil>
	// readfile ../x: invalid argument
	// open missing: no such file or directory
	// walk: . true
	// walk: a true
	// walk: a/b true
	// walk: a/b/deep.txt false
	// walk: top.txt false
	// <nil>
	// "deep" <nil> true
	// true
}

func sigName(s os.Signal) string        { return s.String() }
func fileName(f *os.File) string        { return f.Name() }
func describe(fi os.FileInfo) string    { return fi.Name() + " " + fi.Mode().String() }
func rootName(r *os.Root) string        { return r.Name() }
func stateText(st *os.ProcessState) string { return st.String() }
func modeText(m os.FileMode) string     { return m.String() }

func ExampleFileInfo() {
	inTemp(func() {
		f, err := os.OpenFile("t.txt", os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_SYNC, 0644)
		fmt.Println(err, fileName(f))
		f.WriteString("abc")
		f.Close()
		fi, _ := os.Stat("t.txt")
		fmt.Println(describe(fi), modeText(fi.Mode()|os.ModeDir))
		var entries []os.DirEntry
		entries, err = os.ReadDir(".")
		fmt.Println(len(entries), err)
		r, _ := os.OpenRoot(".")
		fmt.Println(rootName(r) == ".")
		r.Close()
		p, _ := os.StartProcess("/usr/bin/true", []string{"true"}, &os.ProcAttr{})
		st, _ := p.Wait()
		fmt.Println(stateText(st), sigName(os.Kill), sigName(os.Interrupt))
		_, err = os.Open("missing")
		var pe *os.PathError
		fmt.Println(errors.As(err, &pe), pe.Path)
		exit := os.Exit
		fmt.Println(exit != nil)
	})
	// Output:
	// <nil> t.txt
	// t.txt -rw-r--r-- drw-r--r--
	// 1 <nil>
	// true
	// exit status 0 killed interrupt
	// true missing
	// true
}
