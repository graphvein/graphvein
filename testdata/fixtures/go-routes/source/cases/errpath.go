package cases

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"example.com/gvsource/tg"
)

// (router, error) constructors with error returns of a nil router (row
// GR-O5's error-path rule, T126). EP1's call checks the error
// and leaves before using the router: its routes are inferred under
// GR-V8. R6U's call uses the router before checking the error: its
// routes keep the escaped_router refusal, as R6's.

func newCheckedAPI() (*chi.Mux, error) {
	r := chi.NewRouter()
	r.Get("/ep1users", tg.T("EP1/users"))
	if r == nil {
		return nil, errors.New("no router")
	}
	return r, nil
}

// EP1 mounts newCheckedAPI's router at /api.
func EP1() http.Handler {
	api, err := newCheckedAPI()
	if err != nil {
		panic(err)
	}
	root := chi.NewRouter()
	root.Mount("/api", api)
	return root
}

func newUncheckedAPI() (*chi.Mux, error) {
	r := chi.NewRouter()
	r.Get("/r6uusers", tg.T("R6U/users"))
	if r == nil {
		return nil, errors.New("no router")
	}
	return r, nil
}

// R6U mounts newUncheckedAPI's router at /api, checking the error
// only after using the router.
func R6U() http.Handler {
	api, err := newUncheckedAPI()
	root := chi.NewRouter()
	root.Mount("/api", api)
	if err != nil {
		panic(err)
	}
	return root
}
