package main

import (
	"net/http"
	"net/http/httptest"
)

func init() { http.HandleFunc("GET /default", ok) }

func ok(w http.ResponseWriter, r *http.Request) {}

func main() { http.ListenAndServe(":8080", nil) }

// probe serves the default mux on a test server too.
func probe() string {
	s := httptest.NewServer(http.DefaultServeMux)
	return s.URL
}

// child is mounted on a stub and served on a port.
func child() *httptest.Server {
	api := http.NewServeMux()
	api.HandleFunc("GET /child", ok)
	root := http.NewServeMux()
	root.Handle("/", api)
	go http.ListenAndServe(":8081", api)
	return httptest.NewServer(root)
}

// inside serves the router from a handler of another one.
func inside() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /inside", ok)
	http.HandleFunc("/any/", func(w http.ResponseWriter, r *http.Request) { mux.ServeHTTP(w, r) })
	return httptest.NewServer(mux)
}
