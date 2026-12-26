package testutil

import "net/http/httptest"

// Far serves a router another file of the package makes.
func Far() string {
	s := httptest.NewServer(farMux())
	return s.URL
}
