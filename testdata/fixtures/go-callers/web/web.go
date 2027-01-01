// Package web takes handlers.
package web

type Context struct{ Name string }

type Handler func(*Context)

type Router struct{}

func (r *Router) Get(path string, handlers ...Handler)            {}
func (r *Router) Methods(m map[string]Handler, list ...[]Handler) {}

type Command struct {
	Name   string
	Action func() error
	Handle Handler
	Run    Hooks
	Sub    []*Command
}

// Table and Hooks take handlers by name.
type Table map[string]Handler

type Hooks map[string]Handler

func Ping(ctx *Context) {}

type Pinger interface{ Pong(*Context) }
