package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func main() {
	r := setupRouter()
	http.ListenAndServe(":8080", r)
}

func setupRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Get("/chi/factory", h)
	return r
}

func h(w http.ResponseWriter, r *http.Request) {}
