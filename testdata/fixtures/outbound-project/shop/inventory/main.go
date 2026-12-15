// Package main is the inventory service: the routes the orders service
// calls.
package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", h)
	mux.HandleFunc("GET /health", h)
	mux.HandleFunc("GET /prices", h)
	mux.HandleFunc("GET /things/{id}", h)
	other := http.NewServeMux()
	other.HandleFunc("GET /things/{name}", h)
	go http.ListenAndServe(":8090", other)
	http.ListenAndServe(":8080", mux)
}
