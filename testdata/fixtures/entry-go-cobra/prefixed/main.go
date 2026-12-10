// Command pfx turns on prefix matching (ECB-U1: its root carries
// matching_unread).
package main

import "github.com/spf13/cobra"

// Root builds the root.
func Root() *cobra.Command {
	root := &cobra.Command{Use: "pfx"}
	root.AddCommand(&cobra.Command{Use: "status", Run: status})
	return root
}

func main() {
	cobra.EnablePrefixMatching = true
	_ = Root().Execute()
}

func status(cmd *cobra.Command, args []string) {}
