// Package tool rewrites the first argument a to b when it is initialized.
package tool

import "os"

func init() {
	if len(os.Args) > 1 && os.Args[1] == "a" {
		os.Args[1] = "b"
	}
}
