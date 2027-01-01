package issue

import (
	"testing"

	"example.com/forge/contexttest"
)

func TestNew(t *testing.T) { contexttest.Mock(t); New() }
