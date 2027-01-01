package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func need(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func items(r chi.Router) { r.Get("/x", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }) }

func main() {
	r := chi.NewRouter()
	r.Route("/open", items)
	r.Route("/shut", func(r chi.Router) { r.Use(need); items(r) })
	http.ListenAndServe(":1", r)
}
