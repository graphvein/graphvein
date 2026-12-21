package muxfields

import (
	"net/http"

	"github.com/gorilla/mux"
)

// Routes holds subrouters written in Init and in InitLocal on two owner
// objects (row GR-F2): each owner's routes compose under its own router.
type Routes struct {
	Root    *mux.Router
	APIRoot *mux.Router
	Users   *mux.Router
	User    *mux.Router
}

type API struct {
	srv        *Server
	BaseRoutes *Routes
}

func Init(srv *Server) *API {
	api := &API{
		srv:        srv,
		BaseRoutes: &Routes{},
	}
	api.BaseRoutes.Root = srv.Router
	api.BaseRoutes.APIRoot = srv.Router.PathPrefix("/api/v4").Subrouter()
	api.BaseRoutes.Users = api.BaseRoutes.APIRoot.PathPrefix("/users").Subrouter()
	api.BaseRoutes.User = api.BaseRoutes.APIRoot.PathPrefix("/users/{user_id:[A-Za-z0-9]+}").Subrouter()

	api.InitUser()
	api.InitUserMore()

	// Registered after the calls above, behind the /api/v4 subrouter
	// made before them: it takes no earlier route's path (GM-C2).
	srv.Router.Handle("/api/v4/{anything:.*}", http.HandlerFunc(api.notFound))

	InitLocal(srv)
	return api
}

func InitLocal(srv *Server) *API {
	api := &API{
		srv:        srv,
		BaseRoutes: &Routes{},
	}
	api.BaseRoutes.Root = srv.LocalRouter
	api.BaseRoutes.APIRoot = srv.LocalRouter.PathPrefix("/api/v4").Subrouter()
	api.BaseRoutes.Users = api.BaseRoutes.APIRoot.PathPrefix("/users").Subrouter()
	api.BaseRoutes.User = api.BaseRoutes.APIRoot.PathPrefix("/users/{user_id:[A-Za-z0-9]+}").Subrouter()

	api.InitUserLocal()
	return api
}

func (api *API) notFound(w http.ResponseWriter, r *http.Request) {}

// Plugin's router field has two writers on receivers (no owner literal):
// no rule reads it, its routes have no path.
type Plugin struct {
	R *mux.Router
}

func (p *Plugin) Setup(r *mux.Router) {
	p.R = r.PathPrefix("/plugin").Subrouter()
}

func (p *Plugin) Reset(r *mux.Router) {
	p.R = r.PathPrefix("/other").Subrouter()
}
