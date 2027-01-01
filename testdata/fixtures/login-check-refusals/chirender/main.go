package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
)

type problem struct{ code int }

func (p *problem) Render(w http.ResponseWriter, r *http.Request) error {
	render.Status(r, p.code)
	return nil
}

func rendered(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") == "" {
		render.Render(w, r, &problem{401})
		return
	}
	render.JSON(w, r, "ok")
}

func status(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, "sign in")
		return
	}
	render.JSON(w, r, "ok")
}

func open(w http.ResponseWriter, r *http.Request) { render.JSON(w, r, "ok") }

func main() {
	r := chi.NewRouter()
	r.Get("/unknown/rendered", rendered)
	r.Get("/seen/status", status)
	r.Get("/none/open", open)
	http.ListenAndServe(":80", r)
}
