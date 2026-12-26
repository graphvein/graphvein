package muxthird

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Repros of the third T126 review: stores that reach a router field without
// stating its type (stores.go), and mux's order for empty paths, string
// prefixes and several owners. Each Serve function serves one root.

func h(w http.ResponseWriter, r *http.Request) {}

// Wrapped: stores.go writes the field through a struct that embeds this one
// and selects another name on it.
type Wrapped struct{ WrapA, WrapB *mux.Router }

type App struct {
	*Wrapped
	Name string
}

func newApp(s *Wrapped) *App { return &App{Wrapped: s} }

func ServeWrapped() error {
	root := mux.NewRouter()
	s := &Wrapped{WrapA: root.PathPrefix("/wa").Subrouter(), WrapB: root.PathPrefix("/wb").Subrouter()}
	configure(s)
	s.WrapA.HandleFunc("/wrapped", h)
	return http.ListenAndServe(":8080", root)
}

// Marked: the method is declared on an alias.
type Marked struct{ MarkA *mux.Router }

type MarkedAlias = Marked

func (a *MarkedAlias) Touch() {}

func ServeMarked() error {
	root := mux.NewRouter()
	s := &Marked{MarkA: root.PathPrefix("/ma").Subrouter()}
	mark(s, root)
	s.MarkA.HandleFunc("/marked", h)
	return http.ListenAndServe(":8080", root)
}

// Defined: the method is declared on a type defined by the struct.
type Defined struct{ DefA *mux.Router }

type DefinedTwin Defined

func (d *DefinedTwin) Stamp() {}

func ServeDefined() error {
	root := mux.NewRouter()
	s := &Defined{DefA: root.PathPrefix("/da").Subrouter()}
	define(s, root)
	s.DefA.HandleFunc("/defined", h)
	return http.ListenAndServe(":8080", root)
}

// Placed: a positional literal gives the field another router.
type Placed struct{ PlaceA, PlaceB *mux.Router }

func ServePlaced() error {
	root := mux.NewRouter()
	s := &Placed{PlaceA: root.PathPrefix("/pla").Subrouter(), PlaceB: root.PathPrefix("/plb").Subrouter()}
	s = swap(s)
	s.PlaceA.HandleFunc("/placed", h)
	return http.ListenAndServe(":8080", root)
}

// Stored: the whole struct is assigned.
type Stored struct{ StoreA, StoreB *mux.Router }

func ServeStored() error {
	root := mux.NewRouter()
	s := &Stored{StoreA: root.PathPrefix("/sta").Subrouter(), StoreB: root.PathPrefix("/stb").Subrouter()}
	overwrite(s)
	s.StoreA.HandleFunc("/stored", h)
	return http.ListenAndServe(":8080", root)
}

// Reached: the whole struct is assigned through a pointer field of a value
// of unstated type.
type Reached struct{ ReachA, ReachB *mux.Router }

func ServeReached() error {
	root := mux.NewRouter()
	s := &Reached{ReachA: root.PathPrefix("/rea").Subrouter(), ReachB: root.PathPrefix("/reb").Subrouter()}
	reach(s)
	s.ReachA.HandleFunc("/reached", h)
	return http.ListenAndServe(":8080", root)
}

// Lent: a positional literal of a local type with the same fields is
// converted to the struct.
type Lent struct{ LendA, LendB *mux.Router }

func ServeLent() error {
	root := mux.NewRouter()
	s := &Lent{LendA: root.PathPrefix("/lna").Subrouter(), LendB: root.PathPrefix("/lnb").Subrouter()}
	lend(s).LendA.HandleFunc("/lent", h)
	s.LendA.HandleFunc("/kept", h)
	return http.ListenAndServe(":8080", root)
}

// Plain: whole stores of other types and of plain values store no router
// here.
type Plain struct{ PlainA *mux.Router }

func ServePlain() error {
	root := mux.NewRouter()
	s := &Plain{PlainA: root.PathPrefix("/plain").Subrouter()}
	plain()
	s.PlainA.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

// ServeStrictEmpty: under StrictSlash the refused empty path answers "/se/"
// with a redirect, before the later route.
func ServeStrictEmpty() error {
	root := mux.NewRouter().StrictSlash(true)
	s := root.PathPrefix("/se/").Subrouter()
	s.HandleFunc("", h)
	root.HandleFunc("/se/", h)
	return http.ListenAndServe(":8080", root)
}

// ServeStrictRoot: the same on a root router.
func ServeStrictRoot() error {
	root := mux.NewRouter().StrictSlash(true)
	root.HandleFunc("", h)
	root.HandleFunc("/", h).Methods("PURGE")
	return http.ListenAndServe(":8080", root)
}

// ServeNotFound: a NotFoundHandler answers every path that starts with its
// prefix's text; "/nd/x" does not.
func ServeNotFound() error {
	root := mux.NewRouter()
	api := root.PathPrefix("/nf").Subrouter()
	api.HandleFunc("/x", h)
	api.NotFoundHandler = http.HandlerFunc(h)
	docs := root.PathPrefix("/nf-docs").Subrouter()
	docs.HandleFunc("", h)
	docs.HandleFunc("/x", h)
	other := root.PathPrefix("/nd").Subrouter()
	other.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

// ServeNotFoundAlone: the subrouter with the handler has no route.
func ServeNotFoundAlone() error {
	root := mux.NewRouter()
	first := root.PathPrefix("/na").Subrouter()
	first.NotFoundHandler = http.HandlerFunc(h)
	second := root.PathPrefix("/na").Subrouter()
	second.HandleFunc("", h)
	second.HandleFunc("/z", h)
	return http.ListenAndServe(":8080", root)
}
