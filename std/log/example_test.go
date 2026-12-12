package log_test

import (
	"fmt"
	"log"
	"strings"
	"testing"
)

// printer is a writer that prints what it gets (the standard logger's
// output in these examples).
type printer struct{}

func (p *printer) Write(b []byte) (int, error) {
	fmt.Printf("printer: %q\n", string(b))
	return len(b), nil
}

func ExampleLogger() {
	var buf strings.Builder
	logger := log.New(&buf, "logger: ", 0)
	logger.Print("Hello, log file!")
	logger.Printf("n=%03d", 7)
	logger.Println(3.5)
	logger.Print("ends with newline\n")
	fmt.Print(buf.String())
	// Output:
	// logger: Hello, log file!
	// logger: n=007
	// logger: 3.5
	// logger: ends with newline
}

func ExampleLogger_Output() {
	var buf strings.Builder
	logger := log.New(&buf, "INFO: ", log.Lmsgprefix)
	logger.Output(2, "Hello world")
	logger.SetPrefix("WARN: ")
	logger.SetFlags(0)
	logger.Output(1, "second")
	fmt.Println(logger.Prefix(), logger.Flags(), logger.Writer() != nil)
	var other strings.Builder
	logger.SetOutput(&other)
	logger.Print("to other")
	fmt.Print(buf.String(), other.String())
	// Output:
	// WARN:  0 true
	// INFO: Hello world
	// WARN: second
	// WARN: to other
}

func ExampleSetOutput() {
	fmt.Println(log.Flags() == log.LstdFlags, log.Ldate, log.Ltime, log.Lmicroseconds, log.Llongfile, log.Lshortfile, log.LUTC, log.Lmsgprefix)
	log.SetOutput(&printer{})
	log.SetFlags(0)
	log.SetPrefix("std: ")
	fmt.Println(log.Flags(), log.Prefix(), log.Writer() != nil)
	log.Print("print")
	log.Printf("x=%v", true)
	log.Println("line")
	log.Output(1, "output")
	d := log.Default()
	fmt.Println(d.Prefix(), d.Flags())
	// Output:
	// true 1 2 4 8 16 32 64
	// 0 std:  true
	// printer: "std: print\n"
	// printer: "std: x=true\n"
	// printer: "std: line\n"
	// printer: "std: output\n"
	// std:  0
}

// fatalAndPanic shows the calls that end the program; never run.
func fatalAndPanic(l *log.Logger) {
	l.Fatal("x")
	l.Fatalf("%d", 1)
	l.Fatalln("x")
	l.Panic("x")
	l.Panicf("%d", 1)
	l.Panicln("x")
	log.Fatal("x")
	log.Fatalf("%d", 1)
	log.Fatalln("x")
	log.Panic("x")
	log.Panicf("%d", 1)
	log.Panicln("x")
}

type sink struct {
	n int
}

func (s *sink) Write(b []byte) (int, error) {
	s.n += len(b)
	return len(b), nil
}

func BenchmarkPrintf(b *testing.B) {
	var w sink
	logger := log.New(&w, "bench: ", 0)
	for i := 0; i < b.N; i++ {
		logger.Printf("i=%d", i)
	}
}
