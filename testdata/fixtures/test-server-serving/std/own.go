package main

import (
	"net/http"
	"net/http/httptest"
)

// own serves one router on a port and on a test server.
func own() *httptest.Server {
	r := http.NewServeMux()
	r.HandleFunc("GET /std/own", h)
	go http.ListenAndServe(":8080", r)
	return httptest.NewServer(r)
}
