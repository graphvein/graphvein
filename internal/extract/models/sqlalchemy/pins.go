package sqlalchemy

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// pins reads SA-V1's pins for a group whose owner is in file: the
// versions of sqlalchemy and flask-sqlalchemy that the nearest directory
// (from the file's directory up to the repository root) pins in uv.lock,
// poetry.lock, requirements*.txt or an exact pyproject.toml requirement.
// Several different versions in that directory are ambiguous: no pin. It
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
	}
	if v := l.pin(file, "flask-sqlalchemy"); v != "" {
		out["flask-sqlalchemy"] = v
		flaskMajor = strings.Split(v, ".")[0]
	}
	return out, saMajor, flaskMajor
}

// pin finds one package's pinned version for file.
func (l *linker) pin(file, pkg string) string {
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
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		found := map[string]bool{}
		for _, name := range l.dirFiles[dir] {
			full := path.Join(dir, name)
			data := string(l.in.Sources[full])
			switch {
			case name == "uv.lock" || name == "poetry.lock":
				for _, v := range lockVersions(data, pkg) {
					found[v] = true
				}
			case strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt"):
				for _, v := range requirementVersions(data, pkg) {
					found[v] = true
				}
			case name == "pyproject.toml":
				for _, v := range pyprojectVersions(data, pkg) {
					found[v] = true
				}
			}
		}
		if len(found) == 1 {
			for v := range found {
				return v
			}
		}
		if len(found) > 1 || dir == "." || dir == "/" || dir == "" {
			return ""
		}
	}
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

// requirementVersions reads `<pkg>[extras]==<v>` lines.
func requirementVersions(data, pkg string) []string {
	var out []string
	for _, line := range strings.Split(data, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		m := exactPin.FindStringSubmatch(strings.TrimSpace(line))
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
