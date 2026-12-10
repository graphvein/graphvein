// Package gostmt (grammar rows GG-21, GG-96): a root whose Execute
// runs only in a goroutine the program does not wait for (a function
// literal, a declared function) serves nothing: the goroutine waits on a
// channel nobody closes, and the call returns after the other root ran.
package gostmt

import "github.com/spf13/cobra"

func run(cmd *cobra.Command, args []string) {}

var ghostCmd = &cobra.Command{Use: "ghostdecl"}

func serve(start chan struct{}) {
	<-start
	_ = ghostCmd.Execute()
}

// Literal starts the ghost root in a function literal.
func Literal() {
	start := make(chan struct{})
	ghost := &cobra.Command{Use: "ghostlit"}
	ghost.AddCommand(&cobra.Command{Use: "sub", Run: run})
	go func() {
		<-start
		_ = ghost.Execute()
	}()
	anchor := &cobra.Command{Use: "anchorlit"}
	anchor.AddCommand(&cobra.Command{Use: "real", Run: run})
	_ = anchor.Execute()
}

// Decl starts the ghost root in a declared function.
func Decl() {
	ghostCmd.AddCommand(&cobra.Command{Use: "sub", Run: run})
	start := make(chan struct{})
	go serve(start)
	anchor := &cobra.Command{Use: "anchordecl"}
	anchor.AddCommand(&cobra.Command{Use: "real", Run: run})
	_ = anchor.Execute()
}
