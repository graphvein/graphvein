package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

// API routes every handler below a base read from configuration: the hop
// r.Route(base, ...) is the route-prefix question of this fixture.
func API(base string) http.Handler {
	r := chi.NewRouter()
	r.Route(base, func(r chi.Router) {
		r.Get("/hrm/items/{id}", h)
		r.Post("/hrm/items", h)
		r.Get("/hrm/status", h)
	})
	return r
}

func Serve(base string) {
	http.ListenAndServe(":9201", API(base))
}
