package cases

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"example.com/gvsource/tg"
)

// chi slash middleware (T108, GR-P2's refusal path_middleware).

// S1 strips trailing slashes before routing: chi routes /a for a request
// of /a/, so a trailing-slash template is never served; a Route child
// "/" keeps its bare prefix.
func S1() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.StripSlashes)
	r.Get("/s1/slash/", tg.T("S1/slash"))
	r.Get("/s1/plain", tg.T("S1/plain"))
	r.Route("/s1/api", func(r chi.Router) {
		r.Get("/", tg.T("S1/index"))
		r.Get("/x/", tg.T("S1/x"))
	})
	return r
}

// S2 redirects trailing-slash paths in a Route and on a With chain:
// those templates are never served; other routes keep theirs.
func S2() http.Handler {
	r := chi.NewRouter()
	r.Get("/s2/kept/", tg.T("S2/kept"))
	r.Route("/s2/api", func(r chi.Router) {
		r.Use(middleware.RedirectSlashes)
		r.Get("/x/", tg.T("S2/x"))
		r.Get("/y", tg.T("S2/y"))
	})
	r.With(middleware.RedirectSlashes).Get("/s2/w/", tg.T("S2/w"))
	return r
}
