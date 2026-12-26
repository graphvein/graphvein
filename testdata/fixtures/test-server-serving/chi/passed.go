package main

import (
	"net/http"
	"net/http/httptest"

	"github.com/go-chi/chi/v5"
)

// passed hands the router to a function that serves it.
func passed() *httptest.Server {
	r := chi.NewRouter()
	r.Get("/chi/passed", h)
	go listen(r)
	return httptest.NewServer(r)
}

func listen(h http.Handler) { http.ListenAndServe(":8081", h) }

// field gives the router to a server.
func field() *httptest.Server {
	r := chi.NewRouter()
	r.Get("/chi/field", h)
	srv := &http.Server{Addr: ":8082"}
	srv.Handler = r
	go srv.ListenAndServe()
	return httptest.NewServer(r)
}

var shared http.Handler

// kept keeps the router where other code finds it.
func kept(use func(http.Handler)) *httptest.Server {
	r := chi.NewRouter()
	r.Get("/chi/kept", h)
	use(r)
	return httptest.NewServer(r)
}
