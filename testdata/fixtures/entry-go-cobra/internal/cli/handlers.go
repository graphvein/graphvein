package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

type serveHandler struct{ port int }

func (h *serveHandler) run(cmd *cobra.Command, args []string) error {
	fmt.Println("serve on", h.port)
	return nil
}

func runVersion(cmd *cobra.Command, args []string) { fmt.Println("v1") }

func runExtra(cmd *cobra.Command, args []string) error { return nil }

func serveAPI(cmd *cobra.Command, args []string) error { return nil }

func ping(cmd *cobra.Command, args []string) {}

func getValue(cmd *cobra.Command, args []string) error { return nil }

func setValue(cmd *cobra.Command, args []string) error { return nil }

func listA(cmd *cobra.Command, args []string) error { return nil }

func listB(cmd *cobra.Command, args []string) error { return nil }

func runStatus(cmd *cobra.Command, args []string) error { return nil }

func runStatusVerbose(cmd *cobra.Command, args []string) error { return errors.New("verbose") }

// wrap returns a new function: a handler through a call is not proven.
func wrap(f func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error { return f(cmd, args) }
}
