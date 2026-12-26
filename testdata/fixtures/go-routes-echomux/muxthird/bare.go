package muxthird

// register is in a file without imports. The first "/list" is behind the
// "/{id}" subrouter, the second registration of "/twice" behind the first.
func (o *Owner) register() {
	o.Trees.One.HandleFunc("", h).Methods("GET")
	o.Trees.All.HandleFunc("/list", h).Methods("GET")
	o.Trees.All.HandleFunc("/twice/x", h).Methods("PUT")
	o.Trees.All.HandleFunc("/twice/x", h).Methods("PUT")
	o.Trees.All.HandleFunc("/free/x", h).Methods("DELETE")
}
