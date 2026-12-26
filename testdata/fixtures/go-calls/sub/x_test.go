package sub_test

import (
	"testing"

	"example.test/calls/sub"
)

type deeper struct{}

func (deeper) secret() {}

type keeps struct{ deeper }

// outer has sub's secret at depth 1, which is not visible here.
type outer struct {
	sub.Store
	keeps
}

func TestOutside(t *testing.T) {
	sub.Fresh().Shown()
	sub.Open().Load()
	outer{}.secret()
	outer{}.Load()
}
