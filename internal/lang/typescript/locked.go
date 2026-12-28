package typescript

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models/lockfile"
)

// exactRelease matches a version a registry serves.
var exactRelease = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)

// LockedPackage is the version of the package name that the lockfile of the
// package folder dir locks: lockfile.Locked, or the text lockfile of Bun when
// no other lockfile stands at or above the folder. "" when none says so.
// spec is the range the package.json states.
func LockedPackage(sources map[string][]byte, dir, name, spec string) string {
	if v, file, _ := lockfile.Locked(sources, dir, name, spec); file != "" {
		return v
	}
	for d := dir; ; d = path.Dir(d) {
		if data, ok := sources[path.Join(d, "bun.lock")]; ok {
			return bunVersion(data, relPath(d, dir), name)
		}
		if d == "." || d == "/" || d == "" {
			return ""
		}
	}
}

// bunVersion reads a bun.lock. Its packages are keyed by name, and by
// `<workspace package>/<name>` where one workspace package has a version of
// its own.
func bunVersion(data []byte, workspace, name string) string {
	var lock struct {
		Workspaces map[string]struct{ Name string }
		Packages   map[string][]json.RawMessage
	}
	if DecodeMetadata(data, &lock) != nil {
		return ""
	}
	if workspace == "." {
		workspace = ""
	}
	entry := lock.Packages[lock.Workspaces[workspace].Name+"/"+name]
	if len(entry) == 0 {
		entry = lock.Packages[name]
	}
	var text string
	if len(entry) == 0 || json.Unmarshal(entry[0], &text) != nil {
		return ""
	}
	v, ok := strings.CutPrefix(text, name+"@")
	if !ok || !exactRelease.MatchString(v) {
		return ""
	}
	return v
}
