// Package goreturn holds helpers that give their refusal back to the route.
package goreturn

import (
	"errors"
	"net/http"
)

type result struct {
	OK   bool
	User string
}

type refusal struct{ status int }

func tokenOf(r *http.Request) string { return r.Header.Get("Authorization") }

// auth answers itself and says so.
func auth(w http.ResponseWriter, r *http.Request) (string, bool) {
	token := tokenOf(r)
	if token == "" {
		http.Error(w, "login", http.StatusUnauthorized)
		return "", false
	}
	return token, true
}

func check(r *http.Request) result {
	if tokenOf(r) == "" {
		return result{}
	}
	return result{OK: true, User: tokenOf(r)}
}

func refuse(r *http.Request) *refusal {
	if tokenOf(r) == "" {
		return &refusal{status: http.StatusForbidden}
	}
	return nil
}

func userOf(r *http.Request) (string, error) {
	if tokenOf(r) == "" {
		return "", errors.New("login")
	}
	return tokenOf(r), nil
}

// open sets the value it is given.
func open(out *result) { out.OK = true }

func fill(out map[string]bool) { out["ok"] = true }

func answered(w http.ResponseWriter, r *http.Request) {
	user, ok := auth(w, r)
	if !ok {
		return
	}
	w.Write([]byte(user))
}

func flag(w http.ResponseWriter, r *http.Request) {
	res := check(r)
	if !res.OK {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Write([]byte(res.User))
}

func pointer(w http.ResponseWriter, r *http.Request) {
	if no := refuse(r); no != nil {
		w.WriteHeader(no.status)
		return
	}
	w.Write([]byte("ok"))
}

func failed(w http.ResponseWriter, r *http.Request) {
	user, err := userOf(r)
	if err != nil {
		http.Error(w, "login", http.StatusUnauthorized)
		return
	}
	w.Write([]byte(user))
}

// ignored gets the refusal and goes on.
func ignored(w http.ResponseWriter, r *http.Request) {
	res := check(r)
	w.Write([]byte("hello " + res.User))
}

func changed(w http.ResponseWriter, r *http.Request) {
	res := &result{OK: tokenOf(r) != ""}
	open(res)
	if !res.OK {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Write([]byte("ok"))
}

func filled(w http.ResponseWriter, r *http.Request) {
	res := map[string]bool{"ok": tokenOf(r) != ""}
	fill(res)
	if !res["ok"] {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Write([]byte("ok"))
}

// Serve starts the server.
func Serve() error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /seen/goreturn/answered", answered)
	mux.HandleFunc("GET /seen/goreturn/flag", flag)
	mux.HandleFunc("GET /seen/goreturn/pointer", pointer)
	mux.HandleFunc("GET /seen/goreturn/failed", failed)
	mux.HandleFunc("GET /none/goreturn/ignored", ignored)
	mux.HandleFunc("GET /unknown/goreturn/changed", changed)
	mux.HandleFunc("GET /unknown/goreturn/filled", filled)
	return http.ListenAndServe("127.0.0.1:4010", mux)
}
