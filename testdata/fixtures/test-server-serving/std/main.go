package main

import (
	"net/http"
)

func main() {
	r := setupRouter()
	http.ListenAndServe(":8080", r)
}

func setupRouter() *http.ServeMux {
	r := http.NewServeMux()
	r.HandleFunc("GET /std/factory", h)
	return r
}

func h(w http.ResponseWriter, r *http.Request) {}
