package main

import (
	"net/http"

	"example.com/goapi/client"
	"example.com/goapi/web"
)

func list(w http.ResponseWriter, r *http.Request) {}

func main() {
	m := web.New()
	m.Get("/health", list) // counted
	m.Group("/issues", func() {
		m.Get("", list)                               // counted
		m.Get("/{id}", list)                          // counted
		m.Methods("PUT,PATCH", "/{id}", list)         // counted
		m.Combo("/labels").Post(http.HandlerFunc(list)) // counted once, at Post
	})
	c := client.New("https://example.com")
	c.Get("/remote", nil)            // a request
	c.On("/event", func(string) {}) // no registration of a router
	_ = http.ListenAndServe("127.0.0.1:8080", nil)
}
