package httptest_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var _ = context.Background
var _ = io.EOF
var _ = strings.NewReader
var _ = testing.Short
var _ = time.Second
var _ = http.StatusOK

func useTB(t testing.TB) {
	ts := httptest.NewTestServer(t, nil)
	ts.Close()
}

func ExampleResponseRecorder() {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Trailer", "X-Sum")
		io.WriteString(w, "<html><body>Hello World!</body></html>")
		w.WriteHeader(http.StatusTeapot)
		w.Header().Set("X-Sum", "42")
		w.Header().Set("X-Late", "ignored in snapshot")
	}
	req := httptest.NewRequest("GET", "http://example.com/foo", nil)
	w := httptest.NewRecorder()
	handler(w, req)
	resp := w.Result()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(resp.StatusCode, resp.Status, resp.Proto, resp.ContentLength)
	fmt.Println(resp.Header.Get("Content-Type"), resp.Header.Get("X-Late") == "", resp.Trailer.Get("X-Sum"))
	fmt.Println(string(body))
	fmt.Println(w.Code, w.Body.String() == string(body), w.Flushed, len(w.HeaderMap))

	w2 := httptest.NewRecorder()
	w2.Header().Set("Content-Length", "5")
	w2.Header().Set("Trailer:X-T", "v")
	n, err := w2.WriteString("plain")
	w2.Flush()
	r2 := w2.Result()
	fmt.Println(n, err, w2.Flushed, r2.ContentLength, r2.Header.Get("Content-Type"), r2.Trailer.Get("X-T"))
	w3 := httptest.NewRecorder()
	w3.WriteHeader(http.StatusNoContent)
	n, err = w3.Write([]byte("x"))
	fmt.Println(n, err, w3.Result().Status)
	w4 := httptest.NewRecorder()
	fmt.Println(w4.Result().Status, w4.Result().ContentLength, httptest.DefaultRemoteAddr)
	// Output:
	// 200 200 OK HTTP/1.1 -1
	// text/html; charset=utf-8 true 42
	// <html><body>Hello World!</body></html>
	// 200 true false 4
	// 5 <nil> true 5 text/plain; charset=utf-8 v
	// 0 http: request method or response status code does not allow body 204 No Content
	// 200 OK -1 1.2.3.4
}

func ExampleNewRequest() {
	req := httptest.NewRequest("POST", "/upload?x=1", strings.NewReader("payload"))
	b, _ := io.ReadAll(req.Body)
	fmt.Println(req.Method, req.URL.Path, req.URL.RawQuery, req.Host, req.RemoteAddr, req.Proto, req.ContentLength, string(b), req.Close)
	req = httptest.NewRequest("", "http://golang.org/doc", nil)
	fmt.Println(req.Method, req.Host, req.URL.String(), req.ContentLength, req.RequestURI)
	req = httptest.NewRequestWithContext(context.Background(), "PUT", "/p", nil)
	fmt.Println(req.Method, req.Context().Err())
	// Output:
	// POST /upload x=1 example.com 192.0.2.1:1234 HTTP/1.1 7 payload false
	// GET golang.org http://golang.org/doc 0 http://golang.org/doc
	// PUT <nil>
}

func ExampleServer() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", r.Method)
		b, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "hello %s %s %q", r.URL.Path, r.Header.Get("X-A"), b)
	}))
	fmt.Println(strings.HasPrefix(ts.URL, "http://127.0.0.1:"), ts.Listener != nil, ts.Config.Handler != nil, ts.EnableHTTP2, ts.TLS == nil, ts.Certificate() == nil)
	c := ts.Client()
	res, err := c.Get(ts.URL + "/path")
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	fmt.Println(res.StatusCode, res.Header.Get("X-Seen"), string(body), err)
	req, _ := http.NewRequest("POST", ts.URL+"/p", strings.NewReader("data"))
	req.Header.Set("X-A", "b")
	res, err = c.Do(req)
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	fmt.Println(res.StatusCode, res.Header.Get("X-Seen"), string(body), err)
	ts.CloseClientConnections()
	ts.Close()
	_, err = c.Get(ts.URL)
	fmt.Println(err != nil)

	ts2 := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, "unstarted")
	}))
	ts2.Config.ReadTimeout = time.Second
	ts2.Start()
	c2 := ts2.Client()
	res, err = c2.Get(ts2.URL)
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	fmt.Println(res.StatusCode, string(body), err)
	ts2.Close()
	if false {
		ts2.StartTLS()
		httptest.NewTLSServer(nil)
	}
	// Output:
	// true true true false true true
	// 200 GET hello /path  "" <nil>
	// 200 POST hello /p b "data" <nil>
	// true
	// 202 unstarted <nil>
}

func typeNames(r *httptest.ResponseRecorder, s *httptest.Server) {}
