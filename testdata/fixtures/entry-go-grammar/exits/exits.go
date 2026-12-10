// Package exits: the exits of GG-144..GG-146 end the straight-line part:
// what follows them is dead.
package exits

import (
	"log"
	"os"
	"runtime"
	"syscall"

	"github.com/spf13/cobra"
)

func run(cmd *cobra.Command, args []string) {}

// Logger ends with a *log.Logger's Fatal.
func Logger() {
	root := &cobra.Command{Use: "logger"}
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	go func() { _ = root.Execute() }()
	l := log.New(os.Stderr, "", 0)
	l.Fatal("stop")
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}

// Sys ends with syscall.Exit.
func Sys() {
	root := &cobra.Command{Use: "sys"}
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	go func() { _ = root.Execute() }()
	syscall.Exit(0)
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}

// Goexit ends its goroutine with runtime.Goexit.
func Goexit() {
	root := &cobra.Command{Use: "goexit"}
	root.AddCommand(&cobra.Command{Use: "before", Run: run})
	go func() { _ = root.Execute() }()
	runtime.Goexit()
	root.AddCommand(&cobra.Command{Use: "after", Run: run})
}
