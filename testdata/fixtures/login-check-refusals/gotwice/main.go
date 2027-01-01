package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func list(w http.ResponseWriter, r *http.Request) { w.Write([]byte("[]")) }

// Every call makes a router of its own: what a caller adds to one is not on the
// other.
func fresh() chi.Router { return chi.NewRouter() }

func ginUser(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	c.Next()
}

func ginList(c *gin.Context) { c.JSON(http.StatusOK, nil) }

func group(e *gin.Engine, path string) *gin.RouterGroup { return e.Group(path) }

func main() {
	users := fresh()
	users.Use(requireUser)
	users.Get("/unknown/users", list)
	visitors := fresh()
	visitors.Get("/unknown/visitors", list)
	r := chi.NewRouter()
	r.Mount("/closed", users)
	r.Mount("/open", visitors)
	go http.ListenAndServe(":80", r)

	e := gin.New()
	closed := group(e, "/closed")
	closed.Use(ginUser)
	closed.GET("/unknown/one", ginList)
	open := group(e, "/open")
	open.GET("/unknown/two", ginList)
	e.Run()
}
