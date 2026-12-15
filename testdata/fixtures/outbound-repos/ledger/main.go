// Package main is the ledger service: the routes billing calls.
package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /entries", h)
	http.ListenAndServe(":8080", mux)
}
