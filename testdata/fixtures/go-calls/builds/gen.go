//go:build ignore

package main

import "example.test/calls/sub"

type Holder struct{ sub.Store }

func main() {
	Holder{}.Load()
	sub.Open().Part.Work()
}
