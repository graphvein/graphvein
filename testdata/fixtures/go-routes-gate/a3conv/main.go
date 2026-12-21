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

func setup() {
	var hh http.Handler = http.DefaultServeMux
	hh.(*http.ServeMux).HandleFunc("/x", mt("A3C/mux-x"))
}

// routes serves a gin engine from the DefaultServeMux's "/" after a registration through a local holding the DefaultServeMux as an
// http.Handler: the gate is opaque.
func routes() {
	setup()
	r := gin.New()
	r.GET("/x", tag("A3C/x"))
	r.GET("/ok", tag("A3C/ok"))
	http.Handle("/", r)
}

func main() {
	routes()
	http.ListenAndServe(":8080", nil)
}
