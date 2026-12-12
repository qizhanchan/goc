package jsonrpc_test

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/rpc"
	"net/rpc/jsonrpc"
	"net/textproto"
)

// Each example runs alone in scripts/example_output.py.
var _ = textproto.NewConn
var _ = bytes.NewReader
var _ = errors.New
var _ = net.Dial
var _ = fmt.Sprint

type Args struct {
	A, B int
}

type Quotient struct {
	Quo, Rem int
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

// register registers the Arith service in rpc.DefaultServer once.
func register() {
	rpc.Register(new(Arith))
}

func ExampleDial() {
	register()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan bool)
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		jsonrpc.ServeConn(conn)
	}()
	{
		client, err := jsonrpc.Dial("tcp", ln.Addr().String())
		fmt.Println(err)
		args := Args{7, 8}
		var reply int
		fmt.Println(client.Call("Arith.Multiply", &args, &reply), reply)
		quo := new(Quotient)
		call := <-client.Go("Arith.Divide", &Args{17, 5}, quo, nil).Done
		fmt.Println(call.Error, quo.Quo, quo.Rem)
		args.B = 0
		var q Quotient
		fmt.Println(client.Call("Arith.Divide", &args, &q))
		fmt.Println(client.Call("Arith.Nope", &args, &q))
		fmt.Println(client.Close())
	}
	<-done
	_, err := jsonrpc.Dial("tcp", "127.0.0.1:1")
	fmt.Println(err != nil)
	ln.Close()
	// Output:
	// <nil>
	// <nil> 56
	// <nil> 3 2
	// divide by zero
	// rpc: can't find method Arith.Nope
	// <nil>
	// true
}

func ExampleNewClient() {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	responses := []string{
		`{"id":0,"result":56,"error":null}`,
		`{"id":1,"result":null,"error":"boom"}`,
		`{"id":2,"result":{"Quo":3,"Rem":2},"error":null}`,
		`{"id":3,"error":""}`,
		`{"id":4,"result":null,"error":null}`,
	}
	done := make(chan bool)
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		tc := textproto.NewConn(conn)
		for _, resp := range responses {
			line, err := tc.ReadLine()
			if err != nil {
				return
			}
			fmt.Println("server got", line)
			tc.PrintfLine("%s", resp)
		}
		tc.ReadLine()
		tc.Close()
	}()
	{
		conn, _ := net.Dial("tcp", ln.Addr().String())
		client := jsonrpc.NewClient(conn)
		args := Args{7, 8}
		var reply int
		fmt.Println(client.Call("Arith.Multiply", &args, &reply), reply)
		fmt.Println(client.Call("Arith.Multiply", &args, &reply), reply)
		var q Quotient
		fmt.Println(client.Call("Arith.Divide", &args, &q), q)
		fmt.Println(client.Call("Arith.Divide", &args, &q), q)
		fmt.Println(client.Call("Arith.Divide", &args, &q), q)
		fmt.Println(client.Call("Arith.Divide", &args, &q) == rpc.ErrShutdown)
		client.Close()
	}
	<-done
	ln.Close()
	// Output:
	// server got {"method":"Arith.Multiply","params":[{"A":7,"B":8}],"id":0}
	// <nil> 56
	// server got {"method":"Arith.Multiply","params":[{"A":7,"B":8}],"id":1}
	// boom 56
	// server got {"method":"Arith.Divide","params":[{"A":7,"B":8}],"id":2}
	// <nil> {3 2}
	// server got {"method":"Arith.Divide","params":[{"A":7,"B":8}],"id":3}
	// unspecified error {3 2}
	// server got {"method":"Arith.Divide","params":[{"A":7,"B":8}],"id":4}
	// invalid error <nil> {3 2}
	// true
}

// rec is a connection that reads from in and records what is written.
type rec struct {
	in  *bytes.Reader
	out *bytes.Buffer
}

func (r *rec) Read(p []byte) (int, error)  { return r.in.Read(p) }
func (r *rec) Write(p []byte) (int, error) { return r.out.Write(p) }
func (r *rec) Close() error                { return nil }

func ExampleNewServerCodec() {
	register()
	requests := `{"method":"Arith.Multiply","params":[{"A":7,"B":8}],"id":1}
{"method":"Arith.Divide","params":[{"A":7,"B":0}],"id":"abc"}
  {"method":"Arith.Divide","params":[{"A":17,"B":5}],"id":null}
{"method":"Arith.Multiply","id":2}
{"method":"Nope.X","params":[{}],"id":3}
{"method":"Arith.Multiply","params":[],"id":[4]}
{"method":"Arith.Multiply","params":{"A":1},"id":5}
{"id":6,"params":[{"A":2,"B":3},"extra"],"method":"Arith.Multiply"}`
	var out bytes.Buffer
	codec := jsonrpc.NewServerCodec(&rec{in: bytes.NewReader([]byte(requests)), out: &out})
	for i := 0; i < 9; i++ {
		err := rpc.ServeRequest(codec)
		fmt.Println(err)
	}
	fmt.Print(out.String())
	fmt.Println(codec.Close())
	// Output:
	// <nil>
	// <nil>
	// <nil>
	// jsonrpc: request body missing params
	// rpc: can't find service Nope.X
	// <nil>
	// json: cannot unmarshal object into Go value of type [1]interface {}
	// <nil>
	// EOF
	// {"id":1,"result":56,"error":null}
	// {"id":"abc","result":null,"error":"divide by zero"}
	// {"id":null,"result":{"Quo":3,"Rem":2},"error":null}
	// {"id":2,"result":null,"error":"jsonrpc: request body missing params"}
	// {"id":3,"result":null,"error":"rpc: can't find service Nope.X"}
	// {"id":[4],"result":0,"error":null}
	// {"id":5,"result":null,"error":"json: cannot unmarshal object into Go value of type [1]interface {}"}
	// {"id":6,"result":6,"error":null}
	// <nil>
}

func ExampleNewClientCodec() {
	var out bytes.Buffer
	codec := jsonrpc.NewClientCodec(&rec{in: bytes.NewReader([]byte(`{"id":0,"result":{"Quo":1,"Rem":2},"error":null} {"id":9,"error":7}`)), out: &out})
	req := rpc.Request{ServiceMethod: "Arith.Divide", Seq: 0}
	args := Args{5, 3}
	fmt.Println(codec.WriteRequest(&req, &args))
	var resp rpc.Response
	fmt.Printf("%v %s %d %q\n", codec.ReadResponseHeader(&resp), resp.ServiceMethod, resp.Seq, resp.Error)
	var q Quotient
	fmt.Println(codec.ReadResponseBody(&q), q)
	fmt.Println(codec.ReadResponseHeader(&resp))
	fmt.Println(codec.ReadResponseHeader(&resp))
	fmt.Print(out.String())
	fmt.Println(codec.Close())
	// Output:
	// <nil>
	// <nil> Arith.Divide 0 ""
	// <nil> {1 2}
	// invalid error 7
	// EOF
	// {"method":"Arith.Divide","params":[{"A":5,"B":3}],"id":0}
	// <nil>
}
