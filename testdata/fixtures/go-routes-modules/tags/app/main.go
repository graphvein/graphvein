package main

import (
	"net/http"

	"github.com/gorilla/mux"

	"example.com/tagsshared/paths"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := mux.NewRouter()
	r.HandleFunc(paths.Same, h)
	r.HandleFunc(localSame, h)
	r.HandleFunc(paths.Health, h)
	r.HandleFunc(local, h)
	r.PathPrefix(paths.Prefix).Subrouter().HandleFunc("/x", h)
	http.ListenAndServe(":8080", r)
}
