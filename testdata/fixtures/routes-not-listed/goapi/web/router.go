// Package web wraps chi in a type of its own.
package web

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// Router holds a chi router and the prefix of the current group.
type Router struct {
	mux    *chi.Mux
	prefix string
}

// New makes a router.
func New() *Router { return &Router{mux: chi.NewRouter()} }

func (r *Router) full(pattern string) string { return r.prefix + pattern }

// Methods registers one handler for several methods (UR-1).
func (r *Router) Methods(methods, pattern string, h ...any) {
	handler := last(h)
	path := r.full(pattern)
	for _, method := range strings.Split(methods, ",") {
		r.mux.With().Method(method, path, handler)
	}
}

// Get hands its path on (UR-2).
func (r *Router) Get(pattern string, h ...any) { r.Methods("GET", pattern, h...) }

// Group calls fn below a prefix: it registers nothing itself.
func (r *Router) Group(pattern string, fn func()) {
	before := r.prefix
	r.prefix += pattern
	fn()
	r.prefix = before
}

// Combo keeps the path for several methods.
type Combo struct {
	r       *Router
	pattern string
}

// Combo makes one.
func (r *Router) Combo(pattern string) *Combo { return &Combo{r, pattern} }

// Post hands the path of its field on (UR-2).
func (c *Combo) Post(h ...any) *Combo {
	c.r.Methods("POST", c.pattern, h...)
	return c
}

func last(h []any) http.HandlerFunc {
	f, _ := h[len(h)-1].(http.HandlerFunc)
	return f
}
