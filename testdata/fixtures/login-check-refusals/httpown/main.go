package main

import (
	"net/http"

	"example.com/other/problems"
)

type handler func(w http.ResponseWriter, r *http.Request) error

type apiError struct{ code int }

func (e apiError) Error() string { return "x" }

func (e apiError) write(w http.ResponseWriter) { w.WriteHeader(e.code) }

func wrap(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			problems.Write(w, err)
		}
	}
}

func wrapped(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("Authorization") == "" {
		return apiError{401}
	}
	w.Write([]byte("x"))
	return nil
}

func method(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") == "" {
		apiError{401}.write(w)
		return
	}
	w.Write([]byte("x"))
}

func header(w http.ResponseWriter, r *http.Request) {
	if !problems.Valid(r.Header) {
		w.WriteHeader(401)
		return
	}
	w.Write([]byte("x"))
}

func headerErr(w http.ResponseWriter, r *http.Request) {
	if err := problems.Check(r.Header); err != nil {
		http.Error(w, "x", err.Code)
		return
	}
	w.Write([]byte("x"))
}

func main() {
	http.HandleFunc("/unknown/wrapped", wrap(wrapped))
	http.HandleFunc("/unknown/method", method)
	http.HandleFunc("/unknown/header", header)
	http.HandleFunc("/unknown/headerErr", headerErr)
	http.ListenAndServe(":80", nil)
}
