package main

import (
	"example.com/forge/checks"
	"example.com/forge/issue"
)

func main() {
	issue.New()
	checks.Run()
}
