package http_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var _ = bufio.NewReader
var _ = bytes.NewReader
var _ = gzip.NewWriter
var _ = context.Background
var _ = errors.New
var _ = io.EOF
var _ = fs.ErrNotExist
var _ = multipart.NewWriter
var _ = net.Listen
var _ = url.Parse
var _ = os.Remove
var _ = filepath.Join
var _ = sort.Strings
var _ = strconv.Itoa
var _ = strings.NewReader
var _ = time.Second
var _ atomic.Bool
var _ sync.Mutex

type ctxKey struct{}

// recorder is a minimal http.ResponseWriter.
type recorder struct {
	h    http.Header
	code int
	body strings.Builder
}

func newRecorder() *recorder { return &recorder{h: http.Header{}, code: 200} }

func (r *recorder) Header() http.Header         { return r.h }
func (r *recorder) Write(p []byte) (int, error) { return r.body.Write(p) }
func (r *recorder) WriteHeader(code int)        { r.code = code }

func mustRead(raw string) *http.Request {
	req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		panic(err)
	}
	return req
}

// serve runs h on the request described by spec: "METHOD TARGET|Key=Value|body=..."
// and prints the response.
func serve(h http.Handler, spec string) {
	parts := strings.Split(spec, "|")
	method, target, _ := strings.Cut(parts[0], " ")
	raw := method + " " + target + " HTTP/1.1\r\nHost: example.com\r\n"
	body := ""
	for _, p := range parts[1:] {
		k, v, _ := strings.Cut(p, "=")
		if k == "body" {
			body = v
			continue
		}
		raw += k + ": " + v + "\r\n"
	}
	if body != "" {
		raw += "Content-Length: " + strconv.Itoa(len(body)) + "\r\n"
	}
	raw += "\r\n" + body
	req := mustRead(raw)
	rec := newRecorder()
	h.ServeHTTP(rec, req)
	fmt.Printf("%s -> %d", spec, rec.code)
	keys := []string{}
	for k := range rec.h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := strings.Join(rec.h[k], ",")
		if k == "Last-Modified" && !strings.Contains(v, "2020") {
			v = "<now>"
		}
		fmt.Printf(" %s=%q", k, v)
	}
	fmt.Printf(" body=%q\n", rec.body.String())
}

// memJar is a minimal cookie jar keeping cookies by name.
type memJar struct {
	mu      sync.Mutex
	cookies map[string]string
}

func (j *memJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cookies == nil {
		j.cookies = map[string]string{}
	}
	for _, c := range cookies {
		j.cookies[c.Name] = c.Value
	}
}

func (j *memJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []*http.Cookie
	for k, v := range j.cookies {
		out = append(out, &http.Cookie{Name: k, Value: v})
	}
	return out
}
func Example_constants() {
	codes := []int{http.StatusContinue, http.StatusSwitchingProtocols, http.StatusProcessing, http.StatusEarlyHints,
		http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNonAuthoritativeInfo, http.StatusNoContent,
		http.StatusResetContent, http.StatusPartialContent, http.StatusMultiStatus, http.StatusAlreadyReported, http.StatusIMUsed,
		http.StatusMultipleChoices, http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusNotModified,
		http.StatusUseProxy, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
		http.StatusBadRequest, http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusNotFound,
		http.StatusMethodNotAllowed, http.StatusNotAcceptable, http.StatusProxyAuthRequired, http.StatusRequestTimeout,
		http.StatusConflict, http.StatusGone, http.StatusLengthRequired, http.StatusPreconditionFailed,
		http.StatusRequestEntityTooLarge, http.StatusRequestURITooLong, http.StatusUnsupportedMediaType,
		http.StatusRequestedRangeNotSatisfiable, http.StatusExpectationFailed, http.StatusTeapot,
		http.StatusMisdirectedRequest, http.StatusUnprocessableEntity, http.StatusLocked, http.StatusFailedDependency,
		http.StatusTooEarly, http.StatusUpgradeRequired, http.StatusPreconditionRequired, http.StatusTooManyRequests,
		http.StatusRequestHeaderFieldsTooLarge, http.StatusUnavailableForLegalReasons,
		http.StatusInternalServerError, http.StatusNotImplemented, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout, http.StatusHTTPVersionNotSupported, http.StatusVariantAlsoNegotiates,
		http.StatusInsufficientStorage, http.StatusLoopDetected, http.StatusNotExtended,
		http.StatusNetworkAuthenticationRequired, 999}
	for _, c := range codes {
		fmt.Printf("%d %q\n", c, http.StatusText(c))
	}
	fmt.Println(http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace)
	fmt.Println(int(http.SameSiteDefaultMode), int(http.SameSiteLaxMode), int(http.SameSiteStrictMode), int(http.SameSiteNoneMode))
	states := []http.ConnState{http.StateNew, http.StateActive, http.StateIdle, http.StateHijacked, http.StateClosed}
	names := []string{}
	for _, s := range states {
		names = append(names, s.String())
	}
	fmt.Println(strings.Join(names, ","))
	fmt.Println(http.DefaultMaxHeaderBytes, http.DefaultMaxHeaderValueCount, http.DefaultMaxIdleConnsPerHost)
	fmt.Println(http.TimeFormat, http.TrailerPrefix)
	var p http.Protocols
	fmt.Println(p.String(), p.HTTP1(), p.HTTP2(), p.UnencryptedHTTP2())
	p.SetHTTP1(true)
	p.SetHTTP2(true)
	p.SetUnencryptedHTTP2(true)
	fmt.Println(p.String())
	p.SetHTTP2(false)
	fmt.Println(p.String(), p.HTTP1(), p.HTTP2(), p.UnencryptedHTTP2())
	var h2 http.HTTP2Config
	h2.MaxConcurrentStreams = 10
	h2.StrictMaxConcurrentRequests = true
	h2.MaxDecoderHeaderTableSize = 1
	h2.MaxEncoderHeaderTableSize = 2
	h2.MaxReadFrameSize = 3
	h2.MaxReceiveBufferPerConnection = 4
	h2.MaxReceiveBufferPerStream = 5
	h2.SendPingTimeout = time.Second
	h2.PingTimeout = 2 * time.Second
	h2.WriteByteTimeout = 3 * time.Second
	h2.PermitProhibitedCipherSuites = true
	fmt.Println(h2.MaxConcurrentStreams, h2.StrictMaxConcurrentRequests, h2.MaxDecoderHeaderTableSize, h2.MaxEncoderHeaderTableSize,
		h2.MaxReadFrameSize, h2.MaxReceiveBufferPerConnection, h2.MaxReceiveBufferPerStream, h2.SendPingTimeout.String(),
		h2.PingTimeout.String(), h2.WriteByteTimeout.String(), h2.PermitProhibitedCipherSuites, h2.CountError == nil)
	var po http.PushOptions
	po.Method = "GET"
	po.Header = http.Header{}
	fmt.Println(po.Method, len(po.Header))
	errs := []error{http.ErrNotSupported, http.ErrUnexpectedTrailer, http.ErrMissingBoundary, http.ErrNotMultipart,
		http.ErrHeaderTooLong, http.ErrShortBody, http.ErrMissingContentLength, http.ErrMissingFile, http.ErrNoCookie,
		http.ErrNoLocation, http.ErrSchemeMismatch, http.ErrUseLastResponse, http.ErrBodyNotAllowed, http.ErrHijacked,
		http.ErrContentLength, http.ErrWriteAfterFlush, http.ErrAbortHandler, http.ErrServerClosed, http.ErrHandlerTimeout,
		http.ErrLineTooLong, http.ErrBodyReadAfterClose, http.ErrSkipAltProtocol}
	for _, e := range errs {
		fmt.Println(e)
	}
	fmt.Println(errors.Is(http.ErrNotSupported, errors.ErrUnsupported))
	var pe *http.ProtocolError
	fmt.Println(errors.As(http.ErrNotMultipart, &pe), pe.ErrorString, pe.Error(), pe.Is(errors.ErrUnsupported))
	fmt.Println(http.ServerContextKey != nil, http.LocalAddrContextKey != nil)
	n, err := http.NoBody.Read(make([]byte, 4))
	fmt.Println(n, err, http.NoBody.Close())
	for _, v := range []string{"HTTP/1.1", "HTTP/1.0", "HTTP/2.0", "HTTP/2", "HTTP/a.b", "http/1.1", "HTTP/0.9"} {
		major, minor, ok := http.ParseHTTPVersion(v)
		fmt.Println(v, major, minor, ok)
	}
	// Output:
	// 100 "Continue"
	// 101 "Switching Protocols"
	// 102 "Processing"
	// 103 "Early Hints"
	// 200 "OK"
	// 201 "Created"
	// 202 "Accepted"
	// 203 "Non-Authoritative Information"
	// 204 "No Content"
	// 205 "Reset Content"
	// 206 "Partial Content"
	// 207 "Multi-Status"
	// 208 "Already Reported"
	// 226 "IM Used"
	// 300 "Multiple Choices"
	// 301 "Moved Permanently"
	// 302 "Found"
	// 303 "See Other"
	// 304 "Not Modified"
	// 305 "Use Proxy"
	// 307 "Temporary Redirect"
	// 308 "Permanent Redirect"
	// 400 "Bad Request"
	// 401 "Unauthorized"
	// 402 "Payment Required"
	// 403 "Forbidden"
	// 404 "Not Found"
	// 405 "Method Not Allowed"
	// 406 "Not Acceptable"
	// 407 "Proxy Authentication Required"
	// 408 "Request Timeout"
	// 409 "Conflict"
	// 410 "Gone"
	// 411 "Length Required"
	// 412 "Precondition Failed"
	// 413 "Request Entity Too Large"
	// 414 "Request URI Too Long"
	// 415 "Unsupported Media Type"
	// 416 "Requested Range Not Satisfiable"
	// 417 "Expectation Failed"
	// 418 "I'm a teapot"
	// 421 "Misdirected Request"
	// 422 "Unprocessable Entity"
	// 423 "Locked"
	// 424 "Failed Dependency"
	// 425 "Too Early"
	// 426 "Upgrade Required"
	// 428 "Precondition Required"
	// 429 "Too Many Requests"
	// 431 "Request Header Fields Too Large"
	// 451 "Unavailable For Legal Reasons"
	// 500 "Internal Server Error"
	// 501 "Not Implemented"
	// 502 "Bad Gateway"
	// 503 "Service Unavailable"
	// 504 "Gateway Timeout"
	// 505 "HTTP Version Not Supported"
	// 506 "Variant Also Negotiates"
	// 507 "Insufficient Storage"
	// 508 "Loop Detected"
	// 510 "Not Extended"
	// 511 "Network Authentication Required"
	// 999 ""
	// GET HEAD POST PUT PATCH DELETE CONNECT OPTIONS TRACE
	// 1 2 3 4
	// new,active,idle,hijacked,closed
	// 1048576 500 2
	// Mon, 02 Jan 2006 15:04:05 GMT Trailer:
	// {} false false false
	// {HTTP1,HTTP2,UnencryptedHTTP2}
	// {HTTP1,UnencryptedHTTP2} true false true
	// 10 true 1 2 3 4 5 1s 2s 3s true true
	// GET 0
	// feature not supported
	// trailer header without chunked transfer encoding
	// no multipart boundary param in Content-Type
	// request Content-Type isn't multipart/form-data
	// header too long
	// entity body too short
	// missing ContentLength in HEAD response
	// http: no such file
	// http: named cookie not present
	// http: no Location header in response
	// http: server gave HTTP response to HTTPS client
	// net/http: use last response
	// http: request method or response status code does not allow body
	// http: connection has been hijacked
	// http: wrote more than the declared Content-Length
	// unused
	// net/http: abort Handler
	// http: Server closed
	// http: Handler timeout
	// header line too long
	// http: invalid Read on closed Body
	// net/http: skip alternate protocol
	// true
	// true request Content-Type isn't multipart/form-data request Content-Type isn't multipart/form-data false
	// true true
	// 0 EOF <nil>
	// HTTP/1.1 1 1 true
	// HTTP/1.0 1 0 true
	// HTTP/2.0 2 0 true
	// HTTP/2 0 0 false
	// HTTP/a.b 0 0 false
	// http/1.1 0 0 false
	// HTTP/0.9 0 9 true
}

func ExampleHeader() {
	h := http.Header{}
	h.Add("content-type", "text/plain")
	h.Add("X-Multi", "a")
	h.Add("x-multi", "b")
	h.Set("Accept-Encoding", "gzip")
	h["nonCanonical"] = []string{"raw"}
	fmt.Println(h.Get("Content-Type"), h.Get("CONTENT-TYPE"), h.Values("x-multi"), len(h.Values("missing")))
	fmt.Printf("%q\n", h.Get("missing"))
	var sb strings.Builder
	h.Write(&sb)
	fmt.Printf("%q\n", sb.String())
	sb.Reset()
	h.WriteSubset(&sb, map[string]bool{"X-Multi": true, "nonCanonical": true})
	fmt.Printf("%q\n", sb.String())
	c := h.Clone()
	h.Del("x-multi")
	fmt.Println(len(h), len(c), c.Values("X-Multi"))
	h.Set("Bad\nKey", "v")
	h.Set("Folded", "a\r\nb")
	sb.Reset()
	h.Write(&sb)
	fmt.Printf("%q\n", sb.String())
	for _, k := range []string{"accept-encoding", "x-forwarded-for", "WWW-AUTHENTICATE", "foo bar", "a_b"} {
		fmt.Println(http.CanonicalHeaderKey(k))
	}
	for _, s := range []string{"Sun, 06 Nov 1994 08:49:37 GMT", "Sunday, 06-Nov-94 08:49:37 GMT", "Sun Nov  6 08:49:37 1994", "bogus"} {
		t, err := http.ParseTime(s)
		fmt.Println(t.UTC().Format(time.RFC3339), err != nil)
	}
	fmt.Println(time.Date(2009, 11, 10, 23, 0, 0, 0, time.UTC).Format(http.TimeFormat))
	for _, d := range []string{"<html><body>", "  <!DOCTYPE HTML>", "%PDF-1.4", "\x89PNG\x0D\x0A\x1A\x0A....", "GIF89a", "\xFF\xD8\xFF\xE0",
		"plain text", "\x00\x01\x02", "{\"a\":1}", "<?xml version=\"1.0\"?>", "\xEF\xBB\xBFhi", "PK\x03\x04", "\x1F\x8B\x08",
		"RIFF\x00\x00\x00\x00WEBPVP8 ", "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", "OggS\x00", "wOFF", ""} {
		fmt.Println(http.DetectContentType([]byte(d)))
	}
	// Output:
	// text/plain text/plain [a b] 0
	// ""
	// "Accept-Encoding: gzip\r\nContent-Type: text/plain\r\nX-Multi: a\r\nX-Multi: b\r\nnonCanonical: raw\r\n"
	// "Accept-Encoding: gzip\r\nContent-Type: text/plain\r\n"
	// 3 4 [a b]
	// "Accept-Encoding: gzip\r\nContent-Type: text/plain\r\nFolded: a  b\r\nnonCanonical: raw\r\n"
	// Accept-Encoding
	// X-Forwarded-For
	// Www-Authenticate
	// foo bar
	// A_b
	// 1994-11-06T08:49:37Z false
	// 1994-11-06T08:49:37Z false
	// 1994-11-06T08:49:37Z false
	// 0001-01-01T00:00:00Z true
	// Tue, 10 Nov 2009 23:00:00 GMT
	// text/html; charset=utf-8
	// text/html; charset=utf-8
	// application/pdf
	// image/png
	// image/gif
	// image/jpeg
	// text/plain; charset=utf-8
	// application/octet-stream
	// text/plain; charset=utf-8
	// text/xml; charset=utf-8
	// text/plain; charset=utf-8
	// application/zip
	// application/x-gzip
	// image/webp
	// video/mp4
	// application/ogg
	// font/woff
	// text/plain; charset=utf-8
}

func ExampleCookie() {
	c := http.Cookie{Name: "session", Value: "abc 123"}
	fmt.Println(c.String())
	c.Path = "/app"
	c.Domain = ".example.com"
	c.Expires = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	c.MaxAge = 3600
	c.Secure = true
	c.HttpOnly = true
	c.SameSite = http.SameSiteLaxMode
	c.Partitioned = true
	fmt.Println(c.String())
	fmt.Println(c.Valid())
	c.Quoted = true
	c.Value = "q"
	c.SameSite = http.SameSiteStrictMode
	c.MaxAge = -1
	fmt.Println(c.String())
	c.SameSite = http.SameSiteNoneMode
	c.Secure = false
	fmt.Println(c.Valid())
	fmt.Println((&http.Cookie{Name: "a;b", Value: "v"}).String() == "", (&http.Cookie{Name: "a;b"}).Valid())
	fmt.Println((&http.Cookie{Name: "a", Value: "x\"y"}).Valid())
	fmt.Println((&http.Cookie{Name: "a", Path: "/a;b"}).Valid())
	fmt.Println((&http.Cookie{Name: "a", Domain: "bad domain"}).Valid())
	fmt.Println((&http.Cookie{Name: "a", Expires: time.Date(1600, 1, 1, 0, 0, 0, 0, time.UTC)}).Valid())

	cs, err := http.ParseCookie(`a=1; b="two"; c=3`)
	fmt.Println(len(cs), err)
	for _, x := range cs {
		fmt.Println(x.Name, x.Value, x.Quoted)
	}
	for _, line := range []string{"", "noequals", "bad name=1", "a=\"x"} {
		_, err := http.ParseCookie(line)
		fmt.Println(err)
	}
	sc, err := http.ParseSetCookie(`id=a3fWa; Expires=Wed, 21 Oct 2015 07:28:00 GMT; Max-Age=60; Domain=example.com; Path=/docs; Secure; HttpOnly; SameSite=Lax; Partitioned; Foo=bar`)
	fmt.Println(err, sc.Name, sc.Value, sc.Quoted, sc.Path, sc.Domain, sc.Expires.Format(time.RFC3339), sc.RawExpires)
	fmt.Println(sc.MaxAge, sc.Secure, sc.HttpOnly, int(sc.SameSite), sc.Partitioned, sc.Unparsed)
	fmt.Println(sc.Raw)
	for _, line := range []string{"", "x", "a b=c", "k=v; Max-Age=0", "k=v; Max-Age=bad; SameSite=Strict", "k=v; SameSite=None", "k=v; SameSite=weird", "k=v; expires=bad"} {
		sc, err := http.ParseSetCookie(line)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println(sc.Name, sc.MaxAge, int(sc.SameSite), sc.Unparsed, strconv.Quote(sc.RawExpires))
	}
	rec := newRecorder()
	http.SetCookie(rec, &http.Cookie{Name: "k", Value: "v", Path: "/"})
	http.SetCookie(rec, &http.Cookie{Name: "bad name", Value: "v"})
	fmt.Println(rec.Header().Values("Set-Cookie"))

	req := mustRead("GET / HTTP/1.1\r\nHost: x\r\nCookie: a=1; b=2\r\nCookie: a=3\r\n\r\n")
	for _, x := range req.Cookies() {
		fmt.Print(x.Name, "=", x.Value, ";")
	}
	fmt.Println()
	ck, err := req.Cookie("b")
	fmt.Println(ck.Value, err)
	_, err = req.Cookie("zz")
	fmt.Println(err)
	_, err = req.Cookie("")
	fmt.Println(err)
	fmt.Println(len(req.CookiesNamed("a")), len(req.CookiesNamed("")))
	req.AddCookie(&http.Cookie{Name: "new", Value: "v w"})
	fmt.Println(req.Header.Get("Cookie"))
	r2 := mustRead("GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	r2.AddCookie(&http.Cookie{Name: "only", Value: "1"})
	fmt.Println(r2.Header.Get("Cookie"))
	// Output:
	// session="abc 123"
	// session="abc 123"; Path=/app; Domain=example.com; Expires=Wed, 02 Jan 2030 03:04:05 GMT; Max-Age=3600; HttpOnly; Secure; SameSite=Lax; Partitioned
	// <nil>
	// session="q"; Path=/app; Domain=example.com; Expires=Wed, 02 Jan 2030 03:04:05 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Strict; Partitioned
	// http: partitioned cookies must be set with Secure
	// true http: invalid Cookie.Name
	// http: invalid byte '"' in Cookie.Value
	// http: invalid byte ';' in Cookie.Path
	// http: invalid Cookie.Domain
	// http: invalid Cookie.Expires
	// 3 <nil>
	// a 1 false
	// b two true
	// c 3 false
	// http: blank cookie
	// http: '=' not found in cookie
	// http: invalid cookie name
	// http: invalid cookie value
	// <nil> id a3fWa false /docs example.com 2015-10-21T07:28:00Z Wed, 21 Oct 2015 07:28:00 GMT
	// 60 true true 2 true [Foo=bar]
	// id=a3fWa; Expires=Wed, 21 Oct 2015 07:28:00 GMT; Max-Age=60; Domain=example.com; Path=/docs; Secure; HttpOnly; SameSite=Lax; Partitioned; Foo=bar
	// http: blank cookie
	// http: '=' not found in cookie
	// http: invalid cookie name
	// k -1 0 [] ""
	// k 0 3 [Max-Age=bad] ""
	// k 0 4 [] ""
	// k 0 1 [] ""
	// k 0 0 [expires=bad] "bad"
	// [k=v; Path=/]
	// a=1;b=2;a=3;
	// 2 <nil>
	// http: named cookie not present
	// http: named cookie not present
	// 2 0
	// a=1; b=2; new="v w"
	// only=1
}
func ExampleReadRequest() {
	raw := "POST /search?q=go&lang=en HTTP/1.1\r\n" +
		"Host: example.com:8080\r\n" +
		"User-Agent: test-agent\r\n" +
		"Referer: http://example.com/\r\n" +
		"Authorization: Basic QWxhZGRpbjpvcGVuIHNlc2FtZQ==\r\n" +
		"Content-Type: application/x-www-form-urlencoded\r\n" +
		"Content-Length: 19\r\n" +
		"Pragma: no-cache\r\n" +
		"\r\n" +
		"q=http&page=2&x=%41"
	req := mustRead(raw)
	fmt.Println(req.Method, req.RequestURI, req.Proto, req.ProtoMajor, req.ProtoMinor, req.Host)
	fmt.Println(req.URL.Path, req.URL.RawQuery, req.ContentLength, req.Close, len(req.TransferEncoding))
	fmt.Println(req.UserAgent(), req.Referer(), req.ProtoAtLeast(1, 0), req.ProtoAtLeast(1, 2), req.ProtoAtLeast(2, 0))
	fmt.Println(req.Header.Get("Host") == "", req.Header.Get("Cache-Control"), req.RemoteAddr == "", req.TLS == nil, req.Cancel == nil)
	user, pass, ok := req.BasicAuth()
	fmt.Println(user, pass, ok)
	fmt.Println(req.FormValue("q"), req.Form["q"], req.PostFormValue("q"), req.PostForm["page"], req.FormValue("lang"), req.PostFormValue("lang") == "")
	fmt.Println(req.ParseForm(), len(req.Form), len(req.PostForm), req.MultipartForm == nil, req.Pattern == "")
	fmt.Println(req.Context() != nil, req.Response == nil, req.GetBody == nil, len(req.Trailer))

	req.SetBasicAuth("user", "p:ss")
	fmt.Println(req.Header.Get("Authorization"))
	u, p, ok := req.BasicAuth()
	fmt.Println(u, p, ok)
	req.Header.Set("Authorization", "Bearer x")
	_, _, ok = req.BasicAuth()
	fmt.Println(ok)

	req.SetPathValue("id", "42")
	fmt.Println(req.PathValue("id"), req.PathValue("none") == "")

	ctx := context.WithValue(context.Background(), ctxKey{}, "v")
	r2 := req.WithContext(ctx)
	fmt.Println(r2.Context().Value(ctxKey{}), r2.Method, r2.URL.Path)
	r3 := req.Clone(context.Background())
	r3.Header.Set("X-Clone", "1")
	r3.URL.Path = "/changed"
	fmt.Println(req.Header.Get("X-Clone") == "", req.URL.Path, r3.URL.Path, r3.PathValue("id"))

	// Chunked body with a trailer.
	chunked := mustRead("PUT /up HTTP/1.1\r\nHost: h\r\nTransfer-Encoding: chunked\r\nTrailer: X-Sum\r\n\r\n" +
		"5\r\nhello\r\n6;ext=1\r\n world\r\n0\r\nX-Sum: 99\r\n\r\n")
	body, err := io.ReadAll(chunked.Body)
	fmt.Println(string(body), err, chunked.ContentLength, chunked.TransferEncoding, chunked.Trailer.Get("X-Sum"))
	fmt.Println(chunked.Body.Close())

	// HTTP/1.0 and Connection headers.
	r10 := mustRead("GET / HTTP/1.0\r\nHost: h\r\n\r\n")
	fmt.Println(r10.Close, r10.ProtoMinor)
	rka := mustRead("GET / HTTP/1.0\r\nConnection: keep-alive\r\n\r\n")
	fmt.Println(rka.Close, rka.Host == "")
	rc := mustRead("GET http://other.com/abs?x=1 HTTP/1.1\r\nHost: ignored\r\nConnection: close\r\n\r\n")
	fmt.Println(rc.Close, rc.Host, rc.URL.Host, rc.URL.Path, rc.URL.Scheme)
	rconn := mustRead("CONNECT www.example.com:443 HTTP/1.1\r\nHost: www.example.com:443\r\n\r\n")
	fmt.Println(rconn.Method, rconn.URL.Host, rconn.URL.Scheme == "", rconn.RequestURI)

	for _, bad := range []string{
		"",
		"GET\r\n\r\n",
		"G@T / HTTP/1.1\r\n\r\n",
		"GET / HTTP/x\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: a\r\nHost: b\r\n\r\n",
		"POST / HTTP/1.1\r\nContent-Length: 2\r\nContent-Length: 3\r\n\r\nabc",
		"POST / HTTP/1.1\r\nContent-Length: x\r\n\r\n",
		"POST / HTTP/1.1\r\nTransfer-Encoding: gzip\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: a\r\n",
	} {
		_, err := http.ReadRequest(bufio.NewReader(strings.NewReader(bad)))
		fmt.Println(err)
	}
	short := mustRead("POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 10\r\n\r\nabc")
	b, err := io.ReadAll(short.Body)
	fmt.Println(string(b), err)
	// Output:
	// POST /search?q=go&lang=en HTTP/1.1 1 1 example.com:8080
	// /search q=go&lang=en 19 false 0
	// test-agent http://example.com/ true false false
	// true no-cache true true true
	// Aladdin open sesame true
	// http [http go] http [2] en true
	// <nil> 4 3 true true
	// true true true 0
	// Basic dXNlcjpwOnNz
	// user p:ss true
	// false
	// 42 true
	// v POST /search
	// true /search /changed 42
	// hello world <nil> -1 [chunked] 99
	// <nil>
	// true 0
	// false true
	// true other.com other.com /abs http
	// CONNECT www.example.com:443 true www.example.com:443
	// EOF
	// malformed HTTP request "GET"
	// invalid method "G@T"
	// malformed HTTP version "HTTP/x"
	// too many Host headers
	// http: message cannot contain multiple Content-Length headers; got ["2" "3"]
	// bad Content-Length "x"
	// unsupported transfer encoding: "gzip"
	// unexpected EOF
	// abc unexpected EOF
}

func ExampleRequest_ParseMultipartForm() {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.SetBoundary("BOUNDARY")
	mw.WriteField("name", "gopher")
	mw.WriteField("name", "second")
	fw, _ := mw.CreateFormFile("upload", "hello.txt")
	fw.Write([]byte("file contents"))
	mw.Close()
	raw := "POST /form?name=query HTTP/1.1\r\nHost: h\r\nContent-Type: " + mw.FormDataContentType() +
		"\r\nContent-Length: " + strconv.Itoa(buf.Len()) + "\r\n\r\n" + buf.String()
	req := mustRead(raw)
	fmt.Println(req.ParseMultipartForm(1 << 20))
	fmt.Println(req.Form["name"], req.PostForm["name"], req.FormValue("name"), req.PostFormValue("name"))
	fmt.Println(len(req.MultipartForm.Value["name"]), len(req.MultipartForm.File["upload"]))
	f, fh, err := req.FormFile("upload")
	fmt.Println(fh.Filename, fh.Size, err)
	data, _ := io.ReadAll(f)
	fmt.Println(string(data))
	_, _, err = req.FormFile("missing")
	fmt.Println(err)
	fmt.Println(req.ParseMultipartForm(1 << 20))
	_, err = req.MultipartReader()
	fmt.Println(err)

	req2 := mustRead(raw)
	mr, err := req2.MultipartReader()
	fmt.Println(err)
	for {
		part, err := mr.NextPart()
		if err != nil {
			fmt.Println(err)
			break
		}
		d, _ := io.ReadAll(part)
		fmt.Println(part.FormName(), part.FileName(), string(d))
	}
	_, err = req2.MultipartReader()
	fmt.Println(err)
	fmt.Println(req2.ParseMultipartForm(100))

	req3 := mustRead("POST / HTTP/1.1\r\nHost: h\r\nContent-Type: text/plain\r\nContent-Length: 1\r\n\r\nx")
	fmt.Println(req3.ParseMultipartForm(100))
	_, err = req3.MultipartReader()
	fmt.Println(err)
	req4 := mustRead("POST / HTTP/1.1\r\nHost: h\r\nContent-Type: multipart/form-data\r\nContent-Length: 1\r\n\r\nx")
	fmt.Println(req4.ParseMultipartForm(100))
	// Output:
	// <nil>
	// [query gopher second] [gopher second] query gopher
	// 2 1
	// hello.txt 13 <nil>
	// file contents
	// http: no such file
	// <nil>
	// http: multipart handled by ParseMultipartForm
	// <nil>
	// name  gopher
	// name  second
	// upload hello.txt file contents
	// EOF
	// http: MultipartReader called twice
	// http: multipart handled by MultipartReader
	// request Content-Type isn't multipart/form-data
	// request Content-Type isn't multipart/form-data
	// no multipart boundary param in Content-Type
}

func ExampleNewRequest() {
	req, err := http.NewRequest("POST", "http://user:pw@example.com:/path/x?y=1#frag", strings.NewReader("hello body"))
	fmt.Println(err, req.Method, req.Host, req.URL.Host, req.URL.Path, req.ContentLength, req.Proto, req.GetBody != nil)
	req.Header.Set("X-Custom", "1")
	req.Header.Set("User-Agent", "my-agent")
	req.Trailer = nil
	var sb strings.Builder
	fmt.Println(req.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	rc, err := req.GetBody()
	b, _ := io.ReadAll(rc)
	fmt.Println(string(b), err)

	req2, _ := http.NewRequest("", "http://example.com", nil)
	req2.Close = true
	sb.Reset()
	fmt.Println(req2.Method, req2.Write(&sb))
	fmt.Printf("%q\n", sb.String())

	req3, _ := http.NewRequestWithContext(context.Background(), "PUT", "http://example.com/a b", strings.NewReader(""))
	sb.Reset()
	fmt.Println(req3.ContentLength, req3.Body == http.NoBody, req3.Write(&sb))
	fmt.Printf("%q\n", sb.String())

	req4, _ := http.NewRequest("GET", "http://example.com/p?q", nil)
	req4.Header.Set("User-Agent", "")
	sb.Reset()
	fmt.Println(req4.WriteProxy(&sb))
	fmt.Printf("%q\n", sb.String())

	req5, _ := http.NewRequest("POST", "http://example.com/te", nil)
	req5.Body = io.NopCloser(strings.NewReader("chunk me"))
	sb.Reset()
	fmt.Println(req5.Write(&sb))
	fmt.Printf("%q\n", sb.String())

	_, err = http.NewRequest("BAD METHOD", "http://x", nil)
	fmt.Println(err)
	_, err = http.NewRequest("GET", "http://[::1", nil)
	fmt.Println(err)
	req6, _ := http.NewRequest("GET", "http://example.com", nil)
	req6.ContentLength = 5
	fmt.Println(req6.Write(&sb))
	req7, _ := http.NewRequest("GET", "/relative", nil)
	sb.Reset()
	fmt.Println(req7.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	// Output:
	// <nil> POST example.com example.com /path/x 10 HTTP/1.1 true
	// <nil>
	// "POST /path/x?y=1 HTTP/1.1\r\nHost: example.com\r\nUser-Agent: my-agent\r\nContent-Length: 10\r\nX-Custom: 1\r\n\r\nhello body"
	// hello body <nil>
	// GET <nil>
	// "GET / HTTP/1.1\r\nHost: example.com\r\nUser-Agent: Go-http-client/1.1\r\nConnection: close\r\n\r\n"
	// 0 true <nil>
	// "PUT /a%20b HTTP/1.1\r\nHost: example.com\r\nUser-Agent: Go-http-client/1.1\r\nContent-Length: 0\r\n\r\n"
	// <nil>
	// "GET http://example.com/p?q HTTP/1.1\r\nHost: example.com\r\n\r\n"
	// <nil>
	// "POST /te HTTP/1.1\r\nHost: example.com\r\nUser-Agent: Go-http-client/1.1\r\nTransfer-Encoding: chunked\r\n\r\n8\r\nchunk me\r\n0\r\n\r\n"
	// net/http: invalid method "BAD METHOD"
	// parse "http://[::1": missing ']' in host
	// http: Request.ContentLength=5 with nil Body
	// <nil>
	// "GET /relative HTTP/1.1\r\nHost: \r\nUser-Agent: Go-http-client/1.1\r\n\r\n"
}

func ExampleReadResponse() {
	raw := "HTTP/1.1 302 Found\r\n" +
		"Location: /next?x=1\r\n" +
		"Set-Cookie: a=1; Path=/\r\n" +
		"Set-Cookie: b=2; HttpOnly\r\n" +
		"Content-Length: 5\r\n" +
		"\r\n" +
		"hello"
	req, _ := http.NewRequest("GET", "http://example.com/start/page", nil)
	resp, err := http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), req)
	fmt.Println(err, resp.Status, resp.StatusCode, resp.Proto, resp.ProtoMajor, resp.ProtoMinor, resp.ContentLength, resp.Close)
	fmt.Println(resp.ProtoAtLeast(1, 1), resp.ProtoAtLeast(2, 0), resp.Uncompressed, resp.TLS == nil, resp.Request.Method)
	loc, err := resp.Location()
	fmt.Println(loc.String(), err)
	for _, c := range resp.Cookies() {
		fmt.Println(c.Name, c.Value, c.Path, c.HttpOnly)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(string(body))

	resp2, err := http.ReadResponse(bufio.NewReader(strings.NewReader(
		"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTrailer: X-T\r\n\r\n3\r\nabc\r\n0\r\nX-T: done\r\n\r\n")), nil)
	b2, _ := io.ReadAll(resp2.Body)
	fmt.Println(err, string(b2), resp2.ContentLength, resp2.TransferEncoding, resp2.Trailer.Get("X-T"))
	_, err = resp2.Location()
	fmt.Println(err)

	resp3, _ := http.ReadResponse(bufio.NewReader(strings.NewReader("HTTP/1.0 200 OK\r\n\r\nuntil close")), nil)
	b3, _ := io.ReadAll(resp3.Body)
	fmt.Println(string(b3), resp3.Close, resp3.ContentLength)
	head, _ := http.NewRequest("HEAD", "http://x/", nil)
	resp4, _ := http.ReadResponse(bufio.NewReader(strings.NewReader("HTTP/1.1 200 OK\r\nContent-Length: 1234\r\n\r\n")), head)
	fmt.Println(resp4.ContentLength)
	for _, bad := range []string{"", "HTTP/1.1\r\n\r\n", "HTTP/1.1 2000 OK\r\n\r\n", "HTTP/1.1 abc OK\r\n\r\n", "HTTPX 200 OK\r\n\r\n"} {
		_, err := http.ReadResponse(bufio.NewReader(strings.NewReader(bad)), nil)
		fmt.Println(err)
	}

	out := &http.Response{
		StatusCode:    201,
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{"X-A": {"1"}},
		Body:          io.NopCloser(strings.NewReader("created")),
		ContentLength: 7,
	}
	var sb strings.Builder
	fmt.Println(out.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	out2 := &http.Response{Status: "404 Not Here", StatusCode: 404, ProtoMajor: 1, ProtoMinor: 0,
		Body: io.NopCloser(strings.NewReader("unknown length"))}
	sb.Reset()
	fmt.Println(out2.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	out3 := &http.Response{StatusCode: 299, ProtoMajor: 1, ProtoMinor: 1, TransferEncoding: []string{"chunked"},
		Trailer: http.Header{"X-Tr": {"v"}}, Body: io.NopCloser(strings.NewReader("abc"))}
	sb.Reset()
	fmt.Println(out3.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	out4 := &http.Response{StatusCode: 204, ProtoMajor: 1, ProtoMinor: 1}
	sb.Reset()
	fmt.Println(out4.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	out5 := &http.Response{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Request: head, ContentLength: 10}
	sb.Reset()
	fmt.Println(out5.Write(&sb))
	fmt.Printf("%q\n", sb.String())
	out6 := &http.Response{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, ContentLength: 3, Body: io.NopCloser(strings.NewReader("ab"))}
	sb.Reset()
	fmt.Println(out6.Write(&sb))
	// Output:
	// <nil> 302 Found 302 HTTP/1.1 1 1 5 false
	// true false false true GET
	// http://example.com/next?x=1 <nil>
	// a 1 / false
	// b 2  true
	// hello
	// <nil> abc -1 [chunked] done
	// http: no Location header in response
	// until close true -1
	// 1234
	// unexpected EOF
	// malformed HTTP response "HTTP/1.1"
	// malformed HTTP status code "2000"
	// malformed HTTP status code "abc"
	// malformed HTTP version "HTTPX"
	// <nil>
	// "HTTP/1.1 201 Created\r\nContent-Length: 7\r\nX-A: 1\r\n\r\ncreated"
	// <nil>
	// "HTTP/1.0 404 Not Here\r\n\r\nunknown length"
	// <nil>
	// "HTTP/1.1 299 status code 299\r\nTransfer-Encoding: chunked\r\nTrailer: X-Tr\r\n\r\n1\r\na\r\n2\r\nbc\r\n0\r\nX-Tr: v\r\n\r\n"
	// <nil>
	// "HTTP/1.1 204 No Content\r\n\r\n"
	// <nil>
	// "HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\n"
	// http: ContentLength=3 with Body length 2
}
func ExampleServeMux() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "root %s pattern=%q", r.URL.Path, r.Pattern)
	})
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "item %s", r.PathValue("id"))
	})
	mux.HandleFunc("POST /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "post item %s", r.PathValue("id"))
	})
	mux.HandleFunc("/files/{path...}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "file %q", r.PathValue("path"))
	})
	mux.HandleFunc("/exact/{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "exact")
	})
	mux.HandleFunc("/tree/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "tree ", r.URL.Path)
	})
	mux.HandleFunc("example.com/host", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "host-specific")
	})
	mux.Handle("/static/", http.StripPrefix("/static", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "static ", r.URL.Path)
	})))
	mux.Handle("/old", http.RedirectHandler("/new", http.StatusMovedPermanently))
	mux.Handle("/nf", http.NotFoundHandler())
	mux.HandleFunc("/semi", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fmt.Fprint(w, len(q), q["a"], q["b"])
	})
	mux.Handle("/semi2", http.AllowQuerySemicolons(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fmt.Fprint(w, len(q), q["a"], q["b"])
	})))
	mux.Handle("/limited", http.MaxBytesHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		var mbe *http.MaxBytesError
		fmt.Fprint(w, string(b), " ", err, " ", errors.As(err, &mbe) && mbe.Limit == 4)
	}), 4))
	mux.HandleFunc("/error", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "99")
		http.Error(w, "something broke", http.StatusTeapot)
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Query().Get("to"), http.StatusFound)
	})
	for _, t := range []string{
		"GET /",
		"GET /anything/else",
		"GET /items/7",
		"HEAD /items/8",
		"POST /items/9",
		"DELETE /items/9",
		"GET /files/a/b/c.txt",
		"GET /files/",
		"GET /exact/",
		"GET /exact/more",
		"GET /tree",
		"GET /tree/x",
		"GET /a/../tree/./y",
		"GET /host",
		"GET /static/css/site.css",
		"GET /old",
		"GET /nf",
		"GET /semi?a=1;b=2",
		"GET /semi2?a=1;b=2",
		"POST /limited|body=hello world",
		"POST /limited|body=abc",
		"GET /error",
		"GET /redir?to=other",
		"GET /redir?to=../up/x?q=1",
		"GET /redir?to=http://elsewhere.com/%E4%B8%AD",
		"POST /redir?to=/p",
		"OPTIONS *",
	} {
		serve(mux, t)
	}
	r := mustRead("GET /items/5 HTTP/1.1\r\nHost: example.com\r\n\r\n")
	h, pat := mux.Handler(r)
	fmt.Println(pat, h != nil)
	r = mustRead("GET /tree HTTP/1.1\r\nHost: x\r\n\r\n")
	_, pat = mux.Handler(r)
	fmt.Println(pat)
	r = mustRead("PUT /items/5 HTTP/1.1\r\nHost: x\r\n\r\n")
	_, pat = mux.Handler(r)
	fmt.Printf("%q\n", pat)
	rec := newRecorder()
	http.NotFound(rec, r)
	fmt.Println(rec.code, rec.body.String())

	dm := http.NewServeMux()
	dm.HandleFunc("/default", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "default mux") })
	dm.Handle("/default2", http.RedirectHandler("/default", http.StatusSeeOther))
	serve(dm, "GET /default")
	serve(dm, "GET /default2")
	var zero http.ServeMux
	serve(&zero, "GET /")
	// Output:
	// GET / -> 200 body="root / pattern=\"/\""
	// GET /anything/else -> 200 body="root /anything/else pattern=\"/\""
	// GET /items/7 -> 200 body="item 7"
	// HEAD /items/8 -> 200 body="item 8"
	// POST /items/9 -> 200 body="post item 9"
	// DELETE /items/9 -> 200 body="root /items/9 pattern=\"/\""
	// GET /files/a/b/c.txt -> 200 body="file \"a/b/c.txt\""
	// GET /files/ -> 200 body="file \"\""
	// GET /exact/ -> 200 body="exact"
	// GET /exact/more -> 200 body="root /exact/more pattern=\"/\""
	// GET /tree -> 307 Content-Type="text/html; charset=utf-8" Location="/tree/" body="<a href=\"/tree/\">Temporary Redirect</a>.\n\n"
	// GET /tree/x -> 200 body="tree /tree/x"
	// GET /a/../tree/./y -> 307 Content-Type="text/html; charset=utf-8" Location="/tree/y" body="<a href=\"/tree/y\">Temporary Redirect</a>.\n\n"
	// GET /host -> 200 body="host-specific"
	// GET /static/css/site.css -> 200 body="static /css/site.css"
	// GET /old -> 301 Content-Type="text/html; charset=utf-8" Location="/new" body="<a href=\"/new\">Moved Permanently</a>.\n\n"
	// GET /nf -> 404 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="404 page not found\n"
	// GET /semi?a=1;b=2 -> 200 body="0 [] []"
	// GET /semi2?a=1;b=2 -> 200 body="2 [1] [2]"
	// POST /limited|body=hello world -> 200 body="hell http: request body too large true"
	// POST /limited|body=abc -> 200 body="abc <nil> false"
	// GET /error -> 418 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="something broke\n"
	// GET /redir?to=other -> 302 Content-Type="text/html; charset=utf-8" Location="/other" body="<a href=\"/other\">Found</a>.\n\n"
	// GET /redir?to=../up/x?q=1 -> 302 Content-Type="text/html; charset=utf-8" Location="/up/x?q=1" body="<a href=\"/up/x?q=1\">Found</a>.\n\n"
	// GET /redir?to=http://elsewhere.com/%E4%B8%AD -> 302 Content-Type="text/html; charset=utf-8" Location="http://elsewhere.com/%e4%b8%ad" body="<a href=\"http://elsewhere.com/中\">Found</a>.\n\n"
	// POST /redir?to=/p -> 302 Location="/p" body=""
	// OPTIONS * -> 400 Connection="close" body=""
	// GET /items/{id} true
	// /tree/
	// "/"
	// 404 404 page not found
	//
	// GET /default -> 200 body="default mux"
	// GET /default2 -> 303 Content-Type="text/html; charset=utf-8" Location="/default" body="<a href=\"/default\">See Other</a>.\n\n"
	// GET / -> 404 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="404 page not found\n"
}

func ExampleTimeoutHandler() {
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			time.Sleep(time.Millisecond)
		}
	})
	fast := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Fast", "yes")
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("quick"))
	})
	serve(http.TimeoutHandler(fast, time.Second, "too slow"), "GET /")
	serve(http.TimeoutHandler(slow, 20*time.Millisecond, "too slow"), "GET /")
	serve(http.TimeoutHandler(slow, 20*time.Millisecond, ""), "GET /")
	// Output:
	// GET / -> 202 X-Fast="yes" body="quick"
	// GET / -> 503 body="too slow"
	// GET / -> 503 body="<html><head><title>Timeout</title></head><body><h1>Timeout</h1></body></html>"
}
func ExampleServeContent() {
	mod := time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)
	content := "0123456789abcdefghij"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("etag") != "" {
			w.Header().Set("Etag", `"v1"`)
		}
		http.ServeContent(w, r, "data.txt", mod, strings.NewReader(content))
	})
	for _, t := range []string{
		"GET /",
		"HEAD /",
		"GET /|Range=bytes=2-5",
		"GET /|Range=bytes=-3",
		"GET /|Range=bytes=15-",
		"GET /|Range=bytes=50-60",
		"GET /|Range=bytes=a-b",
		"GET /|If-Modified-Since=Wed, 06 May 2020 07:08:09 GMT",
		"GET /|If-Modified-Since=Tue, 05 May 2020 07:08:09 GMT",
		"GET /|If-Unmodified-Since=Tue, 05 May 2020 07:08:09 GMT",
		"GET /?etag=1|If-None-Match=\"v1\"",
		"GET /?etag=1|If-Match=\"v2\"",
		"GET /?etag=1|If-Match=*",
		"POST /?etag=1|If-None-Match=*",
		"GET /?etag=1|Range=bytes=0-1|If-Range=\"v1\"",
		"GET /?etag=1|Range=bytes=0-1|If-Range=\"old\"",
		"GET /|Range=bytes=0-1|If-Range=Wed, 06 May 2020 07:08:09 GMT",
	} {
		serve(h, t)
	}
	multi := newRecorder()
	h.ServeHTTP(multi, mustRead("GET / HTTP/1.1\r\nHost: x\r\nRange: bytes=0-1,4-5\r\n\r\n"))
	fmt.Println(multi.code, strings.HasPrefix(multi.h.Get("Content-Type"), "multipart/byteranges; boundary="),
		multi.h.Get("Content-Length") == strconv.Itoa(multi.body.Len()), strings.Contains(multi.body.String(), "Content-Range: bytes 4-5/20"))
	sniff := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader("<html><p>hi"))
	})
	serve(sniff, "GET /")

	dir, _ := os.MkdirTemp("", "httpfs")
	defer os.RemoveAll(dir)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("file a"), 0o644)
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "index.html"), []byte("<p>index</p>"), 0o644)
	os.Mkdir(filepath.Join(dir, "list"), 0o755)
	os.WriteFile(filepath.Join(dir, "list", "z.txt"), []byte("z"), 0o644)
	os.WriteFile(filepath.Join(dir, "list", "b&c.txt"), []byte("b"), 0o644)
	os.Mkdir(filepath.Join(dir, "list", "d"), 0o755)

	fsrv := http.FileServer(http.Dir(dir))
	for _, t := range []string{"GET /a.txt", "GET /missing", "GET /sub", "GET /sub/", "GET /sub/index.html", "GET /list/", "GET /a.txt/", "GET /list?x=1"} {
		serve(fsrv, t)
	}
	fs2 := http.FileServerFS(os.DirFS(dir))
	for _, t := range []string{"GET /a.txt", "GET /nope", "GET /sub/", "GET /list/"} {
		serve(fs2, t)
	}
	serve(http.FileServer(http.FS(os.DirFS(dir))), "GET /a.txt")
	sf := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(dir, r.URL.Query().Get("f")))
	})
	for _, t := range []string{"GET /?f=a.txt", "GET /?f=sub", "GET /?f=none", "GET /x/../y?f=a.txt"} {
		serve(sf, t)
	}
	sff := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, os.DirFS(dir), r.URL.Query().Get("f"))
	})
	serve(sff, "GET /?f=a.txt")
	serve(sff, "GET /?f=list")

	var fsys http.FileSystem = http.Dir(dir)
	f, err := fsys.Open("/a.txt")
	fmt.Println(err)
	fi, err := f.Stat()
	fmt.Println(fi.Name(), fi.Size(), fi.IsDir(), err)
	b := make([]byte, 3)
	f.Seek(2, io.SeekStart)
	n, _ := f.Read(b)
	fmt.Printf("%q\n", b[:n])
	fmt.Println(f.Close())
	d, _ := fsys.Open("list")
	infos, err := d.Readdir(-1)
	names := []string{}
	for _, i := range infos {
		names = append(names, i.Name())
	}
	sort.Strings(names)
	fmt.Println(names, err)
	d.Close()
	_, err = http.Dir(dir).Open("nothere")
	fmt.Println(os.IsNotExist(err))
	// Output:
	// GET / -> 200 Accept-Ranges="bytes" Content-Length="20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="0123456789abcdefghij"
	// HEAD / -> 200 Accept-Ranges="bytes" Content-Length="20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body=""
	// GET /|Range=bytes=2-5 -> 206 Accept-Ranges="bytes" Content-Length="4" Content-Range="bytes 2-5/20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="2345"
	// GET /|Range=bytes=-3 -> 206 Accept-Ranges="bytes" Content-Length="3" Content-Range="bytes 17-19/20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="hij"
	// GET /|Range=bytes=15- -> 206 Accept-Ranges="bytes" Content-Length="5" Content-Range="bytes 15-19/20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="fghij"
	// GET /|Range=bytes=50-60 -> 416 Content-Range="bytes */20" Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="invalid range: failed to overlap\n"
	// GET /|Range=bytes=a-b -> 416 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="invalid range\n"
	// GET /|If-Modified-Since=Wed, 06 May 2020 07:08:09 GMT -> 304 Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body=""
	// GET /|If-Modified-Since=Tue, 05 May 2020 07:08:09 GMT -> 200 Accept-Ranges="bytes" Content-Length="20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="0123456789abcdefghij"
	// GET /|If-Unmodified-Since=Tue, 05 May 2020 07:08:09 GMT -> 412 Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body=""
	// GET /?etag=1|If-None-Match="v1" -> 304 Etag="\"v1\"" body=""
	// GET /?etag=1|If-Match="v2" -> 412 Etag="\"v1\"" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body=""
	// GET /?etag=1|If-Match=* -> 200 Accept-Ranges="bytes" Content-Length="20" Content-Type="text/plain; charset=utf-8" Etag="\"v1\"" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="0123456789abcdefghij"
	// POST /?etag=1|If-None-Match=* -> 412 Etag="\"v1\"" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body=""
	// GET /?etag=1|Range=bytes=0-1|If-Range="v1" -> 206 Accept-Ranges="bytes" Content-Length="2" Content-Range="bytes 0-1/20" Content-Type="text/plain; charset=utf-8" Etag="\"v1\"" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="01"
	// GET /?etag=1|Range=bytes=0-1|If-Range="old" -> 200 Accept-Ranges="bytes" Content-Length="20" Content-Type="text/plain; charset=utf-8" Etag="\"v1\"" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="0123456789abcdefghij"
	// GET /|Range=bytes=0-1|If-Range=Wed, 06 May 2020 07:08:09 GMT -> 206 Accept-Ranges="bytes" Content-Length="2" Content-Range="bytes 0-1/20" Content-Type="text/plain; charset=utf-8" Last-Modified="Wed, 06 May 2020 07:08:09 GMT" body="01"
	// 206 true true true
	// GET / -> 200 Accept-Ranges="bytes" Content-Length="11" Content-Type="text/html; charset=utf-8" body="<html><p>hi"
	// GET /a.txt -> 200 Accept-Ranges="bytes" Content-Length="6" Content-Type="text/plain; charset=utf-8" Last-Modified="<now>" body="file a"
	// GET /missing -> 404 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="404 page not found\n"
	// GET /sub -> 301 Location="sub/" body=""
	// GET /sub/ -> 200 Accept-Ranges="bytes" Content-Length="12" Content-Type="text/html; charset=utf-8" Last-Modified="<now>" body="<p>index</p>"
	// GET /sub/index.html -> 301 Location="./" body=""
	// GET /list/ -> 200 Content-Type="text/html; charset=utf-8" Last-Modified="<now>" body="<!doctype html>\n<meta name=\"viewport\" content=\"width=device-width\">\n<pre>\n<a href=\"b&c.txt\">b&amp;c.txt</a>\n<a href=\"d/\">d/</a>\n<a href=\"z.txt\">z.txt</a>\n</pre>\n"
	// GET /a.txt/ -> 301 Location="../a.txt" body=""
	// GET /list?x=1 -> 301 Location="list/?x=1" body=""
	// GET /a.txt -> 200 Accept-Ranges="bytes" Content-Length="6" Content-Type="text/plain; charset=utf-8" Last-Modified="<now>" body="file a"
	// GET /nope -> 404 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="404 page not found\n"
	// GET /sub/ -> 200 Accept-Ranges="bytes" Content-Length="12" Content-Type="text/html; charset=utf-8" Last-Modified="<now>" body="<p>index</p>"
	// GET /list/ -> 200 Content-Type="text/html; charset=utf-8" Last-Modified="<now>" body="<!doctype html>\n<meta name=\"viewport\" content=\"width=device-width\">\n<pre>\n<a href=\"b&c.txt\">b&amp;c.txt</a>\n<a href=\"d/\">d/</a>\n<a href=\"z.txt\">z.txt</a>\n</pre>\n"
	// GET /a.txt -> 200 Accept-Ranges="bytes" Content-Length="6" Content-Type="text/plain; charset=utf-8" Last-Modified="<now>" body="file a"
	// GET /?f=a.txt -> 200 Accept-Ranges="bytes" Content-Length="6" Content-Type="text/plain; charset=utf-8" Last-Modified="<now>" body="file a"
	// GET /?f=sub -> 200 Accept-Ranges="bytes" Content-Length="12" Content-Type="text/html; charset=utf-8" Last-Modified="<now>" body="<p>index</p>"
	// GET /?f=none -> 404 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="404 page not found\n"
	// GET /x/../y?f=a.txt -> 400 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="invalid URL path\n"
	// GET /?f=a.txt -> 200 Accept-Ranges="bytes" Content-Length="6" Content-Type="text/plain; charset=utf-8" Last-Modified="<now>" body="file a"
	// GET /?f=list -> 200 Content-Type="text/html; charset=utf-8" Last-Modified="<now>" body="<!doctype html>\n<meta name=\"viewport\" content=\"width=device-width\">\n<pre>\n<a href=\"b&c.txt\">b&amp;c.txt</a>\n<a href=\"d/\">d/</a>\n<a href=\"z.txt\">z.txt</a>\n</pre>\n"
	// <nil>
	// a.txt 6 false <nil>
	// "le "
	// <nil>
	// [b&c.txt d z.txt] <nil>
	// true
}
func ExampleServer() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	fmt.Println(err)
	hostport := ln.Addr().String()
	addr := "http://" + hostport
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Server", "test")
		fmt.Fprintf(w, "hello %s %s ua=%q ae=%q close=%v", r.Method, r.URL.Query().Get("name"), r.UserAgent(), r.Header.Get("Accept-Encoding"), r.Close)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		u, p, ok := r.BasicAuth()
		fmt.Fprintf(w, "%s %s len=%d ct=%q te=%v body=%q auth=%s:%s:%v x=%q", r.Method, r.Proto, r.ContentLength,
			r.Header.Get("Content-Type"), r.TransferEncoding, b, u, p, ok, r.Header.Get("X-Test"))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hello?name=redirected", http.StatusFound)
	})
	mux.HandleFunc("/redirect307", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/echo", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("x"), 5000))
	})
	mux.HandleFunc("/flush", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "part1 ")
		fmt.Fprint(w, http.NewResponseController(w).Flush(), " ")
		fmt.Fprint(w, "part2")
	})
	mux.HandleFunc("/cookie", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "s1"})
		c, err := r.Cookie("sid")
		v := ""
		if err == nil {
			v = c.Value
		}
		fmt.Fprint(w, "sid=", v, " ", err)
	})
	mux.HandleFunc("/nocontent", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/trailer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Trailer", "X-Checksum")
		fmt.Fprint(w, "body with trailer")
		w.Header().Set("X-Checksum", "abc")
	})
	mux.HandleFunc("/gzip", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") == "gzip" {
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			zw.Write([]byte("compressed hello"))
			zw.Close()
			return
		}
		fmt.Fprint(w, "plain hello")
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		fmt.Fprint(w, "slow")
	})
	var sawNew, sawActive atomic.Bool
	srv := &http.Server{
		Handler:           mux,
		ReadTimeout:       5 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       5 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ConnState: func(c net.Conn, s http.ConnState) {
			if s == http.StateNew {
				sawNew.Store(true)
			}
			if s == http.StateActive {
				sawActive.Store(true)
			}
		},
	}
	srv.DisableGeneralOptionsHandler = false
	srv.MaxHeaderValueCount = 0
	srv.DisableClientPriority = false
	fmt.Println(srv.Addr == "", srv.TLSConfig == nil, len(srv.TLSNextProto), srv.ErrorLog == nil, srv.BaseContext == nil,
		srv.ConnContext == nil, srv.HTTP2 == nil, srv.Protocols == nil, srv.ReadTimeout.String(), srv.ReadHeaderTimeout.String(),
		srv.WriteTimeout.String(), srv.IdleTimeout.String(), srv.MaxHeaderBytes, srv.Handler != nil, srv.DisableGeneralOptionsHandler,
		srv.MaxHeaderValueCount, srv.DisableClientPriority)
	shut := make(chan bool, 1)
	srv.RegisterOnShutdown(func() { shut <- true })
	done := make(chan error)
	go func() { done <- srv.Serve(ln) }()

	clean := func(err error) string { return strings.ReplaceAll(fmt.Sprint(err), hostport, "HOST") }
	show := func(resp *http.Response, err error) {
		if err != nil {
			fmt.Println("error:", clean(err))
			return
		}
		b, berr := io.ReadAll(resp.Body)
		resp.Body.Close()
		bs := fmt.Sprintf("%q", b)
		if len(b) > 100 {
			bs = fmt.Sprintf("<%d bytes>", len(b))
		}
		fmt.Printf("%s %s cl=%d te=%v close=%v unc=%v ct=%q body=%s %v\n", resp.Status, resp.Proto, resp.ContentLength,
			resp.TransferEncoding, resp.Close, resp.Uncompressed, resp.Header.Get("Content-Type"), bs, berr)
	}
	client := &http.Client{}
	show(client.Get(addr + "/hello?name=gopher"))
	fmt.Println(sawNew.Load(), sawActive.Load())
	sr := strings.NewReader("post data")
	show(client.Post(addr+"/echo", "text/plain", sr))
	show(client.PostForm(addr+"/echo", url.Values{"a": {"1"}, "b": {"x y"}}))
	show(client.Head(addr + "/hello"))
	req, _ := http.NewRequest("PUT", addr+"/echo", strings.NewReader("put body"))
	req.SetBasicAuth("u", "p")
	req.Header.Set("X-Test", "custom")
	show(client.Do(req))
	resp, err := client.Get(addr + "/redirect")
	fmt.Println(err, resp.StatusCode, resp.Request.URL.Path, resp.Request.Response.StatusCode)
	resp.Body.Close()
	show(client.Post(addr+"/redirect", "text/plain", strings.NewReader("dropped")))
	show(client.Post(addr+"/redirect307", "text/plain", strings.NewReader("kept")))
	show(client.Get(addr + "/loop"))
	show(client.Get(addr + "/big"))
	show(client.Get(addr + "/flush"))
	show(client.Get(addr + "/nocontent"))
	show(client.Get(addr + "/missing"))
	resp, err = client.Get(addr + "/trailer")
	tb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(err, string(tb), resp.Trailer.Get("X-Checksum"), resp.TransferEncoding)
	show(client.Get(addr + "/gzip"))
	show(client.Get("ftp://example.com/"))
	_, err = client.Get("https://" + hostport + "/")
	fmt.Println(err != nil)
	_, err = client.Get("http://[::1")
	fmt.Println(err != nil)

	c2 := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			fmt.Println("check redirect", req.URL.Path, len(via), req.Response.StatusCode)
			return http.ErrUseLastResponse
		},
	}
	resp, err = c2.Get(addr + "/redirect")
	fmt.Println(err, resp.StatusCode, resp.Header.Get("Location"))
	resp.Body.Close()
	c3 := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return errors.New("no redirects") }}
	show(c3.Get(addr + "/redirect"))

	jar := &memJar{}
	c4 := &http.Client{Jar: jar}
	show(c4.Get(addr + "/cookie"))
	show(c4.Get(addr + "/cookie"))
	fmt.Println(c4.Jar != nil, len(jar.cookies))

	c5 := &http.Client{Timeout: 50 * time.Millisecond}
	_, err = c5.Get(addr + "/slow")
	fmt.Println(c5.Timeout.String(), strings.Contains(fmt.Sprint(err), "Client.Timeout exceeded"))

	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxIdleConns: 5, MaxIdleConnsPerHost: 1,
		MaxConnsPerHost: 2, IdleConnTimeout: time.Second, ResponseHeaderTimeout: 5 * time.Second,
		ExpectContinueTimeout: time.Second, TLSHandshakeTimeout: time.Second, MaxResponseHeaderBytes: 1 << 20,
		WriteBufferSize: 4096, ReadBufferSize: 4096, ForceAttemptHTTP2: false}
	fmt.Println(tr.Proxy == nil, tr.OnProxyConnectResponse == nil, tr.DialContext == nil, tr.Dial == nil, tr.DialTLSContext == nil,
		tr.DialTLS == nil, tr.TLSClientConfig == nil, len(tr.TLSNextProto), len(tr.ProxyConnectHeader), tr.GetProxyConnectHeader == nil,
		tr.HTTP2 == nil, tr.Protocols == nil, tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.MaxConnsPerHost, tr.IdleConnTimeout.String(),
		tr.ResponseHeaderTimeout.String(), tr.ExpectContinueTimeout.String(), tr.TLSHandshakeTimeout.String(), tr.MaxResponseHeaderBytes,
		tr.WriteBufferSize, tr.ReadBufferSize, tr.ForceAttemptHTTP2, tr.DisableKeepAlives, tr.DisableCompression)
	c6 := &http.Client{Transport: tr}
	show(c6.Get(addr + "/hello"))
	show(c6.Get(addr + "/gzip"))
	rreq, _ := http.NewRequest("GET", addr+"/hello?name=rt", nil)
	show(tr.RoundTrip(rreq))
	tr.CancelRequest(rreq)
	tr2 := tr.Clone()
	fmt.Println(tr2.DisableKeepAlives, tr2.MaxIdleConns)
	tr.CloseIdleConnections()
	client.CloseIdleConnections()
	pu, err := http.ProxyFromEnvironment(rreq)
	fmt.Println(pu == nil, err)
	fixed, _ := url.Parse("http://proxy.example:3128")
	pu, err = http.ProxyURL(fixed)(rreq)
	fmt.Println(pu.String(), err)
	tr.Proxy = nil

	dir, _ := os.MkdirTemp("", "httpft")
	defer os.RemoveAll(dir)
	os.WriteFile(filepath.Join(dir, "f.txt"), []byte("from file transport"), 0o644)
	ft := &http.Transport{}
	ft.RegisterProtocol("file", http.NewFileTransport(http.Dir(dir)))
	ft.RegisterProtocol("fsfile", http.NewFileTransportFS(os.DirFS(dir)))
	fc := &http.Client{Transport: ft}
	show(fc.Get("file:///f.txt"))
	show(fc.Get("fsfile:///f.txt"))
	show(fc.Get("file:///nothere"))

	ctr := &http.Transport{}
	cc, err := ctr.NewClientConn(context.Background(), "http", hostport)
	fmt.Println(err, cc.Available(), cc.InFlight(), cc.Err())
	var hookCalls atomic.Int32
	cc.SetStateHook(func(*http.ClientConn) { hookCalls.Add(1) })
	fmt.Println(cc.Reserve(), cc.Available(), cc.InFlight(), cc.Reserve())
	cc.Release()
	fmt.Println(cc.Available(), cc.InFlight())
	creq, _ := http.NewRequest("GET", addr+"/hello?name=cc", nil)
	show(cc.RoundTrip(creq))
	fmt.Println(cc.Close(), cc.Err() != nil, cc.Available())
	_, err = tr.NewClientConn(context.Background(), "gopher", hostport)
	fmt.Println(err)

	show(http.Get(addr + "/hello?name=default"))
	show(http.Post(addr+"/echo", "a/b", strings.NewReader("pkg post")))
	show(http.PostForm(addr+"/echo", url.Values{"k": {"v"}}))
	show(http.Head(addr + "/hello"))
	fmt.Println(http.DefaultClient.Timeout == 0, http.DefaultTransport.(*http.Transport).MaxIdleConns)

	srv.SetKeepAlivesEnabled(false)
	show(client.Get(addr + "/hello"))
	srv.SetKeepAlivesEnabled(true)

	fmt.Println(srv.Shutdown(context.Background()))
	fmt.Println("on shutdown", <-shut)
	fmt.Println(<-done)
	fmt.Println(srv.ListenAndServe())
	fmt.Println(srv.Close())
	fmt.Println(srv.ListenAndServeTLS("cert.pem", "key.pem") != nil)
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	fmt.Println(srv.ServeTLS(ln2, "cert.pem", "key.pem") != nil)
	ln3, _ := net.Listen("tcp", "127.0.0.1:0")
	ln3.Close()
	fmt.Println(http.Serve(ln3, mux) != nil)
	ln4, _ := net.Listen("tcp", "127.0.0.1:0")
	fmt.Println(http.ServeTLS(ln4, mux, "cert.pem", "key.pem") != nil)
	fmt.Println(http.ListenAndServe("bad:addr:x", http.NotFoundHandler()) != nil)
	fmt.Println(http.ListenAndServeTLS("bad:addr:x", "c", "k", http.NotFoundHandler()) != nil)
	// Output:
	// <nil>
	// true true 0 true true true true true 5s 5s 5s 5s 1048576 true false 0 false
	// 200 OK HTTP/1.1 cl=62 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="hello GET gopher ua=\"Go-http-client/1.1\" ae=\"gzip\" close=false" <nil>
	// true true
	// 200 OK HTTP/1.1 cl=76 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="POST HTTP/1.1 len=9 ct=\"text/plain\" te=[] body=\"post data\" auth=::false x=\"\"" <nil>
	// 200 OK HTTP/1.1 cl=99 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="POST HTTP/1.1 len=9 ct=\"application/x-www-form-urlencoded\" te=[] body=\"a=1&b=x+y\" auth=::false x=\"\"" <nil>
	// 200 OK HTTP/1.1 cl=53 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="" <nil>
	// 200 OK HTTP/1.1 cl=71 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="PUT HTTP/1.1 len=8 ct=\"\" te=[] body=\"put body\" auth=u:p:true x=\"custom\"" <nil>
	// <nil> 200 /hello 302
	// 200 OK HTTP/1.1 cl=66 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="hello GET redirected ua=\"Go-http-client/1.1\" ae=\"gzip\" close=false" <nil>
	// 200 OK HTTP/1.1 cl=71 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="POST HTTP/1.1 len=4 ct=\"text/plain\" te=[] body=\"kept\" auth=::false x=\"\"" <nil>
	// error: Get "/loop": stopped after 10 redirects
	// 200 OK HTTP/1.1 cl=-1 te=[chunked] close=false unc=false ct="text/plain; charset=utf-8" body=<5000 bytes> <nil>
	// 200 OK HTTP/1.1 cl=-1 te=[chunked] close=false unc=false ct="text/plain; charset=utf-8" body="part1 <nil> part2" <nil>
	// 204 No Content HTTP/1.1 cl=0 te=[] close=false unc=false ct="" body="" <nil>
	// 404 Not Found HTTP/1.1 cl=19 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="404 page not found\n" <nil>
	// <nil> body with trailer abc [chunked]
	// 200 OK HTTP/1.1 cl=-1 te=[] close=false unc=true ct="" body="compressed hello" <nil>
	// error: Get "ftp://example.com/": unsupported protocol scheme "ftp"
	// true
	// true
	// check redirect /hello 1 302
	// <nil> 302 /hello?name=redirected
	// error: Get "/hello?name=redirected": no redirects
	// 200 OK HTTP/1.1 cl=35 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="sid= http: named cookie not present" <nil>
	// 200 OK HTTP/1.1 cl=12 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="sid=s1 <nil>" <nil>
	// true 1
	// 50ms true
	// true true true true true true true 0 0 true true true 5 1 2 1s 5s 1s 1s 1048576 4096 4096 false true true
	// 200 OK HTTP/1.1 cl=51 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="hello GET  ua=\"Go-http-client/1.1\" ae=\"\" close=true" <nil>
	// 200 OK HTTP/1.1 cl=11 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="plain hello" <nil>
	// 200 OK HTTP/1.1 cl=53 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="hello GET rt ua=\"Go-http-client/1.1\" ae=\"\" close=true" <nil>
	// true 5
	// true <nil>
	// http://proxy.example:3128 <nil>
	// 200 OK HTTP/1.0 cl=-1 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="from file transport" <nil>
	// 200 OK HTTP/1.0 cl=-1 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="from file transport" <nil>
	// 404 Not Found HTTP/1.0 cl=-1 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="404 page not found\n" <nil>
	// <nil> 1 0 <nil>
	// <nil> 0 1 connection is unavailable
	// 1 0
	// 200 OK HTTP/1.1 cl=58 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="hello GET cc ua=\"Go-http-client/1.1\" ae=\"gzip\" close=false" <nil>
	// <nil> true 0
	// net/http: invalid scheme "gopher"
	// 200 OK HTTP/1.1 cl=63 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="hello GET default ua=\"Go-http-client/1.1\" ae=\"gzip\" close=false" <nil>
	// 200 OK HTTP/1.1 cl=68 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="POST HTTP/1.1 len=8 ct=\"a/b\" te=[] body=\"pkg post\" auth=::false x=\"\"" <nil>
	// 200 OK HTTP/1.1 cl=93 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="POST HTTP/1.1 len=3 ct=\"application/x-www-form-urlencoded\" te=[] body=\"k=v\" auth=::false x=\"\"" <nil>
	// 200 OK HTTP/1.1 cl=53 te=[] close=false unc=false ct="text/plain; charset=utf-8" body="" <nil>
	// true 100
	// 200 OK HTTP/1.1 cl=56 te=[] close=true unc=false ct="text/plain; charset=utf-8" body="hello GET  ua=\"Go-http-client/1.1\" ae=\"gzip\" close=false" <nil>
	// <nil>
	// on shutdown true
	// http: Server closed
	// http: Server closed
	// <nil>
	// true
	// true
	// true
	// true
	// true
	// true
}
type pusher struct{}

func (pusher) Push(target string, opts *http.PushOptions) error { return http.ErrNotSupported }

type notifier struct{}

func (notifier) CloseNotify() <-chan bool { return nil }

func typeNames(j http.CookieJar, rt http.RoundTripper, fsys http.FileSystem, f http.File, fl http.Flusher, hj http.Hijacker,
	p http.Pusher, cn http.CloseNotifier, ss http.SameSite, rc *http.ResponseController, cop *http.CrossOriginProtection) int {
	return int(ss)
}

func ExampleCrossOriginProtection() {
	cop := http.NewCrossOriginProtection()
	fmt.Println(cop.AddTrustedOrigin("https://trusted.example"))
	fmt.Println(cop.AddTrustedOrigin("not a url"))
	fmt.Println(cop.AddTrustedOrigin("https://x.example/path"))
	fmt.Println(cop.AddTrustedOrigin("//x.example"))
	fmt.Println(cop.AddTrustedOrigin("https://"))
	cop.AddInsecureBypassPattern("POST /webhook/")
	for _, t := range []string{
		"GET /|Sec-Fetch-Site=cross-site",
		"POST /|Sec-Fetch-Site=same-origin",
		"POST /|Sec-Fetch-Site=cross-site",
		"POST /|Sec-Fetch-Site=cross-site|Origin=https://trusted.example",
		"POST /webhook/github|Sec-Fetch-Site=cross-site",
		"POST /",
		"POST /|Origin=https://example.com",
		"POST /|Origin=https://evil.example",
	} {
		parts := strings.Split(t, "|")
		raw := strings.Replace(parts[0], " ", " ", 1) + " HTTP/1.1\r\nHost: example.com\r\n"
		for _, p := range parts[1:] {
			k, v, _ := strings.Cut(p, "=")
			raw += k + ": " + v + "\r\n"
		}
		req := mustRead(raw + "\r\n")
		fmt.Println(t, "->", cop.Check(req))
	}
	h := cop.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	serve(h, "POST /|Sec-Fetch-Site=cross-site")
	serve(h, "POST /|Sec-Fetch-Site=same-origin")
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		fmt.Fprint(w, "denied")
	}))
	serve(h, "POST /|Sec-Fetch-Site=cross-site")

	rec := newRecorder()
	rc := http.NewResponseController(rec)
	_, _, err := rc.Hijack()
	fmt.Println(err, errors.Is(err, http.ErrNotSupported))
	fmt.Println(rc.SetReadDeadline(time.Now()), rc.SetWriteDeadline(time.Now()), rc.EnableFullDuplex())

	req := mustRead("POST / HTTP/1.1\r\nHost: h\r\nContent-Length: 10\r\n\r\n0123456789")
	req.Body = http.MaxBytesReader(rec, req.Body, 4)
	b, err := io.ReadAll(req.Body)
	fmt.Println(string(b), err)
	b, err = io.ReadAll(req.Body)
	fmt.Println(string(b), err, req.Body.Close())

	j := &memJar{}
	u, _ := url.Parse("http://example.com/")
	j.SetCookies(u, []*http.Cookie{{Name: "a", Value: "1"}})
	fmt.Println(len(j.Cookies(u)))
	fmt.Println(pusher{}.Push("/x", nil), notifier{}.CloseNotify() == nil)
	fmt.Println(typeNames(nil, nil, nil, nil, nil, nil, nil, nil, http.SameSiteLaxMode, nil, nil))
	// Output:
	// <nil>
	// invalid origin "not a url": scheme is required
	// invalid origin "https://x.example/path": path, query, and fragment are not allowed
	// invalid origin "//x.example": scheme is required
	// invalid origin "https://": host is required
	// GET /|Sec-Fetch-Site=cross-site -> <nil>
	// POST /|Sec-Fetch-Site=same-origin -> <nil>
	// POST /|Sec-Fetch-Site=cross-site -> cross-origin request detected from Sec-Fetch-Site header
	// POST /|Sec-Fetch-Site=cross-site|Origin=https://trusted.example -> <nil>
	// POST /webhook/github|Sec-Fetch-Site=cross-site -> <nil>
	// POST / -> <nil>
	// POST /|Origin=https://example.com -> <nil>
	// POST /|Origin=https://evil.example -> cross-origin request detected, and/or browser is out of date: Sec-Fetch-Site is missing, and Origin does not match Host
	// POST /|Sec-Fetch-Site=cross-site -> 403 Content-Type="text/plain; charset=utf-8" X-Content-Type-Options="nosniff" body="cross-origin request detected from Sec-Fetch-Site header\n"
	// POST /|Sec-Fetch-Site=same-origin -> 200 body="ok"
	// POST /|Sec-Fetch-Site=cross-site -> 418 body="denied"
	// feature not supported true
	// feature not supported feature not supported feature not supported
	// 0123 http: request body too large
	//  http: request body too large <nil>
	// 1
	// feature not supported true
	// 2
}
