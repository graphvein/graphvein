package ginhop

import (
	"errors"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// Repros of the second T126 review on gin. ServeGroups (V1): flipGroups
// (reviewflip.go, no router call) swaps the two group fields; gin serves
// /grtwo/flip. Refused (row RN-stores). ServeMaybeNil (V3): the error
// return passes an error that may be nil, so the caller may serve a nil
// engine: refused (escaped_router). ServeGuarded: the error return is
// guarded by `if err != nil` (row RR-guarded) and ServeMade returns
// errors.New: both keep their routes under GR-V8.

type Groups struct {
	GrRoot *gin.Engine
	GrOne  *gin.RouterGroup
	GrTwo  *gin.RouterGroup
}

func grOK(c *gin.Context) { c.String(http.StatusOK, "ok") }

func ServeGroups() error {
	root := gin.New()
	s := &Groups{GrRoot: root, GrOne: root.Group("/grone"), GrTwo: root.Group("/grtwo")}
	flipGroups(s)
	s.GrOne.GET("/flip", grOK)
	return http.ListenAndServe(":8080", s.GrRoot)
}

func mayFail() error {
	if os.Getenv("GINHOP_FAIL") != "" {
		return errors.New("failed")
	}
	return nil
}

func maybeNil() (*gin.Engine, error) {
	if os.Getenv("GINHOP_SKIP") != "" {
		err := mayFail()
		return nil, err
	}
	r := gin.New()
	r.GET("/review/maybe", grOK)
	return r, nil
}

func ServeMaybeNil() error {
	h, err := maybeNil()
	if err != nil {
		return err
	}
	return http.ListenAndServe(":8080", h)
}

func guarded() (*gin.Engine, error) {
	err := mayFail()
	if err != nil {
		return nil, err
	}
	r := gin.New()
	r.GET("/review/guarded", grOK)
	return r, nil
}

func ServeGuarded() error {
	h, err := guarded()
	if err != nil {
		return err
	}
	return http.ListenAndServe(":8080", h)
}

func made() (*gin.Engine, error) {
	if os.Getenv("GINHOP_SKIP") != "" {
		return nil, errors.New("skipped")
	}
	r := gin.New()
	r.GET("/review/made", grOK)
	return r, nil
}

func ServeMade() error {
	h, err := made()
	if err != nil {
		return err
	}
	return http.ListenAndServe(":8080", h)
}
