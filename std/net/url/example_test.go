package url_test

import (
	"errors"
	"fmt"
	"net/url"
	"testing"
)

func user(u *url.URL) string {
	if u.User == nil {
		return "nouser"
	}
	ui := u.User
	s := "user=" + ui.Username()
	if p, ok := ui.Password(); ok {
		s += " pass=" + p
	}
	return s + " ui=" + ui.String()
}

func dump(u *url.URL) {
	fmt.Printf("  scheme=%q opaque=%q %s host=%q path=%q rawpath=%q query=%q frag=%q rawfrag=%q force=%v omit=%v\n",
		u.Scheme, u.Opaque, user(u), u.Host, u.Path, u.RawPath, u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery, u.OmitHost)
	fmt.Printf("  string=%q hostname=%q port=%q escpath=%q escfrag=%q requri=%q abs=%v redacted=%q\n",
		u.String(), u.Hostname(), u.Port(), u.EscapedPath(), u.EscapedFragment(), u.RequestURI(), u.IsAbs(), u.Redacted())
}

func showErr(err error) {
	fmt.Println("  error:", err)
	var e *url.Error
	if errors.As(err, &e) {
		fmt.Println("  op:", e.Op, "url:", e.URL, "err:", e.Err, e.Unwrap() == e.Err, e.Timeout(), e.Temporary())
	}
}

func ExampleParse() {
	for _, s := range []string{
		"http://www.google.com",
		"http://www.google.com/",
		"http://www.google.com/file%20one%26two",
		"http://www.google.com/#file%20one%26two",
		"ftp://webmaster@www.google.com/",
		"ftp://john%20doe@www.google.com/",
		"http://j@ne:password@google.com",
		"http://jane:p@ssword@google.com/p?q=1",
		"http://www.google.com/?",
		"http://www.google.com/?foo=bar?",
		"http://www.google.com/?q=go+language",
		"http://www.google.com/?q=go%20language",
		"http://www.google.com/a%20b?q=c+d",
		"mailto:/webmaster@golang.org",
		"mailto:webmaster@golang.org",
		"/foo?query=http://bad",
		"//foo",
		"//user@foo/path?a=b",
		"///threeslashes",
		"http://user:password@google.com",
		"http://user:password@google.com:80",
		"http://[fe80::1]/",
		"http://[fe80::1]:8080/",
		"http://[fe80::1%25en0]/",
		"http://[fe80::1%25%65%6e%301-._~]:8080/",
		"http://192.168.0.1:8080/",
		"http://rest.rsc.io/foo%2fbar/baz%2Fquux?alt=media",
		"mysql://a,b,c/bar",
		"mongodb://host1:1,host2:2/db",
		"scheme://!$&'()*+,;=hello!:1/path",
		"http://host/!$&'()*+,;=:@[hello]",
		"http://example.com/oid/[order_id]",
		"http://192.168.0.2:8080/foo",
		"http://hello.世界.com/foo",
		"http://hello.%e4%b8%96%e7%95%8c.com/foo",
		"http://example.com//foo",
		"myscheme://authority<\"hi\">/foo",
		"tcp://[2020::2020:20:2020:2020%25Windows%20Loves%20Spaces]:2020",
		"magnet:?xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn",
		"mailto:?subject=hi",
		"file:///home/user/f.txt",
		"http://www.google.com/a/b/../c",
		"*",
		"a/b/c",
		"./a:b",
		"http://h/p#frag%20x",
		"http://h/p#frag x",
		"",
		"http://[::1]:namedport",
		"http://[::1]a",
		"http://[1.2.3.4]/",
		"http://[fe80::1",
		"http://a[b]/",
		"http://host:port/",
		"http://a:1:2/",
		"http://%41:8080/",
		"http://%zz/",
		"http://host/%zz",
		"http://host/p#%zz",
		"http://us er@host/",
		"http://user%zz@host/",
		"http://us\ner@host/",
		":foo",
		"1http://foo",
		"cache_object:foo/bar",
		"http://host/%",
	} {
		u, err := url.Parse(s)
		fmt.Printf("%q\n", s)
		if err != nil {
			showErr(err)
			continue
		}
		dump(u)
	}
	// Output:
	// "http://www.google.com"
	//   scheme="http" opaque="" nouser host="www.google.com" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com" hostname="www.google.com" port="" escpath="" escfrag="" requri="/" abs=true redacted="http://www.google.com"
	// "http://www.google.com/"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/" abs=true redacted="http://www.google.com/"
	// "http://www.google.com/file%20one%26two"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/file one&two" rawpath="/file%20one%26two" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/file%20one%26two" hostname="www.google.com" port="" escpath="/file%20one%26two" escfrag="" requri="/file%20one%26two" abs=true redacted="http://www.google.com/file%20one%26two"
	// "http://www.google.com/#file%20one%26two"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/" rawpath="" query="" frag="file one&two" rawfrag="file%20one%26two" force=false omit=false
	//   string="http://www.google.com/#file%20one%26two" hostname="www.google.com" port="" escpath="/" escfrag="file%20one%26two" requri="/" abs=true redacted="http://www.google.com/#file%20one%26two"
	// "ftp://webmaster@www.google.com/"
	//   scheme="ftp" opaque="" user=webmaster ui=webmaster host="www.google.com" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="ftp://webmaster@www.google.com/" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/" abs=true redacted="ftp://webmaster@www.google.com/"
	// "ftp://john%20doe@www.google.com/"
	//   scheme="ftp" opaque="" user=john doe ui=john%20doe host="www.google.com" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="ftp://john%20doe@www.google.com/" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/" abs=true redacted="ftp://john%20doe@www.google.com/"
	// "http://j@ne:password@google.com"
	//   scheme="http" opaque="" user=j@ne pass=password ui=j%40ne:password host="google.com" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://j%40ne:password@google.com" hostname="google.com" port="" escpath="" escfrag="" requri="/" abs=true redacted="http://j%40ne:xxxxx@google.com"
	// "http://jane:p@ssword@google.com/p?q=1"
	//   scheme="http" opaque="" user=jane pass=p@ssword ui=jane:p%40ssword host="google.com" path="/p" rawpath="" query="q=1" frag="" rawfrag="" force=false omit=false
	//   string="http://jane:p%40ssword@google.com/p?q=1" hostname="google.com" port="" escpath="/p" escfrag="" requri="/p?q=1" abs=true redacted="http://jane:xxxxx@google.com/p?q=1"
	// "http://www.google.com/?"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/" rawpath="" query="" frag="" rawfrag="" force=true omit=false
	//   string="http://www.google.com/?" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/?" abs=true redacted="http://www.google.com/?"
	// "http://www.google.com/?foo=bar?"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/" rawpath="" query="foo=bar?" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/?foo=bar?" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/?foo=bar?" abs=true redacted="http://www.google.com/?foo=bar?"
	// "http://www.google.com/?q=go+language"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/" rawpath="" query="q=go+language" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/?q=go+language" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/?q=go+language" abs=true redacted="http://www.google.com/?q=go+language"
	// "http://www.google.com/?q=go%20language"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/" rawpath="" query="q=go%20language" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/?q=go%20language" hostname="www.google.com" port="" escpath="/" escfrag="" requri="/?q=go%20language" abs=true redacted="http://www.google.com/?q=go%20language"
	// "http://www.google.com/a%20b?q=c+d"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/a b" rawpath="" query="q=c+d" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/a%20b?q=c+d" hostname="www.google.com" port="" escpath="/a%20b" escfrag="" requri="/a%20b?q=c+d" abs=true redacted="http://www.google.com/a%20b?q=c+d"
	// "mailto:/webmaster@golang.org"
	//   scheme="mailto" opaque="" nouser host="" path="/webmaster@golang.org" rawpath="" query="" frag="" rawfrag="" force=false omit=true
	//   string="mailto:/webmaster@golang.org" hostname="" port="" escpath="/webmaster@golang.org" escfrag="" requri="/webmaster@golang.org" abs=true redacted="mailto:/webmaster@golang.org"
	// "mailto:webmaster@golang.org"
	//   scheme="mailto" opaque="webmaster@golang.org" nouser host="" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="mailto:webmaster@golang.org" hostname="" port="" escpath="" escfrag="" requri="webmaster@golang.org" abs=true redacted="mailto:webmaster@golang.org"
	// "/foo?query=http://bad"
	//   scheme="" opaque="" nouser host="" path="/foo" rawpath="" query="query=http://bad" frag="" rawfrag="" force=false omit=false
	//   string="/foo?query=http://bad" hostname="" port="" escpath="/foo" escfrag="" requri="/foo?query=http://bad" abs=false redacted="/foo?query=http://bad"
	// "//foo"
	//   scheme="" opaque="" nouser host="foo" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="//foo" hostname="foo" port="" escpath="" escfrag="" requri="/" abs=false redacted="//foo"
	// "//user@foo/path?a=b"
	//   scheme="" opaque="" user=user ui=user host="foo" path="/path" rawpath="" query="a=b" frag="" rawfrag="" force=false omit=false
	//   string="//user@foo/path?a=b" hostname="foo" port="" escpath="/path" escfrag="" requri="/path?a=b" abs=false redacted="//user@foo/path?a=b"
	// "///threeslashes"
	//   scheme="" opaque="" nouser host="" path="///threeslashes" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="///threeslashes" hostname="" port="" escpath="///threeslashes" escfrag="" requri="///threeslashes" abs=false redacted="///threeslashes"
	// "http://user:password@google.com"
	//   scheme="http" opaque="" user=user pass=password ui=user:password host="google.com" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://user:password@google.com" hostname="google.com" port="" escpath="" escfrag="" requri="/" abs=true redacted="http://user:xxxxx@google.com"
	// "http://user:password@google.com:80"
	//   scheme="http" opaque="" user=user pass=password ui=user:password host="google.com:80" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://user:password@google.com:80" hostname="google.com" port="80" escpath="" escfrag="" requri="/" abs=true redacted="http://user:xxxxx@google.com:80"
	// "http://[fe80::1]/"
	//   scheme="http" opaque="" nouser host="[fe80::1]" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://[fe80::1]/" hostname="fe80::1" port="" escpath="/" escfrag="" requri="/" abs=true redacted="http://[fe80::1]/"
	// "http://[fe80::1]:8080/"
	//   scheme="http" opaque="" nouser host="[fe80::1]:8080" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://[fe80::1]:8080/" hostname="fe80::1" port="8080" escpath="/" escfrag="" requri="/" abs=true redacted="http://[fe80::1]:8080/"
	// "http://[fe80::1%25en0]/"
	//   scheme="http" opaque="" nouser host="[fe80::1%en0]" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://[fe80::1%25en0]/" hostname="fe80::1%en0" port="" escpath="/" escfrag="" requri="/" abs=true redacted="http://[fe80::1%25en0]/"
	// "http://[fe80::1%25%65%6e%301-._~]:8080/"
	//   scheme="http" opaque="" nouser host="[fe80::1%en01-._~]:8080" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://[fe80::1%25en01-._~]:8080/" hostname="fe80::1%en01-._~" port="8080" escpath="/" escfrag="" requri="/" abs=true redacted="http://[fe80::1%25en01-._~]:8080/"
	// "http://192.168.0.1:8080/"
	//   scheme="http" opaque="" nouser host="192.168.0.1:8080" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://192.168.0.1:8080/" hostname="192.168.0.1" port="8080" escpath="/" escfrag="" requri="/" abs=true redacted="http://192.168.0.1:8080/"
	// "http://rest.rsc.io/foo%2fbar/baz%2Fquux?alt=media"
	//   scheme="http" opaque="" nouser host="rest.rsc.io" path="/foo/bar/baz/quux" rawpath="/foo%2fbar/baz%2Fquux" query="alt=media" frag="" rawfrag="" force=false omit=false
	//   string="http://rest.rsc.io/foo%2fbar/baz%2Fquux?alt=media" hostname="rest.rsc.io" port="" escpath="/foo%2fbar/baz%2Fquux" escfrag="" requri="/foo%2fbar/baz%2Fquux?alt=media" abs=true redacted="http://rest.rsc.io/foo%2fbar/baz%2Fquux?alt=media"
	// "mysql://a,b,c/bar"
	//   scheme="mysql" opaque="" nouser host="a,b,c" path="/bar" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="mysql://a,b,c/bar" hostname="a,b,c" port="" escpath="/bar" escfrag="" requri="/bar" abs=true redacted="mysql://a,b,c/bar"
	// "mongodb://host1:1,host2:2/db"
	//   scheme="mongodb" opaque="" nouser host="host1:1,host2:2" path="/db" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="mongodb://host1:1,host2:2/db" hostname="host1:1,host2" port="2" escpath="/db" escfrag="" requri="/db" abs=true redacted="mongodb://host1:1,host2:2/db"
	// "scheme://!$&'()*+,;=hello!:1/path"
	//   scheme="scheme" opaque="" nouser host="!$&'()*+,;=hello!:1" path="/path" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="scheme://!$&'()*+,;=hello!:1/path" hostname="!$&'()*+,;=hello!" port="1" escpath="/path" escfrag="" requri="/path" abs=true redacted="scheme://!$&'()*+,;=hello!:1/path"
	// "http://host/!$&'()*+,;=:@[hello]"
	//   scheme="http" opaque="" nouser host="host" path="/!$&'()*+,;=:@[hello]" rawpath="/!$&'()*+,;=:@[hello]" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://host/!$&'()*+,;=:@[hello]" hostname="host" port="" escpath="/!$&'()*+,;=:@[hello]" escfrag="" requri="/!$&'()*+,;=:@[hello]" abs=true redacted="http://host/!$&'()*+,;=:@[hello]"
	// "http://example.com/oid/[order_id]"
	//   scheme="http" opaque="" nouser host="example.com" path="/oid/[order_id]" rawpath="/oid/[order_id]" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://example.com/oid/[order_id]" hostname="example.com" port="" escpath="/oid/[order_id]" escfrag="" requri="/oid/[order_id]" abs=true redacted="http://example.com/oid/[order_id]"
	// "http://192.168.0.2:8080/foo"
	//   scheme="http" opaque="" nouser host="192.168.0.2:8080" path="/foo" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://192.168.0.2:8080/foo" hostname="192.168.0.2" port="8080" escpath="/foo" escfrag="" requri="/foo" abs=true redacted="http://192.168.0.2:8080/foo"
	// "http://hello.世界.com/foo"
	//   scheme="http" opaque="" nouser host="hello.世界.com" path="/foo" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://hello.%E4%B8%96%E7%95%8C.com/foo" hostname="hello.世界.com" port="" escpath="/foo" escfrag="" requri="/foo" abs=true redacted="http://hello.%E4%B8%96%E7%95%8C.com/foo"
	// "http://hello.%e4%b8%96%e7%95%8c.com/foo"
	//   scheme="http" opaque="" nouser host="hello.世界.com" path="/foo" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://hello.%E4%B8%96%E7%95%8C.com/foo" hostname="hello.世界.com" port="" escpath="/foo" escfrag="" requri="/foo" abs=true redacted="http://hello.%E4%B8%96%E7%95%8C.com/foo"
	// "http://example.com//foo"
	//   scheme="http" opaque="" nouser host="example.com" path="//foo" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://example.com//foo" hostname="example.com" port="" escpath="//foo" escfrag="" requri="//foo" abs=true redacted="http://example.com//foo"
	// "myscheme://authority<\"hi\">/foo"
	//   scheme="myscheme" opaque="" nouser host="authority<\"hi\">" path="/foo" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="myscheme://authority<\"hi\">/foo" hostname="authority<\"hi\">" port="" escpath="/foo" escfrag="" requri="/foo" abs=true redacted="myscheme://authority<\"hi\">/foo"
	// "tcp://[2020::2020:20:2020:2020%25Windows%20Loves%20Spaces]:2020"
	//   scheme="tcp" opaque="" nouser host="[2020::2020:20:2020:2020%Windows Loves Spaces]:2020" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="tcp://[2020::2020:20:2020:2020%25Windows%20Loves%20Spaces]:2020" hostname="2020::2020:20:2020:2020%Windows Loves Spaces" port="2020" escpath="" escfrag="" requri="/" abs=true redacted="tcp://[2020::2020:20:2020:2020%25Windows%20Loves%20Spaces]:2020"
	// "magnet:?xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn"
	//   scheme="magnet" opaque="" nouser host="" path="" rawpath="" query="xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn" frag="" rawfrag="" force=false omit=false
	//   string="magnet:?xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn" hostname="" port="" escpath="" escfrag="" requri="/?xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn" abs=true redacted="magnet:?xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn"
	// "mailto:?subject=hi"
	//   scheme="mailto" opaque="" nouser host="" path="" rawpath="" query="subject=hi" frag="" rawfrag="" force=false omit=false
	//   string="mailto:?subject=hi" hostname="" port="" escpath="" escfrag="" requri="/?subject=hi" abs=true redacted="mailto:?subject=hi"
	// "file:///home/user/f.txt"
	//   scheme="file" opaque="" nouser host="" path="/home/user/f.txt" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="file:///home/user/f.txt" hostname="" port="" escpath="/home/user/f.txt" escfrag="" requri="/home/user/f.txt" abs=true redacted="file:///home/user/f.txt"
	// "http://www.google.com/a/b/../c"
	//   scheme="http" opaque="" nouser host="www.google.com" path="/a/b/../c" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="http://www.google.com/a/b/../c" hostname="www.google.com" port="" escpath="/a/b/../c" escfrag="" requri="/a/b/../c" abs=true redacted="http://www.google.com/a/b/../c"
	// "*"
	//   scheme="" opaque="" nouser host="" path="*" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="*" hostname="" port="" escpath="*" escfrag="" requri="*" abs=false redacted="*"
	// "a/b/c"
	//   scheme="" opaque="" nouser host="" path="a/b/c" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="a/b/c" hostname="" port="" escpath="a/b/c" escfrag="" requri="a/b/c" abs=false redacted="a/b/c"
	// "./a:b"
	//   scheme="" opaque="" nouser host="" path="./a:b" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="./a:b" hostname="" port="" escpath="./a:b" escfrag="" requri="./a:b" abs=false redacted="./a:b"
	// "http://h/p#frag%20x"
	//   scheme="http" opaque="" nouser host="h" path="/p" rawpath="" query="" frag="frag x" rawfrag="" force=false omit=false
	//   string="http://h/p#frag%20x" hostname="h" port="" escpath="/p" escfrag="frag%20x" requri="/p" abs=true redacted="http://h/p#frag%20x"
	// "http://h/p#frag x"
	//   scheme="http" opaque="" nouser host="h" path="/p" rawpath="" query="" frag="frag x" rawfrag="frag x" force=false omit=false
	//   string="http://h/p#frag%20x" hostname="h" port="" escpath="/p" escfrag="frag%20x" requri="/p" abs=true redacted="http://h/p#frag%20x"
	// ""
	//   scheme="" opaque="" nouser host="" path="" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="" hostname="" port="" escpath="" escfrag="" requri="/" abs=false redacted=""
	// "http://[::1]:namedport"
	//   error: parse "http://[::1]:namedport": invalid port ":namedport" after host
	//   op: parse url: http://[::1]:namedport err: invalid port ":namedport" after host true false false
	// "http://[::1]a"
	//   error: parse "http://[::1]a": invalid port "a" after host
	//   op: parse url: http://[::1]a err: invalid port "a" after host true false false
	// "http://[1.2.3.4]/"
	//   error: parse "http://[1.2.3.4]/": invalid IP-literal
	//   op: parse url: http://[1.2.3.4]/ err: invalid IP-literal true false false
	// "http://[fe80::1"
	//   error: parse "http://[fe80::1": missing ']' in host
	//   op: parse url: http://[fe80::1 err: missing ']' in host true false false
	// "http://a[b]/"
	//   error: parse "http://a[b]/": invalid IP-literal
	//   op: parse url: http://a[b]/ err: invalid IP-literal true false false
	// "http://host:port/"
	//   error: parse "http://host:port/": invalid port ":port" after host
	//   op: parse url: http://host:port/ err: invalid port ":port" after host true false false
	// "http://a:1:2/"
	//   error: parse "http://a:1:2/": invalid port ":1:2" after host
	//   op: parse url: http://a:1:2/ err: invalid port ":1:2" after host true false false
	// "http://%41:8080/"
	//   error: parse "http://%41:8080/": invalid URL escape "%41"
	//   op: parse url: http://%41:8080/ err: invalid URL escape "%41" true false false
	// "http://%zz/"
	//   error: parse "http://%zz/": invalid URL escape "%zz"
	//   op: parse url: http://%zz/ err: invalid URL escape "%zz" true false false
	// "http://host/%zz"
	//   error: parse "http://host/%zz": invalid URL escape "%zz"
	//   op: parse url: http://host/%zz err: invalid URL escape "%zz" true false false
	// "http://host/p#%zz"
	//   error: parse "http://host/p#%zz": invalid URL escape "%zz"
	//   op: parse url: http://host/p#%zz err: invalid URL escape "%zz" true false false
	// "http://us er@host/"
	//   error: parse "http://us er@host/": net/url: invalid userinfo
	//   op: parse url: http://us er@host/ err: net/url: invalid userinfo true false false
	// "http://user%zz@host/"
	//   error: parse "http://user%zz@host/": invalid URL escape "%zz"
	//   op: parse url: http://user%zz@host/ err: invalid URL escape "%zz" true false false
	// "http://us\ner@host/"
	//   error: parse "http://us\ner@host/": net/url: invalid control character in URL
	//   op: parse url: http://us
	// er@host/ err: net/url: invalid control character in URL true false false
	// ":foo"
	//   error: parse ":foo": missing protocol scheme
	//   op: parse url: :foo err: missing protocol scheme true false false
	// "1http://foo"
	//   error: parse "1http://foo": first path segment in URL cannot contain colon
	//   op: parse url: 1http://foo err: first path segment in URL cannot contain colon true false false
	// "cache_object:foo/bar"
	//   error: parse "cache_object:foo/bar": first path segment in URL cannot contain colon
	//   op: parse url: cache_object:foo/bar err: first path segment in URL cannot contain colon true false false
	// "http://host/%"
	//   error: parse "http://host/%": invalid URL escape "%"
	//   op: parse url: http://host/% err: invalid URL escape "%" true false false
}

func ExampleParseRequestURI() {
	for _, s := range []string{"/", "/a/b?x=1", "http://h/p?q", "*", "", "a/b", "/p#frag", "//h/p", "http://[::1]x"} {
		u, err := url.ParseRequestURI(s)
		fmt.Printf("%q\n", s)
		if err != nil {
			showErr(err)
			continue
		}
		dump(u)
	}
	// Output:
	// "/"
	//   scheme="" opaque="" nouser host="" path="/" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="/" hostname="" port="" escpath="/" escfrag="" requri="/" abs=false redacted="/"
	// "/a/b?x=1"
	//   scheme="" opaque="" nouser host="" path="/a/b" rawpath="" query="x=1" frag="" rawfrag="" force=false omit=false
	//   string="/a/b?x=1" hostname="" port="" escpath="/a/b" escfrag="" requri="/a/b?x=1" abs=false redacted="/a/b?x=1"
	// "http://h/p?q"
	//   scheme="http" opaque="" nouser host="h" path="/p" rawpath="" query="q" frag="" rawfrag="" force=false omit=false
	//   string="http://h/p?q" hostname="h" port="" escpath="/p" escfrag="" requri="/p?q" abs=true redacted="http://h/p?q"
	// "*"
	//   scheme="" opaque="" nouser host="" path="*" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="*" hostname="" port="" escpath="*" escfrag="" requri="*" abs=false redacted="*"
	// ""
	//   error: parse "": empty url
	//   op: parse url:  err: empty url true false false
	// "a/b"
	//   error: parse "a/b": invalid URI for request
	//   op: parse url: a/b err: invalid URI for request true false false
	// "/p#frag"
	//   scheme="" opaque="" nouser host="" path="/p#frag" rawpath="/p#frag" query="" frag="" rawfrag="" force=false omit=false
	//   string="/p%23frag" hostname="" port="" escpath="/p%23frag" escfrag="" requri="/p%23frag" abs=false redacted="/p%23frag"
	// "//h/p"
	//   scheme="" opaque="" nouser host="" path="//h/p" rawpath="" query="" frag="" rawfrag="" force=false omit=false
	//   string="//h/p" hostname="" port="" escpath="//h/p" escfrag="" requri="//h/p" abs=false redacted="//h/p"
	// "http://[::1]x"
	//   error: parse "http://[::1]x": invalid port "x" after host
	//   op: parse url: http://[::1]x err: invalid port "x" after host true false false
}

func ExampleQueryEscape() {
	for _, s := range []string{"", "abc", "one two", "10%", " ?&=#+%!<>#\"{}|\\^[]`☺\t:/@$'()*,;", "a/b c+d", "~-._", "\xff\x00"} {
		q := url.QueryEscape(s)
		p := url.PathEscape(s)
		qu, err := url.QueryUnescape(q)
		pu, err2 := url.PathUnescape(p)
		fmt.Printf("%q %q %q %q %v %v\n", q, p, qu, pu, err, err2)
	}
	for _, s := range []string{"%", "%a", "%zz", "a%2", "%20+%2B", "a+b", "%E4%B8%96", "%%41"} {
		q, err := url.QueryUnescape(s)
		p, err2 := url.PathUnescape(s)
		fmt.Printf("%q: %q %v | %q %v\n", s, q, err, p, err2)
		var e url.EscapeError
		if errors.As(err, &e) {
			fmt.Printf("  EscapeError %q\n", string(e))
		}
	}
	var e1 error = url.EscapeError("%zz")
	var e2 error = url.InvalidHostError("<")
	fmt.Println(e1, e2)
	// Output:
	// "" "" "" "" <nil> <nil>
	// "abc" "abc" "abc" "abc" <nil> <nil>
	// "one+two" "one%20two" "one two" "one two" <nil> <nil>
	// "10%25" "10%25" "10%" "10%" <nil> <nil>
	// "+%3F%26%3D%23%2B%25%21%3C%3E%23%22%7B%7D%7C%5C%5E%5B%5D%60%E2%98%BA%09%3A%2F%40%24%27%28%29%2A%2C%3B" "%20%3F&=%23+%25%21%3C%3E%23%22%7B%7D%7C%5C%5E%5B%5D%60%E2%98%BA%09:%2F@$%27%28%29%2A%2C%3B" " ?&=#+%!<>#\"{}|\\^[]`☺\t:/@$'()*,;" " ?&=#+%!<>#\"{}|\\^[]`☺\t:/@$'()*,;" <nil> <nil>
	// "a%2Fb+c%2Bd" "a%2Fb%20c+d" "a/b c+d" "a/b c+d" <nil> <nil>
	// "~-._" "~-._" "~-._" "~-._" <nil> <nil>
	// "%FF%00" "%FF%00" "\xff\x00" "\xff\x00" <nil> <nil>
	// "%": "" invalid URL escape "%" | "" invalid URL escape "%"
	//   EscapeError "%"
	// "%a": "" invalid URL escape "%a" | "" invalid URL escape "%a"
	//   EscapeError "%a"
	// "%zz": "" invalid URL escape "%zz" | "" invalid URL escape "%zz"
	//   EscapeError "%zz"
	// "a%2": "" invalid URL escape "%2" | "" invalid URL escape "%2"
	//   EscapeError "%2"
	// "%20+%2B": "  +" <nil> | " ++" <nil>
	// "a+b": "a b" <nil> | "a+b" <nil>
	// "%E4%B8%96": "世" <nil> | "世" <nil>
	// "%%41": "" invalid URL escape "%%4" | "" invalid URL escape "%%4"
	//   EscapeError "%%4"
	// invalid URL escape "%zz" invalid character "<" in host name
}

func ExampleValues() {
	v := url.Values{}
	v.Set("name", "Ava")
	v.Add("friend", "Jess")
	v.Add("friend", "Sarah")
	v.Add("friend", "Zoe")
	v.Add("z", "a b&c=d")
	fmt.Println(v.Encode())
	fmt.Println(v.Get("name"), v.Get("friend"), len(v["friend"]), v.Get("missing") == "")
	fmt.Println(v.Has("name"), v.Has("missing"))
	c := v.Clone()
	v.Del("friend")
	v.Set("name", "Bob")
	fmt.Println(v.Encode())
	fmt.Println(c.Encode())
	fmt.Println(url.Values{}.Encode() == "")
	for _, q := range []string{"a=1&b=2&a=3", "x=%20y&z=a+b", "a=1;b=2&c=3", "bad=%zz&ok=1", "&&k&=v&k2=", "a%3D=b%26"} {
		m, err := url.ParseQuery(q)
		fmt.Printf("%q -> %q %v\n", q, m.Encode(), err)
	}
	u, _ := url.Parse("https://example.org/?a=1&a=2&b=&=3&&&&")
	q := u.Query()
	fmt.Println(q.Get("a"), q.Has("b"), q.Has(""), len(q["a"]), q.Encode())
	// Output:
	// friend=Jess&friend=Sarah&friend=Zoe&name=Ava&z=a+b%26c%3Dd
	// Ava Jess 3 true
	// true false
	// name=Bob&z=a+b%26c%3Dd
	// friend=Jess&friend=Sarah&friend=Zoe&name=Ava&z=a+b%26c%3Dd
	// true
	// "a=1&b=2&a=3" -> "a=1&a=3&b=2" <nil>
	// "x=%20y&z=a+b" -> "x=+y&z=a+b" <nil>
	// "a=1;b=2&c=3" -> "c=3" invalid semicolon separator in query
	// "bad=%zz&ok=1" -> "ok=1" invalid URL escape "%zz"
	// "&&k&=v&k2=" -> "=v&k=&k2=" <nil>
	// "a%3D=b%26" -> "a%3D=b%26" <nil>
	// 1 true true 2 =3&a=1&a=2&b=
}

func ExampleURL_ResolveReference() {
	base, _ := url.Parse("http://a/b/c/d;p?q")
	for _, r := range []string{
		"g:h", "g", "./g", "g/", "/g", "//g", "?y", "g?y", "#s", "g#s", "g?y#s", ";x", "g;x", "g;x?y#s",
		"", ".", "./", "..", "../", "../g", "../..", "../../", "../../g", "../../../g", "../../../../g",
		"/./g", "/../g", "g.", ".g", "g..", "..g", "./../g", "./g/.", "g/./h", "g/../h", "g;x=1/./y",
		"g;x=1/../y", "g?y/./x", "g?y/../x", "g#s/./x", "g#s/../x", "http:g", "//h/p", "http://x/y/../z",
	} {
		ref, err := url.Parse(r)
		if err != nil {
			fmt.Println(r, err)
			continue
		}
		fmt.Printf("%q -> %q\n", r, base.ResolveReference(ref).String())
	}
	o, _ := url.Parse("mailto:a@b?x=1#f")
	for _, r := range []string{"", "#g", "?y", "/p"} {
		ref, _ := url.Parse(r)
		fmt.Printf("opaque %q -> %q\n", r, o.ResolveReference(ref).String())
	}
	p, err := base.Parse("../x?k=v#frag")
	fmt.Println(p.String(), err)
	_, err = base.Parse("http://[x")
	fmt.Println(err)
	// Output:
	// "g:h" -> "g:h"
	// "g" -> "http://a/b/c/g"
	// "./g" -> "http://a/b/c/g"
	// "g/" -> "http://a/b/c/g/"
	// "/g" -> "http://a/g"
	// "//g" -> "http://g"
	// "?y" -> "http://a/b/c/d;p?y"
	// "g?y" -> "http://a/b/c/g?y"
	// "#s" -> "http://a/b/c/d;p?q#s"
	// "g#s" -> "http://a/b/c/g#s"
	// "g?y#s" -> "http://a/b/c/g?y#s"
	// ";x" -> "http://a/b/c/;x"
	// "g;x" -> "http://a/b/c/g;x"
	// "g;x?y#s" -> "http://a/b/c/g;x?y#s"
	// "" -> "http://a/b/c/d;p?q"
	// "." -> "http://a/b/c/"
	// "./" -> "http://a/b/c/"
	// ".." -> "http://a/b/"
	// "../" -> "http://a/b/"
	// "../g" -> "http://a/b/g"
	// "../.." -> "http://a/"
	// "../../" -> "http://a/"
	// "../../g" -> "http://a/g"
	// "../../../g" -> "http://a/g"
	// "../../../../g" -> "http://a/g"
	// "/./g" -> "http://a/g"
	// "/../g" -> "http://a/g"
	// "g." -> "http://a/b/c/g."
	// ".g" -> "http://a/b/c/.g"
	// "g.." -> "http://a/b/c/g.."
	// "..g" -> "http://a/b/c/..g"
	// "./../g" -> "http://a/b/g"
	// "./g/." -> "http://a/b/c/g/"
	// "g/./h" -> "http://a/b/c/g/h"
	// "g/../h" -> "http://a/b/c/h"
	// "g;x=1/./y" -> "http://a/b/c/g;x=1/y"
	// "g;x=1/../y" -> "http://a/b/c/y"
	// "g?y/./x" -> "http://a/b/c/g?y/./x"
	// "g?y/../x" -> "http://a/b/c/g?y/../x"
	// "g#s/./x" -> "http://a/b/c/g#s/./x"
	// "g#s/../x" -> "http://a/b/c/g#s/../x"
	// "http:g" -> "http:g"
	// "//h/p" -> "http://h/p"
	// "http://x/y/../z" -> "http://x/z"
	// opaque "" -> "mailto:a@b?x=1#f"
	// opaque "#g" -> "mailto:a@b?x=1#g"
	// opaque "?y" -> "mailto:a@b?y"
	// opaque "/p" -> "mailto:///p"
	// http://a/b/x?k=v#frag <nil>
	// parse "http://[x": missing ']' in host
}

func ExampleURL_JoinPath() {
	for _, c := range []struct {
		base string
		elem []string
	}{
		{"https://go.googlesource.com", []string{"go"}},
		{"https://go.googlesource.com/a/b/c", []string{"../../../go"}},
		{"https://go.googlesource.com/", []string{"../go"}},
		{"https://go.googlesource.com", []string{"go/"}},
		{"https://go.googlesource.com", []string{"go//", "x"}},
		{"https://go.googlesource.com/a%2fb", []string{"c"}},
		{"relative/path", []string{"x", "../y"}},
		{"", []string{"a", "b"}},
		{"/", []string{}},
		{"https://h/x/", []string{}},
		{"http://[x", []string{"a"}},
	} {
		s, err := url.JoinPath(c.base, c.elem...)
		fmt.Printf("%q %q -> %q %v\n", c.base, c.elem, s, err)
	}
	u, _ := url.Parse("https://example.com/foo?q=1#f")
	j := u.JoinPath("bar", "baz qux")
	fmt.Println(j.String(), j.Path, j.RawPath)
	// Output:
	// "https://go.googlesource.com" ["go"] -> "https://go.googlesource.com/go" <nil>
	// "https://go.googlesource.com/a/b/c" ["../../../go"] -> "https://go.googlesource.com/go" <nil>
	// "https://go.googlesource.com/" ["../go"] -> "https://go.googlesource.com/go" <nil>
	// "https://go.googlesource.com" ["go/"] -> "https://go.googlesource.com/go/" <nil>
	// "https://go.googlesource.com" ["go//" "x"] -> "https://go.googlesource.com/go/x" <nil>
	// "https://go.googlesource.com/a%2fb" ["c"] -> "https://go.googlesource.com/a%2fb/c" <nil>
	// "relative/path" ["x" "../y"] -> "relative/path/y" <nil>
	// "" ["a" "b"] -> "a/b" <nil>
	// "/" [] -> "/" <nil>
	// "https://h/x/" [] -> "https://h/x/" <nil>
	// "http://[x" ["a"] -> "" parse "http://[x": missing ']' in host
	// https://example.com/foo/bar/baz%20qux?q=1#f /foo/bar/baz qux /foo/bar/baz qux
}

func ExampleURL_misc() {
	u, _ := url.Parse("https://user:secret@example.com:8443/a%2Fb/c?x=1#top")
	c := u.Clone()
	c.Host = "other.org"
	c.User = url.User("anon")
	fmt.Println(u.String(), c.String())
	fmt.Println(u.Redacted(), c.Redacted())
	b, err := u.MarshalBinary()
	fmt.Println(string(b), err)
	ab, err := u.AppendBinary([]byte("url="))
	fmt.Println(string(ab), err)
	var v url.URL
	fmt.Println(v.UnmarshalBinary([]byte("http://x.org/p?q#f")), v.String(), v.Host)
	fmt.Println(v.UnmarshalBinary([]byte("http://[x")), v.String())
	var ui *url.Userinfo = url.UserPassword("a b", "p:w@d")
	fmt.Println(ui.Username(), ui.String())
	if p, ok := ui.Password(); ok {
		fmt.Println("password", p)
	}
	nu := url.User("solo")
	if _, ok := nu.Password(); !ok {
		fmt.Println("no password", nu.String())
	}
	w := url.URL{Scheme: "https", Host: "h.io", Path: "/a b", RawQuery: "x=y", Fragment: "f g"}
	fmt.Println(w.String(), w.RequestURI())
	o := url.URL{Scheme: "s", Opaque: "//op", RawQuery: "q", ForceQuery: true}
	fmt.Println(o.String(), o.RequestURI())
	e := url.URL{Path: "a:b/c"}
	fmt.Println(e.String())
	om := url.URL{Scheme: "s", Path: "//p", OmitHost: true}
	fmt.Println(om.String())
	ue := url.Error{Op: "get", URL: "http://x", Err: errors.New("boom")}
	fmt.Println(ue.Error(), ue.Timeout(), ue.Temporary(), ue.Unwrap())
	// Output:
	// https://user:secret@example.com:8443/a%2Fb/c?x=1#top https://anon@other.org/a%2Fb/c?x=1#top
	// https://user:xxxxx@example.com:8443/a%2Fb/c?x=1#top https://anon@other.org/a%2Fb/c?x=1#top
	// https://user:secret@example.com:8443/a%2Fb/c?x=1#top <nil>
	// url=https://user:secret@example.com:8443/a%2Fb/c?x=1#top <nil>
	// <nil> http://x.org/p?q#f x.org
	// parse "http://[x": missing ']' in host http://x.org/p?q#f
	// a b a%20b:p%3Aw%40d
	// password p:w@d
	// no password solo
	// https://h.io/a%20b?x=y#f%20g /a%20b?x=y
	// s://op?q s://op?q
	// ./a:b/c
	// s:%2F/p
	// get "http://x": boom false false boom
}

var sink int

func BenchmarkParse(b *testing.B) {
	for i := 0; i < b.N; i++ {
		u, _ := url.Parse("https://user:pw@example.com:8080/a/b%20c/d?x=1&y=two#frag")
		sink += len(u.String()) + len(u.Query())
	}
}

func BenchmarkQueryEscape(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += len(url.QueryEscape("a b&c=d/é?x"))
	}
}
