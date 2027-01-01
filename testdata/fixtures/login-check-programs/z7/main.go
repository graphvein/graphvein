package main

import "github.com/labstack/echo/v4"

func need(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().Header.Get("Authorization") == "" {
			return echo.NewHTTPError(401, "no")
		}
		return next(c)
	}
}

func items(g *echo.Group) { g.GET("/x", func(c echo.Context) error { return c.String(200, "x") }) }

func main() {
	e := echo.New()
	items(e.Group("/open"))
	items(e.Group("/shut", need))
	e.Start(":1")
}
