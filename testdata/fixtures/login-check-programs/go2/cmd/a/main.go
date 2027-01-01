package main

import (
	"net/http"

	"example.com/go2/web"
)

func main() {
	r := web.New()
	r.Get("/p/a", web.List)
	r.With(web.Auth).Get("/s/a", web.List)
	e := web.NewGin()
	e.GET("/p/ga", web.GList)
	go e.Run()
	http.ListenAndServe(":80", r)
}
