package main

import "github.com/gin-gonic/gin"

var engines = map[string]*gin.Engine{}

func registerOrders(r *gin.RouterGroup) {
	r.GET("/orders", listOrders)
	r.GET("/orders/:id", getOrder)
}

func main() {
	engines["api"] = gin.New()
	registerOrders(engines["api"].Group("/api"))
	engines["api"].Run(":8080")
}

func listOrders(c *gin.Context) {}
func getOrder(c *gin.Context)   {}
