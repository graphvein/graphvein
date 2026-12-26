package main

import (
	"net/http/httptest"

	"github.com/labstack/echo/v4"
)

// own serves one router on a port and on a test server.
func own() *httptest.Server {
	r := echo.New()
	r.GET("/echo/own", h)
	go r.Start(":8080")
	return httptest.NewServer(r)
}
