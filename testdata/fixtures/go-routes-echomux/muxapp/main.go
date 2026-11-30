package muxapp

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

func list(w http.ResponseWriter, r *http.Request) {}
func show(w http.ResponseWriter, r *http.Request) {}

type server struct{}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {}

// Serve builds the mux router (GM-K2) and serves it.
func Serve() error {
	r := mux.NewRouter()
	r = r.StrictSlash(true)
	r.UseEncodedPath()
	r.SkipClean(false)
	r.HandleFunc("/users", list).Methods("GET", "post")
	r.Handle("/server", &server{})
	r.Path("/path").HandlerFunc(show).Methods(http.MethodDelete).Name("path")
	r.HandleFunc("/items/{id:[0-9]+}", show)
	r.HandleFunc("/rest/{rest:.*}", show)
	r.HandleFunc("/file.{ext}", show)
	r.HandleFunc("/host", show).Host("example.com")
	r.HandleFunc("/query", show).Queries("q", "{q}")
	r.HandleFunc("/dyn", show).Methods(os.Getenv("METHOD"))
	r.HandleFunc("/{name}", show).Methods("PUT")
	r.HandleFunc("/shadowed", show).Methods("PUT")
	r.HandleFunc("/free", show).Methods("PATCH")

	api := r.PathPrefix("/api/").Subrouter()
	api.HandleFunc("/campaigns/", list)
	api.HandleFunc("/campaigns/{id}", show).Methods("GET")
	register(api)
	v2 := api.PathPrefix("/v2").Subrouter()
	v2.HandleFunc("/things", list)
	cond := r.PathPrefix("/cond").Methods("GET").Subrouter()
	cond.HandleFunc("/x", list)

	r.PathPrefix("/static/").Handler(http.FileServer(http.Dir("static")))
	r.PathPrefix("/part").HandlerFunc(show)
	return http.ListenAndServe(":8080", r)
}

// register registers on a router parameter (GM-O2).
func register(r *mux.Router) {
	r.HandleFunc("/registered", show).Methods("POST")
}

type holder struct{ h http.Handler }

// build stores its router in a field (escaped_router): its routes keep
// unknown-prefix entries, and GM-C2 still orders them.
func (s *holder) build() {
	r := mux.NewRouter()
	r.HandleFunc("/{any}", show)
	r.HandleFunc("/hidden", show)
	s.h = r
}
