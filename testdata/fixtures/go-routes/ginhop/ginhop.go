package ginhop

import (
	_ "expvar"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
)

// A gin engine served from the DefaultServeMux's "/" (row GR-C7, task
// T126): a factory method returning (http.Handler, error), registered with
// http.Handle and served by an http.Server without a Handler. The
// DefaultServeMux's other patterns are this module's registrations
// (nethttp/mux.go: /default, /default/tree/, GET /via-default) and
// expvar's GET /debug/vars, imported above.

type Server struct{ name string }

func (s *Server) GenerateRoutes() (http.Handler, error) {
	r := gin.Default()
	r.GET("/ginhop", func(c *gin.Context) { c.String(http.StatusOK, "running") })
	r.HEAD("/ginhop", func(c *gin.Context) { c.String(http.StatusOK, "running") })
	r.GET("/ginhop/api/version", s.version)
	r.POST("/ginhop/api/chat", s.chat)
	r.GET("/ginhop/api/models/:name/show", s.version)
	r.Any("/ginhop/codex/*path", s.chat)
	// Taken by the DefaultServeMux's other patterns: no path.
	r.GET("/default", s.version)
	r.GET("/default/tree/x", s.version)
	r.GET("/via-default", s.version)
	r.GET("/debug/vars", s.version)
	// Another method than the sibling's: reached.
	r.POST("/via-default", s.chat)
	r.POST("/debug/vars", s.chat)
	return r, nil
}

func (s *Server) version(c *gin.Context) { c.String(http.StatusOK, s.name) }

func (s *Server) chat(c *gin.Context) { c.String(http.StatusOK, s.name) }

func Serve(ln net.Listener) error {
	s := &Server{name: "x"}
	h, err := s.GenerateRoutes()
	if err != nil {
		return err
	}
	http.Handle("/", h)
	srvr := &http.Server{
		Handler: nil,
	}
	return srvr.Serve(ln)
}
