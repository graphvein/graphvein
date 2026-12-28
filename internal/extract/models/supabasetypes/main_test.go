package supabasetypes_test

import (
	"os"
	"testing"

	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestMain lets the package's tests share the compiled grammars.
func TestMain(m *testing.M) { os.Exit(parsetest.Main(m)) }
