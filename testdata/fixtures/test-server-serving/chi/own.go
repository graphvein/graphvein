package main

import (
	"net/http"
	"net/http/httptest"

	"github.com/go-chi/chi/v5"
)

// own serves one router on a port and on a test server.
func own() *httptest.Server {
	r := chi.NewRouter()
	r.Get("/chi/own", h)
	go http.ListenAndServe(":8080", r)
	return httptest.NewServer(r)
}
