package main

import (
	"net/http"
	"net/http/httptest"
)

// stub is served by test servers alone.
func stub() *httptest.Server {
	r := http.NewServeMux()
	r.HandleFunc("GET /std/stub", h)
	return httptest.NewServer(r)
}

type fake struct{ srv *httptest.Server }

// stored keeps the server of a stub in a field.
func stored() *fake {
	f := &fake{}
	r := http.NewServeMux()
	r.HandleFunc("GET /std/stored", h)
	f.srv = httptest.NewServer(r)
	return f
}
