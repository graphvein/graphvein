package main

import "net/http"

// signed adds the login of this service to every request.
type signed struct{ next http.RoundTripper }

func (s signed) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Header.Set("X-Service-Key", serviceKey)
	return s.next.RoundTrip(r)
}

func newClient() *http.Client { return &http.Client{Transport: signed{http.DefaultTransport}} }
