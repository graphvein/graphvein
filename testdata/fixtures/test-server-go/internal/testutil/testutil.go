// Package testutil holds servers for the tests of this module.
package testutil

import (
	"net/http"
	"net/http/httptest"

	"example.com/shop/internal/api"
)

// Backend answers every request below /api/.
func Backend() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", ok)
	mux.HandleFunc("/api/", ok)
	return httptest.NewServer(mux)
}

// Unstarted is the same with a server the test starts.
func Unstarted() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/unstarted", ok)
	srv := httptest.NewUnstartedServer(mux)
	return srv
}

// Real serves the production router to a test.
func Real() *httptest.Server {
	h := api.New()
	return httptest.NewServer(h)
}

func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }
