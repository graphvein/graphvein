package main

import (
	"github.com/labstack/echo/v4"
)

func main() {
	r := setupRouter()
	r.Start(":8080")
}

func setupRouter() *echo.Echo {
	r := echo.New()
	r.GET("/echo/factory", h)
	return r
}

func h(c echo.Context) error { return nil }
