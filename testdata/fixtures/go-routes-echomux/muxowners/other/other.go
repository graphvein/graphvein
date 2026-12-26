package other

import "github.com/gorilla/mux"

type Foreign struct{ For *mux.Router }

func Store(f *Foreign, root *mux.Router) {
	f.For, _ = root.PathPrefix("/fb").Subrouter(), 0
}
