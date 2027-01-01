package main

import "github.com/gin-gonic/gin"

func need(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.AbortWithStatus(401)
		return
	}
	c.Next()
}

func items(r *gin.RouterGroup) { r.GET("/x", func(c *gin.Context) { c.JSON(200, 1) }) }

func main() {
	r := gin.Default()
	items(r.Group("/open"))
	items(r.Group("/shut", need))
	g := r.Group("/late")
	items(g)
	g.Use(need)
	r.Run()
}
