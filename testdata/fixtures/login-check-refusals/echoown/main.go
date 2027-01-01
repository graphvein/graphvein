package main

import (
	"errors"
	"net/http"

	"example.com/other/problems"
	"github.com/labstack/echo/v4"
)

type apiError struct{ code int }

func (e *apiError) Error() string { return "x" }

func (e *apiError) toEcho() error { return echo.NewHTTPError(e.code) }

var errNoKey = &apiError{401}

var noKey = echo.NewHTTPError(http.StatusUnauthorized)

func key(c echo.Context) (string, error) {
	k := c.Request().Header.Get("Authorization")
	if k == "" {
		return "", errNoKey
	}
	return k, nil
}

func variable(c echo.Context) error {
	if c.Request().Header.Get("Authorization") == "" {
		return noKey
	}
	return c.JSON(200, 1)
}

func ownError(c echo.Context) error {
	if _, err := key(c); err != nil {
		return err
	}
	return c.JSON(200, 1)
}

func library(c echo.Context) error {
	if c.Request().Header.Get("Authorization") == "" {
		return problems.Unauthorized("no key")
	}
	return c.JSON(200, 1)
}

func converted(c echo.Context) error {
	if _, err := key(c); err != nil {
		var a *apiError
		if errors.As(err, &a) {
			return a.toEcho()
		}
		return err
	}
	return c.JSON(200, 1)
}

func unreadHeader(c echo.Context) error {
	if err := problems.Check(c.Request().Header); err != nil {
		return err
	}
	return c.JSON(200, 1)
}

func main() {
	e := echo.New()
	e.GET("/unknown/variable", variable)
	e.GET("/unknown/ownError", ownError)
	e.GET("/unknown/library", library)
	e.GET("/unknown/converted", converted)
	e.GET("/unknown/unreadHeader", unreadHeader)
	e.Start(":80")
}
