package main

import (
	"net/http/httptest"

	"github.com/gorilla/mux"
)

// stub is served by test servers alone.
func stub() *httptest.Server {
	r := mux.NewRouter()
	r.HandleFunc("/mux/stub", h).Methods("GET")
	return httptest.NewServer(r)
}

type fake struct{ srv *httptest.Server }

// stored keeps the server of a stub in a field.
func stored() *fake {
	f := &fake{}
	r := mux.NewRouter()
	r.HandleFunc("/mux/stored", h).Methods("GET")
	f.srv = httptest.NewServer(r)
	return f
}
