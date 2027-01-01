package index

import (
	"io/fs"
	"syscall"
	"time"
)

// changeID is the inode of a file and the time its content, name or rights last
// changed, which no program can set back.
type changeID struct {
	inode uint64
	at    time.Time
}

func changeOf(info fs.FileInfo) changeID {
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		return changeID{s.Ino, time.Unix(s.Ctimespec.Unix())}
	}
	return changeID{}
}

func (c changeID) after(t time.Time) bool { return c.at.After(t) }
