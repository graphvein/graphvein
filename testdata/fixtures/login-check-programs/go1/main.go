package main

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

var errNo = errors.New("no")

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "x", 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func noReturn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := key(r); err != nil {
			w.Header().Set("X-Anon", "1")
		}
		next.ServeHTTP(w, r)
	})
}
func key(r *http.Request) (string, error) {
	if v := r.Header.Get("Authorization"); v != "" {
		return v, nil
	}
	return "", errNo
}
func list(w http.ResponseWriter, r *http.Request) { w.Write([]byte("[]")) }

type opts struct{ Open bool }

func guard(o opts) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if o.Open {
			return next
		}
		return auth(next)
	}
}
func routes(r chi.Router)               { r.Get("/items", list) }
func withAuth(r chi.Router) chi.Router  { r.Use(auth); return r }
func withArg(r chi.Router) chi.Router   { return r.With(auth) }
func sub(secure bool) chi.Router {
	r := chi.NewRouter()
	if secure {
		r.Use(auth)
	}
	r.Get("/s", list)
	return r
}
func sub2(mw ...func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()
	r.Use(mw...)
	r.Get("/s2", list)
	return r
}

type srv struct{ r chi.Router }

func newSrv() *srv { return &srv{r: chi.NewRouter()} }

func gauth(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(401)
		return
	}
}
func gNoAbort(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.JSON(401, nil)
	}
}
func gErr(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.Error(errNo)
	}
	c.Next()
}
func gl(c *gin.Context) { c.JSON(200, nil) }
func gg(e *gin.Engine, p string, h ...gin.HandlerFunc) *gin.RouterGroup { return e.Group(p, h...) }

func main() {
	r := chi.NewRouter()
	r.Get("/p/before", list)
	r.Group(func(r chi.Router) { r.Use(auth); r.Get("/s/group", list) })
	r.Get("/p/aftergroup", list)
	r.Route("/p/routes", routes)
	r.Route("/s/routes", func(r chi.Router) { r.Use(auth); routes(r) })
	r.With(guard(opts{Open: true})).Get("/p/guard", list)
	r.With(guard(opts{Open: false})).Get("/s/guard", list)
	r.With(noReturn).Get("/p/noreturn", list)
	withArg(r).Get("/s/witharg", list)
	r.Get("/p/witharg", list)
	r.Mount("/p/sub", sub(false))
	r.Mount("/s/sub", sub(true))
	r.Mount("/p/sub2", sub2())
	r.Mount("/s/sub2", sub2(auth))
	a, b := newSrv(), newSrv()
	a.r.Use(auth)
	a.r.Get("/s/a", list)
	b.r.Get("/p/b", list)
	r.Mount("/fa", a.r)
	r.Mount("/fb", b.r)
	go http.ListenAndServe(":80", r)

	e := gin.New()
	e.GET("/p/gbefore", gl)
	s := gg(e, "/s/gg", gauth)
	s.GET("/x", gl)
	p := gg(e, "/p/gg")
	p.GET("/x", gl)
	e.GET("/p/gnoabort", gNoAbort, gl)
	e.GET("/p/gerr", gErr, gl)
	e.Use(gauth)
	e.GET("/s/gafter", gl)
	p.GET("/late", gl)
	e.Run()
}
