package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// mt is a handler answering with its tag (the oracle reads X-Route).
func mt(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Route", s) }
}

// routes serves a chi router from a NewServeMux's "/" beside siblings
// that ServeMux's trailing-slash redirect reads (review rcg-A1; the same
// gap predates T126 for chi): /a -> /a/ ({$}), /b -> /b/ ({rest...}),
// /e/7 -> /e/7/ (a wildcard then {$}).
func routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /a/{$}", mt("A1C/mux-a"))
	m.HandleFunc("/b/{rest...}", mt("A1C/mux-b"))
	m.HandleFunc("GET /e/{p}/{$}", mt("A1C/mux-e"))
	r := chi.NewRouter()
	r.Get("/a", mt("A1C/a"))
	r.Post("/a", mt("A1C/a-post"))
	r.Get("/b", mt("A1C/b"))
	r.Get("/d", mt("A1C/d"))
	r.Get("/e/{id}", mt("A1C/e"))
	r.Get("/e/{id}/x", mt("A1C/e-x"))
	m.Handle("/", r)
	return m
}

func main() {
	http.ListenAndServe(":8080", routes())
}
