package muxapp

import (
	"net/http"

	"github.com/gorilla/mux"
)

// unrun holds registrations the oracle does not run (this file is not
// copied into the oracle's module): mux panics on a capture group in a
// variable regexp, and never matches one that does not compile (GM-P1,
// T108).
func unrun() error {
	r := mux.NewRouter()
	r.HandleFunc("/cap/{id:(a|b)}", show)
	r.HandleFunc("/bad/{id:a**}", show)
	return http.ListenAndServe(":8080", r)
}
