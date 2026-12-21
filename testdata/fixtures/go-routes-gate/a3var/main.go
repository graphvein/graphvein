package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// tag answers with the route's own tag (the oracle reads X-Route).
func tag(s string) gin.HandlerFunc {
	return func(c *gin.Context) { c.Header("X-Route", s) }
}

// mt is a ServeMux handler answering with its tag.
func mt(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Route", s) }
}

var dm = http.DefaultServeMux

func setup() { dm.HandleFunc("/x", mt("A3V/mux-x")) }

// routes serves a gin engine from the DefaultServeMux's "/" after a registration through a package-level variable holding the
// DefaultServeMux (review rcg-A3): the gate is opaque.
func routes() {
	setup()
	r := gin.New()
	r.GET("/x", tag("A3V/x"))
	r.GET("/ok", tag("A3V/ok"))
	http.Handle("/", r)
}

func main() {
	routes()
	http.ListenAndServe(":8080", nil)
}
