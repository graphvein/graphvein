//go:build !unix

package connect

import "io/fs"

// Windows takes a new file's owner and rights from its folder.
func ownFile(fs.FileInfo) bool    { return true }
func hardLinked(fs.FileInfo) bool { return false }
