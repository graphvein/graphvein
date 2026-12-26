//go:build !tagged

package builds

import "os/signal"

// Use calls the package os/signal; only tagged builds have a variable signal.
func Use() { signal.Reset() }
