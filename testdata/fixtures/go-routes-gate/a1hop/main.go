package main

import "net/http"

// mt is a handler answering with its tag (the oracle reads X-Route).
func mt(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Route", s) }
}

// routes composes a ServeMux under another's "/api/" (row GR-C3) beside
// outer siblings that the trailing-slash redirect reads (review rcg-A1):
// /api/x -> /api/x/ ({$}), /api/y -> /api/y/ ({rest...}); GET only on x.
func routes() http.Handler {
	sub := http.NewServeMux()
	sub.HandleFunc("GET /x", mt("A1H/x"))
	sub.HandleFunc("POST /x", mt("A1H/x-post"))
	sub.HandleFunc("GET /y", mt("A1H/y"))
	sub.HandleFunc("GET /z", mt("A1H/z"))
	m := http.NewServeMux()
	m.Handle("/api/", http.StripPrefix("/api", sub))
	m.HandleFunc("GET /api/x/{$}", mt("A1H/mux-x"))
	m.HandleFunc("/api/y/{rest...}", mt("A1H/mux-y"))
	return m
}

func main() {
	http.ListenAndServe(":8080", routes())
}
