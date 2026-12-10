// Package cli is the "tool" program: a root built by a factory, children
// from factories, package vars and literals, and the refused forms.
package cli

import (
	"os"

	"github.com/spf13/cobra"
)

// Execute runs the root (ECB-K3: Execute on the result of a factory).
func Execute() error {
	return NewRoot().Execute()
}

// NewRoot builds the command tree (ECB-K2: one local bound to one literal).
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "tool [command]",
		Short: "Entry point fixture",
	}
	root.AddCommand(newServe(), versionCmd, newConfig(), newAuth())
	root.AddCommand(&cobra.Command{Use: "ping", Run: ping})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		root.AddCommand(extraCmd)
	}
	root.AddCommand(newMisc())
	return root
}

// newMisc holds the children whose names are not proven: a name from a
// parameter and a spread. Their siblings' handlers cannot be told apart
// from theirs (a sibling may share a name, ECB-P1), so they live in their
// own group.
func newMisc() *cobra.Command {
	misc := &cobra.Command{Use: "misc"}
	misc.AddCommand(&cobra.Command{Use: "peer", Run: ping})
	misc.AddCommand(dynamic("dyn"))
	misc.AddCommand(more()...)
	return misc
}

// versionCmd is a package var (ECB-K1) with literal aliases (ECB-R1) and a
// named Run handler (ECB-H1).
var versionCmd = &cobra.Command{
	Use:     "version",
	Aliases: []string{"v", "ver"},
	Run:     runVersion,
}

// extraCmd is registered in a branch (ECB-C2).
var extraCmd = &cobra.Command{
	Use:    "extra",
	Hidden: os.Getenv("ENTRY_FIXTURE_HIDE") != "",
	RunE:   runExtra,
}

// newServe returns a local bound to a literal; RunE is a method value of a
// local bound to &serveHandler{} (ECB-H1).
func newServe() *cobra.Command {
	h := &serveHandler{port: 8080}
	cmd := &cobra.Command{
		Use:  "serve [flags]",
		RunE: h.run,
	}
	cmd.AddCommand(&cobra.Command{Use: "api", Hidden: true, RunE: serveAPI})
	cmd.AddCommand(newServeDebug())
	return cmd
}

// newServeDebug returns its literal directly (ECB-K2); the handler is a
// function literal (ECB-H2) and the command is deprecated (ECB-R1).
func newServeDebug() *cobra.Command {
	return &cobra.Command{
		Use:        "debug",
		Deprecated: "use serve api",
		Run:        func(*cobra.Command, []string) {},
	}
}

// newConfig is a group without a handler (ECB-H1: handler none); "get"
// takes its handler by a later store (ECB-H3), "set" through a call
// (unproven), "list" and "ls" clash on the word "list" (ECB-P1).
func newConfig() *cobra.Command {
	cfg := &cobra.Command{Use: "config"}
	get := &cobra.Command{Use: "get"}
	get.RunE = getValue
	set := &cobra.Command{Use: "set", RunE: wrap(setValue)}
	cfg.AddCommand(get, set)
	cfg.AddCommand(&cobra.Command{Use: "list", RunE: listA}, &cobra.Command{Use: "ls", Aliases: []string{"list"}, RunE: listB})
	cfg.AddCommand(statusCmd)
	return cfg
}

// newAuth returns early before its literal (that return does not make the
// children conditional) and after "login" (so "logout" is conditional).
func newAuth() *cobra.Command {
	if os.Getenv("ENTRY_FIXTURE_NOAUTH") != "" {
		return nil
	}
	cmd := &cobra.Command{Use: "auth"}
	cmd.AddCommand(&cobra.Command{Use: "login", Run: ping})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") == "" {
		return cmd
	}
	cmd.AddCommand(&cobra.Command{Use: "logout", Run: ping})
	return cmd
}

// statusCmd's handler is replaced in a branch of init (ECB-H3 refusal:
// handler unproven).
var statusCmd = &cobra.Command{Use: "status", RunE: runStatus}

func init() {
	if os.Getenv("ENTRY_FIXTURE_VERBOSE") != "" {
		statusCmd.RunE = runStatusVerbose
	}
}

// dynamic names its command from a parameter (ECB-K1 refusal).
func dynamic(name string) *cobra.Command {
	return &cobra.Command{Use: name, Run: ping}
}

// more returns a slice; its spread is no proven child (ECB-C1 refusal).
func more() []*cobra.Command {
	return []*cobra.Command{{Use: "more", Run: ping}}
}
