//go:build unix

package connect

import (
	"io/fs"
	"os"
	"syscall"
)

// ownFile reports whether the file belongs to the user Graphvein runs as. A
// file written anew under sudo would become root's, and the agent could not
// read its settings any more.
func ownFile(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || int(st.Uid) == os.Geteuid()
}

func hardLinked(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && st.Nlink > 1
}

// running reports whether a process exists, also one of another user.
func running(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }
