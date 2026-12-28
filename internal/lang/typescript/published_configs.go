package typescript

import (
	_ "embed"
	"encoding/json"
	"path"
	"strconv"
	"strings"
	"sync"
)

// Published configurations (row TS-C4 of docs/lang/typescript-structure.md).
// Many projects extend a configuration that a package publishes, such as
// `@tsconfig/node22/tsconfig.json`, which no checkout holds. What a release
// contains never changes, so published_configs.json lists the options that
// module resolution reads, by package and release, as the packages ship them
// (all MIT). A release that no lockfile states, or that the list does not
// have, stays unread.

//go:embed published_configs.json
var publishedConfigsJSON []byte

// publishedRelease holds the configurations of the releases From to To.
type publishedRelease struct {
	From, To string
	// Files are the configurations by their path in the package.
	Files map[string]json.RawMessage
	// Names maps what may follow the package's name to a file, for a package
	// with an exports map; without one a file is named by its path, also
	// without ".json", and the package alone names its tsconfig.json.
	Names map[string]string
}

var publishedConfigs = sync.OnceValue(func() map[string][]publishedRelease {
	out := map[string][]publishedRelease{}
	if err := json.Unmarshal(publishedConfigsJSON, &out); err != nil {
		panic("published_configs.json: " + err.Error())
	}
	return out
})

// releaseNumbers reads a stable version; ok is false for any other.
func releaseNumbers(v string) (out [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func notAfter(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return true
}

// publishedAt finds the configurations of one release of a package.
func publishedAt(name, version string) *publishedRelease {
	v, ok := releaseNumbers(version)
	if !ok {
		return nil
	}
	releases := publishedConfigs()[name]
	for i := range releases {
		from, _ := releaseNumbers(releases[i].From)
		to, _ := releaseNumbers(releases[i].To)
		if notAfter(from, v) && notAfter(v, to) {
			return &releases[i]
		}
	}
	return nil
}

// file is the configuration that rest, the part of an `extends` entry after
// the package's name, names; "" when it names none.
func (p *publishedRelease) file(rest string) string {
	if p.Names != nil {
		return p.Names[rest]
	}
	if rest == "" {
		rest = "tsconfig.json"
	}
	for _, f := range []string{rest, rest + ".json"} {
		if _, ok := p.Files[f]; ok {
			return f
		}
	}
	return ""
}

// publishedConfig is the path of the published configuration that an
// `extends` entry of a file in dir names, where the package would be
// installed: its relative paths lead into the package, as the compiler reads
// them. The configurations of the release are added to the generated ones. ""
// when the package, its locked release or the file is not known.
func (r *ModuleResolver) publishedConfig(dir, ext string) string {
	if strings.HasPrefix(ext, ".") || strings.HasPrefix(ext, "/") {
		return ""
	}
	name := packageName(ext)
	if len(publishedConfigs()[name]) == 0 || r.scannedPackageName(name) {
		return ""
	}
	at, spec := r.declaredRangeOf(dir, name)
	if at == "" {
		return ""
	}
	key := at + "\x00" + name
	version, known := r.lockedPackages[key]
	if !known {
		version = LockedPackage(r.sources, at, name, spec)
		r.lockedPackages[key] = version
	}
	release := publishedAt(name, version)
	if release == nil {
		return ""
	}
	file := release.file(strings.TrimPrefix(strings.TrimPrefix(ext, name), "/"))
	if file == "" {
		return ""
	}
	structureTag("TS-C4")
	root := path.Join(at, "node_modules", name)
	if r.generated == nil {
		r.generated = map[string][]byte{}
	}
	for f, data := range release.Files {
		r.generated[path.Join(root, f)] = data
	}
	return path.Join(root, file)
}

// declaredRangeOf is the nearest folder at or above dir whose package.json
// declares the package name, with the range it states.
func (r *ModuleResolver) declaredRangeOf(dir, name string) (at, spec string) {
	for d := dir; ; d = path.Dir(d) {
		if v, ok := r.packageJSON(path.Join(d, "package.json")); ok {
			for _, field := range dependencyFields {
				if deps, ok := v.get(field); ok && deps.Kind == "object" {
					if s, ok := deps.str(name); ok {
						return d, s
					}
				}
			}
		}
		if d == "." || d == "/" {
			return "", ""
		}
	}
}
