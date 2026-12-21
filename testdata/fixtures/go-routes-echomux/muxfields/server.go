package muxfields

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Server holds its routers in struct fields (T126, row GR-F1):
// each field has one writer in the module, so every owner holds the
// router that write makes.
type Server struct {
	RootRouter  *mux.Router
	Router      *mux.Router
	LocalRouter *mux.Router
}

func NewServer() *Server {
	rootRouter := mux.NewRouter()
	localRouter := mux.NewRouter()
	s := &Server{
		RootRouter:  rootRouter,
		LocalRouter: localRouter,
	}
	s.Router = s.RootRouter.PathPrefix("/sub").Subrouter()
	return s
}

// Serve builds the API on both routers and serves them.
func Serve() error {
	s := NewServer()
	Init(s)
	if err := http.ListenAndServe(":8080", s.LocalRouter); err != nil {
		return err
	}
	return http.ListenAndServe(":8080", s.RootRouter)
}
