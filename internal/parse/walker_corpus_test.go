//go:build graphveincorpus

package parse

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWalkerMatchesAccessorsOnCorpora compares both readings of every tree
// of the local corpora (GRAPHVEIN_WALKER_CORPUS names one directory instead).
func TestWalkerMatchesAccessorsOnCorpora(t *testing.T) {
	dirs, _ := filepath.Glob(filepath.Join("..", "..", "spike", "parsing", ".corpus", "*"))
	if dir := os.Getenv("GRAPHVEIN_WALKER_CORPUS"); dir != "" {
		dirs = []string{dir}
	}
	if len(dirs) == 0 {
		t.Skip("no corpora")
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) { t.Logf("compared: %v", compareWalker(t, dir, 256<<10, 1<<30)) })
	}
}
