package testutil

import (
	"net/http"
	"net/http/httptest"
)

// Held keeps the server in a variable.
func Held(use func(string)) {
	mux := http.NewServeMux()
	mux.HandleFunc("/held", ok)
	s := httptest.NewServer(mux)
	defer s.Close()
	use(s.URL)
}

// Configured writes the server as a literal.
func Configured() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/configured", ok)
	s := &httptest.Server{Config: &http.Server{Handler: mux}}
	return s
}

// Made serves a router only test servers use.
func Made() *httptest.Server {
	return httptest.NewServer(stubMux())
}

func stubMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/made", ok)
	return mux
}

func farMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/far", ok)
	return mux
}
