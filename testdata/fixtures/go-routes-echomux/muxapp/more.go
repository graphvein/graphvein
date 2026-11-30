package muxapp

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

// ServeMore serves the mux roots of the T108 precision fixes: earlier
// routes GM-C2 counts although they claim nothing, and overlapping
// methods.
func ServeMore() error {
	_ = serveOpaque()
	_ = serveMatcher()
	_ = serveLoop()
	_ = serveCatchAll()
	return nil
}

// serveOpaque: each refused route follows the earlier route that takes
// its requests.
func serveOpaque() error {
	r := mux.NewRouter()
	r.HandleFunc("/mo/{x}", show).Methods(os.Getenv("METHOD"))
	r.HandleFunc("/mo/one", show)
	r.HandleFunc("/mk/{x}", show).Methods("GET")
	r.HandleFunc("/mk/one", show)
	r.HandleFunc("/mk/two", show).Methods("POST")
	r.HandleFunc("/mw/{*}", show)
	r.HandleFunc("/mw/one", show)
	r.Path("/nh/{x}")
	r.HandleFunc("/nh/one", show)
	bound := r.Path("/nb/{x}")
	bound.HandlerFunc(show)
	r.HandleFunc("/nb/one", show)
	named := r.HandleFunc("/named", show)
	named.Methods("GET")
	sub := mux.NewRouter()
	sub.HandleFunc("/ms/one", show)
	r.PathPrefix("/ms/").Handler(sub)
	r.HandleFunc("/ms/two", show)
	r.Handle("/mh/x", sub)
	r.HandleFunc("/mh/x", show).Methods("GET")
	r.HandleFunc("/mq", show).Queries("q", "")
	r.HandleFunc("/mq", show)
	nf := r.PathPrefix("/nf/").Subrouter()
	nf.NotFoundHandler = http.NotFoundHandler()
	nf.HandleFunc("/a", show)
	r.HandleFunc("/nf/b", show)
	mna := r.PathPrefix("/mna/").Subrouter()
	mna.MethodNotAllowedHandler = http.NotFoundHandler()
	mna.HandleFunc("/a", show).Methods("GET")
	r.HandleFunc("/mna/a", show).Methods("POST")
	r.HandleFunc("/mv/a", show).Methods("GET")
	r.HandleFunc("/mv/a", show).Methods("POST")
	return http.ListenAndServe(":8080", r)
}

// serveMatcher: subrouters with other matchers take the requests below
// their prefix for their methods.
func serveMatcher() error {
	r := mux.NewRouter()
	api := r.PathPrefix("/mc").Methods("GET").Subrouter()
	api.HandleFunc("/x", show)
	r.HandleFunc("/mc/x", show)
	r.HandleFunc("/mc/y", show).Methods("POST")
	r.HandleFunc("/other", show)
	post := r.Methods("POST").Subrouter()
	post.HandleFunc("/p", show)
	r.HandleFunc("/after-post", show).Methods("GET")
	r.HandleFunc("/after-post-any", show)
	return http.ListenAndServe(":8080", r)
}

var table = []struct{ method, path string }{{"GET", "/table/{id}"}}

// serveLoop: a loop registering unknown routes runs at its position.
func serveLoop() error {
	r := mux.NewRouter()
	r.HandleFunc("/table/before", show)
	for _, t := range table {
		r.Methods(t.method).Path(t.path).HandlerFunc(show)
	}
	r.HandleFunc("/table/health", show)
	return http.ListenAndServe(":8080", r)
}

// serveCatchAll: a route without a path takes every later request.
func serveCatchAll() error {
	r := mux.NewRouter()
	r.HandleFunc("/catch/before", show)
	r.NewRoute().HandlerFunc(show)
	r.HandleFunc("/catch/after", show)
	return http.ListenAndServe(":8080", r)
}
