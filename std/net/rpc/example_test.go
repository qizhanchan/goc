package rpc_test

import (
	"bytes"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/rpc"
	"strconv"
	"strings"
	"testing"
)

// Each example runs alone in scripts/example_output.py.
var _ = hex.EncodeToString
var _ = json.Marshal
var _ = io.EOF
var _ = net.Dial
var _ = strconv.Itoa
var _ = strings.Cut
var _ = bytes.NewReader

type Args struct {
	A, B int
}

type Quotient struct {
	Quo, Rem int
}

func init() {
	// goc's gob has no reflect type names: give the structs their Go wire names.
	gob.RegisterName("Args", Args{})
	gob.RegisterName("Quotient", Quotient{})
}

type Arith int

func (t *Arith) Multiply(args *Args, reply *int) error {
	*reply = args.A * args.B
	return nil
}

func (t *Arith) Divide(args *Args, quo *Quotient) error {
	if args.B == 0 {
		return errors.New("divide by zero")
	}
	quo.Quo = args.A / args.B
	quo.Rem = args.A % args.B
	return nil
}

func (t *Arith) unexported(args *Args, reply *int) error {
	return t.Multiply(args, reply)
}

// arith is the receiver of type Arith with its methods.
func arith() *Arith {
	return new(Arith)
}

type lower int

func (l *lower) Multiply(args *Args, reply *int) error { return nil }

type Empty int

// typeNames mentions the types the examples only reach through constructors.
func typeNames(s *rpc.Server, c *rpc.Client, cc rpc.ClientCodec, sc rpc.ServerCodec, call *rpc.Call) {}

// rec is a connection that reads from in and records what is written.
type rec struct {
	in  *bytes.Reader
	out *bytes.Buffer
}

func (r *rec) Read(p []byte) (int, error)  { return r.in.Read(p) }
func (r *rec) Write(p []byte) (int, error) { return r.out.Write(p) }
func (r *rec) Close() error                { return nil }

// Requests written by Go's client: Arith.Multiply {7 8}, Arith.Divide {7 0},
// Arith.Divide {7 2} and Arith.Nope {1 1}, each on a new connection.
var goRequests = []string{
	"2e7f030101075265717565737401ff80000102010d536572766963654d6574686f64010c000103536571010600000013ff80010e41726974682e4d756c7469706c79001eff81030101044172677301ff82000102010141010400010142010400000007ff82010e011000",
	"2e7f030101075265717565737401ff80000102010d536572766963654d6574686f64010c000103536571010600000011ff80010c41726974682e446976696465001eff81030101044172677301ff82000102010141010400010142010400000005ff82010e00",
	"2e7f030101075265717565737401ff80000102010d536572766963654d6574686f64010c000103536571010600000011ff80010c41726974682e446976696465001eff81030101044172677301ff82000102010141010400010142010400000007ff82010e010400",
	"2e7f030101075265717565737401ff80000102010d536572766963654d6574686f64010c00010353657101060000000fff80010a41726974682e4e6f7065001eff81030101044172677301ff82000102010141010400010142010400000007ff820102010200",
}

// The response Go's server writes to the third request.
var goResponse = "3aff8303010108526573706f6e736501ff84000103010d536572766963654d6574686f64010c00010353657101060001054572726f72010c00000011ff84010c41726974682e4469766964650026ff870301010851756f7469656e7401ff88000102010351756f010400010352656d010400000007ff880106010200"

func ExampleServer_ServeConn() {
	// The client writes Go's wire format.
	var out bytes.Buffer
	{
		c := rpc.NewClient(&rec{in: bytes.NewReader([]byte{}), out: &out})
		c.Go("Arith.Multiply", &Args{7, 8}, new(int), nil)
	}
	fmt.Println(hex.EncodeToString(out.Bytes()) == goRequests[0])

	// The server reads it and answers as Go's does.
	srv := rpc.NewServer()
	fmt.Println(srv.Register(arith()))
	for _, h := range goRequests {
		req, _ := hex.DecodeString(h)
		var resp bytes.Buffer
		srv.ServeConn(&rec{in: bytes.NewReader(req[:]), out: &resp})
		fmt.Println(hex.EncodeToString(resp.Bytes()))
	}

	// The client reads Go's response.
	in, _ := hex.DecodeString(goResponse)
	var sink bytes.Buffer
	c := rpc.NewClient(&rec{in: bytes.NewReader(in[:]), out: &sink})
	var q Quotient
	args := Args{7, 2}
	fmt.Println(c.Call("Arith.Divide", &args, &q), q.Quo, q.Rem)
	fmt.Println(c.Close(), c.Close())
	// Output:
	// true
	// <nil>
	// 3aff8303010108526573706f6e736501ff84000103010d536572766963654d6574686f64010c00010353657101060001054572726f72010c00000013ff84010e41726974682e4d756c7469706c790003040070
	// 3aff8303010108526573706f6e736501ff84000103010d536572766963654d6574686f64010c00010353657101060001054572726f72010c00000021ff84010c41726974682e446976696465020e646976696465206279207a65726f000aff85030102ff8600000003ff8600
	// 3aff8303010108526573706f6e736501ff84000103010d536572766963654d6574686f64010c00010353657101060001054572726f72010c00000011ff84010c41726974682e4469766964650026ff870301010851756f7469656e7401ff88000102010351756f010400010352656d010400000007ff880106010200
	// 3aff8303010108526573706f6e736501ff84000103010d536572766963654d6574686f64010c00010353657101060001054572726f72010c00000032ff84010a41726974682e4e6f706502217270633a2063616e27742066696e64206d6574686f642041726974682e4e6f7065000aff85030102ff8600000003ff8600
	// <nil> 3 1
	// <nil> connection is shut down
}

func Example() {
	fmt.Println(rpc.Register(arith()))
	fmt.Println(rpc.Register(arith()))
	fmt.Println(rpc.RegisterName("Calculator", arith()))
	fmt.Println(rpc.DefaultServer.RegisterName("Calc2", arith()))
	fmt.Println(rpc.Register(new(lower)))
	fmt.Println(rpc.Register(new(Empty)))
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan bool)
	go func() { rpc.Accept(ln); close(done) }()
	client, err := rpc.Dial("tcp", ln.Addr().String())
	fmt.Println(err)

	// Synchronous call
	args := Args{7, 8}
	var reply int
	err = client.Call("Arith.Multiply", &args, &reply)
	fmt.Printf("Arith: %d*%d=%d %v\n", args.A, args.B, reply, err)
	err = client.Call("Calculator.Multiply", &args, &reply)
	fmt.Println(reply, err)

	// Asynchronous call
	quotient := new(Quotient)
	divCall := client.Go("Arith.Divide", &Args{17, 5}, quotient, make(chan *rpc.Call, 1))
	fmt.Println(divCall.ServiceMethod, divCall.Args.(*Args).A, false)
	replyCall := <-divCall.Done
	err = replyCall.Error
	fmt.Println(divCall.Reply.(*Quotient).Quo, quotient.Rem, divCall.Error, err, true)

	// Errors
	args.B = 0
	var q Quotient
	err = client.Call("Arith.Divide", &args, &q)
	var se rpc.ServerError
	if errors.As(err, &se) {
		fmt.Println("server error:", se.Error())
	}
	fmt.Println(client.Call("Arith.Nope", &args, &q))
	fmt.Println(client.Call("Nope.Divide", &args, &q))
	fmt.Println(client.Call("NoDot", &args, &q))
	fmt.Println(client.Call("Arith.unexported", &args, &reply))
	fmt.Println(client.Call("Arith.Multiply", &args, &reply), reply)

	fmt.Println(client.Close())
	fmt.Println(client.Close() == rpc.ErrShutdown)
	fmt.Println(client.Call("Arith.Multiply", &args, &reply) == rpc.ErrShutdown)
	call := client.Go("Arith.Multiply", args, new(int), nil)
	<-call.Done
	fmt.Println(true, call.Error)
	ln.Close()
	<-done
	_, err = rpc.Dial("tcp", "127.0.0.1:1")
	fmt.Println(err != nil)
	// Output:
	// <nil>
	// rpc: service already defined: Arith
	// <nil>
	// <nil>
	// rpc.Register: type lower is not exported
	// rpc.Register: type Empty has no exported methods of suitable type
	// <nil>
	// Arith: 7*8=56 <nil>
	// 56 <nil>
	// Arith.Divide 17 false
	// 3 2 <nil> <nil> true
	// server error: divide by zero
	// rpc: can't find method Arith.Nope
	// rpc: can't find service Nope.Divide
	// rpc: service/method request ill-formed: NoDot
	// rpc: can't find method Arith.unexported
	// <nil> 0
	// <nil>
	// true
	// true
	// true connection is shut down
	// true
}

func ExampleServer() {
	srv := rpc.NewServer()
	fmt.Println(srv.RegisterName("Math", arith()))
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan bool)
	go func() { srv.Accept(ln); close(done) }()
	for i := 1; i <= 2; i++ {
		conn, _ := net.Dial("tcp", ln.Addr().String())
		client := rpc.NewClient(conn)
		args := Args{i, 10}
		var reply int
		fmt.Println(client.Call("Math.Multiply", &args, &reply), reply)
		client.Close()
	}
	ln.Close()
	<-done
	// Output:
	// <nil>
	// <nil> 10
	// <nil> 20
}

// lineServerCodec reads requests of the form "Service.Method body" and
// writes the responses as text, with JSON bodies.
type lineServerCodec struct {
	lines []string
	next  int
	body  string
}

func (c *lineServerCodec) ReadRequestHeader(r *rpc.Request) error {
	if c.next >= len(c.lines) {
		return io.EOF
	}
	line := c.lines[c.next]
	c.next++
	m, b, _ := strings.Cut(line, " ")
	r.ServiceMethod = m
	r.Seq = uint64(c.next * 10)
	c.body = b
	return nil
}

func (c *lineServerCodec) ReadRequestBody(body any) error {
	if body == nil {
		return nil
	}
	return json.Unmarshal([]byte(c.body), body)
}

func (c *lineServerCodec) WriteResponse(r *rpc.Response, body any) error {
	b, err := json.Marshal(body)
	fmt.Printf("response %d %s %q %s\n", r.Seq, r.ServiceMethod, r.Error, string(b[:]))
	return err
}

func (c *lineServerCodec) Close() error {
	fmt.Println("server codec closed")
	return nil
}

func ExampleServeCodec() {
	rpc.RegisterName("Arith2", arith())
	lines := []string{`Arith2.Multiply {"A":6,"B":7}`, `Arith2.Divide {"A":7,"B":0}`, `Bad {}`, `Arith2.Missing {}`, `Arith2.Divide {"A":9,"B":4}`}
	single := &lineServerCodec{lines: lines}
	fmt.Println(rpc.ServeRequest(single))
	fmt.Println(rpc.DefaultServer.ServeRequest(single))
	rpc.ServeCodec(single)
	srv := rpc.NewServer()
	srv.Register(arith())
	var codec rpc.ServerCodec = &lineServerCodec{lines: []string{`Arith.Multiply {"A":2,"B":3}`}}
	srv.ServeCodec(codec)
	empty := &lineServerCodec{}
	fmt.Println(srv.ServeRequest(empty))

	// Using a codec directly.
	direct := &lineServerCodec{lines: []string{`Arith.Multiply {"A":4,"B":5}`}}
	var req rpc.Request
	fmt.Println(direct.ReadRequestHeader(&req), req.ServiceMethod, req.Seq)
	var a Args
	fmt.Println(direct.ReadRequestBody(&a), a.A, a.B)
	resp := rpc.Response{ServiceMethod: req.ServiceMethod, Seq: req.Seq}
	n := a.A * a.B
	fmt.Println(direct.WriteResponse(&resp, &n))
	// Output:
	// response 10 Arith2.Multiply "" 42
	// <nil>
	// response 20 Arith2.Divide "divide by zero" {}
	// <nil>
	// response 30 Bad "rpc: service/method request ill-formed: Bad" {}
	// response 40 Arith2.Missing "rpc: can't find method Arith2.Missing" {}
	// response 50 Arith2.Divide "" {"Quo":2,"Rem":1}
	// server codec closed
	// response 10 Arith.Multiply "" 6
	// server codec closed
	// EOF
	// <nil> Arith.Multiply 10
	// <nil> 4 5
	// response 10 Arith.Multiply "" 20
	// <nil>
}

// lineClientCodec prints the requests and answers them from canned
// responses "error|body", by sequence number.
type lineClientCodec struct {
	canned map[uint64]string
	queue  chan uint64
	body   string
}

func (c *lineClientCodec) WriteRequest(r *rpc.Request, body any) error {
	b, _ := json.Marshal(body)
	fmt.Printf("request %d %s %s\n", r.Seq, r.ServiceMethod, string(b[:]))
	c.queue <- r.Seq
	return nil
}

func (c *lineClientCodec) ReadResponseHeader(r *rpc.Response) error {
	seq, ok := <-c.queue
	if !ok {
		return io.EOF
	}
	e, b, _ := strings.Cut(c.canned[seq], "|")
	r.Seq = seq
	r.ServiceMethod = "?"
	r.Error = e
	c.body = b
	return nil
}

func (c *lineClientCodec) ReadResponseBody(body any) error {
	if body == nil {
		return nil
	}
	return json.Unmarshal([]byte(c.body), body)
}

func (c *lineClientCodec) Close() error {
	fmt.Println("client codec closed")
	close(c.queue)
	return nil
}

func ExampleNewClientWithCodec() {
	canned := map[uint64]string{0: "|56", 1: "boom|", 2: `|{"Quo":3,"Rem":1}`, 3: `|{"Quo":4}`}
	client := rpc.NewClientWithCodec(&lineClientCodec{canned: canned, queue: make(chan uint64, 10)})
	args := Args{7, 8}
	var reply int
	fmt.Println(client.Call("Arith.Multiply", &args, &reply), reply)
	fmt.Println(client.Call("Arith.Multiply", &args, &reply), reply)
	quo := &Quotient{Rem: 9}
	call := <-client.Go("Arith.Divide", &Args{7, 2}, quo, nil).Done
	fmt.Println(call.Error, *quo)
	var q Quotient
	fmt.Println(client.Call("Arith.Divide", &args, &q), q)
	fmt.Println(client.Close())
	// Output:
	// request 0 Arith.Multiply {"A":7,"B":8}
	// <nil> 56
	// request 1 Arith.Multiply {"A":7,"B":8}
	// boom 56
	// request 2 Arith.Divide {"A":7,"B":2}
	// <nil> {3 1}
	// request 3 Arith.Divide {"A":7,"B":8}
	// <nil> {4 0}
	// client codec closed
	// <nil>
}

// serveHTTPConnect answers the CONNECT request of DialHTTP with status
// and, if it is 200, serves RPC on the connection.
func serveHTTPConnect(conn net.Conn, status string) bool {
	line := []byte{}
	one := make([]byte, 1)
	for {
		n, _ := conn.Read(one[:])
		if n == 0 {
			return false
		}
		line = append(line, one[0])
		if strings.HasSuffix(string(line[:]), "\n\n") {
			break
		}
	}
	fmt.Printf("server got %q\n", string(line[:]))
	conn.Write([]byte("HTTP/1.0 " + status + "\n\n"))
	return strings.HasPrefix(status, "200")
}

func ExampleDialHTTP() {
	rpc.RegisterName("HTTPArith", arith())
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	done := make(chan bool)
	go func() {
		defer close(done)
		for _, status := range []string{"200 Connected to Go RPC", "404 Not Found"} {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			if serveHTTPConnect(conn, status) {
				rpc.ServeConn(conn)
			} else {
				conn.Close()
			}
		}
	}()
	client, err := rpc.DialHTTP("tcp", addr)
	fmt.Println(err)
	args := Args{3, 4}
	var reply int
	fmt.Println(client.Call("HTTPArith.Multiply", &args, &reply), reply)
	client.Close()
	_, err = rpc.DialHTTPPath("tcp", addr, "/other")
	fmt.Println(strings.ReplaceAll(err.Error(), addr, "ADDR"))
	<-done
	ln.Close()
	fmt.Println(rpc.DefaultRPCPath, rpc.DefaultDebugPath, strconv.Itoa(len(rpc.DefaultRPCPath)))
	// Output:
	// server got "CONNECT /_goRPC_ HTTP/1.0\n\n"
	// <nil>
	// <nil> 12
	// server got "CONNECT /other HTTP/1.0\n\n"
	// dial-http tcp ADDR: unexpected HTTP response: 404 Not Found
	// /_goRPC_ /debug/rpc 8
}

func BenchmarkCall(b *testing.B) {
	srv := rpc.NewServer()
	srv.Register(arith())
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan bool)
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err == nil {
			srv.ServeConn(conn)
		}
	}()
	client, _ := rpc.Dial("tcp", ln.Addr().String())
	args := Args{7, 8}
	var q Quotient
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		args.A = i
		client.Call("Arith.Divide", &args, &q)
	}
	client.Close()
	<-done
	ln.Close()
}
