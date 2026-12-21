package muxfields

import "net/http"

// Registrations on field-held routers in a file importing no router
// package (row RG-field).

func createUser(w http.ResponseWriter, r *http.Request)  {}
func searchUsers(w http.ResponseWriter, r *http.Request) {}
func getUser(w http.ResponseWriter, r *http.Request)     {}
func ping(w http.ResponseWriter, r *http.Request)        {}
func stats(w http.ResponseWriter, r *http.Request)       {}
func local(w http.ResponseWriter, r *http.Request)       {}

func (api *API) InitUser() {
	api.BaseRoutes.Users.Handle("", http.HandlerFunc(createUser)).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/search", http.HandlerFunc(searchUsers)).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/count", http.HandlerFunc(stats)).Methods(http.MethodGet)
	api.BaseRoutes.User.Handle("", http.HandlerFunc(getUser)).Methods(http.MethodGet)
	api.BaseRoutes.Root.Handle("/ping", http.HandlerFunc(ping)).Methods(http.MethodGet)
}

// InitUserMore runs after InitUser: its catch-all takes no route
// InitUser registered (call order, GM-C2), but takes /stats below it.
func (api *API) InitUserMore() {
	api.BaseRoutes.Users.Handle("/{anything:.*}", http.HandlerFunc(ping)).Methods(http.MethodGet)
	api.BaseRoutes.Users.Handle("/stats", http.HandlerFunc(stats)).Methods(http.MethodGet)
}

func (api *API) InitUserLocal() {
	api.BaseRoutes.Users.Handle("/local", http.HandlerFunc(local)).Methods(http.MethodGet)
	api.BaseRoutes.User.Handle("", http.HandlerFunc(getUser)).Methods(http.MethodDelete)
}

func (p *Plugin) Register() {
	p.R.Handle("/x", http.HandlerFunc(ping)).Methods(http.MethodGet)
}
