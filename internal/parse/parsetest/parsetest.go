// Package parsetest lets the tests of one package share the compiled
// grammars. The parser keeps one engine per cache directory for the life of
// the process, so a test with a directory of its own compiles every grammar
// it uses again, and the machine code stays in memory until the process
// ends. Imported by tests only.
package parsetest

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

var shared struct {
	sync.Mutex
	running bool
	dir     string
}

// Main runs the package's tests and then removes the shared directory. A
// package that calls CacheDir has this TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(parsetest.Main(m)) }
func Main(m *testing.M) int {
	shared.Lock()
	shared.running = true
	shared.Unlock()
	code := m.Run()
	shared.Lock()
	defer shared.Unlock()
	shared.running = false
	if shared.dir != "" {
		if err := os.RemoveAll(shared.dir); err != nil {
			fmt.Fprintln(os.Stderr, "removing the shared grammar cache:", err)
			if code == 0 {
				code = 1
			}
		}
	}
	return code
}

// CacheDir is the parse.Options.CacheDir of every test in this process that
// does not test the cache itself. It is new for each process, so no test
// reads what an earlier run left.
func CacheDir(t testing.TB) string {
	t.Helper()
	shared.Lock()
	defer shared.Unlock()
	if !shared.running {
		t.Fatal("the package needs a TestMain that calls parsetest.Main")
	}
	if shared.dir == "" {
		dir, err := os.MkdirTemp("", "graphvein-grammars-")
		if err != nil {
			t.Fatal(err)
		}
		shared.dir = dir
	}
	return filepath.Join(shared.dir, "wazero")
}
