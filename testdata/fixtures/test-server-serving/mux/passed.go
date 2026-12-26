package main

import (
	"net/http"
	"net/http/httptest"

	"github.com/gorilla/mux"
)

// passed hands the router to a function that serves it.
func passed() *httptest.Server {
	r := mux.NewRouter()
	r.HandleFunc("/mux/passed", h).Methods("GET")
	go listen(r)
	return httptest.NewServer(r)
}

func listen(h http.Handler) { http.ListenAndServe(":8081", h) }

// field gives the router to a server.
func field() *httptest.Server {
	r := mux.NewRouter()
	r.HandleFunc("/mux/field", h).Methods("GET")
	srv := &http.Server{Addr: ":8082"}
	srv.Handler = r
	go srv.ListenAndServe()
	return httptest.NewServer(r)
}

var shared http.Handler

// kept keeps the router where other code finds it.
func kept(use func(http.Handler)) *httptest.Server {
	r := mux.NewRouter()
	r.HandleFunc("/mux/kept", h).Methods("GET")
	use(r)
	return httptest.NewServer(r)
}
