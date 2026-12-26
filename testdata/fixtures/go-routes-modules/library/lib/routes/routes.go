package routes

import (
	"net/http"

	"github.com/gorilla/mux"

	"example.com/libshared/paths"
)

func h(w http.ResponseWriter, r *http.Request) {}

// Serve is run by the program of the module app, whose go.mod builds
// another copy of paths.
func Serve() error {
	r := mux.NewRouter()
	r.PathPrefix(paths.Prefix).Subrouter().HandleFunc("/x", h)
	r.HandleFunc(paths.Prefix+"/health", h)
	return http.ListenAndServe(":8080", r)
}
