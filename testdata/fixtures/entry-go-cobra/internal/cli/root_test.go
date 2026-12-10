package cli

import (
	"testing"

	"github.com/spf13/cobra"
)

// A test's Execute makes no root (ECB-K3: production scope only).
func TestRoot(t *testing.T) {
	r := &cobra.Command{Use: "probe", Run: ping}
	r.SetArgs([]string{})
	if err := r.Execute(); err != nil {
		t.Fatal(err)
	}
}
