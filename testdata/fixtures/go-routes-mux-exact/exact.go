package muxexact

import (
	"net/http"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) {}

func Serve() error {
	r := mux.NewRouter()
	// The empty path beside "/": "/ex-items" and "/ex-items/".
	items := r.PathPrefix("/ex-items").Subrouter()
	items.HandleFunc("", h)
	items.HandleFunc("/", h)
	// The slash form first.
	users := r.PathPrefix("/ex-users").Subrouter()
	users.HandleFunc("/", h).Methods("GET")
	users.HandleFunc("", h).Methods("GET")
	// A variable takes no slash, a static path no other form.
	r.HandleFunc("/ex/{name}", h)
	r.HandleFunc("/ex/list/", h)
	r.HandleFunc("/ex/taken", h)
	// The empty path below "/ex-api/" matches nothing.
	api := r.PathPrefix("/ex-api/").Subrouter()
	api.HandleFunc("", h)
	r.HandleFunc("/ex-api/", h)
	// Nor does the empty path of a root router.
	r.HandleFunc("", h)
	r.HandleFunc("/", h)
	// A subtree route does not take its prefix without the slash.
	r.PathPrefix("/ex-files/").Handler(http.HandlerFunc(h))
	r.HandleFunc("/ex-files", h)
	return http.ListenAndServe(":8080", r)
}
