package main

import (
	"errors"
	"net/http"
)

func data(w http.ResponseWriter, r *http.Request) { w.Write([]byte("data")) }

func need(r *http.Request) {
	if r.Header.Get("Authorization") == "" {
		panic(errors.New("x"))
	}
}

func f1(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				w.WriteHeader(401)
			}
		}()
		need(r)
		next.ServeHTTP(w, r)
	})
}

func f2(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer next.ServeHTTP(w, r)
		if r.Header.Get("Authorization") == "" {
			return
		}
	})
}

func f3(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recover()
			next.ServeHTTP(w, r)
		}()
		need(r)
	})
}

func f4(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r) {
			w.WriteHeader(401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowed(r *http.Request) (ok bool) {
	defer func() {
		recover()
		ok = true
	}()
	need(r)
	return false
}

func f5(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		func() {
			defer func() { recover() }()
			need(r)
		}()
		next.ServeHTTP(w, r)
	})
}

func f6(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		go need2(w, r)
		next.ServeHTTP(w, r)
	})
}

func need2(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") == "" {
		w.WriteHeader(401)
	}
}

func mux() *http.ServeMux {
	m := http.NewServeMux()
	m.Handle("/f1", f1(http.HandlerFunc(data)))
	m.Handle("/f2", f2(http.HandlerFunc(data)))
	m.Handle("/f3", f3(http.HandlerFunc(data)))
	m.Handle("/f4", f4(http.HandlerFunc(data)))
	m.Handle("/f5", f5(http.HandlerFunc(data)))
	m.Handle("/f6", f6(http.HandlerFunc(data)))
	return m
}

func main() { http.ListenAndServe(":8080", mux()) }
