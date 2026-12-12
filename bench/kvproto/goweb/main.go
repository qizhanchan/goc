//go:build ignore

// Workload B in Go: a goroutine per HTTP connection, each with its own KV
// connection, the same parsing as common/web.goc (no net/http, so both
// sides do the same work). Run with GOMAXPROCS=1 for the one-core
// comparison.
//
//	ADDR (default 127.0.0.1:8094), KV (default 127.0.0.1:6401)
package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"strconv"
)

func parseInt(b []byte, i int) (int, int, int) {
	v, neg, digits := 0, false, 0
	if i < len(b) && b[i] == '-' {
		neg = true
		i++
	}
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		v = v*10 + int(b[i]-'0')
		i++
		digits++
	}
	if i+1 >= len(b) {
		return 0, 0, 0
	}
	if digits == 0 || b[i] != '\r' || b[i+1] != '\n' {
		return 0, 0, -1
	}
	if neg {
		v = -v
	}
	return v, i + 2, 1
}

func parseRequest(b []byte) (int, int, int) {
	e := bytes.Index(b, []byte("\r\n\r\n"))
	if e < 0 {
		if len(b) > 8192 {
			return -1, 0, 0
		}
		return 0, 0, 0
	}
	end := e + 4
	if !bytes.HasPrefix(b, []byte("GET /u/")) {
		return -1, 0, 0
	}
	lo, hi := 7, 7
	for hi < end && b[hi] != ' ' {
		hi++
	}
	return end, lo, hi
}

func parseBulk(b []byte) (int, int, int) {
	if len(b) == 0 {
		return 0, 0, 0
	}
	if b[0] != '$' {
		return -1, 0, 0
	}
	l, i, st := parseInt(b, 1)
	if st <= 0 {
		return st, 0, 0
	}
	if l < 0 {
		return i, i, i
	}
	if i+l+2 > len(b) {
		return 0, 0, 0
	}
	return i + l + 2, i, i + l
}

type kvConn struct {
	c   net.Conn
	buf []byte
	n   int
	req []byte
}

func (k *kvConn) get(prefix string, id []byte, val []byte) ([]byte, bool) {
	k.req = append(k.req[:0], "*2\r\n$3\r\nGET\r\n$"...)
	k.req = strconv.AppendInt(k.req, int64(len(prefix)+len(id)), 10)
	k.req = append(k.req, "\r\n"...)
	k.req = append(k.req, prefix...)
	k.req = append(k.req, id...)
	k.req = append(k.req, "\r\n"...)
	if _, err := k.c.Write(k.req); err != nil {
		return val, false
	}
	for {
		m, lo, hi := parseBulk(k.buf[:k.n])
		if m < 0 {
			return val, false
		}
		if m > 0 {
			val = append(val[:0], k.buf[lo:hi]...)
			copy(k.buf, k.buf[m:k.n])
			k.n -= m
			return val, true
		}
		if k.n == len(k.buf) {
			return val, false
		}
		r, err := k.c.Read(k.buf[k.n:])
		if err != nil || r == 0 {
			return val, false
		}
		k.n += r
	}
}

func appendJSON(out, v []byte) []byte {
	if len(v) == 0 {
		return append(out, "null"...)
	}
	return append(out, v...)
}

func appendResponse(out, user, stats []byte) []byte {
	n := len(`{"user":,"stats":}`)
	for _, v := range [][]byte{user, stats} {
		if len(v) == 0 {
			n += 4
		} else {
			n += len(v)
		}
	}
	out = append(out, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: "...)
	out = strconv.AppendInt(out, int64(n), 10)
	out = append(out, "\r\n\r\n{\"user\":"...)
	out = appendJSON(out, user)
	out = append(out, ",\"stats\":"...)
	out = appendJSON(out, stats)
	return append(out, '}')
}

func serve(c net.Conn, kvAddr string) {
	defer c.Close()
	kc, err := net.Dial("tcp", kvAddr)
	if err != nil {
		return
	}
	defer kc.Close()
	kv := &kvConn{c: kc, buf: make([]byte, 4096)}
	buf := make([]byte, 8192)
	n := 0
	var out, user, stats []byte
	for {
		m, err := c.Read(buf[n:])
		if err != nil || m == 0 {
			return
		}
		n += m
		for {
			used, lo, hi := parseRequest(buf[:n])
			if used < 0 {
				n = 0
				break
			}
			if used == 0 {
				break
			}
			id := buf[lo:hi]
			var ok bool
			if user, ok = kv.get("user:", id, user); !ok {
				return
			}
			if stats, ok = kv.get("stats:", id, stats); !ok {
				return
			}
			out = appendResponse(out, user, stats)
			copy(buf, buf[used:n])
			n -= used
		}
		if len(out) > 0 {
			if _, err := c.Write(out); err != nil {
				return
			}
			out = out[:0]
		}
	}
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8094"
	}
	kvAddr := os.Getenv("KV")
	if kvAddr == "" {
		kvAddr = "127.0.0.1:6401"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Println("listen:", err)
		return
	}
	fmt.Println("goweb listening on", ln.Addr())
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go serve(c, kvAddr)
	}
}
