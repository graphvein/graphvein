package main

import (
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{Use: "tool", Short: "calls https://svc:{{P:cobra-description}}@h.example.net", Run: func(cmd *cobra.Command, args []string) {}}
	root.Flags().String("token", "{{P:cobra-default}}", "like https://svc:{{P:cobra-usage}}@h.example.net")
	root.Flags().String("url", "https://svc:{{P:cobra-url}}@h.example.net/?token={{P:cobra-url-query}}", "the address")
	root.Execute()
}
