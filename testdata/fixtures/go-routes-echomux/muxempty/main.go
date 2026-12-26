package muxempty

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Empty paths on mux routes (row GM-R3): served at exactly the subrouter's
// prefix, and never where the joined prefix is empty or ends in "/".

func list(w http.ResponseWriter, r *http.Request)   {}
func create(w http.ResponseWriter, r *http.Request) {}
func one(w http.ResponseWriter, r *http.Request)    {}
func never(w http.ResponseWriter, r *http.Request)  {}

// Serve: /items, /items/{id}, /items/{id}/parts and /teams/{team:[a-z]+}.
func Serve() error {
	r := mux.NewRouter()
	r.HandleFunc("", never)
	items := r.PathPrefix("/items").Subrouter()
	items.HandleFunc("", list).Methods(http.MethodGet)
	items.Handle("", http.HandlerFunc(create)).Methods(http.MethodPost)
	item := items.PathPrefix("/{id}").Subrouter()
	item.HandleFunc("", one).Methods(http.MethodGet)
	parts := item.PathPrefix("/parts").Subrouter()
	parts.Path("").HandlerFunc(list).Methods(http.MethodGet)
	team := r.PathPrefix("/teams/{team:[a-z]+}").Subrouter()
	team.HandleFunc("", one).Methods(http.MethodGet)
	// Never matched: the prefix ends in "/", or joins to nothing.
	slash := r.PathPrefix("/slash/").Subrouter()
	slash.HandleFunc("", never)
	root := r.PathPrefix("/").Subrouter()
	root.HandleFunc("", never)
	return http.ListenAndServe(":8080", r)
}

// ServeStrict: the same rule with StrictSlash, UseEncodedPath and
// SkipClean.
func ServeStrict() error {
	r := mux.NewRouter().StrictSlash(true)
	strict := r.PathPrefix("/strict").Subrouter()
	strict.HandleFunc("", list).Methods(http.MethodGet)
	return http.ListenAndServe(":8080", r)
}

func ServeEncoded() error {
	r := mux.NewRouter().UseEncodedPath().SkipClean(true)
	encoded := r.PathPrefix("/encoded").Subrouter()
	encoded.HandleFunc("", list).Methods(http.MethodGet)
	return http.ListenAndServe(":8080", r)
}

// ServeOrder: the earlier catch-all takes the empty path registered below
// its prefix afterwards (GM-C2), not the one registered before it.
func ServeOrder() error {
	r := mux.NewRouter()
	early := r.PathPrefix("/early").Subrouter()
	early.HandleFunc("", list).Methods(http.MethodGet)
	r.PathPrefix("/late").HandlerFunc(never)
	late := r.PathPrefix("/late").Subrouter()
	late.HandleFunc("", list).Methods(http.MethodGet)
	return http.ListenAndServe(":8080", r)
}

// Configured serves below a prefix the code does not fix: its routes get
// unknown-prefix entries that name the PathPrefix call, never a path.
func Configured(subpath string) error {
	r := mux.NewRouter()
	site := r.PathPrefix(subpath).Subrouter()
	site.HandleFunc("/ping", list).Methods(http.MethodGet)
	api := site.PathPrefix("/api").Subrouter()
	api.HandleFunc("", list).Methods(http.MethodGet)
	api.HandleFunc("/users/{id}", one).Methods(http.MethodGet)
	return http.ListenAndServe(":8080", r)
}
