// Package ginapp holds the gin routes of the fixture.
package ginapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Store finds users.
type Store interface {
	User(token string) (*User, error)
	Save(name string) error
}

// User is a signed-in user.
type User struct{ Name string }

// Auth holds the middleware.
type Auth struct {
	DB         Store
	CronSecret string
}

// Require refuses a request without a token.
func (a *Auth) Require(c *gin.Context) {
	token := bearer(c)
	if token == "" {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	user, err := a.DB.User(token)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "login"})
		return
	}
	c.Set("user", user)
	c.Next()
}

func bearer(c *gin.Context) string {
	if token := c.Query("token"); token != "" {
		return token
	}
	return strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
}

// Optional answers 401 to a wrong token and lets a visitor through.
func (a *Auth) Optional(c *gin.Context) {
	token := bearer(c)
	if token == "" {
		c.Next()
		return
	}
	if _, err := a.DB.User(token); err != nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	c.Next()
}

// Token makes a middleware that refuses only when strict is true.
func (a *Auth) Token(strict bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if bearer(c) == "" {
			if strict {
				c.AbortWithStatus(401)
			}
			return
		}
		c.Next()
	}
}

// RequireStored asks for the user an earlier step stored.
func RequireStored(c *gin.Context) {
	if _, ok := c.Get("user"); !ok {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	c.Next()
}

// Cron asks for a machine's secret.
func (a *Auth) Cron(c *gin.Context) {
	if c.GetHeader("Authorization") != "Bearer "+a.CronSecret {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	c.Next()
}

// SameOrigin refuses a request of another site. It reads no login.
func SameOrigin(c *gin.Context) {
	if c.GetHeader("Origin") != "https://example.com" {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	c.Next()
}

// Routes registers everything.
func Routes(a *Auth, on bool) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), requestID)
	r.GET("/none/open", list)
	r.GET("/none/filled", filled)
	r.GET("/none/optional", a.Optional, list)
	r.GET("/none/loose", a.Token(false), list)
	r.GET("/seen/strict", a.Token(true), list)
	r.GET("/seen/route", a.Require, list)
	r.GET("/seen/basic", gin.BasicAuth(gin.Accounts{"a": "b"}), list)
	r.GET("/seen/stored", RequireStored, list)
	r.GET("/seen/handler", a.inHandler)
	r.GET("/unknown/argument", a.Token(on), list)
	r.GET("/unknown/cron", a.Cron, list)
	r.GET("/unknown/origin", SameOrigin, list)
	r.GET("/unknown/link", confirm)
	r.GET("/unknown/late", a.lateCheck)
	r.POST("/unknown/login", a.login)
	r.GET("/none/https", https, list)
	r.GET("/unknown/portal", portal, list)
	group := r.Group("/seen/group")
	group.Use(a.Require)
	group.GET("/a", list)
	maybe := r.Group("/unknown/maybe")
	if on {
		maybe.Use(a.Require)
	}
	maybe.GET("/a", list)

	// A group takes over what its parent holds when it is made.
	before := r.Group("/none/early")
	r.GET("/none/registered-before", list)
	r.Use(a.Require)
	before.GET("/b", list)
	r.GET("/seen/registered-after", list)
	r.Group("/seen/later").GET("/c", list)
	return r
}

// filled decides by what a call puts into its variables.
func filled(c *gin.Context) {
	var name string
	if err := json.Unmarshal([]byte(c.Query("q")), &name); err != nil || name == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, name)
}

func requestID(c *gin.Context) {
	c.Header("X-Request-ID", "1")
}

func list(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": []string{}})
}

func (a *Auth) inHandler(c *gin.Context) {
	if bearer(c) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "login"})
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

// confirm reads the token of a link in a mail.
func confirm(c *gin.Context) {
	if c.Query("token") == "" {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

// lateCheck asks for the login for some requests only.
func (a *Auth) lateCheck(c *gin.Context) {
	if c.Query("private") == "1" {
		if bearer(c) == "" {
			c.JSON(http.StatusUnauthorized, gin.H{})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{})
}

// login reads the password from the body.
func (a *Auth) login(c *gin.Context) {
	var in struct{ Name, Password string }
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{})
		return
	}
	if in.Password != "x" {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

// https sends a visitor to the same address over HTTPS.
func https(c *gin.Context) {
	if c.Request.TLS != nil {
		c.Next()
		return
	}
	host := c.Request.Host
	if host == "localhost" {
		host = "localhost:8443"
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("https://%s%s", host, c.Request.RequestURI))
	c.Abort()
}

// portal sends a visitor to another address, which may be a login page.
func portal(c *gin.Context) {
	if c.Request.TLS != nil {
		c.Next()
		return
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("https://%s/login?next=%s", c.Request.Host, c.Request.RequestURI))
	c.Abort()
}

// Run serves the routes.
func Run(a *Auth) error { return Routes(a, true).Run(":8080") }
