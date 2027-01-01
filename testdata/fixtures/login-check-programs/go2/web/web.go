package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "x", 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func List(w http.ResponseWriter, r *http.Request) { w.Write(nil) }
func GList(c *gin.Context)                        { c.JSON(200, nil) }

func New() chi.Router { r := chi.NewRouter(); r.Get("/p/in", List); return r }
func NewGin() *gin.Engine { e := gin.New(); e.GET("/p/gin", GList); return e }
