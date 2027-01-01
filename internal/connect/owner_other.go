//go:build !unix

package connect

import (
	"io/fs"
	"os"
)

// Windows takes a new file's owner and rights from its folder.
func ownFile(fs.FileInfo) bool    { return true }
func hardLinked(fs.FileInfo) bool { return false }

// running reports whether a process exists. Windows opens it to find it.
func running(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return os.IsPermission(err)
	}
	_ = p.Release()
	return true
}
