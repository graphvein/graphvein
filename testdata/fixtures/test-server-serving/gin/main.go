package main

import (
	"github.com/gin-gonic/gin"
)

func main() {
	r := setupRouter()
	r.Run(":8080")
}

func setupRouter() *gin.Engine {
	r := gin.New()
	r.GET("/gin/factory", h)
	return r
}

func h(c *gin.Context) {}
