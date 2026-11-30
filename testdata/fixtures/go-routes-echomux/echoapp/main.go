package echoapp

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
)

type handlers struct{}

func (h *handlers) list(c echo.Context) error { return nil }
func (h *handlers) show(c echo.Context) error { return nil }

func index(c echo.Context) error { return nil }

func auth(next echo.HandlerFunc) echo.HandlerFunc { return next }

const usersPath = "/users"

// Start builds the echo app (GE-K2) and registers its routes.
func Start() {
	e := echo.New()
	h := &handlers{}
	e.GET("/", index)
	e.CONNECT("/tunnel", index)
	e.Any("/any", index)
	e.Add(http.MethodPut, "/put", index, auth)
	e.Match([]string{"GET", http.MethodPost}, "/match", index)
	e.File("/favicon.ico", "public/favicon.ico")
	e.Static("/static", "public")
	e.RouteNotFound("/*", index)
	e.Host("api.example.com").GET("/host", index)
	e.Add(os.Getenv("METHOD"), "/dynamic", index)
	e.GET("/files/*", index)
	e.GET("/a-:id", index)
	e.GET("/dup", index)
	e.GET("/dup", h.list)

	api := e.Group("/api", auth)
	api.GET(usersPath, h.list)
	api.GET("/users/:id", h.show, auth)
	api.POST("", func(c echo.Context) error { return nil })
	v1 := api.Group("/v1")
	mount(v1.Group("/things"), h)
	slash := e.Group("/slash/")
	slash.GET("/x", index)
	bare := e.Group("/bare")
	bare.GET("joined", index)

	e.Group(os.Getenv("PREFIX")).GET("/prefixed", index)
	_ = e.Start(":8080")
}

// mount registers on a group parameter (GE-O2).
func mount(g *echo.Group, h *handlers) {
	g.GET("/:thing", h.show)
	g.DELETE("/:thing", h.show)
	g.FileFS("/doc", "doc.txt", nil)
}
