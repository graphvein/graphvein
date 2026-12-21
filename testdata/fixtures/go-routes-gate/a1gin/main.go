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

// routes serves a gin engine from the DefaultServeMux's "/" beside
// siblings that ServeMux's trailing-slash redirect reads (review rcg-A1):
// /a -> /a/ ({$}), /b -> /b/ ({rest...}), /c -> /c/ (a subtree) and
// /e/7 -> /e/7/ (a wildcard then {$}), for GET requests only on /a and /e.
func routes() {
	http.HandleFunc("GET /a/{$}", mt("A1G/mux-a"))
	http.HandleFunc("/b/{rest...}", mt("A1G/mux-b"))
	http.HandleFunc("/c/", mt("A1G/mux-c"))
	http.HandleFunc("GET /e/{p}/{$}", mt("A1G/mux-e"))
	r := gin.New()
	r.GET("/a", tag("A1G/a"))
	r.POST("/a", tag("A1G/a-post"))
	r.GET("/a/x", tag("A1G/a-x"))
	r.GET("/b", tag("A1G/b"))
	r.GET("/c", tag("A1G/c"))
	r.GET("/d", tag("A1G/d"))
	r.GET("/e/:id", tag("A1G/e"))
	r.POST("/e/:id", tag("A1G/e-post"))
	r.GET("/e/:id/x", tag("A1G/e-x"))
	http.Handle("/", r)
}

func main() {
	routes()
	http.ListenAndServe(":8080", nil)
}
