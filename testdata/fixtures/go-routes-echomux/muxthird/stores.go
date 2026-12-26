package muxthird

import "github.com/gorilla/mux"

// configure writes a promoted field; Name is a field of the wrapper.
func configure(s *Wrapped) {
	app := newApp(s)
	app.Name = "x"
	app.WrapA = app.WrapB
}

func sameMarked(s *Marked) *Marked { return s }

func mark(s *Marked, root *mux.Router) {
	t := sameMarked(s)
	t.Touch()
	t.MarkA, _ = root.PathPrefix("/mb").Subrouter(), 0
}

func twin(s *Defined) *DefinedTwin { return (*DefinedTwin)(s) }

func define(s *Defined, root *mux.Router) {
	t := twin(s)
	t.Stamp()
	t.DefA, _ = root.PathPrefix("/db").Subrouter(), 0
}

func swap(s *Placed) *Placed { return &Placed{s.PlaceB, s.PlaceA} }

func overwrite(s *Stored) { *s = Stored{s.StoreB, s.StoreA} }

type pair struct{ left, right *mux.Router }

type settings struct{ Title, Count *string }

func load() *settings { return &settings{Title: new(string), Count: new(string)} }

// Reached: a store through a field that points to the struct.
type holder struct{ Inner *Reached }

func held(s *Reached) *holder { return &holder{Inner: s} }

func reach(s *Reached) {
	t := held(s)
	*t.Inner = Reached{ReachA: s.ReachB, ReachB: s.ReachA}
}

func reachCopy(s *Reached, v Reached) {
	t := held(s)
	*t.Inner = v
}

// lend stores through a local type with the struct's own fields.
func lend(s *Lent) *Lent {
	type local struct{ LendA, LendB *mux.Router }
	return (*Lent)(&local{s.LendB, s.LendA})
}

// atLeast stores into a number: its constraint allows no struct.
func atLeast[T int | ~int64](p *T, low T) {
	if *p < low {
		*p = low
	}
}

type level string

type levels []level

type index map[string][]level

func titles() *[]*settings { return new([]*settings) }

func plain() {
	type entry struct {
		key   level
		count *int
	}
	_ = entry{"a", new(int)}
	_ = []entry{{"b", new(int)}, {"c", nil}}
	_ = index{"k": {level("a"), "b"}}
	list := titles()
	*list = append(*list, load())
	set := func(field func() *string, name string) { *field() = name }
	set(func() *string { return load().Title }, "t")
	c := load()
	*c.Title = *load().Count
	p := pair{nil, nil}
	q := &p
	*q = pair{p.right, p.left}
	n := new(int)
	*n = 1
	var l level = "a"
	m := &l
	*m = l
	_ = levels{l, "b"}
	_ = []struct {
		name string
		n    int
	}{{"a", *n}}
}
