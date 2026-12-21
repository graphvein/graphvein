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

func reg(m *http.ServeMux) { m.HandleFunc("/y", mt("K/mux-y")) }

// routes serves a gin engine from the DefaultServeMux's "/" beside a
// direct registration, a registration through a bound parameter and a
// DefaultServeMux served from an http.Server literal: the siblings are
// read, the gate stays transparent.
func routes() {
	http.HandleFunc("/x", mt("K/mux-x"))
	reg(http.DefaultServeMux)
	r := gin.New()
	r.GET("/x", tag("K/x"))
	r.GET("/y", tag("K/y"))
	r.GET("/ok", tag("K/ok"))
	http.Handle("/", r)
}

func main() {
	routes()
	srv := &http.Server{Addr: ":8080", Handler: http.DefaultServeMux}
	srv.ListenAndServe()
}
