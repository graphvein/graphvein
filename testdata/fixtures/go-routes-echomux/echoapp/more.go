package echoapp

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// StartMore builds the echo roots of the T108 precision fixes: Pre
// middleware (GE-C3) and registrations that may replace a route although
// they claim nothing (GE-C2).
func StartMore() {
	startRemove()
	startAdd()
	startAddRedirect()
	startRewrite()
	startDynamic()
}

// startRemove: RemoveTrailingSlash routes no trailing-slash template but /.
func startRemove() {
	e := echo.New()
	e.Pre(middleware.RemoveTrailingSlash())
	e.GET("/", index)
	e.GET("/rm/kept", index)
	e.GET("/rm/slash/", index)
	g := e.Group("/rm/group")
	g.GET("/", index)
	_ = e.Start(":8080")
}

// startAdd: AddTrailingSlash routes only trailing-slash templates, / and
// a final wildcard.
func startAdd() {
	e := echo.New()
	e.Pre(middleware.AddTrailingSlash())
	e.GET("/add/noslash", index)
	e.GET("/add/slash/", index)
	e.GET("/add/files/*", index)
	_ = e.Start(":8080")
}

// startAddRedirect: with a config the middleware may redirect instead, so
// a wildcard keeps no path either.
func startAddRedirect() {
	e := echo.New()
	e.Pre(middleware.AddTrailingSlashWithConfig(middleware.TrailingSlashConfig{RedirectCode: http.StatusMovedPermanently}))
	e.GET("/addr/slash/", index)
	e.GET("/addr/files/*", index)
	_ = e.Start(":8080")
}

// startRewrite: any other Pre middleware leaves the routed path unknown.
func startRewrite() {
	e := echo.New()
	e.Pre(middleware.Rewrite(map[string]string{"/old/*": "/rw/$1"}))
	e.GET("/rw/x", index)
	_ = e.Start(":8080")
}

// startDynamic: a later registration with an unknown pattern or method,
// or Static, may replace an earlier route of an overlapping method.
func startDynamic() {
	e := echo.New()
	e.GET("/dyn/before", index)
	e.POST("/dyn/post", index)
	e.GET(os.Getenv("DYN_PATH"), index)
	e.GET("/dyn/after", index)
	e.PUT("/dyn/before-loop", index)
	for _, p := range []string{"/dyn/loop"} {
		e.PUT(p, index)
	}
	e.PUT("/dyn/after-loop", index)
	e.PATCH("/dyn/m", index)
	e.Add(os.Getenv("DYN_METHOD"), "/dyn/m", index)
	e.DELETE("/dyn/other", index)
	e.GET("/assets/app.js", index)
	e.Static("/assets", "public")
	_ = e.Start(":8080")
}
