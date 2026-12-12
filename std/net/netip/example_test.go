package netip_test

import (
	"fmt"
	"net/netip"
	"testing"
)

func ExampleParseAddr() {
	for _, s := range []string{
		"192.0.2.1", "0.0.0.0", "255.255.255.255", "2001:db8::68", "::", "::1",
		"fe80::1cc0:3e8c:119f:c2e1%ens18", "::ffff:1.2.3.4", "::ffff:1.2.3.4%eth0",
		"1:2:3:4:5:6:7:8", "1:0:0:4:0:0:0:8", "0:0:1::", "2001:DB8:0:0:8:800:200C:417A",
		"64:ff9b::192.0.2.33", "1:2:3:4:5:6:1.2.3.4",
		"", "1.2.3", "1.2.3.4.5", "01.2.3.4", "1.2.3.256", "1..2.3", "1.2.3.a", "%eth0",
		"fe80::1%", "1:2:3:4:5:6:7:8:9", "12345::", "1:::2", "1::2::3", "1:2", "::ffff:1.2.3",
		"1:2:3:4:5:6:7:1.2.3.4", "1::2:", ":1::2", "abc", "1:2:3:4:5:6:7::",
	} {
		a, err := netip.ParseAddr(s)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(a.String(), a.StringExpanded(), a.BitLen(), a.Zone(), a.Is4(), a.Is6(), a.Is4In6(), a.IsValid())
	}
	fmt.Println(netip.Addr{}.String(), netip.Addr{}.IsValid(), netip.Addr{}.BitLen())
	// Output:
	// 192.0.2.1 192.0.2.1 32  true false false true
	// 0.0.0.0 0.0.0.0 32  true false false true
	// 255.255.255.255 255.255.255.255 32  true false false true
	// 2001:db8::68 2001:0db8:0000:0000:0000:0000:0000:0068 128  false true false true
	// :: 0000:0000:0000:0000:0000:0000:0000:0000 128  false true false true
	// ::1 0000:0000:0000:0000:0000:0000:0000:0001 128  false true false true
	// fe80::1cc0:3e8c:119f:c2e1%ens18 fe80:0000:0000:0000:1cc0:3e8c:119f:c2e1%ens18 128 ens18 false true false true
	// ::ffff:1.2.3.4 0000:0000:0000:0000:0000:ffff:0102:0304 128  false true true true
	// ::ffff:1.2.3.4%eth0 0000:0000:0000:0000:0000:ffff:0102:0304%eth0 128 eth0 false true true true
	// 1:2:3:4:5:6:7:8 0001:0002:0003:0004:0005:0006:0007:0008 128  false true false true
	// 1:0:0:4::8 0001:0000:0000:0004:0000:0000:0000:0008 128  false true false true
	// 0:0:1:: 0000:0000:0001:0000:0000:0000:0000:0000 128  false true false true
	// 2001:db8::8:800:200c:417a 2001:0db8:0000:0000:0008:0800:200c:417a 128  false true false true
	// 64:ff9b::c000:221 0064:ff9b:0000:0000:0000:0000:c000:0221 128  false true false true
	// 1:2:3:4:5:6:102:304 0001:0002:0003:0004:0005:0006:0102:0304 128  false true false true
	// error: ParseAddr(""): unable to parse IP
	// error: ParseAddr("1.2.3"): IPv4 address too short
	// error: ParseAddr("1.2.3.4.5"): IPv4 address too long
	// error: ParseAddr("01.2.3.4"): IPv4 field has octet with leading zero
	// error: ParseAddr("1.2.3.256"): IPv4 field has value >255
	// error: ParseAddr("1..2.3"): IPv4 field must have at least one digit (at ".2.3")
	// error: ParseAddr("1.2.3.a"): unexpected character (at "a")
	// error: ParseAddr("%eth0"): missing IPv6 address
	// error: ParseAddr("fe80::1%"): zone must be a non-empty string
	// error: ParseAddr("1:2:3:4:5:6:7:8:9"): trailing garbage after address (at "9")
	// error: ParseAddr("12345::"): each group must have 4 or less digits (at "12345::")
	// error: ParseAddr("1:::2"): each colon-separated field must have at least one digit (at ":2")
	// error: ParseAddr("1::2::3"): multiple :: in address (at ":3")
	// error: ParseAddr("1:2"): address string too short
	// error: ParseAddr("::ffff:1.2.3"): IPv4 address too short
	// error: ParseAddr("1:2:3:4:5:6:7:1.2.3.4"): embedded IPv4 address must replace the final 2 fields of the address (at "1.2.3.4")
	// error: ParseAddr("1::2:"): colon must be followed by more characters (at ":")
	// error: ParseAddr(":1::2"): each colon-separated field must have at least one digit (at ":1::2")
	// error: ParseAddr("abc"): unable to parse IP
	// 1:2:3:4:5:6:7:0 0001:0002:0003:0004:0005:0006:0007:0000 128  false true false true
	// invalid IP false 0
}

func ExampleAddr_classify() {
	for _, s := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "172.32.0.1", "192.168.1.1", "169.254.1.1",
		"224.0.0.1", "239.1.1.1", "8.8.8.8", "0.0.0.0", "255.255.255.255", "::", "::1",
		"fe80::1", "ff01::1", "ff02::2", "ff05::1", "fc00::1", "fd12::1", "2001:db8::1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:224.0.0.5", "::%eth0",
	} {
		a := netip.MustParseAddr(s)
		fmt.Println(s, a.IsLoopback(), a.IsPrivate(), a.IsLinkLocalUnicast(), a.IsMulticast(),
			a.IsLinkLocalMulticast(), a.IsInterfaceLocalMulticast(), a.IsGlobalUnicast(), a.IsUnspecified())
	}
	var z netip.Addr
	fmt.Println(z.IsLoopback(), z.IsPrivate(), z.IsGlobalUnicast(), z.IsUnspecified(), z.IsMulticast())
	// Output:
	// 127.0.0.1 true false false false false false false false
	// 10.1.2.3 false true false false false false true false
	// 172.16.0.1 false true false false false false true false
	// 172.32.0.1 false false false false false false true false
	// 192.168.1.1 false true false false false false true false
	// 169.254.1.1 false false true false false false false false
	// 224.0.0.1 false false false true true false false false
	// 239.1.1.1 false false false true false false false false
	// 8.8.8.8 false false false false false false true false
	// 0.0.0.0 false false false false false false false true
	// 255.255.255.255 false false false false false false false false
	// :: false false false false false false false true
	// ::1 true false false false false false false false
	// fe80::1 false false true false false false false false
	// ff01::1 false false false true false true false false
	// ff02::2 false false false true true false false false
	// ff05::1 false false false true false false false false
	// fc00::1 false true false false false false true false
	// fd12::1 false true false false false false true false
	// 2001:db8::1 false false false false false false true false
	// ::ffff:127.0.0.1 true false false false false false false false
	// ::ffff:10.0.0.1 false true false false false false true false
	// ::ffff:224.0.0.5 false false false true true false false false
	// ::%eth0 false false false false false false true false
	// false false false false false
}

func ExampleAddr_construct() {
	fmt.Println(netip.IPv4Unspecified().String(), netip.IPv6Unspecified().String(), netip.IPv6Loopback().String())
	fmt.Println(netip.IPv6LinkLocalAllNodes().String(), netip.IPv6LinkLocalAllRouters().String())
	a := netip.AddrFrom4([4]byte{192, 168, 0, 1})
	fmt.Println(a.String(), a.As4(), a.As16(), a.AsSlice())
	b := netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1})
	fmt.Println(b.String(), b.As16(), b.AsSlice())
	m := netip.AddrFrom16([16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 1, 2, 3, 4})
	fmt.Println(m.String(), m.Is4In6(), m.Unmap().String(), m.Unmap().Is4(), m.As4())
	fmt.Println(netip.MustParseAddr("fe80::1").WithZone("eth0").String(), netip.MustParseAddr("fe80::1%a").WithZone("").String())
	fmt.Println(a.WithZone("eth0").String(), b.Unmap().String())
	if x, ok := netip.AddrFromSlice([]byte{1, 2, 3, 4}); ok {
		fmt.Println("slice4", x.String(), true)
	}
	if x, ok := netip.AddrFromSlice([]byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 9}); ok {
		fmt.Println("slice16", x.String(), true)
	}
	if _, ok := netip.AddrFromSlice([]byte{1, 2, 3}); !ok {
		fmt.Println("slice3", false)
	}
	// Output:
	// 0.0.0.0 :: ::1
	// ff02::1 ff02::2
	// 192.168.0.1 [192 168 0 1] [0 0 0 0 0 0 0 0 0 0 255 255 192 168 0 1] [192 168 0 1]
	// 2001:db8::1 [32 1 13 184 0 0 0 0 0 0 0 0 0 0 0 1] [32 1 13 184 0 0 0 0 0 0 0 0 0 0 0 1]
	// ::ffff:1.2.3.4 true 1.2.3.4 true [1 2 3 4]
	// fe80::1%eth0 fe80::1
	// 192.168.0.1 2001:db8::1
	// slice4 1.2.3.4 true
	// slice16 fe80::9 true
	// slice3 false
}

func ExampleAddr_Compare() {
	addrs := []string{"1.2.3.4", "1.2.3.5", "::1", "::1%eth0", "::2", "10.0.0.1", "::ffff:1.2.3.4"}
	for _, x := range addrs {
		for _, y := range addrs {
			a := netip.MustParseAddr(x)
			b := netip.MustParseAddr(y)
			fmt.Print(" ", a.Compare(b))
			if a.Less(b) {
				fmt.Print(" <")
			}
		}
		fmt.Println()
	}
	fmt.Println(netip.Addr{}.Compare(netip.MustParseAddr("0.0.0.0")))
	// Output:
	// 0 -1 < -1 < -1 < -1 < -1 < -1 <
	//  1 0 -1 < -1 < -1 < -1 < -1 <
	//  1 1 0 -1 < -1 < 1 -1 <
	//  1 1 1 0 -1 < 1 -1 <
	//  1 1 1 1 0 1 -1 <
	//  1 1 -1 < -1 < -1 < 0 -1 <
	//  1 1 1 1 1 1 0
	// -1
}

func ExampleAddr_Next() {
	for _, s := range []string{"1.2.3.4", "1.2.3.255", "255.255.255.255", "0.0.0.0", "::", "::ffff",
		"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "::1:0:0:0:0", "fe80::1%eth0"} {
		a := netip.MustParseAddr(s)
		fmt.Println(s, a.Next().String(), a.Prev().String())
	}
	// Output:
	// 1.2.3.4 1.2.3.5 1.2.3.3
	// 1.2.3.255 1.2.4.0 1.2.3.254
	// 255.255.255.255 invalid IP 255.255.255.254
	// 0.0.0.0 0.0.0.1 invalid IP
	// :: ::1 invalid IP
	// ::ffff ::1:0 ::fffe
	// ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff invalid IP ffff:ffff:ffff:ffff:ffff:ffff:ffff:fffe
	// ::1:0:0:0:0 ::1:0:0:0:1 ::ffff:ffff:ffff:ffff
	// fe80::1%eth0 fe80::2%eth0 fe80::%eth0
}

func ExampleAddr_Prefix() {
	for _, c := range []struct {
		s string
		b int
	}{{"192.168.1.77", 24}, {"192.168.1.77", 0}, {"192.168.1.77", 32}, {"192.168.1.77", 33},
		{"192.168.1.77", -1}, {"2001:db8::ffff", 32}, {"2001:db8::ffff", 120}, {"2001:db8::ffff", 129},
		{"fe80::1%eth0", 64}, {"::ffff:1.2.3.4", 100}} {
		p, err := netip.MustParseAddr(c.s).Prefix(c.b)
		fmt.Println(c.s, c.b, p.String(), err)
	}
	p, err := netip.Addr{}.Prefix(8)
	fmt.Println(p.String(), p.IsValid(), err)
	// Output:
	// 192.168.1.77 24 192.168.1.0/24 <nil>
	// 192.168.1.77 0 0.0.0.0/0 <nil>
	// 192.168.1.77 32 192.168.1.77/32 <nil>
	// 192.168.1.77 33 invalid Prefix prefix length 33 too large for IPv4
	// 192.168.1.77 -1 invalid Prefix negative Prefix bits
	// 2001:db8::ffff 32 2001:db8::/32 <nil>
	// 2001:db8::ffff 120 2001:db8::ff00/120 <nil>
	// 2001:db8::ffff 129 invalid Prefix prefix length 129 too large for IPv6
	// fe80::1%eth0 64 fe80::/64 <nil>
	// ::ffff:1.2.3.4 100 ::ffff:0.0.0.0/100 <nil>
	// invalid Prefix false <nil>
}

func ExampleAddr_MarshalText() {
	for _, s := range []string{"1.2.3.4", "2001:db8::1", "fe80::1%eth0", "::ffff:1.2.3.4"} {
		a := netip.MustParseAddr(s)
		t, err := a.MarshalText()
		bin, err2 := a.MarshalBinary()
		fmt.Println(string(t), err, bin, err2)
		ap, _ := a.AppendText([]byte("ip="))
		ab, _ := a.AppendBinary([]byte{9})
		fmt.Println(string(ap), string(a.AppendTo([]byte("<"))), ab)
		var a2 netip.Addr
		err = a2.UnmarshalText(t)
		fmt.Println(a2.String(), err)
		var a3 netip.Addr
		err = a3.UnmarshalBinary(bin)
		fmt.Println(a3.String(), err, a3.Compare(a))
	}
	var z netip.Addr
	t, err := z.MarshalText()
	bin, _ := z.MarshalBinary()
	fmt.Println(len(t), err, len(bin), string(z.AppendTo([]byte("x"))))
	var a netip.Addr
	fmt.Println(a.UnmarshalText([]byte("1.2.3")), a.UnmarshalText([]byte("")), a.IsValid())
	fmt.Println(a.UnmarshalBinary([]byte{1, 2, 3}), a.UnmarshalBinary([]byte{}), a.IsValid())
	// Output:
	// 1.2.3.4 <nil> [1 2 3 4] <nil>
	// ip=1.2.3.4 <1.2.3.4 [9 1 2 3 4]
	// 1.2.3.4 <nil>
	// 1.2.3.4 <nil> 0
	// 2001:db8::1 <nil> [32 1 13 184 0 0 0 0 0 0 0 0 0 0 0 1] <nil>
	// ip=2001:db8::1 <2001:db8::1 [9 32 1 13 184 0 0 0 0 0 0 0 0 0 0 0 1]
	// 2001:db8::1 <nil>
	// 2001:db8::1 <nil> 0
	// fe80::1%eth0 <nil> [254 128 0 0 0 0 0 0 0 0 0 0 0 0 0 1 101 116 104 48] <nil>
	// ip=fe80::1%eth0 <fe80::1%eth0 [9 254 128 0 0 0 0 0 0 0 0 0 0 0 0 0 1 101 116 104 48]
	// fe80::1%eth0 <nil>
	// fe80::1%eth0 <nil> 0
	// ::ffff:1.2.3.4 <nil> [0 0 0 0 0 0 0 0 0 0 255 255 1 2 3 4] <nil>
	// ip=::ffff:1.2.3.4 <::ffff:1.2.3.4 [9 0 0 0 0 0 0 0 0 0 0 255 255 1 2 3 4]
	// ::ffff:1.2.3.4 <nil>
	// ::ffff:1.2.3.4 <nil> 0
	// 0 <nil> 0 x
	// ParseAddr("1.2.3"): IPv4 address too short <nil> false
	// unexpected slice size <nil> false
}

func ExampleParseAddrPort() {
	for _, s := range []string{"1.2.3.4:80", "[::1]:443", "[fe80::1%eth0]:8080", "[::ffff:1.2.3.4]:1",
		"1.2.3.4", "1.2.3.4:", ":80", "[::1:80", "1.2.3.4:65536", "1.2.3.4:x", "[1.2.3.4]:80", "::1:80", "[::1]:0"} {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(ap.String(), ap.Addr().String(), ap.Port(), ap.IsValid())
	}
	ap := netip.AddrPortFrom(netip.MustParseAddr("10.0.0.1"), 53)
	fmt.Println(ap.String(), netip.AddrPort{}.String(), netip.AddrPort{}.IsValid())
	a := netip.MustParseAddrPort("1.2.3.4:80")
	b := netip.MustParseAddrPort("1.2.3.4:81")
	c := netip.MustParseAddrPort("[::1]:1")
	fmt.Println(a.Compare(b), b.Compare(a), a.Compare(a), a.Compare(c), c.Compare(a))
	for _, x := range []netip.AddrPort{a, c, netip.MustParseAddrPort("[fe80::1%en0]:9")} {
		t, err := x.MarshalText()
		bin, err2 := x.MarshalBinary()
		at, _ := x.AppendText([]byte("ap="))
		ab, _ := x.AppendBinary([]byte{7})
		fmt.Println(string(t), err, bin, err2, string(at), ab, string(x.AppendTo([]byte("+"))))
		var y netip.AddrPort
		fmt.Println(y.UnmarshalText(t), y.String())
		var z netip.AddrPort
		fmt.Println(z.UnmarshalBinary(bin), z.String())
	}
	var y netip.AddrPort
	fmt.Println(y.UnmarshalText([]byte("nope")), y.UnmarshalText([]byte{}), y.UnmarshalBinary([]byte{1}))
	t, _ := netip.AddrPort{}.MarshalText()
	fmt.Println(len(t))
	// Output:
	// 1.2.3.4:80 1.2.3.4 80 true
	// [::1]:443 ::1 443 true
	// [fe80::1%eth0]:8080 fe80::1%eth0 8080 true
	// [::ffff:1.2.3.4]:1 ::ffff:1.2.3.4 1 true
	// error: not an ip:port
	// error: no port
	// error: no IP
	// error: missing ]
	// error: invalid port "65536" parsing "1.2.3.4:65536"
	// error: invalid port "x" parsing "1.2.3.4:x"
	// error: invalid ip:port "[1.2.3.4]:80", square brackets can only be used with IPv6 addresses
	// error: invalid ip:port "::1:80", IPv6 addresses must be surrounded by square brackets
	// [::1]:0 ::1 0 true
	// 10.0.0.1:53 invalid AddrPort false
	// -1 1 0 -1 1
	// 1.2.3.4:80 <nil> [1 2 3 4 80 0] <nil> ap=1.2.3.4:80 [7 1 2 3 4 80 0] +1.2.3.4:80
	// <nil> 1.2.3.4:80
	// <nil> 1.2.3.4:80
	// [::1]:1 <nil> [0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 1 1 0] <nil> ap=[::1]:1 [7 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 1 1 0] +[::1]:1
	// <nil> [::1]:1
	// <nil> [::1]:1
	// [fe80::1%en0]:9 <nil> [254 128 0 0 0 0 0 0 0 0 0 0 0 0 0 1 101 110 48 9 0] <nil> ap=[fe80::1%en0]:9 [7 254 128 0 0 0 0 0 0 0 0 0 0 0 0 0 1 101 110 48 9 0] +[fe80::1%en0]:9
	// <nil> [fe80::1%en0]:9
	// <nil> [fe80::1%en0]:9
	// not an ip:port <nil> unexpected slice size
	// 0
}

func ExampleParsePrefix() {
	for _, s := range []string{"192.168.1.0/24", "192.168.1.77/24", "10.0.0.0/8", "0.0.0.0/0", "1.2.3.4/32",
		"2001:db8::/32", "2001:db8::1/128", "::/0", "::ffff:1.2.3.0/120", "1.2.3.4", "1.2.3.4/33",
		"1.2.3.4/-1", "1.2.3.4/08", "1.2.3.4/x", "fe80::1%eth0/64", "::/129", "bad/8", "1.2.3.4/"} {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(p.String(), p.Addr().String(), p.Bits(), p.IsValid(), p.IsSingleIP(), p.Masked().String())
	}
	fmt.Println(netip.Prefix{}.String(), netip.Prefix{}.IsValid(), netip.Prefix{}.Bits())
	fmt.Println(netip.PrefixFrom(netip.MustParseAddr("1.2.3.4"), 40).Bits(), netip.PrefixFrom(netip.MustParseAddr("fe80::1%x"), 10).String())
	// Output:
	// 192.168.1.0/24 192.168.1.0 24 true false 192.168.1.0/24
	// 192.168.1.77/24 192.168.1.77 24 true false 192.168.1.0/24
	// 10.0.0.0/8 10.0.0.0 8 true false 10.0.0.0/8
	// 0.0.0.0/0 0.0.0.0 0 true false 0.0.0.0/0
	// 1.2.3.4/32 1.2.3.4 32 true true 1.2.3.4/32
	// 2001:db8::/32 2001:db8:: 32 true false 2001:db8::/32
	// 2001:db8::1/128 2001:db8::1 128 true true 2001:db8::1/128
	// ::/0 :: 0 true false ::/0
	// ::ffff:1.2.3.0/120 ::ffff:1.2.3.0 120 true false ::ffff:1.2.3.0/120
	// error: netip.ParsePrefix("1.2.3.4"): no '/'
	// error: netip.ParsePrefix("1.2.3.4/33"): prefix length out of range
	// error: netip.ParsePrefix("1.2.3.4/-1"): bad bits after slash: "-1"
	// error: netip.ParsePrefix("1.2.3.4/08"): bad bits after slash: "08"
	// error: netip.ParsePrefix("1.2.3.4/x"): bad bits after slash: "x"
	// error: netip.ParsePrefix("fe80::1%eth0/64"): IPv6 zones cannot be present in a prefix
	// error: netip.ParsePrefix("::/129"): prefix length out of range
	// error: netip.ParsePrefix("bad/8"): ParseAddr("bad"): unable to parse IP
	// error: netip.ParsePrefix("1.2.3.4/"): bad bits after slash: ""
	// invalid Prefix false -1
	// -1 fe80::1/10
}

func ExamplePrefix_Contains() {
	p := netip.MustParsePrefix("10.1.0.0/16")
	q := netip.MustParsePrefix("2001:db8::/32")
	for _, s := range []string{"10.1.2.3", "10.2.0.1", "10.1.255.255", "::ffff:10.1.2.3", "2001:db8::1", "2001:db9::1", "2001:db8::1%eth0"} {
		a := netip.MustParseAddr(s)
		fmt.Println(s, p.Contains(a), q.Contains(a))
	}
	fmt.Println(netip.MustParsePrefix("0.0.0.0/0").Contains(netip.MustParseAddr("1.2.3.4")), p.Contains(netip.Addr{}))
	pairs := []string{"10.0.0.0/8", "10.1.0.0/16", "10.2.0.0/16", "0.0.0.0/0", "::/0", "2001:db8::/32", "2001:db8:1::/48", "10.1.2.3/32"}
	for _, x := range pairs {
		for _, y := range pairs {
			a := netip.MustParsePrefix(x)
			b := netip.MustParsePrefix(y)
			if a.Overlaps(b) {
				fmt.Print(" 1")
			} else {
				fmt.Print(" 0")
			}
			fmt.Print(a.Compare(b) + 1)
		}
		fmt.Println()
	}
	fmt.Println(netip.Prefix{}.Overlaps(p))
	// Output:
	// 10.1.2.3 true false
	// 10.2.0.1 false false
	// 10.1.255.255 true false
	// ::ffff:10.1.2.3 false false
	// 2001:db8::1 false true
	// 2001:db9::1 false false
	// 2001:db8::1%eth0 false false
	// true false
	//  11 10 10 12 00 00 00 10
	//  12 11 00 12 00 00 00 10
	//  12 02 11 12 00 00 00 02
	//  10 10 10 11 00 00 00 10
	//  02 02 02 02 11 10 10 02
	//  02 02 02 02 12 11 10 02
	//  02 02 02 02 12 12 11 02
	//  12 12 00 12 00 00 00 11
	// false
}

func ExamplePrefix_MarshalText() {
	for _, s := range []string{"1.2.3.0/24", "2001:db8::/48", "::ffff:1.2.3.4/128"} {
		p := netip.MustParsePrefix(s)
		t, err := p.MarshalText()
		bin, err2 := p.MarshalBinary()
		at, _ := p.AppendText([]byte("p="))
		ab, _ := p.AppendBinary([]byte{1})
		fmt.Println(string(t), err, bin, err2, string(at), ab, string(p.AppendTo([]byte("-"))))
		var q netip.Prefix
		fmt.Println(q.UnmarshalText(t), q.String())
		var r netip.Prefix
		fmt.Println(r.UnmarshalBinary(bin), r.String())
	}
	var q netip.Prefix
	fmt.Println(q.UnmarshalText([]byte("1.2.3.4")), q.UnmarshalText([]byte{}), q.UnmarshalBinary([]byte{}))
	t, _ := netip.Prefix{}.MarshalText()
	inv := netip.PrefixFrom(netip.MustParseAddr("1.2.3.4"), 99)
	fmt.Println(len(t), string(netip.Prefix{}.AppendTo([]byte("z"))), string(inv.AppendTo([]byte{})), inv.String())
	// Output:
	// 1.2.3.0/24 <nil> [1 2 3 0 24] <nil> p=1.2.3.0/24 [1 1 2 3 0 24] -1.2.3.0/24
	// <nil> 1.2.3.0/24
	// <nil> 1.2.3.0/24
	// 2001:db8::/48 <nil> [32 1 13 184 0 0 0 0 0 0 0 0 0 0 0 0 48] <nil> p=2001:db8::/48 [1 32 1 13 184 0 0 0 0 0 0 0 0 0 0 0 0 48] -2001:db8::/48
	// <nil> 2001:db8::/48
	// <nil> 2001:db8::/48
	// ::ffff:1.2.3.4/128 <nil> [0 0 0 0 0 0 0 0 0 0 255 255 1 2 3 4 128] <nil> p=::ffff:1.2.3.4/128 [1 0 0 0 0 0 0 0 0 0 0 255 255 1 2 3 4 128] -::ffff:1.2.3.4/128
	// <nil> ::ffff:1.2.3.4/128
	// <nil> ::ffff:1.2.3.4/128
	// netip.ParsePrefix("1.2.3.4"): no '/' <nil> unexpected slice size
	// 0 z invalid Prefix invalid Prefix
}

var sink int

func BenchmarkParseAddr(b *testing.B) {
	for i := 0; i < b.N; i++ {
		a, _ := netip.ParseAddr("2001:db8::ff00:42:8329")
		c, _ := netip.ParseAddr("192.168.1.77")
		sink += len(a.String()) + len(c.String())
	}
}

func BenchmarkPrefixContains(b *testing.B) {
	p := netip.MustParsePrefix("10.1.0.0/16")
	a := netip.MustParseAddr("10.1.2.3")
	for i := 0; i < b.N; i++ {
		if p.Contains(a.Next()) {
			sink++
		}
	}
}
