// Package main is the catalog service behind the three gateways.
package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", h)
	mux.HandleFunc("GET /api/items/{id}", h)
	http.ListenAndServe(":8080", mux)
}
