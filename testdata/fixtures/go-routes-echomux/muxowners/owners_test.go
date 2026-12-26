package muxowners

import (
	"testing"

	"github.com/gorilla/mux"
)

func TestTested(t *testing.T) {
	s := testing.AllocsPerRun
	_ = s
	v := tested()
	v.Tst, _ = mux.NewRouter(), 0
}

func tested() *Tested { return &Tested{} }
