// Package main is the billing service, another project member.
package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /invoices", h)
	mux.HandleFunc("GET /ledger", h)
	http.ListenAndServe(":8082", mux)
}
