package muxreview

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Repro V2 of the second T126 review (GM-C2's call order): a deferred
// call runs after the function's other statements, so the prefix route
// registered by the plain call answers /dapi/x first. Refused
// (route_shadowed).

func prefixed(w http.ResponseWriter, r *http.Request)  { w.Write([]byte("prefix")) }
func specified(w http.ResponseWriter, r *http.Request) { w.Write([]byte("specific")) }

func addPrefix(r *mux.Router)   { r.PathPrefix("/dapi").HandlerFunc(prefixed) }
func addSpecific(r *mux.Router) { r.HandleFunc("/dapi/x", specified).Methods(http.MethodGet) }

func initDeferred(r *mux.Router) {
	defer addSpecific(r)
	addPrefix(r)
}

func ServeDeferred() error {
	root := mux.NewRouter()
	initDeferred(root)
	return http.ListenAndServe(":8080", root)
}
