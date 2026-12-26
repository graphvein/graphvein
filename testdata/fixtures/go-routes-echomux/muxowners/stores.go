package muxowners

import (
	"net/http"

	"github.com/gorilla/mux"
)

type page struct {
	Items []string
	Rows  int
	Count int
	Mark  any
}

func pages(n int, all map[string]page) (page, []page) {
	p := page{Items: nil, Rows: n}
	p.Items, p.Count = append(p.Items, "a"), n
	p.Rows++
	list := []page{{Rows: n}, {Rows: n + 1}}
	_ = map[string]*page{"a": {Rows: n}}
	q := &p.Items
	_ = q
	return p, list
}

func outside(m http.Handler) *http.Server {
	s := &http.Server{}
	s.Handler, s.Addr = m, ":0"
	return s
}

// lacks: marked returns a page, which no syntax of this function says.
func lacks(m any) {
	p := marked()
	p.Mark, p.Count = m, 1
}

func marked() *page { return &page{} }

func promote(o *Outer, root *mux.Router) {
	o.Up, _ = root.PathPrefix("/pb").Subrouter(), 0
}

func alias(a *AliasName, root *mux.Router) {
	a.Ali, _ = root.PathPrefix("/ab").Subrouter(), 0
}

func switched(v any, root *mux.Router) {
	switch s := v.(type) {
	case *Switched:
		s.Swi, _ = root.PathPrefix("/sb").Subrouter(), 0
	}
}

func convert(t *Twin, root *mux.Router) {
	t.Con, _ = root.PathPrefix("/cb").Subrouter(), 0
}

func generic[T any](g *Generic[T], root *mux.Router) {
	g.Gen, _ = root.PathPrefix("/gb").Subrouter(), 0
}
