// Package httpx builds the HTTP clients of the fixture.
package httpx

import (
	"net/http"
	"time"
)

// New returns a client with a timeout (its one result is *http.Client).
func New() *http.Client {
	return &http.Client{Timeout: 5 * time.Second}
}

// Doer is an interface a request may be sent through (not proven).
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}
