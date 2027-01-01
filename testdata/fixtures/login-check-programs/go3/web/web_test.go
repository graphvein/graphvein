package web

import "testing"

func TestA(t *testing.T) { r := New(); r.Use(Auth); r.Get("/t", List); e := NewGin(); e.GET("/tt", GList) }
func TestB(t *testing.T) { r := New(); _ = r; e := NewGin(); _ = e }
