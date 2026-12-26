package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func main() {
	r := setupRouter()
	http.ListenAndServe(":8080", r)
}

func setupRouter() *mux.Router {
	r := mux.NewRouter()
	r.HandleFunc("/mux/factory", h).Methods("GET")
	return r
}

func h(w http.ResponseWriter, r *http.Request) {}
