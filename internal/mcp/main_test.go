package mcp

import (
	"os"
	"testing"

	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/shownhash"
)

// TestMain lets the package's tests share the compiled grammars.
func TestMain(m *testing.M) {
	shownhash.Plain() // the goldens hold the stored hashes
	os.Exit(parsetest.Main(m))
}
