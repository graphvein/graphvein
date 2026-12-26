// Package broken imports a folder with two packages.
package broken

import one "example.test/calls/broken/two"

func Broken() {
	one.New().Run()
}
