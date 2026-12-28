// Package muxapp holds net/http routes below another mux.
package muxapp

import (
	"context"
	"net/http"
	"os"
)

type ctxKey int

const (
	userIDContextKey ctxKey = iota
	isAuthenticatedContextKey
)

func signedIn(r *http.Request) bool {
	if v := r.Context().Value(isAuthenticatedContextKey); v != nil {
		if yes, ok := v.(bool); ok {
			return yes
		}
	}
	return false
}

type guard struct{ keys map[string]int }

func newGuard(keys map[string]int) *guard { return &guard{keys} }

// byKey stores the user of an API key and lets a request without one on.
func (g *guard) byKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Auth-Token")
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		id, ok := g.keys[key]
		if !ok {
			unauthorized(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), userIDContextKey, id)
		ctx = context.WithValue(ctx, isAuthenticatedContextKey, true)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// byPassword refuses a request that byKey did not sign in.
func (g *guard) byPassword(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if signedIn(r) {
			next.ServeHTTP(w, r)
			return
		}
		name, password, ok := r.BasicAuth()
		if !ok || name == "" || password == "" {
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type answer struct {
	w      http.ResponseWriter
	r      *http.Request
	status int
	body   []byte
}

func newAnswer(w http.ResponseWriter, r *http.Request) *answer {
	return &answer{w: w, r: r, status: http.StatusOK}
}

func (a *answer) withStatus(status int) *answer {
	a.status = status
	return a
}

func (a *answer) withBody(body []byte) *answer {
	a.body = body
	return a
}

func (a *answer) write() {
	if a.r.Header.Get("Accept") == "text/csv" {
		// The answer that says so is made the same way.
		notAcceptable(a.w, a.r)
		return
	}
	a.w.Header().Set("Content-Type", "application/json")
	a.w.WriteHeader(a.status)
	a.w.Write(a.body)
}

func notAcceptable(w http.ResponseWriter, r *http.Request) {
	newAnswer(w, r).withStatus(http.StatusNotAcceptable).withBody([]byte("{}")).write()
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	newAnswer(w, r).withStatus(http.StatusUnauthorized).withBody([]byte("{}")).write()
}

func list(w http.ResponseWriter, r *http.Request) {
	newAnswer(w, r).withStatus(http.StatusOK).write()
}

// API wraps the mux it registers on: the wrappers run wherever it is mounted.
func API(keys map[string]int) http.Handler {
	g := newGuard(keys)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /seen/mux/items", list)
	mux.HandleFunc("POST /seen/mux/items", list)
	return g.byKey(g.byPassword(mux))
}

// Leaked hands its mux out beside the wrapper.
func Leaked(keys map[string]int, plain *http.Server) http.Handler {
	g := newGuard(keys)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /unknown/leaked", list)
	plain.Handler = mux
	return g.byPassword(mux)
}

// Pages lets a POST with a form token through.
func Pages() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /seen/method", list)
	mux.HandleFunc("POST /unknown/method", list)
	return byMethod(mux)
}

func byMethod(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if r.PostFormValue("T") == "" {
				unauthorized(w, r)
				return
			}
		} else if r.Header.Get("Authorization") == "" {
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Serve mounts all of them.
func Serve() error {
	root := http.NewServeMux()
	root.HandleFunc("GET /none/live", list)
	root.Handle("/seen/mux/", API(nil))
	root.Handle("/", Pages())
	inner := &http.Server{Addr: ":8081"}
	root.Handle("/unknown/leaked", Leaked(nil, inner))
	return http.ListenAndServe(os.Getenv("ADDR"), root)
}
