package exec_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

var _ = bytes.NewBuffer
var _ = context.Background
var _ = errors.New
var _ = io.EOF
var _ = os.Getpid
var _ = strings.Join
var _ = time.Second
var _ = syscall.Getpid

func ExampleLookPath() {
	path, err := exec.LookPath("sh")
	fmt.Println(strings.HasSuffix(path, "/sh"), err)
	_, err = exec.LookPath("no-such-program-xyz")
	fmt.Println(err)
	var e *exec.Error
	if errors.As(err, &e) {
		fmt.Println(e.Name, e.Err == exec.ErrNotFound, e.Unwrap() == exec.ErrNotFound)
	}
	_, err = exec.LookPath("/etc/hosts")
	fmt.Println(err)
	_, err = exec.LookPath("/no/such/file")
	fmt.Println(err)
	p, err := exec.LookPath("/bin/sh")
	fmt.Println(p, err)
	fmt.Println(exec.ErrDot, exec.ErrWaitDelay)
	// Output:
	// true <nil>
	// exec: "no-such-program-xyz": executable file not found in $PATH
	// no-such-program-xyz true true
	// exec: "/etc/hosts": permission denied
	// exec: "/no/such/file": stat /no/such/file: no such file or directory
	// /bin/sh <nil>
	// cannot run executable found relative to current directory exec: WaitDelay expired before I/O complete
}

func ExampleCommand() {
	cmd := exec.Command("tr", "a-z", "A-Z")
	cmd.Stdin = strings.NewReader("some input")
	var out strings.Builder
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Printf("in all caps: %q\n", out.String())
	fmt.Println(cmd.Args, strings.HasSuffix(cmd.Path, "/tr"), cmd.ProcessState.Success())
	// Output:
	// in all caps: "SOME INPUT"
	// [tr a-z A-Z] true true
}

func ExampleCommand_environment() {
	cmd := exec.Command("sh", "-c", "echo $FOO $BAR")
	cmd.Env = append(os.Environ(),
		"FOO=duplicate_value", // ignored
		"FOO=actual_value",    // this value is used
		"BAR=bar",
	)
	out, err := cmd.Output()
	fmt.Printf("%q %v\n", out, err)
	// Output:
	// "actual_value bar\n" <nil>
}

func ExampleCmd_Output() {
	// Not date -r: a time on BSD, a file on GNU.
	out, err := exec.Command("echo", "1970").Output()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Printf("The year was %s", out)
	_, err = exec.Command("sh", "-c", "echo oops >&2; exit 2").Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		fmt.Printf("%v %q %d %v %v %v\n", ee.Error(), ee.Stderr, ee.ExitCode(), ee.Exited(), ee.Success(), ee.String())
		fmt.Println(ee.Pid() > 0, ee.Sys() != nil, ee.UserTime() >= 0, ee.SystemTime() >= 0)
		_ = ee.SysUsage()
	}
	// Output:
	// The year was 1970
	// exit status 2 "oops\n" 2 true false exit status 2
	// true true true true
}

func ExampleCmd_Run() {
	cmd := exec.Command("sleep", "0")
	err := cmd.Run()
	fmt.Printf("Command finished with error: %v\n", err)
	fmt.Println(cmd.Run())
	cmd = exec.Command("sh", "-c", "exit 7")
	err = cmd.Run()
	fmt.Println(err, cmd.ProcessState.ExitCode())
	err = exec.Command("no-such-program-xyz").Run()
	fmt.Println(err)
	err = exec.Command("/no/such/prog").Run()
	fmt.Println(err)
	var c exec.Cmd
	fmt.Println(c.Run())
	// Output:
	// Command finished with error: <nil>
	// exec: already started
	// exit status 7 7
	// exec: "no-such-program-xyz": executable file not found in $PATH
	// fork/exec /no/such/prog: no such file or directory
	// exec: no command
}

func ExampleCmd_Start() {
	cmd := exec.Command("sleep", "0")
	err := cmd.Start()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println(cmd.Process.Pid > 0, cmd.Start())
	err = cmd.Wait()
	fmt.Printf("Command finished with error: %v\n", err)
	fmt.Println(cmd.Wait())
	c2 := exec.Command("sleep", "5")
	c2.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c2.Start()
	c2.Process.Kill()
	fmt.Println(c2.Wait())
	// Output:
	// true exec: already started
	// Command finished with error: <nil>
	// exec: Wait was already called
	// signal: killed
}

func ExampleCmd_StdoutPipe() {
	cmd := exec.Command("echo", "-n", `{"Name": "Bob", "Age": 32}`)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Println(err)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println(err)
	}
	b, err := io.ReadAll(stdout)
	fmt.Printf("%s %v\n", b, err)
	if err := cmd.Wait(); err != nil {
		fmt.Println(err)
	}
	_, err = cmd.StdoutPipe()
	fmt.Println(err)
	// Output:
	// {"Name": "Bob", "Age": 32} <nil>
	// exec: Stdout already set
}

func ExampleCmd_StdinPipe() {
	cmd := exec.Command("cat")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fmt.Println(err)
	}
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Start()
	io.WriteString(stdin, "values written to stdin are passed to cmd's standard input")
	stdin.Close()
	err = cmd.Wait()
	fmt.Printf("%s %v\n", out.String(), err)
	// Output:
	// values written to stdin are passed to cmd's standard input <nil>
}

func ExampleCmd_StderrPipe() {
	cmd := exec.Command("sh", "-c", "echo stdout; echo 1>&2 stderr")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		fmt.Println(err)
	}
	var out strings.Builder
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		fmt.Println(err)
	}
	slurp, _ := io.ReadAll(stderr)
	fmt.Printf("%s", slurp)
	if err := cmd.Wait(); err != nil {
		fmt.Println(err)
	}
	fmt.Printf("%q\n", out.String())
	// Output:
	// stderr
	// "stdout\n"
}

func ExampleCmd_CombinedOutput() {
	cmd := exec.Command("sh", "-c", "echo stdout; echo 1>&2 stderr")
	stdoutStderr, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Printf("%s", stdoutStderr)
	c2 := exec.Command("true")
	var sb strings.Builder
	c2.Stdout = &sb
	_, err = c2.CombinedOutput()
	fmt.Println(err)
	_, err = c2.Output()
	fmt.Println(err)
	// Output:
	// stdout
	// stderr
	// exec: Stdout already set
	// exec: Stdout already set
}

func ExampleCmd_Environ() {
	cmd := exec.Command("pwd")

	// Set Dir before calling cmd.Environ so that it will include an
	// updated PWD variable (on platforms where that is used).
	cmd.Dir = "/"
	env := cmd.Environ()
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "PWD=") {
			n++
			fmt.Println(kv)
		}
	}
	out, err := cmd.Output()
	fmt.Printf("%s%v %d\n", out, err, n)
	c2 := exec.Command("env")
	c2.Env = []string{"A=1", "B=2", "A=3"}
	fmt.Println(c2.Environ())
	out, _ = c2.Output()
	fmt.Printf("%s", out)
	// Output:
	// PWD=/
	// /
	// <nil> 1
	// [B=2 A=3]
	// B=2
	// A=3
}

func ExampleCmd_String() {
	cmd := exec.Command("sh", "-c", "echo hi")
	fmt.Println(strings.HasSuffix(cmd.String(), "/sh -c echo hi"), cmd.Err)
	c2 := exec.Command("no-such-program-xyz", "a")
	fmt.Println(c2.String(), c2.Err)
	// cat, not ls: a missing file is status 1 for both GNU and BSD cat.
	c3 := exec.Command("sh", "-c", "cat; cat notes.txt >&3 2>&1")
	c3.Stdin = strings.NewReader("in\n")
	var b bytes.Buffer
	var b2 bytes.Buffer
	c3.Stdout = &b
	c3.Stderr = &b2
	r, w, _ := os.Pipe()
	c3.ExtraFiles = []*os.File{w}
	c3.Dir = os.TempDir()
	c3.WaitDelay = time.Second
	err := c3.Run()
	w.Close()
	extra, _ := io.ReadAll(r)
	fmt.Printf("%q %q %v %v\n", b.String(), b2.String(), err, len(extra) > 0)
	// Output:
	// true <nil>
	// no-such-program-xyz a exec: "no-such-program-xyz": executable file not found in $PATH
	// "in\n" "" exit status 1 true
}

func ExampleCommandContext() {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := exec.CommandContext(ctx, "sleep", "5").Run()
	fmt.Println(err, time.Since(start) < 3*time.Second)
	cmd := exec.CommandContext(context.Background(), "echo", "ok")
	out, err := cmd.Output()
	fmt.Printf("%q %v %v\n", out, err, cmd.Cancel != nil)
	// Output:
	// signal: killed true
	// "ok\n" <nil> true
}
