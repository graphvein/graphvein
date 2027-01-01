package api

import (
	"net/http"

	"example.com/t212/kit/router"
)

// Handler registers the routes on a router Graphvein does not read.
func Handler() http.Handler {
	r := router.New()
	r.Methods("GET").Path("/t212/login").Handler(http.HandlerFunc(login))
	r.Methods("GET").Path("/t212/cards").Handler(http.HandlerFunc(cards))
	r.Methods("DELETE").Path("/t212/cards/{id}").Handler(http.HandlerFunc(cards))
	return r
}

func login(w http.ResponseWriter, r *http.Request) {}

func cards(w http.ResponseWriter, r *http.Request) {}
