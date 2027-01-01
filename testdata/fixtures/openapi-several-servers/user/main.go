package main

import (
	"net/http"

	"example.com/t212s/kit/router"
)

func main() {
	r := router.New()
	r.Methods("GET").Path("/t212s/users").Handler(http.HandlerFunc(list))
	http.ListenAndServe(":8081", r)
}

func list(w http.ResponseWriter, r *http.Request) {}
