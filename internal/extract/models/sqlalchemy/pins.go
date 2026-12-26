package sqlalchemy

import (
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// pins reads SA-V1's pins for a group whose owner is in file: the
// versions of sqlalchemy and flask-sqlalchemy that the nearest directory
// (from the file's directory up to the repository root) pins in uv.lock,
// poetry.lock, pdm.lock, Pipfile.lock, requirements*.txt (also in a
// requirements directory) or an exact pyproject.toml or setup.py
// requirement. Several different versions in that directory are ambiguous:
// no pin. Without a pin, a requirement that admits no 2.0 or 2.1 release
// stands for another major. It
// returns the pins, the SQLAlchemy major ("2.0", "2.1", or the version for
// another major) and the Flask-SQLAlchemy major.
func (l *linker) pins(file string) (map[string]any, string, string) {
	out := map[string]any{}
	saMajor, flaskMajor := "", ""
	if v := l.pin(file, "sqlalchemy"); v != "" {
		out["sqlalchemy"] = v
		parts := strings.Split(v, ".")
		if len(parts) >= 2 {
			saMajor = parts[0] + "." + parts[1]
		}
	} else if len(l.pinned(file, "sqlalchemy")) == 0 {
		if spec := l.excluded(file, "sqlalchemy", []string{"2.0", "2.1"}); spec != "" {
			spec = strings.TrimPrefix(spec, "sqlalchemy ")
			out["sqlalchemy"], saMajor = spec, spec
		}
	}
	if v := l.pin(file, "flask-sqlalchemy"); v != "" {
		out["flask-sqlalchemy"] = v
		flaskMajor = strings.Split(v, ".")[0]
	} else if len(l.pinned(file, "flask-sqlalchemy")) == 0 {
		if spec := l.excluded(file, "flask-sqlalchemy", []string{"3.0", "3.1"}); spec != "" {
			spec = strings.TrimPrefix(spec, "flask-sqlalchemy ")
			out["flask-sqlalchemy"], flaskMajor = spec, spec
		}
	}
	return out, saMajor, flaskMajor
}

// pin finds one package's pinned version for file.
func (l *linker) pin(file, pkg string) string {
	if found := l.pinned(file, pkg); len(found) == 1 {
		return found[0]
	}
	return ""
}

// PinnedVersions lists the versions of a package the nearest directory
// from file's up to the repository root pins (the files and forms of
// SA-V1), sorted; more than one is ambiguous. The Alembic front end reads
// its own pin with it (row AL-K1).
func PinnedVersions(sources map[string][]byte, file, pkg string) []string {
	return (&linker{in: Input{Sources: sources}}).pinned(file, pkg)
}

// ExcludedBy returns the requirement of a package that admits no release of
// the minor lines ("1.18"), read in the nearest directory from file's up
// that writes one, or "" (no requirement excludes them all, or a form this
// reader does not evaluate).
func ExcludedBy(sources map[string][]byte, file, pkg string, minors []string) string {
	return (&linker{in: Input{Sources: sources}}).excluded(file, pkg, minors)
}

// files lists the retained files of a directory by name, those of its
// requirements directory with the prefix "requirements/".
func (l *linker) files(dir string) []string {
	if l.dirFiles == nil {
		l.dirFiles = map[string][]string{}
		for f := range l.in.Sources {
			d := path.Dir(f)
			l.dirFiles[d] = append(l.dirFiles[d], path.Base(f))
		}
		for d := range l.dirFiles {
			sort.Strings(l.dirFiles[d])
		}
	}
	out := slices.Clone(l.dirFiles[dir])
	for _, name := range l.dirFiles[path.Join(dir, "requirements")] {
		if strings.HasSuffix(name, ".txt") {
			out = append(out, "requirements/"+name)
		}
	}
	return out
}

func requirementsFile(name string) bool {
	return strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt")
}

func (l *linker) pinned(file, pkg string) []string {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		found := map[string]bool{}
		for _, name := range l.files(dir) {
			data := string(l.in.Sources[path.Join(dir, name)])
			var versions []string
			switch {
			case name == "uv.lock" || name == "poetry.lock" || name == "pdm.lock":
				versions = lockVersions(data, pkg)
			case name == "Pipfile.lock":
				versions = pipfileVersions(data, pkg)
			case requirementsFile(name):
				versions = requirementVersions(data, pkg)
			case name == "pyproject.toml":
				versions = append(pyprojectVersions(data, pkg), poetryVersions(data, pkg)...)
			case name == "setup.py":
				versions = pyprojectVersions(data, pkg)
			}
			for _, v := range versions {
				found[v] = true
			}
		}
		if len(found) > 0 {
			return slices.Sorted(maps.Keys(found))
		}
		if dir == "." || dir == "/" || dir == "" {
			return nil
		}
	}
}

func (l *linker) excluded(file, pkg string, minors []string) string {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		var specs []string
		for _, name := range l.files(dir) {
			data := string(l.in.Sources[path.Join(dir, name)])
			switch {
			case requirementsFile(name):
				for _, line := range requirementLines(data) {
					specs = append(specs, specOf(line, pkg)...)
				}
			case name == "pyproject.toml", name == "setup.py":
				for _, m := range quoted.FindAllStringSubmatch(data, -1) {
					specs = append(specs, specOf(strings.TrimSpace(m[1]+m[2]), pkg)...)
				}
				if name == "pyproject.toml" {
					for _, v := range poetryRequirements(data, pkg) {
						if v != "" && v[0] >= '0' && v[0] <= '9' {
							v = "==" + v
						}
						specs = append(specs, v)
					}
				}
			}
		}
		// Every requirement written must exclude the lines (one may stand
		// under a marker the other does not).
		if len(specs) > 0 && !slices.ContainsFunc(specs, func(s string) bool { return admits(s, minors) }) {
			return pkg + " " + specs[0]
		}
		if dir == "." || dir == "/" || dir == "" {
			return ""
		}
	}
}

var requirement = regexp.MustCompile(`^([A-Za-z0-9_.-]+?)\s*(\[[^\]]*\])?\s*\(?((?:[<>=!~]=?=?\s*[0-9][0-9A-Za-z.*+-]*\s*,?\s*)+)\)?\s*(;.*)?$`)

// specOf is the version specifier of a requirement of the package.
func specOf(line, pkg string) []string {
	m := requirement.FindStringSubmatch(line)
	if m == nil || normalizeName(m[1]) != pkg {
		return nil
	}
	return []string{strings.TrimSpace(m[3])}
}

var clause = regexp.MustCompile(`^(===|==|~=|!=|<=|>=|<|>|\^|~)\s*([0-9]+(?:\.[0-9]+)*)(\.\*)?$`)

// admits reports whether a specifier (comma-separated clauses of PEP 440, or
// Poetry's ^ and ~) admits some release <minor>.0 to <minor>.99 of the
// lines. A clause it does not read admits every release.
func admits(spec string, minors []string) bool {
	type bound struct {
		op       string
		release  []int
		wildcard bool
	}
	var bounds []bound
	for _, c := range strings.Split(spec, ",") {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		m := clause.FindStringSubmatch(c)
		if m == nil {
			return true
		}
		bounds = append(bounds, bound{m[1], release(m[2]), m[3] != ""})
	}
	prefix := func(v, of []int) bool { return len(v) >= len(of) && slices.Equal(v[:len(of)], of) }
	ok := func(b bound, v []int) bool {
		at := compareRelease(v, b.release)
		switch b.op {
		case "==", "===":
			return b.wildcard && prefix(v, b.release) || !b.wildcard && at == 0
		case "!=":
			return !(b.wildcard && prefix(v, b.release) || !b.wildcard && at == 0)
		case "<":
			return at < 0
		case "<=":
			return at <= 0
		case ">":
			return at > 0
		case ">=":
			return at >= 0
		case "~=":
			return at >= 0 && prefix(v, b.release[:max(len(b.release)-1, 1)])
		case "~":
			return at >= 0 && prefix(v, b.release[:min(len(b.release), 2)])
		}
		// ^: up to the next change of the first non-zero part.
		keep := 1
		for keep < len(b.release) && b.release[keep-1] == 0 {
			keep++
		}
		return at >= 0 && prefix(v, b.release[:keep])
	}
	for _, minor := range minors {
		for patch := range 100 {
			v := append(release(minor), patch)
			if !slices.ContainsFunc(bounds, func(b bound) bool { return !ok(b, v) }) {
				return true
			}
		}
	}
	return false
}

func release(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

func compareRelease(a, b []int) int {
	at := func(v []int, i int) int {
		if i < len(v) {
			return v[i]
		}
		return 0
	}
	for i := range max(len(a), len(b)) {
		if d := at(a, i) - at(b, i); d != 0 {
			return d
		}
	}
	return 0
}

// pipfileVersions reads the exact versions of Pipfile.lock's groups.
func pipfileVersions(data, pkg string) []string {
	var groups map[string]json.RawMessage
	if json.Unmarshal([]byte(data), &groups) != nil {
		return nil
	}
	var out []string
	for _, group := range []string{"default", "develop"} {
		var packages map[string]struct{ Version string }
		if json.Unmarshal(groups[group], &packages) != nil {
			continue
		}
		for name, p := range packages {
			if v, ok := strings.CutPrefix(p.Version, "=="); ok && normalizeName(name) == pkg {
				out = append(out, v)
			}
		}
	}
	return out
}

var (
	poetryTable = regexp.MustCompile(`^\[tool\.poetry\.(?:dependencies|dev-dependencies|group\.[^\]]+\.dependencies)\]$`)
	poetryLine  = regexp.MustCompile(`^"?([A-Za-z0-9_.-]+)"?\s*=\s*(?:"([^"]*)"|\{.*\bversion\s*=\s*"([^"]*)".*\})`)
	plainPin    = regexp.MustCompile(`^(?:==\s*)?([0-9]+(?:\.[0-9]+)+[0-9A-Za-z.+-]*)$`)
)

// poetryRequirements lists the version constraints Poetry's dependency
// tables write for a package.
func poetryRequirements(data, pkg string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = poetryTable.MatchString(line)
			continue
		}
		if m := poetryLine.FindStringSubmatch(line); in && m != nil && normalizeName(m[1]) == pkg {
			out = append(out, m[2]+m[3])
		}
	}
	return out
}

// poetryVersions are poetryRequirements' exact versions ("1.12.1").
func poetryVersions(data, pkg string) []string {
	var out []string
	for _, v := range poetryRequirements(data, pkg) {
		if m := plainPin.FindStringSubmatch(v); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func normalizeName(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "_", "-"), ".", "-")
}

// lockVersions reads `name = "<pkg>"` followed by `version = "<v>"` in a
// [[package]] block of uv.lock or poetry.lock.
func lockVersions(data, pkg string) []string {
	var out []string
	lines := strings.Split(data, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "name = \"") || normalizeName(strings.Trim(strings.TrimPrefix(line, "name = "), "\"")) != pkg {
			continue
		}
		if i == 0 || strings.TrimSpace(lines[i-1]) != "[[package]]" || i+1 >= len(lines) {
			continue
		}
		next := strings.TrimSpace(lines[i+1])
		if strings.HasPrefix(next, "version = \"") {
			out = append(out, strings.Trim(strings.TrimPrefix(next, "version = "), "\""))
		}
	}
	return out
}

var exactPin = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*(\[[^\]]*\])?\s*==\s*([0-9][0-9A-Za-z.+-]*)\s*(;.*)?$`)

// requirementLines are the requirements of a pip file: comments, options
// (pip-compile's --hash) and line continuations removed.
func requirementLines(data string) []string {
	var out []string
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\\\n", " ")
	for _, line := range strings.Split(data, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if i := strings.Index(line, " --"); i >= 0 {
			line = line[:i]
		}
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// requirementVersions reads `<pkg>[extras]==<v>` lines.
func requirementVersions(data, pkg string) []string {
	var out []string
	for _, line := range requirementLines(data) {
		m := exactPin.FindStringSubmatch(line)
		if m != nil && normalizeName(m[1]) == pkg {
			out = append(out, m[3])
		}
	}
	return out
}

var quoted = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)

// pyprojectVersions reads exact requirement strings ("<pkg>==<v>").
func pyprojectVersions(data, pkg string) []string {
	var out []string
	for _, m := range quoted.FindAllStringSubmatch(data, -1) {
		s := m[1] + m[2]
		if p := exactPin.FindStringSubmatch(strings.TrimSpace(s)); p != nil && normalizeName(p[1]) == pkg {
			out = append(out, p[3])
		}
	}
	return out
}
