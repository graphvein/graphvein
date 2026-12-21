package muxreview

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Repros V1 and V4 of the second T126 review (rows GR-F1, GR-F2): field
// writes the kept syntax does not hold, and an owner call under defer.

type Flip struct {
	FlipRoot *mux.Router
	FlipOne  *mux.Router
	FlipTwo  *mux.Router
}

func flipped(w http.ResponseWriter, r *http.Request) { w.Write([]byte("flipped")) }

// ServeFlip: flip (flip.go, a file with no router call) swaps the two
// fields; mux serves /two/flip. Refused (RN-stores).
func ServeFlip() error {
	root := mux.NewRouter()
	s := &Flip{FlipRoot: root, FlipOne: root.PathPrefix("/one").Subrouter(), FlipTwo: root.PathPrefix("/two").Subrouter()}
	flip(s)
	s.FlipOne.HandleFunc("/flip", flipped)
	return http.ListenAndServe(":8080", s.FlipRoot)
}

type Tuple struct {
	TupleRoot *mux.Router
	TupleR    *mux.Router
}

// ServeTuple: a tuple assignment in a gated file; mux serves /tb/tuple.
func ServeTuple() error {
	root := mux.NewRouter()
	s := &Tuple{TupleRoot: root, TupleR: root.PathPrefix("/ta").Subrouter()}
	var other *mux.Router
	s.TupleR, other = root.PathPrefix("/tb").Subrouter(), s.TupleR
	_ = other
	s.TupleR.HandleFunc("/tuple", flipped)
	return http.ListenAndServe(":8080", s.TupleRoot)
}

type Addr struct {
	AddrRoot *mux.Router
	AddrR    *mux.Router
}

// ServeAddr: a write through the field's address; mux serves /pb/addr.
func ServeAddr() error {
	root := mux.NewRouter()
	s := &Addr{AddrRoot: root, AddrR: root.PathPrefix("/pa").Subrouter()}
	pr := &s.AddrR
	*pr = root.PathPrefix("/pb").Subrouter()
	s.AddrR.HandleFunc("/addr", flipped)
	return http.ListenAndServe(":8080", s.AddrRoot)
}

type ShareRoutes struct{ ShareUsers *mux.Router }
type ShareAPI struct{ ShareBase *ShareRoutes }

func (a *ShareAPI) Reg() { a.ShareBase.ShareUsers.HandleFunc("/share", flipped) }

// ServeShare: share (flip.go) makes b's routes a's; mux serves /sc/share.
func ServeShare() error {
	root := mux.NewRouter()
	a := &ShareAPI{ShareBase: &ShareRoutes{}}
	b := &ShareAPI{ShareBase: &ShareRoutes{}}
	a.ShareBase.ShareUsers = root.PathPrefix("/sa").Subrouter()
	b.ShareBase.ShareUsers = root.PathPrefix("/sb").Subrouter()
	share(a, b)
	b.ShareBase.ShareUsers = root.PathPrefix("/sc").Subrouter()
	a.Reg()
	return http.ListenAndServe(":8080", root)
}

type LateRoutes struct{ LateUsers *mux.Router }
type LateAPI struct{ LateBase *LateRoutes }

func (a *LateAPI) InitLate() { a.LateBase.LateUsers.HandleFunc("/late", flipped) }

// ServeLate: the deferred owner call reads the field after the second
// write; mux serves /lb/late. Refused (V4).
func ServeLate() error {
	root := mux.NewRouter()
	initLate(root)
	return http.ListenAndServe(":8080", root)
}

func initLate(root *mux.Router) {
	api := &LateAPI{LateBase: &LateRoutes{}}
	api.LateBase.LateUsers = root.PathPrefix("/la").Subrouter()
	defer api.InitLate()
	api.LateBase.LateUsers = root.PathPrefix("/lb").Subrouter()
}
