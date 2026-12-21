// Package portable decides whether this copy of Graphvein is portable
// (ADR 0093 revision 1): a folder named graphvein-data beside the
// executable (symbolic links resolved) holds the settings files
// (workspace.yaml, stores.yaml) and new indexes, as a VS Code portable
// copy keeps its data folder beside the program. Portable mode is on
// exactly when that folder exists.
//
// It also says how a path is written into a file inside a graphvein-data
// folder: relative to that folder when both are on one drive or volume,
// so a copy on a USB drive keeps working when the drive gets another
// letter, and absolute otherwise.
package portable

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DirName is the data folder's name beside the executable.
const DirName = "graphvein-data"

// executable is os.Executable; tests replace it.
var executable = os.Executable

// SetExecutableForTest makes Detect look beside path instead of the
// running binary and returns a function that undoes it. Only tests call
// it.
func SetExecutableForTest(path string) (restore func()) {
	old := executable
	executable = func() (string, error) { return path, nil }
	return func() { executable = old }
}

// State is what Detect found.
type State struct {
	// Dir is the graphvein-data folder beside the executable, whether or
	// not it exists (the place "Make portable" would create).
	Dir string
	// On is true when Dir exists: this copy is portable.
	On bool
}

// UnusableError reports a graphvein-data folder that exists but cannot be
// used (not writable, or a file of that name). Graphvein refuses it on
// every command instead of falling back to the per-user folders, which
// would silently split one copy's data in two.
type UnusableError struct {
	Dir    string
	Reason string
}

func (e *UnusableError) Error() string {
	return fmt.Sprintf("the portable data folder %s %s; Graphvein does not fall back to the per-user folders. Make it writable, or remove it to use the per-user folders", e.Dir, e.Reason)
}

// Detect finds the graphvein-data folder beside the executable. It
// writes nothing but a probe file it removes at once, to tell a folder
// that cannot be written (a read-only drive) from one that can.
func Detect() (State, error) {
	exe, err := executable()
	if err != nil {
		return State{}, fmt.Errorf("finding the program's folder: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return State{}, fmt.Errorf("finding the program's folder: %w", err)
	}
	dir := filepath.Join(filepath.Dir(abs), DirName)
	st := State{Dir: dir}
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return st, nil
	case err != nil:
		return st, &UnusableError{Dir: dir, Reason: "cannot be read (" + err.Error() + ")"}
	case !info.IsDir():
		return st, &UnusableError{Dir: dir, Reason: "is a file, not a folder"}
	}
	if err := writeProbe(dir); err != nil {
		return st, &UnusableError{Dir: dir, Reason: "cannot be written (" + err.Error() + ")"}
	}
	st.On = true
	return st, nil
}

// writeProbe is probe; tests replace it (a read-only folder is writable
// for root and under some Windows ACLs).
var writeProbe = probe

// probe creates and removes a file in dir.
func probe(dir string) error {
	f, err := os.CreateTemp(dir, ".graphvein-write-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// Base returns dir when it is a graphvein-data folder (its base name is
// DirName), else "". A file inside such a folder stores same-volume paths
// relative to it.
func Base(dir string) string {
	if dir != "" && filepath.Base(dir) == DirName {
		return dir
	}
	return ""
}

// Stored is how path p (absolute) is written into a file of the
// graphvein-data folder base: relative to base when both are on one
// drive or volume, else p unchanged. An empty base keeps p.
func Stored(base, p string) string {
	if base == "" || p == "" {
		return p
	}
	return storedFor(runtime.GOOS, base, p, func() bool { return sameDevice(base, p) })
}

// Load is the absolute path a path read from a file of base names: a
// relative one is joined to base; an absolute one is kept.
func Load(base, stored string) string {
	if base == "" || stored == "" || filepath.IsAbs(stored) {
		return stored
	}
	return filepath.Clean(filepath.Join(base, stored))
}

// storedFor is Stored with the operating system and the device test
// passed in, so every platform's rule is tested on every platform: on
// Windows two paths are on one volume when they have the same drive
// letter (in any case) or the same UNC share, and are compared without
// regard to case; elsewhere sameDev decides, and names are compared as
// they are.
func storedFor(goos, base, p string, sameDev func() bool) string {
	if goos == "windows" {
		bv, brest := winVolume(base)
		pv, prest := winVolume(p)
		if bv == "" || pv == "" || !strings.EqualFold(bv, pv) {
			return p
		}
		return relParts(split(brest, `\/`), split(prest, `\/`), true, `\`)
	}
	if !strings.HasPrefix(base, "/") || !strings.HasPrefix(p, "/") || !sameDev() {
		return p
	}
	return relParts(split(base, "/"), split(p, "/"), false, "/")
}

// winVolume splits a Windows path into its volume (C: or \\server\share)
// and the rest; a path without one has an empty volume.
func winVolume(p string) (volume, rest string) {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return p[:2], p[2:]
	}
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
		parts := split(p[2:], `\/`)
		if len(parts) < 2 || parts[0] == "?" || parts[0] == "." {
			// \\?\ and \\.\ paths are not rewritten.
			return "", p
		}
		return `\\` + parts[0] + `\` + parts[1], strings.Join(parts[2:], `\`)
	}
	return "", p
}

// split cuts p into its components at any of seps, dropping empty ones
// and "." and applying "..".
func split(p, seps string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return strings.ContainsRune(seps, r) }) {
		switch part {
		case ".":
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, part)
		}
	}
	return out
}

// relParts is target relative to base, both given as components from one
// root; fold compares components without regard to case. The result for
// the base itself is ".".
func relParts(base, target []string, fold bool, sep string) string {
	common := 0
	for common < len(base) && common < len(target) {
		a, b := base[common], target[common]
		if a != b && !(fold && strings.EqualFold(a, b)) {
			break
		}
		common++
	}
	var parts []string
	for i := common; i < len(base); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, target[common:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, sep)
}

// existingParent is p or its nearest parent that exists.
func existingParent(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}
