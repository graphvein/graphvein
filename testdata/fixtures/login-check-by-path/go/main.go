package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func list(w http.ResponseWriter, r *http.Request) { w.Write([]byte("[]")) }

func items(r chi.Router) {
	r.Get("/items/{id}", list)
}

func main() {
	r := chi.NewRouter()
	r.Route("/seen", func(r chi.Router) {
		r.Use(requireUser)
		items(r)
	})
	r.Route("/none", func(r chi.Router) {
		items(r)
	})
	http.ListenAndServe(":3000", r)
}
