package main

import (
	"net/http"
	"net/http/httptest"
	"os"

	"example.com/shop/internal/api"
)

func main() {
	go both()
	go prefixed()
	go shared()
	http.ListenAndServe(":8080", api.New())
}

// both serves one router on a port and on a test server.
func both() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health)
	s := httptest.NewServer(mux)
	defer s.Close()
	http.ListenAndServe(":8081", mux)
}

// prefixed serves its routes below a prefix the environment gives.
func prefixed() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /reports/weekly/sales", health)
	root := http.NewServeMux()
	prefix := os.Getenv("PREFIX")
	root.Handle(prefix+"/", http.StripPrefix(prefix, mux))
	http.ListenAndServe(":8082", root)
}

// shared serves a private function's router on a port; try serves another
// one on a test server.
func shared() {
	http.ListenAndServe(":8083", sharedMux())
}

func try() *httptest.Server { return httptest.NewServer(sharedMux()) }

func sharedMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /shared", health)
	return mux
}

func health(w http.ResponseWriter, r *http.Request) {}
