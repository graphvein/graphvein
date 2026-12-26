package main

import (
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

// own serves one router on a port and on a test server.
func own() *httptest.Server {
	r := gin.New()
	r.GET("/gin/own", h)
	go r.Run(":8080")
	return httptest.NewServer(r)
}
