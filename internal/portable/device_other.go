//go:build !unix

package portable

// sameDevice is not used on Windows, where the drive letter or UNC share
// decides; on other systems nothing is known, so paths stay absolute.
func sameDevice(a, b string) bool { return false }
