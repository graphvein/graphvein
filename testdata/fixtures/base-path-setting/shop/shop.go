// Package shop registers gorilla/mux and net/http routes behind a setting.
package shop

import (
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/mux"

	"example.com/shop/config"
)

func h(w http.ResponseWriter, r *http.Request) {}

var base = ""

// Mux writes the package's variable in front of every path (UP-12). The
// second route of an equal path is shadowed by the first one (GM-C2).
func Mux() http.Handler {
	base = os.Getenv("BASE_URL")
	r := mux.NewRouter()
	r.HandleFunc(base+"/cart/items/{id}", h).Methods(http.MethodGet)
	r.HandleFunc(base+"/cart/items", h).Methods(http.MethodPost)
	r.HandleFunc(base+"/cart/items/last", h).Methods(http.MethodGet)
	r.HandleFunc(base+"/healthz", h)
	r.PathPrefix(base + "/static/files/").Handler(http.HandlerFunc(h))
	return r
}

// Below has the setting in front of a subrouter's known start (UP-1).
func Below(cfg config.Config) http.Handler {
	r := mux.NewRouter()
	v1 := r.PathPrefix(cfg.BaseURL + "/v1").Subrouter()
	v1.HandleFunc("/stock/{item}", h).Methods(http.MethodPut)
	return r
}

// Outer hands the routes below the setting and /inner to another mux (UP-2).
func Outer(cfg config.Config) http.Handler {
	inner := http.NewServeMux()
	inner.HandleFunc("GET /stock/levels", h)
	m := http.NewServeMux()
	m.Handle(cfg.BaseURL+"/inner/", http.StripPrefix(cfg.BaseURL+"/inner", inner))
	return m
}

// ServeMux has a method in front of the setting, or none.
func ServeMux(cfg config.Config) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET "+cfg.BaseURL+"/orders/recent", h)
	m.HandleFunc(cfg.BaseURL+"/orders/export", h)
	trimmed := strings.TrimSuffix(cfg.BaseURL, "/")
	m.HandleFunc("POST "+trimmed+"/orders/new", h)
	return m
}

// Refused holds the forms no row reads: two values, a value behind a known
// path, a path joined into the value's last segment, a value alone and a
// path that climbs out.
func Refused(a, b string) http.Handler {
	r := mux.NewRouter()
	r.HandleFunc(a+b+"/two/values", h)
	r.HandleFunc("/api/"+a+"/behind/known", h)
	r.HandleFunc(a+"glued/path", h)
	r.HandleFunc(a, h)
	r.HandleFunc(a+"/x/"+b, h)
	return r
}

// Serve starts them.
func Serve(cfg config.Config) {
	http.ListenAndServe(":9101", Mux())
	http.ListenAndServe(":9102", ServeMux(cfg))
	http.ListenAndServe(":9104", Below(cfg))
	http.ListenAndServe(":9105", Outer(cfg))
	http.ListenAndServe(":9103", Refused(cfg.BaseURL, cfg.Second))
}
