package pem_test

import (
	"encoding/pem"
	"fmt"
	"sort"
)

type bufW struct {
	b []byte
}

func (w *bufW) Write(p []byte) (int, error) {
	for _, c := range p {
		w.b = append(w.b, c)
	}
	return len(p), nil
}

const input = `junk before
-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAlRuRnThUjU8/prwYxbty
WPT9pURI3lbsKMiB6Fn/VHOKE13p4D8xgOCADpdRagdT6n4etr9atzDKUSvpMtR3
-----END PUBLIC KEY-----
-----BEGIN RSA PRIVATE KEY-----
Proc-Type: 4,ENCRYPTED
DEK-Info: DES-EDE3-CBC,80C7C7A09690757A
X-Zeta:  last header 

eQp5ZkH6CyHBz7BZfUPxyLCCmftH
-----END RSA PRIVATE KEY-----
-----BEGIN EMPTY-----
-----END EMPTY-----
-----BEGIN BROKEN-----
!!!notbase64!!!
-----END BROKEN-----
-----BEGIN MISMATCH-----
AAAA
-----END OTHER-----
trailing text
`

func show(b pem.Block) {
	fmt.Println("type:", b.Type, "bytes:", len(b.Bytes), "headers:", len(b.Headers))
	keys := []string{}
	for k := range b.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %s=%q\n", k, b.Headers[k])
	}
	if len(b.Bytes) > 0 {
		fmt.Println("  first", b.Bytes[0], "last", b.Bytes[len(b.Bytes)-1])
	}
}

func Example() {
	rest := []byte(input)
	for i := 0; i < 10; i++ {
		blk, r := pem.Decode(rest)
		if blk == nil {
			fmt.Printf("no more blocks; rest %d bytes\n", len(r))
			break
		}
		show(*blk)
		rest = r
	}
	nb, r2 := pem.Decode([]byte("-----BEGIN X-----\nAAAA\n-----END X-----"))
	fmt.Println(nb != nil, len(r2))
	nb2, r3 := pem.Decode([]byte("nothing here"))
	fmt.Println(nb2 != nil, len(r3))

	blk := pem.Block{Headers: map[string]string{}}
	blk.Type = "TEST DATA"
	blk.Headers["Proc-Type"] = "4,ENCRYPTED"
	blk.Headers["b"] = "2"
	blk.Headers["a"] = "1"
	for i := 0; i < 100; i++ {
		blk.Bytes = append(blk.Bytes, byte(i*7))
	}
	out := pem.EncodeToMemory(&blk)
	fmt.Print(string(out))
	back, _ := pem.Decode(out[:])
	show(*back)
	var w bufW
	var empty pem.Block
	empty.Type = "EMPTY"
	fmt.Println(pem.Encode(&w, &empty))
	fmt.Print(string(w.b))
	bad := pem.Block{Headers: map[string]string{}}
	bad.Type = "BAD"
	bad.Headers["a:b"] = "x"
	fmt.Println(pem.Encode(&w, &bad), len(pem.EncodeToMemory(&bad)))

	big := pem.Block{}
	big.Type = "BIG"
	for i := 0; i < 600000; i++ {
		big.Bytes = append(big.Bytes, byte(i*131+i>>9))
	}
	sum := 0
	for k := 0; k < 3; k++ {
		enc := pem.EncodeToMemory(&big)
		d, _ := pem.Decode(enc[:])
		sum += len(enc) + len(d.Bytes) + int(d.Bytes[12345])
	}
	fmt.Println("big", sum)
	// Output:
	// type: PUBLIC KEY bytes: 96 headers: 0
	//   first 48 last 119
	// type: RSA PRIVATE KEY bytes: 21 headers: 3
	//   DEK-Info="DES-EDE3-CBC,80C7C7A09690757A"
	//   Proc-Type="4,ENCRYPTED"
	//   X-Zeta="last header"
	//   first 121 last 71
	// type: EMPTY bytes: 0 headers: 0
	// no more blocks; rest 124 bytes
	// true 0
	// false 12
	// -----BEGIN TEST DATA-----
	// Proc-Type: 4,ENCRYPTED
	// a: 1
	// b: 2
	//
	// AAcOFRwjKjE4P0ZNVFtiaXB3foWMk5qhqK+2vcTL0tng5+71/AMKERgfJi00O0JJ
	// UFdeZWxzeoGIj5adpKuyucDHztXc4+rx+P8GDRQbIikwNz5FTFNaYWhvdn2Ei5KZ
	// oKeutQ==
	// -----END TEST DATA-----
	// type: TEST DATA bytes: 100 headers: 3
	//   Proc-Type="4,ENCRYPTED"
	//   a="1"
	//   b="2"
	//   first 0 last 181
	// <nil>
	// -----BEGIN EMPTY-----
	// -----END EMPTY-----
	// pem: cannot encode a header key that contains a colon 0
	// big 4237815
}
