package main

import (
	"net/http/httptest"
	"testing"
)

func TestRouter(t *testing.T) {
	s := httptest.NewServer(setupRouter())
	defer s.Close()
}

func TestServed(t *testing.T) {
	r := setupRouter()
	s := httptest.NewServer(r)
	defer s.Close()
}
