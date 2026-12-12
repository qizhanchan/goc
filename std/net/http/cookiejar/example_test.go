package cookiejar_test

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

var _ = strings.Join
var _ = time.Second

type testPSL struct{}

func (testPSL) String() string { return "testPSL" }
func (testPSL) PublicSuffix(d string) string {
	if d == "co.uk" || strings.HasSuffix(d, ".co.uk") {
		return "co.uk"
	}
	return d[strings.LastIndex(d, ".")+1:]
}

func show(jar http.CookieJar, raw string) {
	u, _ := url.Parse(raw)
	var parts []string
	for _, c := range jar.Cookies(u) {
		parts = append(parts, c.Name+"="+c.Value)
	}
	fmt.Printf("%s: [%s]\n", raw, strings.Join(parts, " "))
}

func ExampleNew() {
	jar, err := cookiejar.New(nil)
	fmt.Println(err)
	u, _ := url.Parse("http://www.example.com/a/b/page")
	jar.SetCookies(u, []*http.Cookie{
		{Name: "host", Value: "1"},
		{Name: "domain", Value: "2", Domain: "example.com"},
		{Name: "root", Value: "3", Path: "/"},
		{Name: "deep", Value: "4", Path: "/a/b/c"},
		{Name: "secure", Value: "5", Secure: true},
		{Name: "gone", Value: "6", MaxAge: -1},
		{Name: "expired", Value: "7", Expires: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Name: "future", Value: "8", Expires: time.Now().Add(time.Hour), SameSite: http.SameSiteLaxMode},
		{Name: "persist", Value: "9", MaxAge: 3600, HttpOnly: true},
		{Name: "evil", Value: "x", Domain: "other.com"},
		{Name: "quoted", Value: "q", Quoted: true},
	})
	show(jar, "http://www.example.com/a/b/page")
	show(jar, "https://www.example.com/a/b/c/d")
	show(jar, "http://sub.example.com/")
	show(jar, "http://example.com/a/")
	show(jar, "ftp://www.example.com/")
	show(jar, "http://other.com/")
	jar.SetCookies(u, []*http.Cookie{{Name: "host", Value: "1", MaxAge: -1}, {Name: "root", Value: "new", Path: "/"}})
	show(jar, "http://www.example.com/a/b/page")

	ip, _ := url.Parse("http://127.0.0.1:8080/x")
	jar.SetCookies(ip, []*http.Cookie{{Name: "ip", Value: "1"}, {Name: "ipdom", Value: "2", Domain: "127.0.0.1"}, {Name: "bad", Value: "3", Domain: "1.2.3.4"}, {Name: "sec", Value: "4", Secure: true}})
	show(jar, "http://127.0.0.1/x")
	idn, _ := url.Parse("http://bücher.example/")
	jar.SetCookies(idn, []*http.Cookie{{Name: "idn", Value: "1"}})
	show(jar, "http://xn--bcher-kva.example/")
	lh, _ := url.Parse("http://localhost/")
	jar.SetCookies(lh, []*http.Cookie{{Name: "lh", Value: "1", Secure: true}, {Name: "dot", Value: "2", Domain: ".."}, {Name: "trail", Value: "3", Domain: "localhost."}})
	show(jar, "http://localhost/")

	j2, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: testPSL{}})
	o := cookiejar.Options{PublicSuffixList: testPSL{}}
	fmt.Println(o.PublicSuffixList.String(), o.PublicSuffixList.PublicSuffix("a.b.co.uk"))
	uk, _ := url.Parse("http://www.bbc.co.uk/")
	j2.SetCookies(uk, []*http.Cookie{{Name: "ok", Value: "1", Domain: "bbc.co.uk"}, {Name: "psl", Value: "2", Domain: "co.uk"}})
	show(j2, "http://news.bbc.co.uk/")
	show(j2, "http://other.co.uk/")
	cuk, _ := url.Parse("http://co.uk/")
	j2.SetCookies(cuk, []*http.Cookie{{Name: "self", Value: "1", Domain: "co.uk"}})
	show(j2, "http://co.uk/")
	var _ *cookiejar.Jar = jar
	// Output:
	// <nil>
	// http://www.example.com/a/b/page: [host=1 domain=2 future=8 persist=9 quoted=q root=3]
	// https://www.example.com/a/b/c/d: [deep=4 host=1 domain=2 secure=5 future=8 persist=9 quoted=q root=3]
	// http://sub.example.com/: []
	// http://example.com/a/: []
	// ftp://www.example.com/: []
	// http://other.com/: []
	// http://www.example.com/a/b/page: [domain=2 future=8 persist=9 quoted=q root=new]
	// http://127.0.0.1/x: [ip=1 ipdom=2 sec=4]
	// http://xn--bcher-kva.example/: [idn=1]
	// http://localhost/: [lh=1]
	// testPSL co.uk
	// http://news.bbc.co.uk/: [ok=1]
	// http://other.co.uk/: []
	// http://co.uk/: [self=1]
}
