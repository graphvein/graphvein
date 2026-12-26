package main

import (
	"net/http"
	"net/http/httptest"
)

// passed hands the router to a function that serves it.
func passed() *httptest.Server {
	r := http.NewServeMux()
	r.HandleFunc("GET /std/passed", h)
	go listen(r)
	return httptest.NewServer(r)
}

func listen(h http.Handler) { http.ListenAndServe(":8081", h) }

// field gives the router to a server.
func field() *httptest.Server {
	r := http.NewServeMux()
	r.HandleFunc("GET /std/field", h)
	srv := &http.Server{Addr: ":8082"}
	srv.Handler = r
	go srv.ListenAndServe()
	return httptest.NewServer(r)
}

var shared http.Handler

// kept keeps the router where other code finds it.
func kept(use func(http.Handler)) *httptest.Server {
	r := http.NewServeMux()
	r.HandleFunc("GET /std/kept", h)
	use(r)
	return httptest.NewServer(r)
}
