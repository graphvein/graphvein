package main

import (
	"net/http"

	"example.com/go3/web"
)

func main() {
	r := web.New()
	r.Use(web.Auth)
	r.Get("/s/b", web.List)
	http.ListenAndServe(":81", r)
}
