package main

import "net/http"

func main() {
	http.HandleFunc("GET /invoices", list)
	http.ListenAndServe(":8080", nil)
}

func list(w http.ResponseWriter, r *http.Request) {}
