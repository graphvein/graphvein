package main

import (
	"net/http"

	"github.com/gorilla/mux"

	"example.com/awayshared/paths"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := mux.NewRouter()
	api := r.PathPrefix(paths.Prefix).Subrouter()
	api.HandleFunc("/x", h)
	r.HandleFunc(paths.Health, h)
	http.ListenAndServe(":8080", r)
}
