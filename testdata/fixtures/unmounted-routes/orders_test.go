package main

import (
	"testing"

	"github.com/gin-gonic/gin"
)

func TestOrders(t *testing.T) {
	r := gin.New()
	r.GET("/api/orders", listOrders)
	r.GET("/api/orders/:id", getOrder)
}
