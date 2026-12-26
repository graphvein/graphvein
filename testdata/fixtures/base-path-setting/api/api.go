// Package api registers chi, gin and echo routes behind a setting.
package api

import (
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/labstack/echo/v4"

	"example.com/shop/config"
)

const version = "/v1"

func h(w http.ResponseWriter, r *http.Request) {}
func g(c *gin.Context)                         {}
func e(c echo.Context) error                   { return nil }

func auth(next http.Handler) http.Handler { return next }

// Chi has the setting in front of a pattern (UP-12) and in front of the
// known start of a router (UP-1).
func Chi(cfg config.Config) http.Handler {
	r := chi.NewRouter()
	r.Get("/invoices/all", h)
	r.With(auth).Get(cfg.BaseURL+"/invoices/all", h)
	r.Post(path.Join("/", cfg.BaseURL, "invoices", "new"), h)
	r.Route(path.Join(cfg.BaseURL, version), func(r chi.Router) {
		r.Get("/customers/{id}", h)
	})
	r.Route(strings.TrimRight(cfg.BaseURL, "/")+"/v2", func(r chi.Router) {
		r.Get("/customers/{id}", h)
	})
	r.Mount(cfg.BaseURL+"/files", files())
	return r
}

func files() chi.Router {
	r := chi.NewRouter()
	r.Get("/list/{folder}", h)
	return r
}

// Gin has the setting alone before a group, and before its known start.
func Gin(cfg config.Config) *gin.Engine {
	r := gin.New()
	plain := r.Group(cfg.BaseURL)
	plain.GET("/reports/daily", g)
	v1 := r.Group(cfg.BaseURL + version)
	v1.Use(gin.Recovery())
	v1.GET("/reports/:year", g)
	r.GET(cfg.BaseURL+"/reports/export", g)
	return r
}

// Echo is the same on echo.
func Echo(cfg config.Config) *echo.Echo {
	r := echo.New()
	r.GET(cfg.BaseURL+"/labels/print", e)
	v1 := r.Group(cfg.BaseURL + version)
	v1.POST("/labels/:id", e)
	return r
}

// Serve starts them.
func Serve(cfg config.Config) {
	http.ListenAndServe(":9201", Chi(cfg))
	Gin(cfg).Run(":9202")
	Echo(cfg).Start(":9203")
}
