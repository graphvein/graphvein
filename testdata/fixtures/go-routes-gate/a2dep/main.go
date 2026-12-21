package main

import (
	"net/http"

	_ "example.com/gate/dep"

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

// routes serves a gin engine from the DefaultServeMux's "/"; the module
// imports none of net/http/pprof, expvar and net/rpc, its dependency does:
// the audited standard library patterns are siblings whatever the module
// imports.
func routes() {
	r := gin.New()
	r.GET("/debug/pprof/heap", tag("A2/pprof"))
	r.GET("/debug/vars", tag("A2/vars"))
	r.POST("/debug/vars", tag("A2/vars-post"))
	r.GET("/_goRPC_", tag("A2/rpc"))
	r.GET("/debug/rpc", tag("A2/rpc-debug"))
	r.GET("/ok", tag("A2/ok"))
	http.Handle("/", r)
}

func main() {
	routes()
	http.ListenAndServe(":8080", nil)
}
