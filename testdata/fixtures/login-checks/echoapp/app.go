// Package echoapp holds the echo routes of the fixture.
package echoapp

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"example.com/shop/settings"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

var errNoUser = errors.New("no user")

func token(c echo.Context) string {
	return strings.TrimPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
}

// load stores the user of a token and lets a visitor through.
func load(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if t := token(c); t != "" {
			c.Set("user", t)
		}
		return next(c)
	}
}

// login refuses a request without a token.
func login(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if token(c) == "" {
			return echo.ErrUnauthorized
		}
		return next(c)
	}
}

// stored asks for the user that load stored.
func stored(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Get("user") == nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "login")
		}
		return next(c)
	}
}

// silent returns an error whose status the error handler decides.
func silent(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if token(c) == "" {
			return errNoUser
		}
		return next(c)
	}
}

// slow asks for no login.
func slow(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set("X-Slow", "1")
		return next(c)
	}
}

// guest sends a visitor somewhere: the address and what it asks for are not
// read.
func guest(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if settings.Known(c.Path()) {
			return next(c)
		}
		return c.Redirect(http.StatusFound, settings.Page("/login"))
	}
}

func ok(c echo.Context) error { return c.NoContent(http.StatusNoContent) }

func own(c echo.Context) error {
	if token(c) == "" {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "login"})
	}
	return c.NoContent(http.StatusNoContent)
}

func body(c echo.Context) error {
	if c.FormValue("password") != "x" {
		return c.NoContent(http.StatusForbidden)
	}
	return c.NoContent(http.StatusNoContent)
}

// New registers the routes.
func New() *echo.Echo {
	e := echo.New()
	e.Use(middleware.Logger(), slow)

	e.GET("/none/open", ok)
	e.GET("/none/loaded", ok, load)
	e.GET("/seen/route", ok, login)
	e.GET("/seen/basic", ok, middleware.BasicAuth(check))
	e.GET("/seen/handler", own)
	e.GET("/seen/stored", ok, load, stored)
	e.GET("/unknown/status", ok, silent)
	e.GET("/unknown/key", ok, middleware.KeyAuth(checkKey))
	e.POST("/unknown/body", body)

	g := e.Group("/seen/group", login)
	g.GET("/a", ok)
	g.Group("/deep").GET("/b", ok)

	// A group's Use counts for what is registered after it.
	late := e.Group("")
	late.GET("/none/before", ok)
	late.Use(login)
	late.GET("/seen/after", ok)

	some := e.Group("/unknown/some")
	if os.Getenv("LOGIN") != "" {
		some.Use(login)
	}
	some.GET("/a", ok)

	handed(e.Group("/seen/handed", login))

	// The text of the prefix is not read, the routers around it are.
	base := e.Group(os.Getenv("PREFIX"))
	base.GET("/none/below", ok)
	base.Group("/v1", login).GET("/seen/below", ok)
	base.Group("/v1", guest).GET("/unknown/below", ok)
	return e
}

func handed(g *echo.Group) {
	g.GET("/a", ok)
}

func check(name, password string, c echo.Context) (bool, error) { return name == password, nil }

func checkKey(key string, c echo.Context) (bool, error) { return key == "x", nil }
