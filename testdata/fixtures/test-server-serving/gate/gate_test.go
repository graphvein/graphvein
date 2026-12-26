package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDefault(t *testing.T) {
	s := httptest.NewServer(http.DefaultServeMux)
	defer s.Close()
}
