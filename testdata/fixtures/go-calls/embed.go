package calls

import (
	"net/http"

	"example.test/calls/sub"
)

type Shallow struct {
	*Deep
	Base
}

type Deep struct{ Deepest }

type Deepest struct{}

func (Deepest) Ping() {}

func (Deepest) Low() {}

func (d *Deep) Mid() {}

func Depth(s Shallow) {
	s.Ping()
	s.Low()
	s.Mid()
	s.Deepest.Ping()
	s.Inner.Run()
}

type Client struct {
	http.Client
	Mid struct{ Deepest }
}

type Beneath struct {
	http.Client
	Deep
}

func Foreign(c Client, b Beneath) {
	b.Low()
	b.Deepest.Low()
	c.Mid.Low()
}

func Beside(b Beneath) { b.Mid() }

type Hook struct {
	Base
	Ping func()
}

func Field(h Hook) {
	h.Ping()
	h.Run()
}

// Outer has sub's unexported secret at depth 1 and Deepest's at depth 2.
type Outer struct {
	sub.Store
	Wrap
}

type Wrap struct{ Keeper }

type Keeper struct{ state B }

func (Keeper) secret() {}

func Unexported(o Outer) {
	o.secret()
	o.state.Run()
}

type Alias = Deepest

type Many2 struct {
	*Base
	Alias
	Box[int]
}

func Forms(m Many2) {
	m.Base.Ping()
	m.Alias.Ping()
	m.Low()
	m.Get()
	m.Box.Get()
}

type Logger interface{ Log() Deepest }

type Loud interface {
	Logger
	Shout()
}

type WithInterface struct {
	Loud
	Next *Under
}

type Under struct{ Logs }

type Logs struct{}

func (Logs) Log() {}

type Mixed struct {
	Loud
	Under
}

func Interface(w WithInterface, m Mixed) {
	w.Log().Low()
	w.Shout()
	m.Log()
	w.Next.Log()
}

type Ring struct {
	*Ring2
	Base
}

type Ring2 struct{ *Ring }

func Cycle(r Ring2) { r.Ping() }
