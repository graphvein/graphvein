package main

// len shadows the builtin in the whole package.
var len = rewrite

func rewrite(s []string) int {
	for i := range s {
		if s[i] == "a" {
			s[i] = "b"
		}
	}
	return 2
}
