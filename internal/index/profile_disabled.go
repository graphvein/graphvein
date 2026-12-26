//go:build !graphveinprofile

package index

func profileCacheHit(string)                {}
func profilingReplays() bool                { return false }
func profileReplayValidation(string) func() { return nil }

func profileBoundary(string) {}
