// Package api makes the production router.
package api

import "net/http"

// New returns the router cmd/app serves.
func New() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders", list)
	return mux
}

func list(w http.ResponseWriter, r *http.Request) {}
