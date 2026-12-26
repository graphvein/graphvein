// Package portal serves its routers behind a prefix that is taken off before
// they see the request (UP-23).
package portal

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gorilla/mux"

	"example.com/shop/config"
)

func h(w http.ResponseWriter, r *http.Request) {}

func log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

// stripPrefix only takes the prefix off (payload row RW-strip).
func stripPrefix(prefix string, h http.Handler) http.Handler {
	if prefix == "" || prefix == "/" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, prefix)
		if p == "" {
			http.Redirect(w, r, prefix+"/", http.StatusMovedPermanently)
			return
		}
		r2 := new(http.Request)
		*r2 = *r
		r2.URL = new(url.URL)
		*r2.URL = *r.URL
		r2.URL.Path = p
		h.ServeHTTP(w, r2)
	})
}

// rewrite does something else to the path, so it is no such function.
func rewrite(prefix string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = prefix + r.URL.Path
		h.ServeHTTP(w, r)
	})
}

// NewHandler returns the router behind the project's own function; its
// caller, not this package, decides where it is served.
func NewHandler(cfg config.Config) (http.Handler, error) {
	r := mux.NewRouter()
	r.HandleFunc("/tickets/open", h).Methods("GET")
	return stripPrefix(cfg.BaseURL, r), nil
}

// Rewritten has no known path behind the function.
func Rewritten(cfg config.Config) (http.Handler, error) {
	r := mux.NewRouter()
	r.HandleFunc("/tickets/rewritten", h)
	return rewrite(cfg.BaseURL, r), nil
}

// Standard is served behind net/http's own function.
func Standard() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /tickets/closed", h)
	return m
}

// Own is served behind the project's function.
func Own() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /tickets/archive", h)
	return m
}

// Fixed is served behind a prefix the code fixes: its paths are full.
func Fixed() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /tickets/fixed", h)
	return m
}

// Serve starts them.
func Serve(cfg config.Config) {
	http.ListenAndServe(":9301", http.StripPrefix(cfg.BaseURL, log(Standard())))
	http.ListenAndServe(":9302", stripPrefix(cfg.BaseURL+"/portal", Own()))
	http.ListenAndServe(":9303", stripPrefix("/fixed", Fixed()))
}
