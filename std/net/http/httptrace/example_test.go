package httptrace_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"strings"
	"sync"
)

var _ = context.Background
var _ tls.ConnectionState
var _ = io.EOF
var _ = net.Listen
var _ = http.StatusOK
var _ textproto.MIMEHeader
var _ = strings.Contains
var _ sync.Mutex

func ExampleWithClientTrace() {
	fmt.Println(httptrace.ContextClientTrace(context.Background()) == nil)
	var si httptrace.DNSStartInfo
	var di httptrace.DNSDoneInfo
	var ci httptrace.GotConnInfo
	var wi httptrace.WroteRequestInfo
	fmt.Println(si.Host == "", len(di.Addrs), di.Err, di.Coalesced, ci.Conn == nil, ci.Reused, ci.WasIdle, ci.IdleTime.String(), wi.Err)

	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "traced") })}
	done := make(chan bool)
	go func() { srv.Serve(ln); done <- true }()

	var mu sync.Mutex
	var events []string
	add := func(s string) { mu.Lock(); events = append(events, s); mu.Unlock() }
	trace := &httptrace.ClientTrace{
		GetConn:              func(hostPort string) { add("GetConn") },
		GotConn:              func(info httptrace.GotConnInfo) { add(fmt.Sprint("GotConn reused=", info.Reused, " idle=", info.WasIdle)) },
		PutIdleConn:          func(err error) {},
		GotFirstResponseByte: func() { add("GotFirstResponseByte") },
		Got100Continue:       func() { add("Got100Continue") },
		Got1xxResponse:       func(code int, header textproto.MIMEHeader) error { add("Got1xx"); return nil },
		DNSStart:             func(info httptrace.DNSStartInfo) { add("DNSStart") },
		DNSDone:              func(info httptrace.DNSDoneInfo) { add("DNSDone") },
		ConnectStart:         func(network, addr string) { add("ConnectStart " + network) },
		ConnectDone:          func(network, addr string, err error) { add(fmt.Sprint("ConnectDone ", network, " ", err)) },
		TLSHandshakeStart:    func() { add("TLSHandshakeStart") },
		TLSHandshakeDone:     func(cs tls.ConnectionState, err error) { add("TLSHandshakeDone") },
		WroteHeaderField:     func(key string, value []string) {},
		WroteHeaders:         func() { add("WroteHeaders") },
		Wait100Continue:      func() { add("Wait100Continue") },
		WroteRequest:         func(info httptrace.WroteRequestInfo) { add(fmt.Sprint("WroteRequest ", info.Err)) },
	}
	ctx := httptrace.WithClientTrace(context.Background(), trace)
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotFirstResponseByte: func() { add("second trace: GotFirstResponseByte") },
	})
	fmt.Println(httptrace.ContextClientTrace(ctx) != nil)
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+ln.Addr().String()+"/", nil)
	c := &http.Client{}
	resp, err := c.Do(req)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(string(b), err)
	mu.Lock()
	for _, e := range events {
		fmt.Println(e)
	}
	mu.Unlock()
	srv.Close()
	<-done
	// Output:
	// true
	// true 0 <nil> false true false false 0s <nil>
	// true
	// traced <nil>
	// GetConn
	// ConnectStart tcp
	// ConnectDone tcp <nil>
	// GotConn reused=false idle=false
	// WroteHeaders
	// WroteRequest <nil>
	// second trace: GotFirstResponseByte
	// GotFirstResponseByte
}

func typeNames(a *httptrace.ClientTrace, b *httptrace.DNSStartInfo, c *httptrace.DNSDoneInfo, d *httptrace.GotConnInfo, e *httptrace.WroteRequestInfo) {
}
