package chiapp

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Settings are read at run time.
type Settings struct {
	Base  string
	Login bool
}

// UnderBase serves its routes under a prefix that is not a constant (row
// SH-S18, form unmounted): the middleware above and below the prefix runs
// for them all the same.
func UnderBase(s Settings) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Route(s.Base, func(r chi.Router) {
		if s.Login {
			r.Use(middleware.BasicAuth("fixture", creds))
		}
		r.Get("/maybe", private)
		r.Group(func(r chi.Router) {
			r.Use(middleware.BasicAuth("fixture", creds))
			r.Get("/always", private)
		})
	})
	return r
}

// api holds a router behind a method.
type api struct{ http.Handler }

// newAPI returns its router through a function that is not read: the
// router's own middleware still runs for its routes.
func newAPI(wrap func(http.Handler) http.Handler) *api {
	r := chi.NewRouter()
	r.Use(middleware.BasicAuth("fixture", creds))
	r.Get("/unmounted", private)
	return &api{Handler: wrap(r)}
}
