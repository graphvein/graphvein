package main

import (
	"net/http/httptest"

	"github.com/labstack/echo/v4"
)

// stub is served by test servers alone.
func stub() *httptest.Server {
	r := echo.New()
	r.GET("/echo/stub", h)
	return httptest.NewServer(r)
}

type fake struct{ srv *httptest.Server }

// stored keeps the server of a stub in a field.
func stored() *fake {
	f := &fake{}
	r := echo.New()
	r.GET("/echo/stored", h)
	f.srv = httptest.NewServer(r)
	return f
}
