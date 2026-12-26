// Package gate holds the middleware forms of row SH-G39: what a gin or
// chi middleware reads and answers belongs to the routes it runs before.
package gate

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

// Keys holds the accepted API keys.
type Keys struct {
	Valid map[string]bool
}

// RequireKey is a method value: it reads a header, a query parameter in a
// function it calls, and answers 401.
func (k Keys) RequireKey(c *gin.Context) {
	key := c.GetHeader("X-Api-Key")
	if key == "" {
		key = keyFromQuery(c)
	}
	if !k.Valid[key] {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "key"})
		return
	}
	c.Next()
}

func keyFromQuery(c *gin.Context) string { return c.Query("key") }

// RequireSession is a function: a cookie and 403.
func RequireSession(c *gin.Context) {
	if _, err := c.Cookie("sid"); err != nil {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	c.Next()
}

// Preflight answers OPTIONS only: the test of the method is not in the
// payload, so its 204 carries a condition on every route.
func Preflight(c *gin.Context) {
	if c.Request.Method == http.MethodOptions {
		c.AbortWithStatus(http.StatusNoContent)
		return
	}
	c.Next()
}

// Me answers 200.
func Me(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"me": c.Query("fields")}) }

// NewGin registers a route for each place a middleware can be.
func NewGin() *gin.Engine {
	keys := Keys{Valid: map[string]bool{"key-1": true}}
	r := gin.New()
	r.GET("/before", Me)
	r.Use(Preflight)
	r.GET("/open", Me)
	private := r.Group("/private")
	private.Use(keys.RequireKey)
	private.GET("/me", Me)
	private.GET("/session", RequireSession, Me)
	debug := r.Group("/debug")
	if os.Getenv("GATE_DEBUG") != "" {
		debug.Use(RequireSession)
	}
	debug.GET("/me", Me)
	inline := r.Group("/inline")
	inline.Use(func(c *gin.Context) {
		if c.GetHeader("X-Trace") == "refuse" {
			c.AbortWithStatus(http.StatusTeapot)
		}
	})
	inline.GET("/me", Me)
	return r
}

// RequireBearer returns a literal: the payload does not say which literal
// a function returns, so nothing is claimed from it.
func RequireBearer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "bearer", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// NewChi mounts a chi middleware.
func NewChi() http.Handler {
	r := chi.NewRouter()
	r.Use(RequireBearer)
	r.Get("/chi", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusAccepted) })
	return r
}
