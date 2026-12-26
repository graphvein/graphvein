package main

import (
	"net/http/httptest"

	"github.com/go-chi/chi/v5"
)

// stub is served by test servers alone.
func stub() *httptest.Server {
	r := chi.NewRouter()
	r.Get("/chi/stub", h)
	return httptest.NewServer(r)
}

type fake struct{ srv *httptest.Server }

// stored keeps the server of a stub in a field.
func stored() *fake {
	f := &fake{}
	r := chi.NewRouter()
	r.Get("/chi/stored", h)
	f.srv = httptest.NewServer(r)
	return f
}
