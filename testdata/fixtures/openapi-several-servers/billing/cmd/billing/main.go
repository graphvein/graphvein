package main

import (
	"net/http"

	"example.com/t212s/kit/router"
)

func main() {
	r := router.New()
	r.Methods("GET").Path("/t212s/invoices").Handler(http.HandlerFunc(list))
	http.ListenAndServe(":8082", r)
}

func list(w http.ResponseWriter, r *http.Request) {}
