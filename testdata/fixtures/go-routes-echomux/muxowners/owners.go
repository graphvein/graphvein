package muxowners

import (
	"net/http"

	"github.com/gorilla/mux"

	"example.com/echomux/muxowners/other"
)

// Owners of field stores (rows GR-F1, RN-owners). Each Serve function
// reads one router field; stores.go stores into a field of the same name.

func h(w http.ResponseWriter, r *http.Request) {}

// Keyed: every other store of Items is into a type the syntax states.
type Keyed struct {
	KeyedRoot *mux.Router
	Items     *mux.Router
}

func ServeKeyed() error {
	root := mux.NewRouter()
	s := &Keyed{KeyedRoot: root}
	s.Items = root.PathPrefix("/keyed").Subrouter()
	s.Items.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", s.KeyedRoot)
}

// Elided: elided elements of slices and maps of a stated type.
type Elided struct{ Rows *mux.Router }

func ServeElided() error {
	root := mux.NewRouter()
	s := &Elided{Rows: root.PathPrefix("/elided").Subrouter()}
	s.Rows.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

// Outside: a store into a type of a package outside the repository, and
// one in a package that never imports this one (apart).
type Outside struct{ Handler *mux.Router }

func ServeOutside() error {
	root := mux.NewRouter()
	s := &Outside{Handler: root.PathPrefix("/outside").Subrouter()}
	s.Handler.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

type Apart struct{ Far *mux.Router }

func ServeApart() error {
	root := mux.NewRouter()
	s := &Apart{Far: root.PathPrefix("/apart").Subrouter()}
	s.Far.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

// Lacks: the store's owner has no stated type, but another name selected
// on it is neither a field nor a method of Lacks.
type Lacks struct{ Mark *mux.Router }

func ServeLacks() error {
	root := mux.NewRouter()
	s := &Lacks{Mark: root.PathPrefix("/lacks").Subrouter()}
	s.Mark.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

// Tested: a _test.go file's store is not in the served program.
type Tested struct{ Tst *mux.Router }

func ServeTested() error {
	root := mux.NewRouter()
	s := &Tested{Tst: root.PathPrefix("/tested").Subrouter()}
	s.Tst.HandleFunc("/x", h)
	return http.ListenAndServe(":8080", root)
}

// Refused below: the store may be into the field read.

// Promoted: the store goes through a struct that embeds the field's.
type Promoted struct{ Up *mux.Router }
type Outer struct{ *Promoted }

func ServePromoted() error {
	root := mux.NewRouter()
	s := &Promoted{Up: root.PathPrefix("/pa").Subrouter()}
	promote(&Outer{s}, root)
	s.Up.HandleFunc("/promoted", h)
	return http.ListenAndServe(":8080", root)
}

// Aliased: the store's owner type is an alias.
type Aliased struct{ Ali *mux.Router }
type AliasName = Aliased

func ServeAliased() error {
	root := mux.NewRouter()
	s := &Aliased{Ali: root.PathPrefix("/aa").Subrouter()}
	alias(s, root)
	s.Ali.HandleFunc("/aliased", h)
	return http.ListenAndServe(":8080", root)
}

// Switched: the owner is a type switch variable.
type Switched struct{ Swi *mux.Router }

func ServeSwitched() error {
	root := mux.NewRouter()
	s := &Switched{Swi: root.PathPrefix("/sa").Subrouter()}
	switched(s, root)
	s.Swi.HandleFunc("/switched", h)
	return http.ListenAndServe(":8080", root)
}

// Converted: the owner's named type has the same fields.
type Converted struct{ Con *mux.Router }
type Twin struct{ Con *mux.Router }

func ServeConverted() error {
	root := mux.NewRouter()
	s := &Converted{Con: root.PathPrefix("/ca").Subrouter()}
	convert((*Twin)(s), root)
	s.Con.HandleFunc("/converted", h)
	return http.ListenAndServe(":8080", root)
}

// Generic: the owner is a type parameter's value.
type Generic[T any] struct{ Gen *mux.Router }

func ServeGeneric() error {
	root := mux.NewRouter()
	s := &Generic[int]{Gen: root.PathPrefix("/ga").Subrouter()}
	generic(s, root)
	s.Gen.HandleFunc("/generic", h)
	return http.ListenAndServe(":8080", root)
}

// Foreign: another package of the module stores into the field.
func ServeForeign() error {
	root := mux.NewRouter()
	s := &other.Foreign{For: root.PathPrefix("/fa").Subrouter()}
	other.Store(s, root)
	s.For.HandleFunc("/foreign", h)
	return http.ListenAndServe(":8080", root)
}
