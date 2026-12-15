// Package proxy mounts single-host reverse proxies (row OB-GO6).
package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// Routes mounts the proxies on a ServeMux.
func Routes() *http.ServeMux {
	mux := http.NewServeMux()
	target, err := url.Parse("http://backend:8080/base")
	if err != nil {
		panic(err)
	}
	api := httputil.NewSingleHostReverseProxy(target)
	mux.Handle("/api/", http.StripPrefix("/api", api))

	other, err := url.Parse("http://legacy:8081")
	if err != nil {
		panic(err)
	}
	legacy := httputil.NewSingleHostReverseProxy(other)
	legacy.Director = func(r *http.Request) { r.URL.Path = "/rewritten" }
	mux.Handle("/legacy/", legacy)
	return mux
}
