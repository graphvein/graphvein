// Package muxgeneric holds the router field a generic function of another
// package may store into (row GR-F1, T126 review 3).
package muxgeneric

import (
	"net/http"

	"example.com/echomux/muxgeneric/set"

	"github.com/gorilla/mux"
)

type Passed struct{ PassA, PassB *mux.Router }

func h(w http.ResponseWriter, r *http.Request) {}

func (s *Passed) routes() { s.PassA.HandleFunc("/passed", h) }

func (s *Passed) turn() { set.To(s, Passed{PassA: s.PassB, PassB: s.PassA}) }

func Serve() error {
	root := mux.NewRouter()
	s := &Passed{PassA: root.PathPrefix("/psa").Subrouter(), PassB: root.PathPrefix("/psb").Subrouter()}
	s.turn()
	s.routes()
	return http.ListenAndServe(":8080", root)
}
