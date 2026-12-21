package muxreview

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Repro V6 of the second T126 review and its GR-O5 form: a constructor
// called twice makes two routers. Refused (escaped_router, "router used
// outside the function that makes it"). ServeOnce's factory runs once per
// run of its caller: its route keeps /once/x.

type Twice struct{ TwiceR *mux.Router }

func newTwice() *Twice {
	s := &Twice{}
	s.TwiceR = mux.NewRouter()
	return s
}

func ServeTwice() error {
	a := newTwice()
	b := newTwice()
	a.TwiceR.HandleFunc("/twice", flipped)
	return http.ListenAndServe(":8080", b.TwiceR)
}

func newFactory() *mux.Router {
	r := mux.NewRouter()
	return r
}

func ServeFactory() error {
	a := newFactory()
	b := newFactory()
	a.HandleFunc("/factory", flipped)
	return http.ListenAndServe(":8080", b)
}

func newOnce() *mux.Router {
	r := mux.NewRouter()
	return r
}

func ServeOnce() error {
	r := newOnce()
	r.HandleFunc("/once/x", flipped)
	return http.ListenAndServe(":8080", r)
}
