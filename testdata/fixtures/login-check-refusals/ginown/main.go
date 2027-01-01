package main

import (
	"example.com/other/problems"
	"github.com/gin-gonic/gin"
)

type answer struct{ code int }

func (a answer) send(c *gin.Context) { c.JSON(a.code, nil) }

func header(c *gin.Context) {
	if err := problems.Check(c.Request.Header); err != nil {
		c.JSON(err.Status, nil)
		return
	}
	c.JSON(200, 1)
}

func writer(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		problems.Write(c.Writer, "no key")
		return
	}
	c.JSON(200, 1)
}

func method(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		answer{401}.send(c)
		return
	}
	c.JSON(200, 1)
}

func aborts(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		problems.Abort(c)
		return
	}
	c.JSON(200, 1)
}

func ownRender(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.Negotiate(401, gin.Negotiate{})
		return
	}
	c.JSON(200, 1)
}

func problem(c *gin.Context) {
	if c.GetHeader("Authorization") == "" {
		c.Error(problems.Unauthorized())
		return
	}
	c.JSON(200, 1)
}

func main() {
	e := gin.New()
	e.GET("/unknown/header", header)
	e.GET("/unknown/writer", writer)
	e.GET("/unknown/method", method)
	e.GET("/unknown/aborts", aborts)
	e.GET("/seen/ownRender", ownRender)
	e.GET("/unknown/problem", problem)
	e.Run()
}
