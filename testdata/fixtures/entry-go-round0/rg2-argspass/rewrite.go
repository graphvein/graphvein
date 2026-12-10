package main

import "os"

// rewrite turns the word a into b in place.
func rewrite(argv []string) {
	if len(argv) > 1 && argv[1] == "a" {
		argv[1] = "b"
	}
}

func init() {
	rewrite(os.Args)
}
