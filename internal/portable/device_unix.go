//go:build unix

package portable

import "syscall"

// sameDevice reports whether a and the nearest existing parent of b lie
// on one device (one mounted file system).
func sameDevice(a, b string) bool {
	var sa, sb syscall.Stat_t
	if syscall.Stat(existingParent(a), &sa) != nil || syscall.Stat(existingParent(b), &sb) != nil {
		return false
	}
	return sa.Dev == sb.Dev
}
