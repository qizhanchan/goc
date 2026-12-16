package net_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

var _ = context.Background
var _ = errors.New
var _ = io.EOF
var _ = netip.Addr{}
var _ = os.Remove
var _ = sort.Strings
var _ = strings.Contains
var _ = syscall.EINVAL
var _ = time.Second
var _ = testing.Short

func isOpErr(err error, target error) bool {
	var oe *net.OpError
	return errors.As(err, &oe) && oe.Err == target
}

func b2s(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func ExampleParseIP() {
	for _, s := range []string{"192.0.2.1", "2001:db8::68", "::ffff:192.0.2.1", "::1", "fe80::1%lo0", "300.1.1.1", ""} {
		ip := net.ParseIP(s)
		fmt.Println(s, "->", ip.String(), len(ip), ip.To4() != nil, ip.To16() != nil)
	}
	fmt.Println(net.IP{1, 2, 3}.String(), net.IP{}.String(), net.IP{10, 0, 0, 1}.String(), len(net.IP{10, 0, 0, 1}.To16()))
	// Output:
	// 192.0.2.1 -> 192.0.2.1 16 true true
	// 2001:db8::68 -> 2001:db8::68 16 false true
	// ::ffff:192.0.2.1 -> 192.0.2.1 16 true true
	// ::1 -> ::1 16 false true
	// fe80::1%lo0 -> <nil> 0 false false
	// 300.1.1.1 -> <nil> 0 false false
	//  -> <nil> 0 false false
	// ?010203 <nil> 10.0.0.1 16
}

func ExampleIPv4() {
	ip := net.IPv4(8, 8, 8, 8)
	fmt.Println(ip.String(), len(ip), net.IPv4len, net.IPv6len)
	fmt.Println(net.IPv4bcast.String(), net.IPv4allsys.String(), net.IPv4allrouter.String(), net.IPv4zero.String())
	fmt.Println(net.IPv6zero.String(), net.IPv6unspecified.String(), net.IPv6loopback.String())
	fmt.Println(net.IPv6interfacelocalallnodes.String(), net.IPv6linklocalallnodes.String(), net.IPv6linklocalallrouters.String())
	// Output:
	// 8.8.8.8 16 4 16
	// 255.255.255.255 224.0.0.1 224.0.0.2 0.0.0.0
	// :: :: ::1
	// ff01::1 ff02::1 ff02::2
}

func ExampleIP_IsGlobalUnicast() {
	fmt.Println("addr glob loop priv mcast ifmc llmc llu unspec")
	for _, s := range []string{"0.0.0.0", "127.0.0.1", "10.1.2.3", "172.16.5.4", "192.168.0.1", "8.8.8.8", "224.0.0.1",
		"239.1.2.3", "169.254.1.1", "255.255.255.255", "::", "::1", "fc00::1", "fe80::1", "ff01::1", "ff02::2", "2001:db8::1"} {
		ip := net.ParseIP(s)
		fmt.Println(s, b2s(ip.IsGlobalUnicast()), b2s(ip.IsLoopback()), b2s(ip.IsPrivate()), b2s(ip.IsMulticast()),
			b2s(ip.IsInterfaceLocalMulticast()), b2s(ip.IsLinkLocalMulticast()), b2s(ip.IsLinkLocalUnicast()), b2s(ip.IsUnspecified()))
	}
	// Output:
	// addr glob loop priv mcast ifmc llmc llu unspec
	// 0.0.0.0 0 0 0 0 0 0 0 1
	// 127.0.0.1 0 1 0 0 0 0 0 0
	// 10.1.2.3 1 0 1 0 0 0 0 0
	// 172.16.5.4 1 0 1 0 0 0 0 0
	// 192.168.0.1 1 0 1 0 0 0 0 0
	// 8.8.8.8 1 0 0 0 0 0 0 0
	// 224.0.0.1 0 0 0 1 0 1 0 0
	// 239.1.2.3 0 0 0 1 0 0 0 0
	// 169.254.1.1 0 0 0 0 0 0 1 0
	// 255.255.255.255 0 0 0 0 0 0 0 0
	// :: 0 0 0 0 0 0 0 1
	// ::1 0 1 0 0 0 0 0 0
	// fc00::1 1 0 1 0 0 0 0 0
	// fe80::1 0 0 0 0 0 0 1 0
	// ff01::1 0 0 0 1 1 0 0 0
	// ff02::2 0 0 0 1 0 1 0 0
	// 2001:db8::1 1 0 0 0 0 0 0 0
}

func ExampleIP_Mask() {
	ip := net.ParseIP("192.0.2.77")
	m := net.CIDRMask(24, 32)
	fmt.Println(ip.Mask(m).String(), m.String(), len(m))
	ones, bits := m.Size()
	fmt.Println(ones, bits)
	fmt.Println(net.IPv4Mask(255, 255, 0, 0).String(), net.IPv4(10, 1, 2, 3).Mask(net.IPv4Mask(255, 255, 0, 0)).String())
	fmt.Println(net.ParseIP("10.1.2.3").DefaultMask().String(), net.ParseIP("172.16.0.1").DefaultMask().String(),
		net.ParseIP("192.168.1.1").DefaultMask().String(), net.ParseIP("2001:db8::1").DefaultMask().String())
	fmt.Println(net.CIDRMask(33, 32).String(), net.CIDRMask(64, 128).String())
	o2, b2 := net.IPv4Mask(255, 0, 255, 0).Size()
	fmt.Println(o2, b2)
	ip6 := net.ParseIP("2001:db8:1234:5678::9")
	fmt.Println(ip6.Mask(net.CIDRMask(32, 128)).String(), ip6.Mask(net.CIDRMask(8, 32)).String())
	fmt.Println(net.IPv4(1, 2, 3, 4).Equal(net.ParseIP("1.2.3.4")), net.IPv4(1, 2, 3, 4).Equal(net.ParseIP("1.2.3.4").To4()),
		net.ParseIP("::1").Equal(net.IPv6loopback), net.ParseIP("::1").Equal(net.IPv4(0, 0, 0, 1)))
	// Output:
	// 192.0.2.0 ffffff00 4
	// 24 32
	// ffff0000 10.1.0.0
	// ff000000 ffff0000 ffffff00 <nil>
	// <nil> ffffffffffffffff0000000000000000
	// 0 0
	// 2001:db8:: <nil>
	// true true true false
}

func ExampleParseCIDR() {
	for _, s := range []string{"192.0.2.1/24", "2001:db8:a0b:12f0::1/32", "10.0.0.0/33", "1.2.3.4", "fe80::1%lo0/64"} {
		ip, ipnet, err := net.ParseCIDR(s)
		if err != nil {
			fmt.Println(s, "error:", err)
			continue
		}
		ones, bits := ipnet.Mask.Size()
		fmt.Println(s, ip.String(), ipnet.String(), ipnet.Network(), ipnet.IP.String(), ipnet.Mask.String(), ones, bits)
		fmt.Println("  contains", ipnet.Contains(net.ParseIP("192.0.2.200")), ipnet.Contains(net.ParseIP("2001:db8::5")), ipnet.Contains(net.ParseIP("8.8.8.8")))
	}
	n := &net.IPNet{IP: net.ParseIP("198.51.100.0"), Mask: net.IPv4Mask(192, 0, 255, 0)}
	fmt.Println(n.String())
	n2 := &net.IPNet{IP: net.ParseIP("10.0.0.0"), Mask: net.CIDRMask(8, 128)}
	fmt.Println(n2.String())
	// Output:
	// 192.0.2.1/24 192.0.2.1 192.0.2.0/24 ip+net 192.0.2.0 ffffff00 24 32
	//   contains true false false
	// 2001:db8:a0b:12f0::1/32 2001:db8:a0b:12f0::1 2001:db8::/32 ip+net 2001:db8:: ffffffff000000000000000000000000 32 128
	//   contains false true false
	// 10.0.0.0/33 error: invalid CIDR address: 10.0.0.0/33
	// 1.2.3.4 error: invalid CIDR address: 1.2.3.4
	// fe80::1%lo0/64 error: invalid CIDR address: fe80::1%lo0/64
	// 198.51.100.0/c000ff00
	// 10.0.0.0/0
}

func ExampleIP_MarshalText() {
	b, err := net.ParseIP("2001:db8::1").MarshalText()
	fmt.Printf("%q %v\n", b, err)
	b, err = net.IP{}.MarshalText()
	fmt.Printf("%q %v\n", b, err)
	b, err = net.IP{1, 2, 3}.MarshalText()
	fmt.Printf("%q %v\n", b, err)
	var ip net.IP
	err = ip.UnmarshalText([]byte("10.0.0.1"))
	fmt.Println(ip.String(), err)
	err = ip.UnmarshalText([]byte("bad"))
	fmt.Println(ip.String(), err)
	err = ip.UnmarshalText([]byte(""))
	fmt.Println(ip.String(), err)
	ab, err := net.IPv4(1, 2, 3, 4).AppendText([]byte("ip="))
	fmt.Printf("%q %v\n", ab, err)
	// Output:
	// "2001:db8::1" <nil>
	// "" <nil>
	// "" address 010203: invalid IP address
	// 10.0.0.1 <nil>
	// 10.0.0.1 invalid IP address: bad
	// <nil> <nil>
	// "ip=1.2.3.4" <nil>
}

func ExampleParseMAC() {
	for _, s := range []string{"00:00:5e:00:53:01", "02:00:5e:10:00:00:00:01", "00-00-5E-00-53-01",
		"0000.5e00.5301", "0200.5e10.0000.0001", "00005e005301",
		"00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01", "00:00:5e:00:53", "0g:00:5e:00:53:01", "01.02.03.04.05.06"} {
		hw, err := net.ParseMAC(s)
		fmt.Println(s, "->", hw.String(), len(hw), err)
	}
	fmt.Println(net.HardwareAddr{0xde, 0xad, 0xbe, 0xef, 0, 1}.String())
	// Output:
	// 00:00:5e:00:53:01 -> 00:00:5e:00:53:01 6 <nil>
	// 02:00:5e:10:00:00:00:01 -> 02:00:5e:10:00:00:00:01 8 <nil>
	// 00-00-5E-00-53-01 -> 00:00:5e:00:53:01 6 <nil>
	// 0000.5e00.5301 -> 00:00:5e:00:53:01 6 <nil>
	// 0200.5e10.0000.0001 -> 02:00:5e:10:00:00:00:01 8 <nil>
	// 00005e005301 -> 00:00:5e:00:53:01 6 <nil>
	// 00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01 -> 00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01 20 <nil>
	// 00:00:5e:00:53 ->  0 address 00:00:5e:00:53: invalid MAC address
	// 0g:00:5e:00:53:01 ->  0 address 0g:00:5e:00:53:01: invalid MAC address
	// 01.02.03.04.05.06 ->  0 address 01.02.03.04.05.06: invalid MAC address
	// de:ad:be:ef:00:01
}

func ExampleSplitHostPort() {
	for _, s := range []string{"golang.org:http", "127.0.0.1:80", "[::1]:443", "[fe80::1%lo0]:53", ":0", "host", "[::1]",
		"a:b:c", "[::1]:80:90", "[::1]x:80", "x[y]:1", "[x]]:1", "[x:1"} {
		h, p, err := net.SplitHostPort(s)
		fmt.Printf("%q -> %q %q %v\n", s, h, p, err)
	}
	fmt.Println(net.JoinHostPort("127.0.0.1", "80"), net.JoinHostPort("::1", "443"), net.JoinHostPort("", "0"))
	// Output:
	// "golang.org:http" -> "golang.org" "http" <nil>
	// "127.0.0.1:80" -> "127.0.0.1" "80" <nil>
	// "[::1]:443" -> "::1" "443" <nil>
	// "[fe80::1%lo0]:53" -> "fe80::1%lo0" "53" <nil>
	// ":0" -> "" "0" <nil>
	// "host" -> "" "" address host: missing port in address
	// "[::1]" -> "" "" address [::1]: missing port in address
	// "a:b:c" -> "" "" address a:b:c: too many colons in address
	// "[::1]:80:90" -> "" "" address [::1]:80:90: too many colons in address
	// "[::1]x:80" -> "" "" address [::1]x:80: missing port in address
	// "x[y]:1" -> "" "" address x[y]:1: unexpected '[' in address
	// "[x]]:1" -> "" "" address [x]]:1: missing port in address
	// "[x:1" -> "" "" address [x:1: missing ']' in address
	// 127.0.0.1:80 [::1]:443 :0
}

func ExampleTCPAddr() {
	a := net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 80}
	fmt.Println(a.Network(), a.String(), a.AddrPort().String())
	z := net.TCPAddr{IP: net.ParseIP("fe80::1"), Port: 443, Zone: "eth0"}
	fmt.Println(z.String(), z.AddrPort().String())
	u := net.UDPAddr{IP: net.IPv4(127, 0, 0, 1).To4(), Port: 53}
	fmt.Println(u.Network(), u.String(), u.AddrPort().String())
	ip := net.IPAddr{IP: net.ParseIP("::1"), Zone: "lo0"}
	fmt.Println(ip.Network(), ip.String(), ip.IP.String(), ip.Zone)
	ux := net.UnixAddr{Name: "/tmp/s", Net: "unixgram"}
	fmt.Println(ux.Network(), ux.String(), ux.Name, ux.Net)
	ap := netip.MustParseAddrPort("10.0.0.1:8080")
	ta := net.TCPAddrFromAddrPort(ap)
	ua := net.UDPAddrFromAddrPort(netip.MustParseAddrPort("[2001:db8::1%en0]:53"))
	fmt.Println(ta.String(), ta.IP.String(), ta.Port, ua.String(), ua.Zone)
	e := net.TCPAddr{Port: 9}
	fmt.Println(e.String(), (&net.UDPAddr{}).String(), (&net.IPAddr{}).String())
	// Output:
	// tcp 192.0.2.1:80 [::ffff:192.0.2.1]:80
	// [fe80::1%eth0]:443 [fe80::1%eth0]:443
	// udp 127.0.0.1:53 127.0.0.1:53
	// ip ::1%lo0 ::1 lo0
	// unixgram /tmp/s /tmp/s unixgram
	// 10.0.0.1:8080 10.0.0.1 8080 [2001:db8::1%en0]:53 en0
	// :9 :0
}

func ExampleResolveTCPAddr() {
	t, err := net.ResolveTCPAddr("tcp", "127.0.0.1:http")
	fmt.Println(t.String(), err)
	t, err = net.ResolveTCPAddr("tcp6", "[::1]:22")
	fmt.Println(t.String(), err)
	t, err = net.ResolveTCPAddr("tcp", ":0")
	fmt.Println(t.String(), err)
	_, err = net.ResolveTCPAddr("udp", "127.0.0.1:1")
	fmt.Println(err)
	_, err = net.ResolveTCPAddr("tcp", "127.0.0.1")
	fmt.Println(err)
	_, err = net.ResolveTCPAddr("tcp", "127.0.0.1:nosuchport")
	fmt.Println(err)
	_, err = net.ResolveTCPAddr("tcp4", "[::1]:80")
	fmt.Println(err)
	u, err := net.ResolveUDPAddr("udp", "localhost:domain")
	fmt.Println(u.String(), err)
	u, err = net.ResolveUDPAddr("udp4", "127.0.0.1:65535")
	fmt.Println(u.String(), err)
	_, err = net.ResolveUDPAddr("udp", "127.0.0.1:65536")
	fmt.Println(err)
	i, err := net.ResolveIPAddr("ip", "127.0.0.1")
	fmt.Println(i.String(), err)
	i, err = net.ResolveIPAddr("ip6", "localhost")
	fmt.Println(i.String(), err)
	i, err = net.ResolveIPAddr("ip4:icmp", "127.0.0.1")
	fmt.Println(i.String(), err)
	_, err = net.ResolveIPAddr("ip4:nosuchproto", "127.0.0.1")
	fmt.Println(err)
	x, err := net.ResolveUnixAddr("unix", "/tmp/x.sock")
	fmt.Println(x.String(), x.Network(), err)
	_, err = net.ResolveUnixAddr("tcp", "/tmp/x.sock")
	fmt.Println(err)
	// Output:
	// 127.0.0.1:80 <nil>
	// [::1]:22 <nil>
	// :0 <nil>
	// unknown network udp
	// address 127.0.0.1: missing port in address
	// lookup tcp/nosuchport: unknown port
	// address ::1: no suitable address found
	// 127.0.0.1:53 <nil>
	// 127.0.0.1:65535 <nil>
	// address 65536: invalid port
	// 127.0.0.1 <nil>
	// ::1 <nil>
	// 127.0.0.1 <nil>
	// address nosuchproto: unknown IP protocol specified
	// /tmp/x.sock unix <nil>
	// unknown network tcp
}

func showNetErr(e net.Error) {
	fmt.Println(e.Error(), e.Timeout(), e.Temporary())
}

func ExampleOpError() {
	ae := net.AddrError{Err: "missing port in address", Addr: "h"}
	showNetErr(&ae)
	fmt.Println(ae.Err, ae.Addr, (&net.AddrError{Err: "no addr"}).Error())
	pe := net.ParseError{Type: "IP address", Text: "x"}
	showNetErr(&pe)
	fmt.Println(pe.Type, pe.Text)
	une := net.UnknownNetworkError("foo")
	showNetErr(une)
	iae := net.InvalidAddrError("bad addr")
	showNetErr(iae)
	de := net.DNSError{Err: "no such host", Name: "x.example", Server: "8.8.8.8:53", IsTimeout: true, IsNotFound: true}
	showNetErr(&de)
	fmt.Println(de.Unwrap() == nil, de.UnwrapErr == nil, de.IsNotFound, de.IsTemporary, de.IsTimeout, de.Name, de.Server, de.Err)
	de2 := net.DNSError{Err: "server misbehaving", Name: "y", IsTemporary: true, UnwrapErr: context.Canceled}
	showNetErr(&de2)
	fmt.Println(de2.Unwrap() == context.Canceled)
	dce := net.DNSConfigError{Err: errors.New("bad conf")}
	showNetErr(&dce)
	fmt.Println(dce.Unwrap(), dce.Err)
	oe := net.OpError{Op: "dial", Net: "tcp", Source: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1000},
		Addr: &net.TCPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 80}, Err: errors.New("boom")}
	showNetErr(&oe)
	fmt.Println(oe.Unwrap(), oe.Op, oe.Net, oe.Source.String(), oe.Addr.String(), oe.Err)
	oe2 := net.OpError{Op: "read", Net: "udp", Addr: &net.UDPAddr{IP: net.IPv4(1, 2, 3, 4), Port: 5}, Err: &de}
	showNetErr(&oe2)
	oe3 := net.OpError{Op: "close", Err: net.ErrClosed}
	showNetErr(&oe3)
	fmt.Println(oe3.Unwrap() == net.ErrClosed)
	fmt.Println(net.ErrClosed, "|", net.ErrWriteToConnected)
	// Output:
	// address h: missing port in address false false
	// missing port in address h no addr
	// invalid IP address: x false false
	// IP address x
	// unknown network foo false false
	// bad addr false false
	// lookup x.example on 8.8.8.8:53: no such host true true
	// true true true false true x.example 8.8.8.8:53 no such host
	// lookup y: server misbehaving false true
	// true
	// error reading DNS config: bad conf false false
	// bad conf bad conf
	// dial tcp 127.0.0.1:1000->10.0.0.1:80: boom false false
	// boom dial tcp 127.0.0.1:1000 10.0.0.1:80 boom
	// read udp 1.2.3.4:5: lookup x.example on 8.8.8.8:53: no such host true true
	// close: use of closed network connection false false
	// true
	// use of closed network connection | use of WriteTo with pre-connected connection
}

func ExampleDial_errors() {
	_, err := net.Dial("tcp", "127.0.0.1:1")
	fmt.Println(err)
	var oe *net.OpError
	if errors.As(err, &oe) {
		fmt.Println(oe.Op, oe.Net, oe.Source == nil, oe.Addr.String(), oe.Timeout())
	}
	_, err = net.DialTimeout("tcp", "127.0.0.1:1", time.Second)
	fmt.Println(err)
	_, err = net.Dial("tcpx", "127.0.0.1:1")
	fmt.Println(err)
	_, err = net.Dial("tcp", "127.0.0.1")
	fmt.Println(err)
	_, err = net.Dial("tcp", "")
	fmt.Println(err)
	_, err = net.Listen("tcp", "127.0.0.1:99999")
	fmt.Println(err)
	_, err = net.Listen("udp", "127.0.0.1:0")
	fmt.Println(err)
	_, err = net.ListenPacket("tcp", "127.0.0.1:0")
	fmt.Println(err)
	_, err = net.Dial("unix", "/nonexistent/sock")
	fmt.Println(err)
	_, err = net.DialTCP("udp", nil, &net.TCPAddr{})
	fmt.Println(err)
	_, err = net.DialTCP("tcp", nil, nil)
	fmt.Println(err)
	_, err = net.ListenMulticastUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(10, 0, 0, 1)})
	// The errno's text is the OS's ("can't assign requested address" on
	// darwin, "cannot assign ..." on Linux): not printed.
	msg := err.Error()
	fmt.Println(msg[:strings.LastIndex(msg, ": ")])
	// Raw IP sockets need privileges.
	ic, err := net.ListenIP("ip4:icmp", &net.IPAddr{IP: net.IPv4(127, 0, 0, 1)})
	fmt.Println(err)
	if err == nil {
		buf := make([]byte, 64)
		ic.SetDeadline(time.Now().Add(time.Millisecond))
		ic.SetReadDeadline(time.Now().Add(time.Millisecond))
		ic.SetWriteDeadline(time.Now().Add(time.Millisecond))
		ic.SetReadBuffer(4096)
		ic.SetWriteBuffer(4096)
		ic.WriteToIP([]byte{8, 0, 0, 0}, &net.IPAddr{IP: net.IPv4(127, 0, 0, 1)})
		ic.WriteTo([]byte{8, 0, 0, 0}, &net.IPAddr{IP: net.IPv4(127, 0, 0, 1)})
		ic.WriteMsgIP([]byte{8, 0, 0, 0}, nil, &net.IPAddr{IP: net.IPv4(127, 0, 0, 1)})
		ic.ReadFromIP(buf)
		ic.ReadFrom(buf)
		ic.ReadMsgIP(buf, nil)
		ic.Read(buf)
		ic.Write(buf)
		ic.LocalAddr()
		ic.RemoteAddr()
		if f, err := ic.File(); err == nil {
			f.Close()
		}
		ic.SyscallConn()
		ic.Close()
	}
	_, err = net.DialIP("ip4:icmp", nil, &net.IPAddr{IP: net.IPv4(127, 0, 0, 1)})
	fmt.Println(err != nil || err == nil)
	// Output:
	// dial tcp 127.0.0.1:1: connect: connection refused
	// dial tcp true 127.0.0.1:1 false
	// dial tcp 127.0.0.1:1: connect: connection refused
	// dial tcpx: unknown network tcpx
	// dial tcp: address 127.0.0.1: missing port in address
	// dial tcp: missing address
	// listen tcp: address 99999: invalid port
	// listen udp 127.0.0.1:0: address 127.0.0.1:0: unexpected address type
	// listen tcp 127.0.0.1:0: address 127.0.0.1:0: unexpected address type
	// dial unix /nonexistent/sock: connect: no such file or directory
	// dial udp :0: unknown network udp
	// dial tcp: missing address
	// listen udp4 10.0.0.1:0: bind
	// listen ip4:icmp 127.0.0.1: socket: operation not permitted
	// true
}

func sortedStrings(xs []string) []string {
	sort.Strings(xs)
	return xs
}

func ExampleLookupHost() {
	hosts, err := net.LookupHost("localhost")
	fmt.Println(sortedStrings(hosts), err)
	ips, err := net.LookupIP("localhost")
	var ss []string
	for _, ip := range ips {
		ss = append(ss, ip.String())
	}
	fmt.Println(sortedStrings(ss), err)
	hosts, err = net.LookupHost("192.0.2.1")
	fmt.Println(hosts, err)
	_, err = net.LookupHost("")
	fmt.Println(err)
	_, err = net.LookupHost("bad..name")
	fmt.Println(err)
	cname, err := net.LookupCNAME("localhost")
	// The resolver's: "localhost." from darwin's, "localhost" from Go's own.
	fmt.Println(strings.TrimSuffix(cname, "."), err)
	names, err := net.LookupAddr("127.0.0.1")
	fmt.Println(names, err)
	_, err = net.LookupAddr("not-an-ip")
	// The text is the resolver's ("invalid address", "unrecognized address").
	fmt.Println(err != nil)
	mx, err := net.LookupMX("bad..name")
	fmt.Println(len(mx), err)
	ns, err := net.LookupNS("bad..name")
	fmt.Println(len(ns), err)
	txt, err := net.LookupTXT("bad..name")
	fmt.Println(len(txt), err)
	cn, srv, err := net.LookupSRV("xmpp", "tcp", "bad..name")
	fmt.Println(cn, len(srv), err)
	var de *net.DNSError
	if errors.As(err, &de) {
		fmt.Println(de.IsNotFound, de.Timeout(), de.Temporary())
	}
	var m net.MX = net.MX{Host: "mx.example.", Pref: 10}
	var n net.NS = net.NS{Host: "ns.example."}
	var s net.SRV = net.SRV{Target: "x.example.", Port: 5222, Priority: 1, Weight: 2}
	fmt.Println(m.Host, m.Pref, n.Host, s.Target, s.Port, s.Priority, s.Weight)
	// Output:
	// [127.0.0.1 ::1] <nil>
	// [127.0.0.1 ::1] <nil>
	// [192.0.2.1] <nil>
	// lookup : no such host
	// lookup bad..name: no such host
	// localhost <nil>
	// [localhost] <nil>
	// true
	// 0 lookup bad..name: no such host
	// 0 lookup bad..name: no such host
	// 0 lookup bad..name: no such host
	//  0 lookup _xmpp._tcp.bad..name: no such host
	// true false false
	// mx.example. 10 ns.example. x.example. 5222 1 2
}

func ExampleLookupPort() {
	// Only services every /etc/services has (darwin's lists http for udp too).
	for _, c := range [][2]string{{"tcp", "http"}, {"tcp", "HTTPS"}, {"udp", "domain"}, {"tcp4", "ssh"}, {"", "smtp"},
		{"tcp", "80"}, {"tcp", "nosuchsvc"}, {"sctp", "http"}, {"tcp", "70000"}, {"tcp", "-1"}} {
		p, err := net.LookupPort(c[0], c[1])
		fmt.Println(c[0], c[1], p, err)
	}
	// Output:
	// tcp http 80 <nil>
	// tcp HTTPS 443 <nil>
	// udp domain 53 <nil>
	// tcp4 ssh 22 <nil>
	//  smtp 25 <nil>
	// tcp 80 80 <nil>
	// tcp nosuchsvc 0 lookup tcp/nosuchsvc: unknown port
	// sctp http 0 address sctp: unknown network
	// tcp 70000 0 address 70000: invalid port
	// tcp -1 0 address -1: invalid port
}

func ExampleResolver() {
	r := &net.Resolver{PreferGo: true, StrictErrors: false}
	fmt.Println(r.PreferGo, r.StrictErrors, r.Dial == nil, net.DefaultResolver.PreferGo)
	ctx := context.Background()
	ia, err := r.LookupIPAddr(ctx, "127.0.0.1")
	fmt.Println(len(ia), ia[0].String(), err)
	na, err := r.LookupNetIP(ctx, "ip4", "localhost")
	fmt.Println(na, err)
	ips, err := r.LookupIP(ctx, "ip6", "localhost")
	fmt.Println(len(ips), ips[0].String(), err)
	_, err = r.LookupIP(ctx, "tcp", "localhost")
	fmt.Println(err)
	h, err := r.LookupHost(ctx, "::1")
	fmt.Println(h, err)
	p, err := r.LookupPort(ctx, "udp", "domain")
	fmt.Println(p, err)
	a, err := r.LookupAddr(ctx, "127.0.0.1")
	fmt.Println(a, err)
	c, err := r.LookupCNAME(ctx, "localhost")
	fmt.Println(c, err)
	_, err = r.LookupMX(ctx, "-bad")
	fmt.Println(err)
	_, err = r.LookupNS(ctx, "bad-")
	fmt.Println(err)
	_, err = r.LookupTXT(ctx, "a..b")
	fmt.Println(err)
	_, _, err = r.LookupSRV(ctx, "", "", "a..b")
	fmt.Println(err)
	// Output:
	// true false true false
	// 1 127.0.0.1 <nil>
	// [::ffff:127.0.0.1] <nil>
	// 1 ::1 <nil>
	// unknown network tcp
	// [::1] <nil>
	// 53 <nil>
	// [localhost] <nil>
	// localhost <nil>
	// lookup -bad: no such host
	// lookup bad-: no such host
	// lookup a..b: no such host
	// lookup a..b: no such host
}

func ExampleListener() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	fmt.Println(err)
	host, _, _ := net.SplitHostPort(ln.Addr().String())
	fmt.Println(host)
	done := make(chan bool)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		buf := make([]byte, 64)
		n, _ := c.Read(buf)
		c.Write([]byte(strings.ToUpper(string(buf[:n]))))
		c.Close()
		done <- true
	}()
	c, err := net.Dial("tcp", ln.Addr().String())
	fmt.Println(err, c.LocalAddr().Network(), c.RemoteAddr().String() == ln.Addr().String())
	c.Write([]byte("hello, net"))
	b, err := io.ReadAll(c)
	fmt.Println(string(b), err)
	<-done
	fmt.Println(c.Close())
	_, err = c.Read(make([]byte, 1))
	fmt.Println(isOpErr(err, net.ErrClosed))
	_, err = c.Write([]byte("x"))
	fmt.Println(isOpErr(err, net.ErrClosed))
	fmt.Println(isOpErr(c.Close(), net.ErrClosed))
	fmt.Println(c.SetDeadline(time.Time{}) != nil, c.SetReadDeadline(time.Time{}) != nil, c.SetWriteDeadline(time.Time{}) != nil)
	fmt.Println(ln.Close())
	_, err = ln.Accept()
	fmt.Println(isOpErr(err, net.ErrClosed))
	// Output:
	// <nil>
	// 127.0.0.1
	// <nil> tcp true
	// HELLO, NET <nil>
	// <nil>
	// true
	// true
	// true
	// true true true
	// <nil>
	// true
}

func ExampleTCPConn() {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	fmt.Println(err, l.Addr().Network())
	raddr, err := net.ResolveTCPAddr("tcp", l.Addr().String())
	fmt.Println(err, raddr.IP.String())
	done := make(chan bool)
	go func() {
		s, err := l.AcceptTCP()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		var sb strings.Builder
		n, err := s.WriteTo(&sb)
		s.Write([]byte(fmt.Sprintf("got %d %q %v", n, sb.String(), err)))
		s.CloseWrite()
		s.CloseRead()
		s.Close()
		done <- true
	}()
	c, err := net.DialTCP("tcp", nil, raddr)
	fmt.Println(err, c.RemoteAddr().String() == l.Addr().String(), c.LocalAddr().Network())
	fmt.Println(c.SetNoDelay(true), c.SetKeepAlive(true), c.SetKeepAlivePeriod(30*time.Second), c.SetLinger(-1))
	fmt.Println(c.SetKeepAliveConfig(net.KeepAliveConfig{Enable: true, Idle: 20 * time.Second, Interval: 5 * time.Second, Count: 3}))
	fmt.Println(c.SetReadBuffer(1<<16), c.SetWriteBuffer(1<<16))
	fmt.Println(c.SetDeadline(time.Now().Add(5*time.Second)), c.SetReadDeadline(time.Now().Add(5*time.Second)), c.SetWriteDeadline(time.Time{}))
	mp, err := c.MultipathTCP()
	fmt.Println(mp, err)
	f, err := c.File()
	fmt.Println(err)
	fc, err := net.FileConn(f)
	fmt.Println(err, fc.LocalAddr().String() == c.LocalAddr().String())
	fc.Close()
	f.Close()
	rc, err := c.SyscallConn()
	ok := false
	rc.Control(func(fd uintptr) { ok = fd > 2 })
	fmt.Println(err, ok)
	n, err := c.ReadFrom(strings.NewReader("ping"))
	fmt.Println(n, err)
	fmt.Println(c.CloseWrite())
	buf := make([]byte, 128)
	m, err := io.ReadFull(c, buf[:21])
	fmt.Println(m, string(buf[:m]), err)
	<-done
	_, err = c.Read(buf)
	fmt.Println(err)
	c.Close()
	lf, err := l.File()
	fmt.Println(err)
	fl, err := net.FileListener(lf)
	fmt.Println(err, fl.Addr().String() == l.Addr().String())
	fl.Close()
	lf.Close()
	_, err = l.SyscallConn()
	fmt.Println(err, l.SetDeadline(time.Now().Add(10*time.Millisecond)))
	_, err = l.Accept()
	var ne net.Error
	fmt.Println(errors.As(err, &ne) && ne.Timeout())
	fmt.Println(l.Close())
	// Output:
	// <nil> tcp
	// <nil> 127.0.0.1
	// <nil> true tcp
	// <nil> <nil> <nil> <nil>
	// <nil>
	// <nil> <nil>
	// <nil> <nil> <nil>
	// false <nil>
	// <nil>
	// <nil> true
	// <nil> true
	// 4 <nil>
	// <nil>
	// 18 got 4 "ping" <nil> unexpected EOF
	// EOF
	// <nil>
	// <nil> true
	// <nil> <nil>
	// true
	// <nil>
}

func ExampleUDPConn() {
	a, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	fmt.Println(err, a.LocalAddr().Network())
	b, err := net.ListenPacket("udp", "127.0.0.1:0")
	fmt.Println(err, b.LocalAddr().Network())
	aaddr := a.LocalAddr().String()
	buf := make([]byte, 64)

	n, err := b.WriteTo([]byte("hi a"), a.LocalAddr())
	fmt.Println(n, err)
	n, from, err := a.ReadFromUDP(buf)
	fmt.Println(string(buf[:n]), from.String() == b.LocalAddr().String(), err)
	n, err = a.WriteToUDP([]byte("hi b"), from)
	fmt.Println(n, err)
	n, addr, err := b.ReadFrom(buf)
	fmt.Println(string(buf[:n]), addr.Network(), addr.String() == aaddr, err)

	bap := netip.MustParseAddrPort(b.LocalAddr().String())
	n, err = a.WriteToUDPAddrPort([]byte("via addrport"), bap)
	fmt.Println(n, err)
	n, _, err = b.ReadFrom(buf)
	fmt.Println(string(buf[:n]), err)

	ra, _ := net.ResolveUDPAddr("udp", aaddr)
	c, err := net.DialUDP("udp", nil, ra)
	fmt.Println(err, c.RemoteAddr().String() == aaddr)
	n, err = c.Write([]byte("connected"))
	fmt.Println(n, err)
	n, ap, err := a.ReadFromUDPAddrPort(buf)
	fmt.Println(string(buf[:n]), ap.String() == c.LocalAddr().String(), err)
	caddr, _ := net.ResolveUDPAddr("udp", c.LocalAddr().String())
	n, oobn, err := a.WriteMsgUDP([]byte("msg"), nil, caddr)
	fmt.Println(n, oobn, err)
	n, oobn, flags, maddr, err := c.ReadMsgUDP(buf, nil)
	fmt.Println(string(buf[:n]), oobn, flags, maddr.String() == aaddr, err)
	n, oobn, err = a.WriteMsgUDPAddrPort([]byte("msg2"), nil, netip.MustParseAddrPort(c.LocalAddr().String()))
	fmt.Println(n, oobn, err)
	n, oobn, flags, map2, err := c.ReadMsgUDPAddrPort(buf, nil)
	fmt.Println(string(buf[:n]), oobn, flags, map2.String() == aaddr, err)
	a.WriteTo([]byte("plain"), c.LocalAddr())
	n, err = c.Read(buf)
	fmt.Println(string(buf[:n]), err)
	_, err = c.WriteTo([]byte("x"), a.LocalAddr())
	fmt.Println(isOpErr(err, net.ErrWriteToConnected))
	n, _, err = c.WriteMsgUDP([]byte("conn msg"), nil, nil)
	fmt.Println(n, err)
	n, _, err = a.ReadFrom(buf)
	fmt.Println(string(buf[:n]), err)

	fmt.Println(a.SetReadDeadline(time.Now().Add(20 * time.Millisecond)))
	_, _, err = a.ReadFromUDP(buf)
	var ne net.Error
	fmt.Println(errors.As(err, &ne) && ne.Timeout(), ne.Temporary())
	fmt.Println(a.SetDeadline(time.Time{}), a.SetWriteDeadline(time.Time{}), a.SetReadBuffer(1<<16), a.SetWriteBuffer(1<<16))
	fmt.Println(b.SetDeadline(time.Time{}), b.SetReadDeadline(time.Time{}), b.SetWriteDeadline(time.Time{}))
	uf, err := a.File()
	fmt.Println(err)
	fpc, err := net.FilePacketConn(uf)
	fmt.Println(err, fpc.LocalAddr().String() == aaddr)
	fpc.Close()
	uf.Close()
	_, err = a.SyscallConn()
	fmt.Println(err)
	fmt.Println(a.Close(), b.Close(), c.Close())
	// Output:
	// <nil> udp
	// <nil> udp
	// 4 <nil>
	// hi a true <nil>
	// 4 <nil>
	// hi b udp true <nil>
	// 12 <nil>
	// via addrport <nil>
	// <nil> true
	// 9 <nil>
	// connected true <nil>
	// 3 0 <nil>
	// msg 0 0 true <nil>
	// 4 0 <nil>
	// msg2 0 0 true <nil>
	// plain <nil>
	// true
	// 8 <nil>
	// conn msg <nil>
	// <nil>
	// true true
	// <nil> <nil> <nil> <nil>
	// <nil> <nil> <nil>
	// <nil>
	// <nil> true
	// <nil>
	// <nil> <nil> <nil>
}

func ExampleUnixConn() {
	path := "/tmp/gocnet_example_stream.sock"
	os.Remove(path)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	fmt.Println(err, l.Addr().String(), l.Addr().Network())
	done := make(chan bool)
	go func() {
		s, err := l.AcceptUnix()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		b, _ := io.ReadAll(s)
		s.Write([]byte("unix:" + string(b)))
		s.Close()
		done <- true
	}()
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	fmt.Println(err, c.RemoteAddr().String(), c.RemoteAddr().Network())
	fmt.Println(c.SetDeadline(time.Time{}), c.SetReadDeadline(time.Time{}), c.SetWriteDeadline(time.Time{}), c.SetReadBuffer(8192), c.SetWriteBuffer(8192))
	c.Write([]byte("hello"))
	fmt.Println(c.CloseWrite())
	b, err := io.ReadAll(c)
	fmt.Println(string(b), err)
	<-done
	// After the peer closed: an error on darwin, none on Linux.
	_ = c.CloseRead()
	if f, err := c.File(); err == nil {
		f.Close()
	}
	_, err = c.SyscallConn()
	fmt.Println(err, c.Close())
	l.SetUnlinkOnClose(true)
	fmt.Println(l.SetDeadline(time.Time{}))
	lf, err := l.File()
	fmt.Println(err)
	lf.Close()
	_, err = l.SyscallConn()
	fmt.Println(err)
	fmt.Println(l.Close())
	_, err = os.Stat(path)
	fmt.Println(err != nil)

	p1 := "/tmp/gocnet_example_dg1.sock"
	p2 := "/tmp/gocnet_example_dg2.sock"
	os.Remove(p1)
	os.Remove(p2)
	u1, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: p1, Net: "unixgram"})
	fmt.Println(err, u1.LocalAddr().String(), u1.LocalAddr().Network())
	u2, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: p2, Net: "unixgram"})
	fmt.Println(err)
	n, err := u2.WriteToUnix([]byte("dgram"), &net.UnixAddr{Name: p1, Net: "unixgram"})
	fmt.Println(n, err)
	buf := make([]byte, 64)
	n, from, err := u1.ReadFromUnix(buf)
	fmt.Println(string(buf[:n]), from.Name, from.Net, err)
	n, err = u1.WriteTo([]byte("back"), from)
	fmt.Println(n, err)
	n, addr, err := u2.ReadFrom(buf)
	fmt.Println(string(buf[:n]), addr.String(), err)
	n, oobn, err := u1.WriteMsgUnix([]byte("msg"), nil, from)
	fmt.Println(n, oobn, err)
	// The flags hold MSG_CMSG_CLOEXEC on Linux, which Go reads with.
	n, oobn, _, maddr, err := u2.ReadMsgUnix(buf, nil)
	fmt.Println(string(buf[:n]), oobn, maddr.Name, err)
	u1.Close()
	u2.Close()
	os.Remove(p1)
	os.Remove(p2)

	p3 := "/tmp/gocnet_example_generic.sock"
	os.Remove(p3)
	gl, err := net.Listen("unix", p3)
	fmt.Println(err)
	go func() {
		s, err := gl.Accept()
		if err == nil {
			s.Write([]byte("generic"))
			s.Close()
		}
		done <- true
	}()
	gc, err := net.Dial("unix", p3)
	fmt.Println(err)
	gb, err := io.ReadAll(gc)
	fmt.Println(string(gb), err)
	<-done
	gc.Close()
	gl.Close()
	os.Remove(p3)
	// Output:
	// <nil> /tmp/gocnet_example_stream.sock unix
	// <nil> /tmp/gocnet_example_stream.sock unix
	// <nil> <nil> <nil> <nil> <nil>
	// <nil>
	// unix:hello <nil>
	// <nil> <nil>
	// <nil>
	// <nil>
	// <nil>
	// <nil>
	// true
	// <nil> /tmp/gocnet_example_dg1.sock unixgram
	// <nil>
	// 5 <nil>
	// dgram /tmp/gocnet_example_dg2.sock unixgram <nil>
	// 4 <nil>
	// back /tmp/gocnet_example_dg1.sock <nil>
	// 3 0 <nil>
	// msg 0 /tmp/gocnet_example_dg1.sock <nil>
	// <nil>
	// <nil>
	// generic <nil>
}

func ExamplePipe() {
	c1, c2 := net.Pipe()
	go func() {
		c1.Write([]byte("through the pipe"))
		c1.Close()
	}()
	b, err := io.ReadAll(c2)
	fmt.Println(string(b), err)
	fmt.Println(c2.LocalAddr().Network(), c2.RemoteAddr().String())
	c2.Close()
	_, err = c2.Read(make([]byte, 1))
	fmt.Println(err)
	// Output:
	// through the pipe <nil>
	// pipe pipe
	// io: read/write on closed pipe
}

func ExampleBuffers() {
	bufs := net.Buffers{[]byte("ab"), []byte("cde"), []byte("f")}
	var sb strings.Builder
	n, err := bufs.WriteTo(&sb)
	fmt.Println(n, err, sb.String(), len(bufs))
	r := net.Buffers{[]byte("ab"), []byte("cde"), []byte("f")}
	p := make([]byte, 4)
	m, err := r.Read(p)
	fmt.Println(m, err, string(p[:m]), len(r))
	m, err = r.Read(p)
	fmt.Println(m, err, string(p[:m]), len(r))
	m, err = r.Read(p)
	fmt.Println(m, err)
	// Output:
	// 6 <nil> abcdef 0
	// 4 <nil> abcd 2
	// 2 EOF ef 0
	// 0 EOF
}

func ExampleInterfaces() {
	ifs, err := net.Interfaces()
	var lo net.Interface
	found := false
	for _, ifi := range ifs {
		if ifi.Flags&net.FlagLoopback != 0 {
			lo = ifi
			found = true
			break
		}
	}
	fmt.Println(err, found, lo.Flags&net.FlagUp != 0, strings.Contains(lo.Flags.String(), "loopback"), lo.MTU > 0, lo.Index > 0, len(lo.HardwareAddr), lo.HardwareAddr.String() == "")
	addrs, err := lo.Addrs()
	has := false
	for _, a := range addrs {
		if a.String() == "127.0.0.1/8" {
			has = true
		}
	}
	fmt.Println(err, has)
	byName, err := net.InterfaceByName(lo.Name)
	fmt.Println(err, byName.Index == lo.Index)
	byIdx, err := net.InterfaceByIndex(lo.Index)
	fmt.Println(err, byIdx.Name == lo.Name)
	_, err = net.InterfaceByName("nosuch0")
	fmt.Println(err)
	_, err = net.InterfaceByIndex(0)
	fmt.Println(err)
	_, err = net.InterfaceByName("")
	fmt.Println(err)
	ia, err := net.InterfaceAddrs()
	has = false
	for _, a := range ia {
		if a.String() == "127.0.0.1/8" {
			has = true
		}
	}
	fmt.Println(err, has)
	_, err = lo.MulticastAddrs()
	fmt.Println(err)
	fmt.Println(net.Flags(0).String(), (net.FlagUp | net.FlagMulticast).String(), net.FlagBroadcast.String(), net.FlagPointToPoint.String(), net.FlagRunning.String())
	// Output:
	// <nil> true true true true true 0 true
	// <nil> true
	// <nil> true
	// <nil> true
	// route ip+net: no such network interface
	// route ip+net: invalid network interface index
	// route ip+net: invalid network interface name
	// <nil> true
	// <nil>
	// 0 up|multicast broadcast pointtopoint running
}

func ExampleDialer() {
	calls := 0
	d := net.Dialer{Timeout: 5 * time.Second, KeepAlive: -1, FallbackDelay: 0, DualStack: true}
	d.Deadline = time.Now().Add(time.Minute)
	d.LocalAddr = &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}
	d.Control = func(network, address string, c syscall.RawConn) error {
		calls++
		return nil
	}
	d.KeepAliveConfig = net.KeepAliveConfig{Enable: true, Idle: 15 * time.Second, Interval: 15 * time.Second, Count: 9}
	fmt.Println(d.Timeout, d.KeepAlive, d.FallbackDelay, d.DualStack, d.Deadline.IsZero(), d.Resolver == nil, d.Cancel == nil, d.ControlContext == nil)
	fmt.Println(d.KeepAliveConfig.Enable, d.KeepAliveConfig.Idle, d.KeepAliveConfig.Interval, d.KeepAliveConfig.Count)
	d.SetMultipathTCP(false)
	fmt.Println(d.MultipathTCP())

	lcalls := 0
	lc := net.ListenConfig{KeepAlive: -1, KeepAliveConfig: net.KeepAliveConfig{Enable: false}}
	lc.Control = func(network, address string, c syscall.RawConn) error {
		lcalls++
		return nil
	}
	lc.SetMultipathTCP(false)
	fmt.Println(lc.MultipathTCP(), lc.KeepAlive, lc.KeepAliveConfig.Enable)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	fmt.Println(err)
	done := make(chan bool)
	go func() {
		for i := 0; i < 4; i++ {
			s, err := ln.Accept()
			if err != nil {
				fmt.Println("accept:", err)
				return
			}
			s.Write([]byte("hi"))
			s.Close()
		}
		done <- true
	}()
	c, err := d.DialContext(ctx, "tcp", ln.Addr().String())
	fmt.Println(err)
	b, err := io.ReadAll(c)
	fmt.Println(string(b), err, calls, lcalls)
	c.Close()
	c2, err := d.Dial("tcp", ln.Addr().String())
	fmt.Println(err)
	b, err = io.ReadAll(c2)
	fmt.Println(string(b), err, calls)
	c2.Close()
	var d2 net.Dialer
	tc, err := d2.DialTCP(ctx, "tcp", netip.AddrPort{}, netip.MustParseAddrPort(ln.Addr().String()))
	fmt.Println(err)
	b, err = io.ReadAll(tc)
	fmt.Println(string(b), err)
	tc.Close()
	tc2, err := d2.DialTCP(ctx, "tcp", netip.MustParseAddrPort("127.0.0.1:0"), netip.MustParseAddrPort(ln.Addr().String()))
	fmt.Println(err)
	b, err = io.ReadAll(tc2)
	fmt.Println(string(b), err)
	tc2.Close()
	<-done
	ln.Close()

	pc, err := lc.ListenPacket(ctx, "udp", "127.0.0.1:0")
	fmt.Println(err, pc.LocalAddr().Network(), lcalls)
	uc, err := d2.DialUDP(ctx, "udp", netip.AddrPort{}, netip.MustParseAddrPort(pc.LocalAddr().String()))
	fmt.Println(err)
	uc.Write([]byte("udp via dialer"))
	buf := make([]byte, 64)
	n, _, err := pc.ReadFrom(buf)
	fmt.Println(string(buf[:n]), err)
	uc.Close()
	pc.Close()

	p := "/tmp/gocnet_example_dialer.sock"
	os.Remove(p)
	ul, err := net.ListenUnix("unix", &net.UnixAddr{Name: p, Net: "unix"})
	fmt.Println(err)
	go func() {
		s, err := ul.Accept()
		if err == nil {
			s.Write([]byte("unix via dialer"))
			s.Close()
		}
		done <- true
	}()
	xc, err := d2.DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: p, Net: "unix"})
	fmt.Println(err)
	b, err = io.ReadAll(xc)
	fmt.Println(string(b), err)
	<-done
	xc.Close()
	ul.Close()
	_, err = d2.DialIP(ctx, "tcp", netip.Addr{}, netip.MustParseAddr("127.0.0.1"))
	fmt.Println(err != nil)
	// Output:
	// 5s -1ns 0s true false true true true
	// true 15s 15s 9
	// false
	// false -1ns false
	// <nil>
	// <nil>
	// hi <nil> 1 1
	// <nil>
	// hi <nil> 2
	// <nil>
	// hi <nil>
	// <nil>
	// hi <nil>
	// <nil> udp 2
	// <nil>
	// udp via dialer <nil>
	// <nil>
	// <nil>
	// unix via dialer <nil>
	// true
}
