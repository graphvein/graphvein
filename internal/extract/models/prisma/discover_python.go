package prisma

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// Prisma Client Python starts the Prisma CLI of its own release in the folder
// of the project: 0.11.0 starts 5.4.2 and 0.15.0, the last release, 5.17.0
// (prisma/_config.py of the published packages); 0.10.0 starts 4.15.0. So the
// schema is found by the rule of Prisma 5, and what it says holds whatever the
// language of the client is.
const (
	pythonFirstMinor = 11
	pythonLastMinor  = 15
)

// pythonRequirement is a requirement of the package `prisma` with the first
// number of its version: `prisma = "^0.15.0"`, `"prisma>=0.13"`, `prisma==0.15.0`.
var pythonRequirement = regexp.MustCompile(`(?m)^\s*["']?prisma["']?\s*(?:\[[^\]\n]*\])?\s*(?:=\s*(?:\{[^}\n]*?version\s*=\s*)?["']\s*)?(?:\^|~=|==|>=|~|=)?\s*0\.(\d+)|["']prisma\s*(?:\[[^\]\n]*\])?\s*(?:~=|==|>=)\s*0\.(\d+)`)

// discoverPython finds the schemas of the Python projects that depend on
// Prisma Client Python, but for those a package.json has.
func discoverPython(sources map[string][]byte, taken map[string]bool) []*Package {
	var manifests []string
	for p := range sources {
		if base := path.Base(p); base == "pyproject.toml" || strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt") {
			manifests = append(manifests, p)
		}
	}
	sort.Strings(manifests)
	var out []*Package
	for _, m := range manifests {
		text := string(sources[m])
		found := pythonRequirement.FindStringSubmatch(text)
		if found == nil {
			continue
		}
		minor, _ := strconv.Atoi(found[1] + found[2])
		if minor < pythonFirstMinor || minor > pythonLastMinor || ownPrismaVersion(m, text) {
			continue
		}
		p := &Package{Dir: path.Dir(m), Manifest: m, Major: 5}
		discoverLegacy(sources, p, nil)
		if len(p.Files) == 0 || taken[p.Files[0]] {
			continue
		}
		taken[p.Files[0]] = true
		out = append(out, p)
	}
	return out
}

// ownPrismaVersion reports a project that sets another version of the CLI, or a
// manifest that can't be read.
func ownPrismaVersion(file, text string) bool {
	if path.Base(file) != "pyproject.toml" {
		return false
	}
	doc, err := cargotoml.Parse(text)
	if err != nil {
		return true
	}
	tool, _ := doc["tool"].(cargotoml.Table)
	prisma, _ := tool["prisma"].(cargotoml.Table)
	return prisma["prisma_version"] != nil
}
