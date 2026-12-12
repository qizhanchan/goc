package syslog_test

import (
	"fmt"
	"log/syslog"
	"net"
	"os"
	"strconv"
	"strings"
)

// typeNames mentions the types the examples only reach through constructors.
func typeNames(w *syslog.Writer) {}

// Each example runs alone in scripts/example_output.py.
var _ = os.Getpid
var _ = strconv.Itoa
var _ = net.Dial

// normalize replaces the timestamp, hostname and pid of a received syslog
// line, which differ from run to run.
func normalize(line string, local bool) string {
	pri, rest, _ := strings.Cut(line, ">")
	if local {
		// time.Stamp is 15 bytes wide.
		rest = rest[15:]
		rest = " TS" + rest
	} else {
		_, rest, _ = strings.Cut(rest, " ")
		_, rest, _ = strings.Cut(rest, " ")
		rest = " TS HOST " + rest
	}
	tag, msg, _ := strings.Cut(rest, "[")
	_, msg, _ = strings.Cut(msg, "]")
	return pri + ">" + tag + "[PID]" + msg
}

func ExampleDial() {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	fmt.Println(err)
	w, err := syslog.Dial("udp", pc.LocalAddr().String(), syslog.LOG_WARNING|syslog.LOG_DAEMON, "demotag")
	fmt.Println(err)
	fmt.Fprintf(w, "This is a daemon warning with demotag.")
	w.Emerg("And this is a daemon emergency with demotag.")
	w.Alert("alert")
	w.Crit("crit")
	w.Err("err")
	w.Warning("warning")
	w.Notice("notice")
	w.Info("info")
	w.Debug("debug\n")
	n, err := w.Write([]byte("written"))
	fmt.Println(n, err)
	buf := make([]byte, 1024)
	for i := 0; i < 10; i++ {
		m, _, rerr := pc.ReadFrom(buf[:])
		if rerr != nil {
			fmt.Println(rerr)
			break
		}
		fmt.Printf("%q\n", normalize(string(buf[:m]), false))
	}
	fmt.Println(w.Close())
	fmt.Println(w.Close())
	// Writing after Close reconnects.
	fmt.Println(w.Info("again"))
	m, _, _ := pc.ReadFrom(buf[:])
	fmt.Printf("%q\n", normalize(string(buf[:m]), false))
	w.Close()
	pc.Close()

	_, err = syslog.Dial("udp", "127.0.0.1:514", syslog.LOG_LOCAL7|syslog.LOG_DEBUG+1, "x")
	fmt.Println(err)
	_, err = syslog.Dial("udp", "127.0.0.1:514", -1, "x")
	fmt.Println(err)
	_, err = syslog.Dial("nonet", "x", syslog.LOG_INFO, "x")
	fmt.Println(err != nil)
	// Output:
	// <nil>
	// <nil>
	// 7 <nil>
	// "<28> TS HOST demotag[PID]: This is a daemon warning with demotag.\n"
	// "<24> TS HOST demotag[PID]: And this is a daemon emergency with demotag.\n"
	// "<25> TS HOST demotag[PID]: alert\n"
	// "<26> TS HOST demotag[PID]: crit\n"
	// "<27> TS HOST demotag[PID]: err\n"
	// "<28> TS HOST demotag[PID]: warning\n"
	// "<29> TS HOST demotag[PID]: notice\n"
	// "<30> TS HOST demotag[PID]: info\n"
	// "<31> TS HOST demotag[PID]: debug\n"
	// "<28> TS HOST demotag[PID]: written\n"
	// <nil>
	// <nil>
	// <nil>
	// "<30> TS HOST demotag[PID]: again\n"
	// log/syslog: invalid priority
	// log/syslog: invalid priority
	// true
}

func ExampleDial_unixgram() {
	path := os.TempDir() + "/goc-syslog-" + strconv.Itoa(os.Getpid()) + ".sock"
	os.Remove(path)
	la := net.UnixAddr{Name: path, Net: "unixgram"}
	l, err := net.ListenUnixgram("unixgram", &la)
	fmt.Println(err)
	w, err := syslog.Dial("unixgram", path, syslog.LOG_MAIL, "local")
	fmt.Println(err)
	w.Notice("short header")
	w.Write([]byte("default severity\n"))
	buf := make([]byte, 1024)
	for i := 0; i < 2; i++ {
		m, _, _ := l.ReadFrom(buf[:])
		fmt.Printf("%q\n", normalize(string(buf[:m]), true))
	}
	w.Close()
	l.Close()
	os.Remove(path)
	// Output:
	// <nil>
	// <nil>
	// "<21> TS local[PID]: short header\n"
	// "<16> TS local[PID]: default severity\n"
}

func ExampleNewLogger() {
	l, err := syslog.NewLogger(syslog.LOG_USER|syslog.LOG_DEBUG, 0)
	fmt.Println(err)
	if err == nil {
		l.Print("goc log/syslog example")
	}
	w, err := syslog.New(syslog.LOG_USER|syslog.LOG_DEBUG, "example")
	fmt.Println(err)
	if err == nil {
		w.Close()
	}
	fmt.Println(syslog.LOG_EMERG, syslog.LOG_ALERT, syslog.LOG_CRIT, syslog.LOG_ERR, syslog.LOG_WARNING,
		syslog.LOG_NOTICE, syslog.LOG_INFO, syslog.LOG_DEBUG)
	fmt.Println(syslog.LOG_KERN, syslog.LOG_USER, syslog.LOG_MAIL, syslog.LOG_DAEMON, syslog.LOG_AUTH,
		syslog.LOG_SYSLOG, syslog.LOG_LPR, syslog.LOG_NEWS, syslog.LOG_UUCP, syslog.LOG_CRON,
		syslog.LOG_AUTHPRIV, syslog.LOG_FTP)
	fmt.Println(syslog.LOG_LOCAL0, syslog.LOG_LOCAL1, syslog.LOG_LOCAL2, syslog.LOG_LOCAL3,
		syslog.LOG_LOCAL4, syslog.LOG_LOCAL5, syslog.LOG_LOCAL6, syslog.LOG_LOCAL7)
	var p syslog.Priority = syslog.LOG_ALERT | syslog.LOG_FTP
	fmt.Println(p)
	// Output:
	// <nil>
	// <nil>
	// 0 1 2 3 4 5 6 7
	// 0 8 16 24 32 40 48 56 64 72 80 88
	// 128 136 144 152 160 168 176 184
	// 89
}
