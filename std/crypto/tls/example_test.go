// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tls_test

// Go's examples (BSD license), made to run by themselves and with output
// added: the connections are to a server of the example's own (Go's dial
// mail.google.com or use net/http/httptest), and the certificates are made
// here (Go's LoadX509KeyPair reads them from testdata).
//
// This is the Go form of example_nowasm_test.goc, to compare what both print.
// Go's ExampleX509KeyPair_httpServer is not in it: goc's net/http has no TLS.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"os"
	"strings"
	"time"
)

// exampleCertificate makes a self-signed certificate for 127.0.0.1 and its key,
// both in PEM.
func exampleCertificate() ([]byte, []byte) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{Organization: []string{"Acme Co"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		log.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		log.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

// exampleServe accepts one connection, greets it and closes it.
func exampleServe(l net.Listener) {
	conn, err := l.Accept()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := conn.Write([]byte("hello")); err != nil {
		log.Fatal(err)
	}
	conn.Close()
}

// exampleListen returns a listener with a certificate of its own, and that
// certificate in PEM.
func exampleListen() (net.Listener, []byte) {
	certPEM, keyPEM := exampleCertificate()
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		log.Fatal(err)
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		log.Fatal(err)
	}
	return listener, certPEM
}

func ExampleDial() {
	// Connecting with a custom root-certificate set.
	listener, rootPEM := exampleListen()
	defer listener.Close()
	addr := listener.Addr().String()

	// First, create the set of root certificates. For this example we only
	// have one. It's also possible to omit this in order to use the
	// default root set of the current operating system.
	roots := x509.NewCertPool()
	ok := roots.AppendCertsFromPEM(rootPEM)
	if !ok {
		panic("failed to parse root certificate")
	}
	config := &tls.Config{
		RootCAs: roots,
	}

	go exampleServe(listener)
	func() {
		conn, err := tls.Dial("tcp", addr, config)
		if err != nil {
			panic("failed to connect: " + err.Error())
		}
		defer conn.Close()
		greeting, err := io.ReadAll(conn)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(greeting), tls.VersionName(conn.ConnectionState().Version))
	}()
	// Output:
	// hello TLS 1.3
}

// labelLog prints the label of each line of a key log, and keeps the secrets
// to itself.
type labelLog struct{}

func (l *labelLog) Write(p []byte) (int, error) {
	label, _, _ := strings.Cut(string(p), " ")
	fmt.Println(label)
	return len(p), nil
}

func ExampleConfig_keyLogWriter() {
	// Debugging TLS applications by decrypting a network traffic capture.
	// WARNING: Use of KeyLogWriter compromises security and should only be
	// used for debugging.

	listener, rootPEM := exampleListen()
	defer listener.Close()
	addr := listener.Addr().String()

	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(rootPEM)

	// Typically the log would go to an open file, such as one made with
	// os.OpenFile("tls-secrets.txt", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600).
	w := &labelLog{}

	config := &tls.Config{
		KeyLogWriter: w,
		RootCAs:      pool,
	}
	go exampleServe(listener)
	func() {
		conn, err := tls.Dial("tcp", addr, config)
		if err != nil {
			log.Fatalf("Failed to dial: %v", err)
		}
		defer conn.Close()
		if _, err := io.ReadAll(conn); err != nil {
			log.Fatal(err)
		}
	}()

	// The resulting file can be used with Wireshark to decrypt the TLS
	// connection by setting (Pre)-Master-Secret log filename in SSL Protocol
	// preferences.

	// Output:
	// CLIENT_HANDSHAKE_TRAFFIC_SECRET
	// SERVER_HANDSHAKE_TRAFFIC_SECRET
	// CLIENT_TRAFFIC_SECRET_0
	// SERVER_TRAFFIC_SECRET_0
}

func ExampleLoadX509KeyPair() {
	dir, err := os.MkdirTemp("", "tls-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	certPEM, keyPEM := exampleCertificate()
	certFile, keyFile := dir+"/example-cert", dir+"/example-key"
	if err := os.WriteFile(certFile, certPEM, 0o600); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		log.Fatal(err)
	}

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Fatal(err)
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		log.Fatal(err)
	}
	listener.Close()
	fmt.Println("listening")
	// Output:
	// listening
}

func ExampleX509KeyPair() {
	certPem := `-----BEGIN CERTIFICATE-----
MIIBhTCCASugAwIBAgIQIRi6zePL6mKjOipn+dNuaTAKBggqhkjOPQQDAjASMRAw
DgYDVQQKEwdBY21lIENvMB4XDTE3MTAyMDE5NDMwNloXDTE4MTAyMDE5NDMwNlow
EjEQMA4GA1UEChMHQWNtZSBDbzBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABD0d
7VNhbWvZLWPuj/RtHFjvtJBEwOkhbN/BnnE8rnZR8+sbwnc/KhCk3FhnpHZnQz7B
5aETbbIgmuvewdjvSBSjYzBhMA4GA1UdDwEB/wQEAwICpDATBgNVHSUEDDAKBggr
BgEFBQcDATAPBgNVHRMBAf8EBTADAQH/MCkGA1UdEQQiMCCCDmxvY2FsaG9zdDo1
NDUzgg4xMjcuMC4wLjE6NTQ1MzAKBggqhkjOPQQDAgNIADBFAiEA2zpJEPQyz6/l
Wf86aX6PepsntZv2GYlA5UpabfT2EZICICpJ5h/iI+i341gBmLiAFQOyTDT+/wQc
6MF9+Yw1Yy0t
-----END CERTIFICATE-----`
	keyPem := `-----BEGIN EC PRIVATE KEY-----
MHcCAQEEIIrYSSNQFaA2Hwf1duRSxKtLYX5CB04fSeQ6tF1aY/PuoAoGCCqGSM49
AwEHoUQDQgAEPR3tU2Fta9ktY+6P9G0cWO+0kETA6SFs38GecTyudlHz6xvCdz8q
EKTcWGekdmdDPsHloRNtsiCa697B2O9IFA==
-----END EC PRIVATE KEY-----`
	cert, err := tls.X509KeyPair([]byte(certPem), []byte(keyPem))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(cert.Certificate), cert.Leaf != nil)
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		log.Fatal(err)
	}
	listener.Close()
	// Output:
	// 1 true
}

// verifyPeer verifies the chain the peer sent, as crypto/tls does.
func verifyPeer(cs tls.ConnectionState, keyUsages []x509.ExtKeyUsage) error {
	intermediates := x509.NewCertPool()
	for _, cert := range cs.PeerCertificates[1:] {
		intermediates.AddCert(cert)
	}
	opts := x509.VerifyOptions{
		DNSName:       cs.ServerName,
		Intermediates: intermediates,
		KeyUsages:     keyUsages,
	}
	_, err := cs.PeerCertificates[0].Verify(opts)
	return err
}

func ExampleConfig_verifyConnection() {
	// VerifyConnection can be used to replace and customize connection
	// verification. This example shows a VerifyConnection implementation that
	// will be approximately equivalent to what crypto/tls does normally to
	// verify the peer's certificate.

	// Client side configuration.
	client := &tls.Config{
		// Set InsecureSkipVerify to skip the default validation we are
		// replacing. This will not disable VerifyConnection.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			return verifyPeer(cs, nil)
		},
	}

	// Server side configuration.
	server := &tls.Config{
		// Require client certificates (or VerifyConnection will run anyway and
		// panic accessing cs.PeerCertificates[0]) but don't verify them with the
		// default verifier. This will not disable VerifyConnection.
		ClientAuth: tls.RequireAnyClientCert,
		VerifyConnection: func(cs tls.ConnectionState) error {
			return verifyPeer(cs, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth})
		},
	}

	// Note that when certificates are not handled by the default verifier
	// ConnectionState.VerifiedChains will be nil.
	fmt.Println(client.VerifyConnection != nil, server.VerifyConnection != nil)
	// Output:
	// true true
}

func ExampleVersionName() {
	fmt.Println(tls.VersionName(tls.VersionTLS13), tls.VersionName(0x0305))
	fmt.Println(tls.CipherSuiteName(tls.TLS_AES_128_GCM_SHA256), tls.X25519MLKEM768, tls.PSSWithSHA256)
	for _, s := range tls.InsecureCipherSuites() {
		fmt.Println(s.Name, s.Insecure)
	}
	// Output:
	// TLS 1.3 0x0305
	// TLS_AES_128_GCM_SHA256 X25519MLKEM768 PSSWithSHA256
	// TLS_RSA_WITH_RC4_128_SHA true
	// TLS_RSA_WITH_3DES_EDE_CBC_SHA true
	// TLS_RSA_WITH_AES_128_CBC_SHA true
	// TLS_RSA_WITH_AES_256_CBC_SHA true
	// TLS_RSA_WITH_AES_128_CBC_SHA256 true
	// TLS_RSA_WITH_AES_128_GCM_SHA256 true
	// TLS_RSA_WITH_AES_256_GCM_SHA384 true
	// TLS_ECDHE_ECDSA_WITH_RC4_128_SHA true
	// TLS_ECDHE_RSA_WITH_RC4_128_SHA true
	// TLS_ECDHE_RSA_WITH_3DES_EDE_CBC_SHA true
	// TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA256 true
	// TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA256 true
}
