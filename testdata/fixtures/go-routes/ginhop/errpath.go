package ginhop

import (
	"errors"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
)

// (router, error) factories with error returns of a nil router (row
// GR-O5's error-path rule, T126). CheckedRoutes's only call
// checks the error and leaves before using the router: its routes are
// inferred under GR-V8. LooseRoutes's call does not check the error: its
// engine keeps the escaped_router refusal.

type ErrServer struct{ fail bool }

func (s *ErrServer) CheckedRoutes() (http.Handler, error) {
	if s.fail {
		return nil, errors.New("setup failed")
	}
	r := gin.New()
	r.GET("/errpath/checked", s.ok)
	return r, nil
}

func (s *ErrServer) LooseRoutes() (http.Handler, error) {
	if s.fail {
		return nil, errors.New("setup failed")
	}
	r := gin.New()
	r.GET("/errpath/loose", s.ok)
	return r, nil
}

func (s *ErrServer) ok(c *gin.Context) { c.String(http.StatusOK, "ok") }

func ServeChecked(ln net.Listener) error {
	s := &ErrServer{}
	h, err := s.CheckedRoutes()
	if err != nil {
		return err
	}
	m := http.NewServeMux()
	m.Handle("/", h)
	return http.Serve(ln, m)
}

func ServeLoose(ln net.Listener) error {
	s := &ErrServer{}
	h, err := s.LooseRoutes()
	m := http.NewServeMux()
	m.Handle("/", h)
	if err != nil {
		return err
	}
	return http.Serve(ln, m)
}
