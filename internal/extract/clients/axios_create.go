package clients

import (
	"encoding/json"
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models/lockfile"
)

// importedCreate reports the name of `import { create } from 'axios'`, also
// under another name.
func (r *resolver) importedCreate(file string, scope int, callee expr) bool {
	if callee.Kind != "identifier" {
		return false
	}
	b, at, ok := r.binding(file, scope, callee.Name)
	return ok && at == 0 && b.Module == "axios" && b.Export == "create" && r.exportsCreate(file)
}

// exportsCreate reports whether the axios of a file's package exports create
// by name. Its ES module does from 1.16.0 on (index.js of the published
// packages 1.15.2 and 1.16.0); the version is the locked one, or the one the
// manifest fixes. An unknown version does, since the import needs it.
func (r *resolver) exportsCreate(file string) bool {
	dir := r.packageDirectory(file)
	if out, ok := r.createExported[dir]; ok {
		return out
	}
	if r.createExported == nil {
		r.createExported = map[string]bool{}
	}
	var manifest struct {
		Dependencies     map[string]string `json:"dependencies"`
		DevDependencies  map[string]string `json:"devDependencies"`
		PeerDependencies map[string]string `json:"peerDependencies"`
	}
	spec := ""
	if json.Unmarshal(r.sources[path.Join(dir, "package.json")], &manifest) == nil {
		for _, list := range []map[string]string{manifest.Dependencies, manifest.DevDependencies, manifest.PeerDependencies} {
			if spec == "" {
				spec = list["axios"]
			}
		}
	}
	version, _, _ := lockfile.Locked(r.sources, dir, "axios", spec)
	if fixed := strings.TrimPrefix(spec, "~"); version == "" && lockfile.AtLeast(fixed, 0, 0) {
		version = fixed
	}
	out := version == "" && lockfile.Major(spec) != 0 || lockfile.AtLeast(version, 1, 16)
	r.createExported[dir] = out
	return out
}
