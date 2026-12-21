//go:build !linux && !darwin && !freebsd && !windows

package storeloc

// freeBytes is not known on this system.
func freeBytes(dir string) (int64, bool) { return 0, false }
