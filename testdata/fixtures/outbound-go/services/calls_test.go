package services

import (
	"net/http"
	"testing"
)

// A test file carries no outbound payload.
func TestCall(t *testing.T) {
	_, _ = http.Get("https://api.github.com/test")
}
