// The same server in Go's net/http, for reference (GOMAXPROCS from the
// environment).
package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/plaintext", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("Hello, World!"))
	})
	mux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(fmt.Sprintf(`{"message":"Hello, World!","path":%q}`, r.URL.Path)))
	})
	srv := http.Server{Addr: os.Args[1], Handler: mux}
	fmt.Println(srv.ListenAndServe())
}
