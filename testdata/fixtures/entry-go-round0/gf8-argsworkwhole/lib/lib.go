// Package lib replaces the whole argument list when the first word is a.
package lib

import "os"

var _ = rewrite()

func rewrite() bool {
	if len(os.Args) > 1 && os.Args[1] == "a" {
		os.Args = []string{os.Args[0], "b"}
	}
	return true
}
