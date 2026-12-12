//go:build ignore

// The Go version of main.goc: same protocol handling, same endpoints, same
// live cache. Uses raw net.Conn (not net/http) so both sides do the same work.
// Run with GOMAXPROCS=3.
package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type Cache struct {
	m map[string]string
}

func newCache(n int) *Cache {
	c := &Cache{m: map[string]string{}}
	for i := 0; i < n; i++ {
		k := "user:" + strconv.Itoa(i)
		c.m[k] = "{\"id\":" + strconv.Itoa(i) + ",\"name\":\"user" + strconv.Itoa(i) + "\",\"tier\":\"gold\"}"
	}
	return c
}

func envInt(name string, def int) int {
	v, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return def
	}
	return v
}

func handleJSON(cache *Cache, head string, seq int) string {
	lines := strings.Split(head, "\r\n")
	headers := map[string]string{}
	for _, line := range lines[1:] {
		k, v, ok := strings.Cut(line, ":")
		if ok {
			headers[strings.ToLower(k)] = strings.TrimSpace(v)
		}
	}
	val := ""
	if len(cache.m) > 0 {
		val = cache.m["user:"+strconv.Itoa(seq%len(cache.m))]
	}
	var b strings.Builder
	b.WriteString("{\"user\":")
	b.WriteString(val)
	b.WriteString(",\"host\":")
	b.WriteString(strconv.Quote(headers["host"]))
	b.WriteString(",\"seq\":")
	b.WriteString(strconv.Itoa(seq))
	b.WriteString("}")
	return b.String()
}

var crlf2 = []byte("\r\n\r\n")

func serveConn(cache *Cache, conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 4096)
	n, seq := 0, 0
	for {
		m, err := conn.Read(buf[n:])
		if err != nil || m == 0 {
			return
		}
		n += m
		for {
			end := bytes.Index(buf[:n], crlf2)
			if end < 0 {
				break
			}
			head := string(buf[:end])
			body := "Hello, World!"
			if strings.HasPrefix(head, "GET /json ") {
				body = handleJSON(cache, head, seq)
			} else if !strings.HasPrefix(head, "GET /plaintext ") {
				body = "not found"
			}
			seq++
			resp := "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: " +
				strconv.Itoa(len(body)) + "\r\n\r\n" + body
			if _, err := conn.Write([]byte(resp)); err != nil {
				return
			}
			n = copy(buf, buf[end+4:n])
		}
		if n == len(buf) {
			return
		}
	}
}

func main() {
	cache := newCache(envInt("CACHE_N", 200000))
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Println("listen:", err)
		return
	}
	fmt.Println("go listening on", ln.Addr(), "GOMAXPROCS", runtime.GOMAXPROCS(0), "cache", len(cache.m))
	// run.sh stops the server with SIGTERM: report the GC count then,
	// instead of running with GODEBUG=gctrace=1, whose per-GC stderr writes
	// would slow the Go side alone.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)
	go func() {
		<-sigs
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		fmt.Printf("gcs=%d\n", ms.NumGC)
		os.Exit(0)
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		go serveConn(cache, conn)
	}
}
