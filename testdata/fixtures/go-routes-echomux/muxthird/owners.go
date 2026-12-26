package muxthird

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

// Trees is made twice, below a prefix no code fixes: the routes of one
// tree still order among themselves.
type Trees struct{ All, One *mux.Router }

type Owner struct{ Trees *Trees }

func ServeTrees() error {
	root := mux.NewRouter()
	Init(root.PathPrefix(os.Getenv("BASE")).Subrouter())
	InitLocal(root.PathPrefix(os.Getenv("LOCAL")).Subrouter())
	return http.ListenAndServe(":8080", root)
}

func Init(r *mux.Router) *Owner {
	o := &Owner{Trees: &Trees{}}
	o.Trees.All = r.PathPrefix("/tr").Subrouter()
	o.Trees.One = o.Trees.All.PathPrefix("/{id}").Subrouter()
	o.register()
	return o
}

func InitLocal(r *mux.Router) *Owner {
	o := &Owner{Trees: &Trees{}}
	o.Trees.All = r.PathPrefix("/tr").Subrouter()
	o.Trees.One = o.Trees.All.PathPrefix("/{id}").Subrouter()
	o.register()
	return o
}
