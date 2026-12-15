// Package main is the billing service, behind nginx's upstream group.
package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /invoices", h)
	mux.HandleFunc("GET /re/{x}", h)
	http.ListenAndServe(":9000", mux)
}
