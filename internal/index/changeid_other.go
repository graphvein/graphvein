//go:build !linux && !darwin

package index

import (
	"io/fs"
	"time"
)

// changeID is empty where Go doesn't tell when a file last changed in any way
// (Windows): a program that writes a file of the same size and sets its old
// time back goes unseen until the program that checks starts again, or the
// next index run, which reads every file.
type changeID struct{}

func changeOf(fs.FileInfo) changeID { return changeID{} }

func (changeID) after(time.Time) bool { return false }
