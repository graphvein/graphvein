package main

import (
	"net/http"
	"net/http/httptest"

	"github.com/gorilla/mux"
)

// own serves one router on a port and on a test server.
func own() *httptest.Server {
	r := mux.NewRouter()
	r.HandleFunc("/mux/own", h).Methods("GET")
	go http.ListenAndServe(":8080", r)
	return httptest.NewServer(r)
}
