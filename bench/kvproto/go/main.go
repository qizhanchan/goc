//go:build ignore

// The Go baseline: a goroutine per connection, the same RESP handling and
// commands as common/kv.goc, the store behind one sync.Mutex (locked once per
// read's worth of commands, as P1 does). Run with GOMAXPROCS=1 for the
// one-core comparison.
//
//	ADDR (default 127.0.0.1:6404)
package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync"
)

type store struct {
	mu sync.Mutex
	m  map[string][]byte
}

const maxArgs = 8

type cmd struct {
	n   int
	pos [maxArgs * 2]int
}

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
		if digits > 18 {
			return 0, 0, -1
		}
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

func parse(b []byte, c *cmd) int {
	if len(b) == 0 {
		return 0
	}
	if b[0] != '*' {
		return -1
	}
	n, i, st := parseInt(b, 1)
	if st <= 0 {
		return st
	}
	if n < 1 || n > maxArgs {
		return -1
	}
	c.n = n
	for k := 0; k < n; k++ {
		if i >= len(b) {
			return 0
		}
		if b[i] != '$' {
			return -1
		}
		l, j, st2 := parseInt(b, i+1)
		if st2 <= 0 {
			return st2
		}
		if l < 0 || l > 512*1024*1024 {
			return -1
		}
		if j+l+2 > len(b) {
			return 0
		}
		c.pos[2*k] = j
		c.pos[2*k+1] = j + l
		i = j + l + 2
	}
	return i
}

func (s *store) exec(b []byte, c *cmd, out []byte) []byte {
	name := b[c.pos[0]:c.pos[1]]
	switch {
	case bytes.EqualFold(name, []byte("GET")) && c.n == 2:
		if v, ok := s.m[string(b[c.pos[2]:c.pos[3]])]; ok {
			out = append(out, '$')
			out = strconv.AppendInt(out, int64(len(v)), 10)
			out = append(out, "\r\n"...)
			out = append(out, v...)
			return append(out, "\r\n"...)
		}
		return append(out, "$-1\r\n"...)
	case bytes.EqualFold(name, []byte("SET")) && c.n >= 3:
		s.m[string(b[c.pos[2]:c.pos[3]])] = append([]byte(nil), b[c.pos[4]:c.pos[5]]...)
		return append(out, "+OK\r\n"...)
	case bytes.EqualFold(name, []byte("PING")):
		return append(out, "+PONG\r\n"...)
	case bytes.EqualFold(name, []byte("CONFIG")):
		return append(out, "*0\r\n"...)
	}
	return append(out, "-ERR unknown command\r\n"...)
}

func serve(c net.Conn, s *store) {
	defer c.Close()
	buf := make([]byte, 16*1024)
	r, w := 0, 0
	var out []byte
	for {
		if w == len(buf) {
			if r > 0 {
				copy(buf, buf[r:w])
				w -= r
				r = 0
			} else {
				nb := make([]byte, 2*len(buf))
				copy(nb, buf[:w])
				buf = nb
			}
		}
		m, err := c.Read(buf[w:])
		if err != nil || m == 0 {
			return
		}
		w += m
		bad := false
		s.mu.Lock()
		for r < w {
			var cm cmd
			n := parse(buf[r:w], &cm)
			if n == 0 {
				break
			}
			if n < 0 {
				bad = true
				break
			}
			out = s.exec(buf[r:r+n], &cm, out)
			r += n
		}
		s.mu.Unlock()
		if len(out) > 0 {
			if _, err := c.Write(out); err != nil {
				return
			}
			out = out[:0]
		}
		if bad {
			c.Write([]byte("-ERR protocol error\r\n"))
			return
		}
		if r == w {
			r, w = 0, 0
		}
	}
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:6404"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Println("listen:", err)
		return
	}
	fmt.Println("go listening on", ln.Addr())
	s := &store{m: map[string][]byte{}}
	for {
		c, err := ln.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		go serve(c, s)
	}
}
