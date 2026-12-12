package flag_test

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// delay is a default duration.
const delay = 1500 * time.Millisecond

// list is a custom flag.Value collecting comma-separated items.
type list struct {
	items []string
}

func (l *list) String() string { return strings.Join(l.items, ",") }

func (l *list) Set(s string) error {
	if s == "" {
		return errors.New("empty item")
	}
	l.items = append(l.items, strings.Split(s, ",")...)
	return nil
}

// level is an encoding.TextMarshaler / TextUnmarshaler.
type level struct {
	n int
}

func (l level) MarshalText() ([]byte, error) {
	names := []string{"debug", "info", "warn", "error"}
	return []byte(names[l.n]), nil
}

func (l *level) UnmarshalText(b []byte) error {
	switch string(b) {
	case "debug":
		l.n = 0
	case "info":
		l.n = 1
	case "warn":
		l.n = 2
	case "error":
		l.n = 3
	default:
		return errors.New("unknown level " + strconv.Quote(string(b)))
	}
	return nil
}

// val is the text of the named flag's value.
func val(fs *flag.FlagSet, name string) string {
	if f := fs.Lookup(name); f != nil {
		return f.Value.String()
	}
	return ""
}

// getText formats a Getter's value.
func getText(g flag.Getter) string {
	return fmt.Sprint(g.Get())
}

func ExampleFlagSet() {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	verbose := fs.Bool("v", false, "verbose output")
	n := fs.Int("n", 3, "number of `items`")
	big := fs.Int64("big", -1, "an int64")
	u := fs.Uint("u", 7, "a uint")
	u64 := fs.Uint64("u64", 0, "a uint64")
	name := fs.String("name", "gopher", "your name")
	f := fs.Float64("f", 0.5, "a factor")
	d := fs.Duration("d", delay, "delay")
	err := fs.Parse([]string{"-v", "-n=7", "--name", "x y", "-big", "0x10", "-u64=18446744073709551615", "-f", "1e3", "-d", "1h2m3.5s", "rest", "-z"})
	fmt.Println(err, fs.Parsed(), fs.Name(), fs.ErrorHandling() == flag.ContinueOnError)
	fmt.Println(*verbose, *n, *big, *u, *u64, *name, *f, *d)
	fmt.Println(fs.NFlag(), fs.NArg(), fs.Args(), fs.Arg(0), fs.Arg(1), fs.Arg(5) == "")
	var eh flag.ErrorHandling = fs.ErrorHandling()
	fmt.Println(eh, flag.ExitOnError, flag.PanicOnError)
	if f := fs.Lookup("n"); f != nil {
		fmt.Println(getText(f.Value.(flag.Getter)))
	}
	// Output:
	// <nil> true demo true
	// true 7 16 7 18446744073709551615 x y 1000 1h2m3.5s
	// 7 2 [rest -z] rest -z true
	// 0 1 2
	// 7
}

func ExampleFlagSet_IntVar() {
	fs := flag.NewFlagSet("vars", flag.ContinueOnError)
	var (
		b   bool
		i   int
		i64 int64
		u   uint
		u64 uint64
		s   string
		f   float64
		d   time.Duration
	)
	fs.BoolVar(&b, "b", true, "")
	fs.IntVar(&i, "i", 1, "")
	fs.Int64Var(&i64, "i64", 2, "")
	fs.UintVar(&u, "u", 3, "")
	fs.Uint64Var(&u64, "u64", 4, "")
	fs.StringVar(&s, "s", "five", "")
	fs.Float64Var(&f, "f", 6.5, "")
	fs.DurationVar(&d, "d", 7*time.Second, "")
	err := fs.Parse([]string{"-b=false", "-i", "-10", "-s", "", "--", "-u", "9"})
	fmt.Println(err, fs.Args(), val(fs, "d"))
	fmt.Println(b, i, i64, u, u64, s == "", f)
	// Output:
	// <nil> [-u 9] 7s
	// false -10 2 3 4 true 6.5
}

func ExampleFlagSet_PrintDefaults() {
	var out strings.Builder
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(&out)
	fs.Bool("v", false, "verbose output")
	fs.Bool("x", true, "on by default")
	fs.Int("n", 3, "number of `items`")
	fs.String("name", "gopher", "your name")
	fs.String("empty", "", "no default shown")
	fs.Float64("f", 0, "a factor")
	fs.Duration("d", 0, "delay")
	fs.Duration("t", 90*time.Second, "timeout")
	fs.Uint("u", 0, "multi\nline usage")
	fs.Func("fn", "a func flag", func(string) error { return nil })
	fs.PrintDefaults()
	fmt.Print(out.String())
	// Output:
	// -d duration
	//     	delay
	//   -empty string
	//     	no default shown
	//   -f float
	//     	a factor
	//   -fn value
	//     	a func flag
	//   -n items
	//     	number of items (default 3)
	//   -name string
	//     	your name (default "gopher")
	//   -t duration
	//     	timeout (default 1m30s)
	//   -u uint
	//     	multi
	//     	line usage
	//   -v	verbose output
	//   -x	on by default (default true)
}

func ExampleFlagSet_Visit() {
	fs := flag.NewFlagSet("visit", flag.ContinueOnError)
	fs.Int("b", 1, "bee")
	fs.String("a", "x", "`path` to it")
	fs.Bool("c", false, "see")
	fs.Parse([]string{"-c", "-b", "2"})
	fs.VisitAll(func(f *flag.Flag) {
		name, usage := flag.UnquoteUsage(f)
		fmt.Printf("all %s %q %q %q %q\n", f.Name, f.Value.String(), f.DefValue, name, usage)
	})
	fs.Visit(func(f *flag.Flag) {
		fmt.Println("set", f.Name, f.Usage)
	})
	if f := fs.Lookup("b"); f != nil {
		fmt.Println(f.Name, f.Value.String(), f.DefValue)
	}
	fmt.Println(fs.Lookup("nope") == nil)
	fmt.Println(fs.Set("a", "changed"), fs.Set("nope", "1"), fs.Set("b", "bad"))
	if f := fs.Lookup("a"); f != nil {
		fmt.Println(f.Value.String(), fs.NFlag())
	}
	// Output:
	// all a "x" "x" "path" "path to it"
	// all b "2" "1" "int" "bee"
	// all c "true" "false" "" "see"
	// set b bee
	// set c see
	// b 2 1
	// true
	// <nil> no such flag -nope parse error
	// changed 3
}

func ExampleFlagSet_Parse_errors() {
	var out strings.Builder
	fs := flag.NewFlagSet("err", flag.ContinueOnError)
	fs.SetOutput(&out)
	fs.Int("n", 0, "a number")
	fs.Bool("q", false, "quiet")
	for _, args := range [][]string{{"-bogus"}, {"-n", "x"}, {"-n", "99999999999999999999"}, {"-n"}, {"---n"}, {"-q=maybe"}, {"-h"}, {"-=x"}} {
		err := fs.Parse(args)
		fmt.Println(err, err == flag.ErrHelp)
	}
	fmt.Print(out.String())
	// Output:
	// flag provided but not defined: -bogus false
	// invalid value "x" for flag -n: parse error false
	// invalid value "99999999999999999999" for flag -n: value out of range false
	// flag needs an argument: -n false
	// bad flag syntax: ---n false
	// invalid boolean value "maybe" for -q: parse error false
	// flag: help requested true
	// bad flag syntax: -=x false
	// flag provided but not defined: -bogus
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// invalid value "x" for flag -n: parse error
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// invalid value "99999999999999999999" for flag -n: value out of range
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// flag needs an argument: -n
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// bad flag syntax: ---n
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// invalid boolean value "maybe" for -q: parse error
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
	// bad flag syntax: -=x
	// Usage of err:
	//   -n int
	//     	a number
	//   -q	quiet
}

func ExampleFlagSet_Usage() {
	var out strings.Builder
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.SetOutput(&out)
	fs.Int("n", 0, "a number")
	fs.Parse([]string{"-x"})
	fs.Usage = func() { fmt.Println("custom usage") }
	fs.Parse([]string{"-y"})
	fs.Init("renamed", flag.ContinueOnError)
	fmt.Println(fs.Name(), fs.Output() != nil)
	fmt.Print(out.String())
	// Output:
	// custom usage
	// renamed true
	// flag provided but not defined: -x
	// Usage:
	//   -n int
	//     	a number
	// flag provided but not defined: -y
}

func ExampleFlagSet_Func() {
	fs := flag.NewFlagSet("func", flag.ContinueOnError)
	var out strings.Builder
	fs.SetOutput(&out)
	fs.Func("ip", "an `address`", func(s string) error {
		if !strings.Contains(s, ".") {
			return errors.New("not dotted")
		}
		fmt.Println("ip:", s)
		return nil
	})
	fs.BoolFunc("log", "log a message", func(s string) error {
		fmt.Println("log:", s)
		return nil
	})
	fmt.Println(fs.Parse([]string{"-ip", "1.2.3.4", "-log", "-log=yes", "-ip", "bad"}))
	fmt.Print(out.String())
	// Output:
	// ip: 1.2.3.4
	// log: true
	// log: yes
	// invalid value "bad" for flag -ip: not dotted
	// invalid value "bad" for flag -ip: not dotted
	// Usage of func:
	//   -ip address
	//     	an address
	//   -log
	//     	log a message
}

func ExampleFlagSet_Var() {
	fs := flag.NewFlagSet("var", flag.ContinueOnError)
	fs.Var(&list{}, "item", "items to add")
	var lv level
	fs.TextVar(&lv, "level", level{2}, "log level")
	err := fs.Parse([]string{"-item", "a,b", "-item", "c", "-level", "error"})
	if f := fs.Lookup("item"); f != nil {
		fmt.Println(err, f.Value.String(), f.DefValue == "")
	}
	if f := fs.Lookup("level"); f != nil {
		fmt.Println(f.Value.String(), f.DefValue, lv.n)
	}
	fmt.Println(fs.Set("level", "loud"), fs.Set("item", ""))
	// Output:
	// <nil> a,b,c true
	// error warn 3
	// unknown level "loud" empty item
}

func BenchmarkParse(b *testing.B) {
	args := []string{"-v", "-n=7", "--name", "x", "-d", "1m30s", "rest"}
	for i := 0; i < b.N; i++ {
		fs := flag.NewFlagSet("bench", flag.ContinueOnError)
		fs.Bool("v", false, "")
		fs.Int("n", 0, "")
		fs.String("name", "", "")
		fs.Duration("d", 0, "")
		fs.Parse(args)
	}
}
