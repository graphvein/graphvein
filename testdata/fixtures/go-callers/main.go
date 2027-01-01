package main

import "example.com/callers/web"

// CW-3: the exported variable is the caller; CW-5: the file stands for a
// name without a record.
var Started = start()
var count = start()
var First, second = start(), other()
var Later = func() int { return start() }

func start() int { return 1 }
func other() int { return 2 }

// HV-2 in a package value: CmdRun hands run to Command.Action, in a nested
// literal too.
var CmdRun = &web.Command{Name: "run", Action: run, Sub: []*web.Command{{Name: "sub", Action: (sub)}}}
var hidden = web.Command{Action: hiddenAction}

func run() error          { return nil }
func sub() error          { return nil }
func hiddenAction() error { return nil }

type server struct {
	base
	hook web.Handler
}

func (s *server) list(ctx *web.Context) {}

// Key is the name of a page.
const Key = "home"

type base struct{}

func (base) edit(ctx *web.Context) {}

func home(ctx *web.Context)           {}
func show(ctx *web.Context)           {}
func generic[T any](v T)              {}
func apply(f func(int), v any)        {}
func guard(h web.Handler) web.Handler { return h }

func register(r *web.Router, p web.Pinger) {
	s := &server{hook: home}                                            // HV-2
	r.Get("/", home, guard(show))                                       // HV-1, HV-1 inside another call
	r.Get("/list", s.list, s.edit)                                      // HV-1: method values, one promoted
	r.Get("/ping", web.Ping)                                            // HV-1: another package
	r.Get("/convert", web.Handler(home))                                // HV-1: a conversion takes it
	r.Methods(map[string]web.Handler{"GET": home}, []web.Handler{show}) // HV-2
	apply(generic[int], nil)                                            // HV-1: an instance of a generic function

	_ = map[string]web.Handler{Key: home}                                     // HV-2: a key of a map is no name of what takes it
	_ = web.Table{Key: show}                                                  // HV-2: nor one of a named map
	_ = []web.Command{{Handle: home, Name: Key}, {Run: web.Hooks{Key: show}}} // HV-2: a field of an element

	r.Get("/pong", p.Pong) // HV-U: a method of an interface
	r.Get("/hook", s.hook) // HV-U: a field may hold any function
	local := home
	r.Get("/local", local) // HV-U: a variable may hold any function
	home := func(*web.Context) {}
	r.Get("/shadow", home)               // HV-U: the name is a variable here
	apply(nil, (*server).list)           // HV-U: a method expression
	defer func() { apply(nil, start) }() // HV-1 in a function literal
}

func main() {
	register(&web.Router{}, nil)
	_, _, _, _ = Started, count, First, second
	_, _, _ = Later, CmdRun, hidden
}
