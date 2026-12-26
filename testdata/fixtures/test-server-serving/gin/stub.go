package main

import (
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

// stub is served by test servers alone.
func stub() *httptest.Server {
	r := gin.New()
	r.GET("/gin/stub", h)
	return httptest.NewServer(r)
}

type fake struct{ srv *httptest.Server }

// stored keeps the server of a stub in a field.
func stored() *fake {
	f := &fake{}
	r := gin.New()
	r.GET("/gin/stored", h)
	f.srv = httptest.NewServer(r)
	return f
}
