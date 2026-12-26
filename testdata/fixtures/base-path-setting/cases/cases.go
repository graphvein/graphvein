// Package cases holds servers whose values stand in more than one place, or
// hold more than one thing (the review of T150). Each function is one server;
// the names say what the entry of its routes must not claim.
package cases

import (
	"net/http"
	"path"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/mux"

	"example.com/shop/config"
)

func h(w http.ResponseWriter, r *http.Request) {}
func g(c *gin.Context)                         {}

// StripAgain takes a known prefix off below the value: it stays in the path.
func StripAgain(cfg config.Config) {
	r := chi.NewRouter()
	r.Get("/n/one", h)
	http.ListenAndServe(":9501", http.StripPrefix(cfg.BaseURL, http.StripPrefix("/fixed", r)))
}

// StripAbove has the known prefix in front of the value.
func StripAbove(cfg config.Config) {
	r := chi.NewRouter()
	r.Get("/n/two", h)
	http.ListenAndServe(":9502", http.StripPrefix("/fixed", http.StripPrefix(cfg.BaseURL, r)))
}

// StripTwoValues has two values: no entry.
func StripTwoValues(cfg config.Config) {
	r := chi.NewRouter()
	r.Get("/n/three", h)
	http.ListenAndServe(":9503", http.StripPrefix(cfg.BaseURL, http.StripPrefix(cfg.Second, r)))
}

// StripSlash takes the leading "/" of every path off: nothing is served.
func StripSlash(cfg config.Config) {
	r := chi.NewRouter()
	r.Get("/n/four", h)
	http.ListenAndServe(":9504", http.StripPrefix(cfg.BaseURL+"/", r))
}

// Climb has a known path that leaves the value again.
func Climb(cfg config.Config) {
	r := mux.NewRouter()
	r.HandleFunc(path.Join(cfg.BaseURL+"/..", "/n/five"), h)
	http.ListenAndServe(":9505", r)
}

// Nested has a value above another one: Help asks for the whole path.
func Nested(cfg config.Config) {
	r := chi.NewRouter()
	r.Route(cfg.BaseURL+"/v1", func(r chi.Router) {
		r.Get(cfg.Second+"/n/six", h)
	})
	http.ListenAndServe(":9506", r)
}

// NestedGin is the same with gin groups.
func NestedGin(cfg config.Config) {
	r := gin.New()
	outer := r.Group(cfg.BaseURL + "/v1")
	outer.GET(cfg.Second+"/n/seven", g)
	http.ListenAndServe(":9507", r)
}

// Rewritten gives one name two values.
func Rewritten(cfg config.Config) {
	r := chi.NewRouter()
	base := cfg.BaseURL
	r.Get(base+"/n/eight", h)
	base = cfg.Second
	r.Get(base+"/n/nine", h)
	http.ListenAndServe(":9508", r)
}

// Stored writes the setting between two routes.
func Stored(cfg config.Config) {
	r := chi.NewRouter()
	r.Get(cfg.Third+"/n/ten", h)
	cfg.Third = cfg.Second
	r.Get(cfg.Third+"/n/eleven", h)
	http.ListenAndServe(":9509", r)
}

// Looped has one segment that a loop gives, not a base path.
func Looped() {
	r := chi.NewRouter()
	for _, name := range []string{"red", "blue"} {
		r.Get("/"+name+"/status/all", h)
	}
	http.ListenAndServe(":9510", r)
}

// Private stands behind a secret: nobody is asked for it.
func Private(cfg config.Config) {
	r := chi.NewRouter()
	r.Get("/"+cfg.Token+"/n/twelve", h)
	r.Get(cfg.WebhookSecret+"/n/thirteen", h)
	http.ListenAndServe(":9511", r)
}

// Composed is a ServeMux below a value and a known path.
func Composed(cfg config.Config) {
	inner := http.NewServeMux()
	inner.HandleFunc("GET /n/fourteen", h)
	m := http.NewServeMux()
	m.Handle(cfg.BaseURL+"/x/", http.StripPrefix(cfg.BaseURL+"/x", inner))
	http.ListenAndServe(":9512", m)
}

// named is called for two values.
func named(base string) http.Handler {
	r := chi.NewRouter()
	r.Get(base+"/n/fifteen", h)
	return r
}

// Named has no one value to ask for.
func Named(cfg config.Config) {
	m := http.NewServeMux()
	m.Handle(cfg.BaseURL+"/", named(cfg.BaseURL))
	m.Handle(cfg.Second+"/", named(cfg.Second))
	http.ListenAndServe(":9513", m)
}

// Constant passes a value the code fixes.
func Constant() { http.ListenAndServe(":9514", fixed("/user")) }

func fixed(name string) http.Handler {
	r := chi.NewRouter()
	r.Get(name+"/n/sixteen", h)
	return r
}

// FirstAny has a route of an unread path in front of others: mux tries it
// first, so each of them stands only while the value is another path (GR-V12).
func FirstAny(cfg config.Config) {
	r := mux.NewRouter()
	r.HandleFunc("/n/before", h)
	r.HandleFunc(cfg.Third, h).Methods("GET")
	r.HandleFunc(cfg.BaseURL+"/n/seventeen", h).Methods("GET")
	r.HandleFunc("/n/eighteen", h)
	r.HandleFunc("/n/nineteen", h).Methods("POST")
	http.ListenAndServe(":9517", r)
}

// FirstEnd has one whose end is known: only a path of the same end can be it.
func FirstEnd(cfg config.Config) {
	r := mux.NewRouter()
	r.HandleFunc(cfg.Third+"/end", h).Methods("GET")
	r.HandleFunc("/n/twenty/end", h).Methods("GET")
	r.HandleFunc("/n/twenty/other", h).Methods("GET")
	r.HandleFunc("/n/{id}/more/end", h).Methods("GET")
	r.HandleFunc("/n/{id}", h).Methods("GET")
	http.ListenAndServe(":9518", r)
}

// FirstStart has one whose start is known, registered by a loop.
func FirstStart() {
	r := mux.NewRouter()
	r.HandleFunc("/w/items/first", h).Methods("POST")
	for _, action := range []string{"list", "drop"} {
		r.HandleFunc("/w/items/"+action, h).Methods("POST")
	}
	r.HandleFunc("/w/other", h).Methods("POST")
	r.HandleFunc("/w/items/{id}", h).Methods("POST")
	http.ListenAndServe(":9520", r)
}

// Under has its routes below an unread prefix: only a route that surely takes
// a later one's requests withholds it.
func Under(cfg config.Config) {
	r := mux.NewRouter()
	s := r.PathPrefix(cfg.BaseURL + "/u").Subrouter()
	s.HandleFunc(cfg.Third, h).Methods("PUT")
	if cfg.Third != "/cc" {
		s.HandleFunc("/m/{id}", h)
	}
	s.HandleFunc("/m/one", h)
	s.HandleFunc("/k/{id}", h)
	s.HandleFunc("/k/one", h)
	http.ListenAndServe(":9519", r)
}

// Twice puts one value in front of two routers: one question, one answer.
func Twice(cfg config.Config) {
	inner := http.NewServeMux()
	inner.HandleFunc("GET /n/below", h)
	r := chi.NewRouter()
	r.Route(cfg.BaseURL+"/v1", func(r chi.Router) { r.Get("/n/beside", h) })
	m := http.NewServeMux()
	m.Handle(cfg.BaseURL+"/x/", http.StripPrefix(cfg.BaseURL+"/x", inner))
	go http.ListenAndServe(":9524", r)
	http.ListenAndServe(":9521", m)
}

// Control's routers stand in a list of an unnamed type, which has other fields
// than Control: no store into it, though another type embeds Control (GR-F1).
type Control struct {
	Name    string
	Metrics *mux.Router
}

type controlled struct{ *Control }

// Listed serves its routers from that list.
func Listed() {
	c := &Control{Name: "control"}
	c.Metrics = mux.NewRouter()
	c.Metrics.HandleFunc("/n/metrics", h)
	for _, e := range []struct {
		Name    string
		Handler http.Handler
	}{{"metrics", c.Metrics}} {
		http.ListenAndServe(":9522", e.Handler)
	}
}

// Pair is written by an unnamed literal with its own fields: a store.
type Pair struct{ Left, Right *mux.Router }

func swapped(a, b *mux.Router) *Pair {
	p := Pair(struct{ Left, Right *mux.Router }{b, a})
	return &p
}

func (p *Pair) register() { p.Left.HandleFunc("/n/pair", h) }

// Swapped serves "/right/n/pair", never "/left/n/pair".
func Swapped() {
	root := mux.NewRouter()
	a, b := root.PathPrefix("/left").Subrouter(), root.PathPrefix("/right").Subrouter()
	first := &Pair{}
	first.Left = a
	swapped(first.Left, b).register()
	http.ListenAndServe(":9523", root)
}

// Site holds a router that no rule proves.
type Site struct{ Handler http.Handler }

// Attach serves wrapped's router below a path nobody reads here.
func (s *Site) Attach() {
	router := s.Handler.(*mux.Router)
	api := router.PathPrefix("/api").Subrouter()
	api.PathPrefix("/service").Handler(http.StripPrefix("/api/service", wrapped()))
}

// wrapped has no full path of its own: it is no root (GR-C4).
func wrapped() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/fixed/", h)
	return m
}
