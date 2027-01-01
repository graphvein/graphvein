package scan

import (
	"path/filepath"
	"strings"
)

// links tells the symbolic links that hide nothing: a link that leads to a
// file or folder of the repository the walk met under its own path. What it
// holds is read there, or has a record of its own there. A link that leads
// outside the repository, nowhere, or to what is left out stays a gap.
type links struct {
	root string
	// met are the files and folders the walk came to, complete only after it.
	met map[string]bool
}

func newLinks(root string) *links {
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return &links{root: root, met: map[string]bool{}}
}

// read reports that the walk met what the link at p leads to.
func (l *links) read(p string) bool {
	target, err := filepath.EvalSymlinks(filepath.Join(l.root, filepath.FromSlash(p)))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(l.root, target)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel == "." || !strings.HasPrefix(rel, "../") && l.met[rel]
}
