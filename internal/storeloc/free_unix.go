//go:build linux || darwin || freebsd

package storeloc

import "golang.org/x/sys/unix"

// freeBytes is the space an unprivileged user can still write on the file
// system holding dir; ok is false when it cannot be read.
func freeBytes(dir string) (int64, bool) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, false
	}
	return int64(uint64(st.Bavail) * uint64(st.Bsize)), true
}
