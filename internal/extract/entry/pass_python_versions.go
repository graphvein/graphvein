package entry

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// Versions of the Python entry libraries (rows ECK-V1, ETY-V1, EMC-V1,
// EMF-V1; toolchain rows GPY-22..GPY-31; claim file section "Versions").
// The admitted releases are exactly the ones the API audit read
// (scripts/oracle/entry_py/releases.json); the behaviour lines are the
// audit's CK-L*, TY-L*, MC-L*/MV-L* and MF-L* lines.

// pyLine is one behaviour line of a library: its audited releases lo..hi.
type pyLine struct{ id, lo, hi string }

// pyLib is one library: its distributions (the code-carrying ones
// included, GPY-27), its audited releases in order and its lines.
type pyLib struct {
	dists    []string
	releases []string
	lines    []pyLine
}

var pyLibs = map[string]pyLib{
	"click": {dists: []string{"click"},
		releases: strings.Fields("8.1.0 8.1.1 8.1.2 8.1.3 8.1.4 8.1.5 8.1.6 8.1.7 8.1.8 8.2.0 8.2.1 8.3.0 8.3.1 8.3.2 8.3.3 8.4.0 8.4.1 8.4.2 8.5.0 8.5.1"),
		lines: []pyLine{{"CK-L1", "8.1.0", "8.1.3"}, {"CK-L2", "8.1.4", "8.1.8"}, {"CK-L3", "8.2.0", "8.2.1"}, {"CK-L4", "8.3.0", "8.3.3"},
			{"CK-L5", "8.4.0", "8.5.1"}}},
	"typer": {dists: []string{"typer", "typer-slim"},
		releases: strings.Fields("0.9.0 0.9.1 0.9.2 0.9.3 0.9.4 0.10.0 0.11.0 0.11.1 0.12.0 0.12.1 0.12.2 0.12.3 0.12.4 0.12.5 0.13.0 0.13.1 " +
			"0.14.0 0.15.0 0.15.1 0.15.2 0.15.3 0.15.4 0.16.0 0.16.1 0.17.0 0.17.1 0.17.2 0.17.3 0.17.4 0.17.5 0.18.0 0.19.0 0.19.1 0.19.2 " +
			"0.20.0 0.20.1 0.21.0 0.21.1 0.21.2 0.22.0 0.23.0 0.23.1 0.23.2 0.24.0 0.24.1 0.24.2 0.25.0 0.25.1 0.26.0 0.26.1 0.26.2 0.26.3 " +
			"0.26.4 0.26.5 0.26.6 0.26.7 0.26.8 0.27.0 0.27.1 0.27.2 0.27.3 0.28.0 0.29.0 0.29.1 0.29.2"),
		lines: []pyLine{{"TY-L1", "0.9.0", "0.13.1"}, {"TY-L2", "0.14.0", "0.14.0"}, {"TY-L3", "0.15.0", "0.19.2"}, {"TY-L4", "0.20.0", "0.25.1"},
			{"TY-L5", "0.26.0", "0.29.2"}}},
	"mcp": {dists: []string{"mcp"},
		releases: strings.Fields("1.17.0 1.18.0 1.19.0 1.20.0 1.21.0 1.21.1 1.21.2 1.22.0 1.23.0 1.23.1 1.23.2 1.23.3 1.24.0 1.25.0 1.26.0 " +
			"1.27.0 1.27.1 1.27.2 1.28.0 1.28.1 1.29.0 1.29.1 1.30.0 2.0.0 2.0.1 2.1.0 2.1.1 2.2.0 2.3.0"),
		lines: []pyLine{{"MC-L1", "1.17.0", "1.18.0"}, {"MC-L2", "1.19.0", "1.21.0"}, {"MC-L3", "1.21.1", "1.22.0"}, {"MC-L4", "1.23.0", "1.30.0"},
			{"MV-L1", "2.0.0", "2.0.1"}, {"MV-L2", "2.1.0", "2.2.0"}, {"MV-L3", "2.3.0", "2.3.0"}}},
	"fastmcp": {dists: []string{"fastmcp", "fastmcp-slim"},
		releases: strings.Fields("2.14.0 2.14.1 2.14.2 2.14.3 2.14.4 2.14.5 2.14.6 2.14.7 3.0.0 3.0.1 3.0.2 3.1.0 3.1.1 3.2.0 3.2.1 3.2.2 " +
			"3.2.3 3.2.4 3.3.0 3.3.1 3.4.0 3.4.1 3.4.2 3.4.3 3.4.4 3.4.5 3.4.6 3.4.7 3.4.8 3.4.9 3.4.10 3.4.11 4.0.0 4.0.1 4.0.2 4.0.3 " +
			"4.0.4 4.0.5 4.0.6 4.0.7 4.0.8 4.0.9 4.0.10 4.0.11 4.1.0 4.1.1 4.1.2 4.1.3 4.1.4 4.1.5 4.1.6 4.1.7 4.1.8 4.2.0 4.2.1 4.2.2 " +
			"4.2.3 4.2.4 4.2.5"),
		lines: []pyLine{{"MF-L1", "2.14.0", "2.14.0"}, {"MF-L2", "2.14.1", "2.14.7"}, {"MF-L3", "3.0.0", "3.0.2"}, {"MF-L4", "3.1.0", "3.1.1"},
			{"MF-L5", "3.2.0", "3.2.4"}, {"MF-L6", "3.3.0", "3.4.11"}, {"MF-L7", "4.0.0", "4.0.10"}, {"MF-L8", "4.0.11", "4.1.8"},
			{"MF-L9", "4.2.0", "4.2.5"}}},
}

// pyPydanticBreak is the first pydantic release mcp 1.17.0..1.21.0 do not
// import with (API audit, "Environment" of the mcp lines).
const pyPydanticBreak = "2.14.0"

// Version status of a library for a program.
const (
	pyVerUnknown = iota // not proven: the version-dependent rows refuse
	pyVerFact           // a fresh uv.lock pins an audited release (GPY-24)
	pyVerLine           // inside one audited line only (EA-2, GPY-24)
)

// pyVer is the version proof of one library for one program.
type pyVer struct {
	status int
	line   string
	// read is the release the record names: the locked release (fact) or
	// the newest audited release of the line (EA-2).
	read  string
	basis string
	why   string
}

// pyProject is a pyproject.toml read once.
type pyProject struct {
	dir string
	doc cargotoml.Table
	err error
}

// pyproject returns the parsed pyproject.toml of dir, or nil.
func (p *pyPass) pyproject(dir string) *pyProject {
	if pr, ok := p.projects[dir]; ok {
		return pr
	}
	var pr *pyProject
	if src, ok := p.in.Sources[path.Join(dir, "pyproject.toml")]; ok {
		doc, err := cargotoml.Parse(string(src))
		pr = &pyProject{dir: dir, doc: doc, err: err}
	}
	p.projects[dir] = pr
	return pr
}

// pyTable reads a nested table.
func pyTable(t cargotoml.Table, keys ...string) cargotoml.Table {
	for _, k := range keys {
		next, _ := t[k].(cargotoml.Table)
		if next == nil {
			return nil
		}
		t = next
	}
	return t
}

// pyDistName normalises a distribution name (PEP 503).
func pyDistName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer("_", "-", ".", "-").Replace(s)
}

// pyRequirement splits a PEP 508 requirement into its normalised name,
// its specifier without spaces and extras, and its marker.
func pyRequirement(s string) (name, spec, marker string) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ";"); i >= 0 {
		s, marker = strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
	}
	i := 0
	for i < len(s) && (s[i] == '-' || s[i] == '_' || s[i] == '.' || s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z' || s[i] >= '0' && s[i] <= '9') {
		i++
	}
	name, rest := s[:i], strings.TrimSpace(s[i:])
	if strings.HasPrefix(rest, "[") {
		if j := strings.Index(rest, "]"); j >= 0 {
			rest = strings.TrimSpace(rest[j+1:])
		}
	}
	rest = strings.TrimSuffix(strings.TrimPrefix(rest, "("), ")")
	return pyDistName(name), strings.ReplaceAll(rest, " ", ""), marker
}

// declaration finds where a library's distribution is declared for a
// file (GPY-22): the nearest pyproject.toml above the file whose [project]
// dependencies or default dependency group (`dev`) name it, every
// occurrence with one specifier. found is false when no pyproject on the
// path declares it; why is set when the declaration is not read (an
// extra or non-default group only, a marker, a direct reference).
func (p *pyPass) declaration(file, dist string) (dir, spec string, found bool, why string) {
	for d := path.Dir(file); ; d = path.Dir(d) {
		if pr := p.pyproject(d); pr != nil {
			if pr.err != nil {
				return d, "", true, "pyproject.toml is not read: " + pr.err.Error()
			}
			var specs []string
			extra := false
			add := func(v any, into *[]string) {
				list, _ := v.([]any)
				for _, item := range list {
					s, ok := item.(string)
					if !ok {
						continue
					}
					name, sp, marker := pyRequirement(s)
					if name != dist {
						continue
					}
					if marker != "" && !strings.HasPrefix(marker, "python_") {
						*into = append(*into, "\x00marker")
						continue
					}
					*into = append(*into, sp)
				}
			}
			project := pyTable(pr.doc, "project")
			add(project["dependencies"], &specs)
			groups := pyTable(pr.doc, "dependency-groups")
			add(groups["dev"], &specs)
			var others []string
			for _, v := range pyTable(project, "optional-dependencies") {
				add(v, &others)
			}
			for k, v := range groups {
				if k != "dev" {
					add(v, &others)
				}
			}
			extra = len(others) > 0
			if len(specs) == 0 && !extra {
				if d == "." || d == "/" {
					return "", "", false, ""
				}
				continue
			}
			if len(specs) == 0 {
				return d, "", true, dist + " is declared only in an extra or a non-default group (GPY-22)"
			}
			for _, s := range specs[1:] {
				if s != specs[0] {
					return d, "", true, dist + " is declared with different specifiers"
				}
			}
			if specs[0] == "\x00marker" {
				return d, "", true, dist + " is declared with a platform marker (GPY-23)"
			}
			if strings.HasPrefix(specs[0], "@") {
				return d, "", true, dist + " is a direct reference (GPY-27)"
			}
			return d, specs[0], true, ""
		}
		if d == "." || d == "/" {
			return "", "", false, ""
		}
	}
}

// version is the version proof of lib for a program whose entry file is
// file (GPY-24): a fresh uv.lock covering the project with the library
// from the default registry, else the declared range.
func (p *pyPass) version(file, lib string) pyVer {
	key := file + "\x00" + lib
	if v, ok := p.versions[key]; ok {
		return v
	}
	v := p.readVersion(file, lib)
	if v.status != pyVerUnknown {
		v = p.versionContext(file, lib, v)
	}
	p.versions[key] = v
	return v
}

// versionContext applies what a library's behaviour also depends on: the
// installed click under typer before 0.26 (TY-L1..TY-L4), pydantic under
// mcp 1.17.0..1.21.0 (MC-L1, MC-L2).
func (p *pyPass) versionContext(file, lib string, v pyVer) pyVer {
	switch {
	case lib == "typer" && v.line != "TY-L5":
		c := p.readVersion(file, "click")
		if c.status == pyVerUnknown && v.basis == BasisLockfile {
			// click undeclared beside typer: the fresh lock that pins
			// typer pins the click it resolved with it (GPY-24).
			if r, ok := p.lockedRelease(file, "click"); ok {
				c = pyReleaseLine("click", r)
			}
		}
		if c.status == pyVerUnknown {
			return pyVer{why: "typer before 0.26 builds on the installed click, whose version is not proven: " + c.why}
		}
		if c.status == pyVerLine && v.status == pyVerFact {
			v.status, v.read = pyVerLine, p.newest("typer", v.line)
		}
	case lib == "mcp" && (v.line == "MC-L1" || v.line == "MC-L2"):
		pv, ok := p.lockedRelease(file, "pydantic")
		if !ok || pyCmpVersion(pv, pyPydanticBreak) >= 0 {
			return pyVer{why: "mcp " + v.line + " imports only with pydantic below " + pyPydanticBreak + ", which is not proven"}
		}
	}
	return v
}

// newest is the newest audited release of a line.
func (p *pyPass) newest(lib, line string) string {
	for _, l := range pyLibs[lib].lines {
		if l.id == line {
			return l.hi
		}
	}
	return ""
}

func (p *pyPass) readVersion(file, lib string) pyVer {
	spec := pyLibs[lib]
	dist := spec.dists[0]
	dir, req, found, why := p.declaration(file, dist)
	if !found {
		return pyVer{why: "no pyproject.toml above the program declares " + dist + " (GPY-22)"}
	}
	if why != "" {
		return pyVer{why: why}
	}
	pr := p.pyproject(dir)
	uv := pyTable(pr.doc, "tool", "uv")
	for _, d := range spec.dists {
		if sources := pyTable(uv, "sources"); sources != nil {
			for k := range sources {
				if pyDistName(k) == d {
					return pyVer{why: "tool.uv.sources names " + d + ": library code the audit did not read (GPY-27)"}
				}
			}
		}
	}
	overridden := false
	for _, key := range []string{"override-dependencies", "constraint-dependencies"} {
		list, _ := uv[key].([]any)
		for _, item := range list {
			if s, ok := item.(string); ok {
				if name, _, _ := pyRequirement(s); slices.Contains(spec.dists, name) {
					overridden = true
				}
			}
		}
	}
	if lock, ok := p.uvLockFor(dir); ok {
		v, read := p.fromLock(lock, dir, lib, req)
		if read {
			return v
		}
	}
	if overridden {
		return pyVer{why: "an override or constraint names " + dist + " and no fresh lock decides it (GPY-31)"}
	}
	return p.fromRange(lib, req)
}

// lockedRelease returns the single release of a distribution the fresh
// lock of file's project pins (pydantic for MC-L1, MC-L2).
func (p *pyPass) lockedRelease(file, dist string) (string, bool) {
	for d := path.Dir(file); ; d = path.Dir(d) {
		if pr := p.pyproject(d); pr != nil {
			lock, ok := p.uvLockFor(d)
			if !ok {
				return "", false
			}
			l := p.lockfile(lock)
			if l == nil || len(l.versions[dist]) != 1 || l.other[dist] {
				return "", false
			}
			return l.versions[dist][0], true
		}
		if d == "." || d == "/" {
			return "", false
		}
	}
}

// pyLock is a uv.lock read once: the versions per distribution, the
// distributions with a source other than the default registry, and the
// recorded requires-dist per editable or virtual project.
type pyLock struct {
	doc      cargotoml.Table
	versions map[string][]string
	other    map[string]bool
	requires map[string]map[string]string // project name -> dist -> specifier
	roots    map[string]bool              // projects locked as editable or virtual "."
}

func (p *pyPass) lockfile(lock string) *pyLock {
	if l, ok := p.locks[lock]; ok {
		return l
	}
	doc, err := cargotoml.Parse(string(p.in.Sources[lock]))
	var l *pyLock
	if err == nil {
		l = &pyLock{doc: doc, versions: map[string][]string{}, other: map[string]bool{}, requires: map[string]map[string]string{}, roots: map[string]bool{}}
		list, _ := doc["package"].([]any)
		for _, v := range list {
			t, ok := v.(cargotoml.Table)
			if !ok {
				continue
			}
			name, _ := t["name"].(string)
			version, _ := t["version"].(string)
			n := pyDistName(name)
			src, _ := t["source"].(cargotoml.Table)
			if reg, _ := src["registry"].(string); reg != "https://pypi.org/simple" {
				l.other[n] = true
			}
			if src != nil && (src["editable"] == "." || src["virtual"] == ".") {
				l.roots[n] = true
			}
			if src != nil && (src["editable"] != nil || src["virtual"] != nil) {
				reqs := map[string]string{}
				if meta := pyTable(t, "metadata"); meta != nil {
					rl, _ := meta["requires-dist"].([]any)
					pyLockSpecs(reqs, rl)
					dev, _ := pyTable(meta, "requires-dev")["dev"].([]any)
					pyLockSpecs(reqs, dev)
				}
				l.requires[n] = reqs
			}
			if version != "" && !slices.Contains(l.versions[n], version) {
				l.versions[n] = append(l.versions[n], version)
			}
		}
		// A virtual workspace root (no [project]) records its own groups
		// under [manifest.dependency-groups].
		root := map[string]string{}
		dev, _ := pyTable(doc, "manifest", "dependency-groups")["dev"].([]any)
		pyLockSpecs(root, dev)
		l.requires[""] = root
	}
	p.locks[lock] = l
	return l
}

// fromLock reads the version from a uv.lock (GPY-26..GPY-29); read is
// false when the lock does not decide (a stale lock: the range decides).
func (p *pyPass) fromLock(lock, dir, lib, req string) (pyVer, bool) {
	l := p.lockfile(lock)
	if l == nil {
		return pyVer{}, false
	}
	pr := p.pyproject(dir)
	name := ""
	if n, ok := pyTable(pr.doc, "project")["name"].(string); ok {
		name = pyDistName(n)
	}
	if name == "" && path.Dir(lock) != dir {
		return pyVer{}, false
	}
	if path.Dir(lock) == dir {
		if name != "" && !l.roots[name] {
			return pyVer{why: lock + " does not lock the project (GPY-26)"}, true
		}
	} else {
		members, _ := pyTable(l.doc, "manifest")["members"].([]any)
		listed := false
		for _, m := range members {
			s, _ := m.(string)
			listed = listed || pyDistName(s) == name
		}
		if !listed || pyWorkspaceExcluded(p.pyproject(path.Dir(lock)), path.Dir(lock), dir) {
			return pyVer{why: lock + " does not list the project as a workspace member (GPY-26)"}, true
		}
	}
	spec := pyLibs[lib]
	if recorded, ok := l.requires[name][spec.dists[0]]; !ok || recorded != req {
		// A stale lock (GPY-28): uv re-resolves; the range decides.
		return pyVer{}, false
	}
	for _, d := range spec.dists {
		if len(l.versions[d]) > 0 && l.other[d] {
			return pyVer{why: lock + " locks " + d + " from another source than the default registry (GPY-27)"}, true
		}
	}
	versions := l.versions[spec.dists[0]]
	if len(versions) == 0 {
		return pyVer{}, false
	}
	var out pyVer
	for i, r := range versions {
		v := pyReleaseLine(lib, r)
		if v.status == pyVerUnknown {
			return v, true
		}
		if i > 0 && v.line != out.line {
			return pyVer{why: lock + " locks " + lib + " in several behaviour lines (GPY-29)"}, true
		}
		if i == 0 || v.status == pyVerLine {
			out = v
		}
	}
	out.basis = BasisLockfile
	return out, true
}

// pyReleaseLine classifies one locked release: audited (fact), a patch
// release after the newest audited release of a line's minor (EA-2), or
// unknown.
func pyReleaseLine(lib, r string) pyVer {
	spec := pyLibs[lib]
	for _, l := range spec.lines {
		if slices.Contains(spec.releases, r) && pyCmpVersion(r, l.lo) >= 0 && pyCmpVersion(r, l.hi) <= 0 {
			return pyVer{status: pyVerFact, line: l.id, read: r}
		}
	}
	for _, l := range spec.lines {
		if pyCmpVersion(r, l.hi) > 0 && pyCmpVersion(r, pyBumpMinor(l.hi)) < 0 && !pyLaterInMinor(spec, l.hi) {
			return pyVer{status: pyVerLine, line: l.id, read: l.hi}
		}
	}
	return pyVer{why: fmt.Sprintf("%s %s is not an audited release (GPY-24)", lib, r)}
}

// pyLaterInMinor reports an audited release after hi in hi's minor (then
// hi is not the newest of its minor and a later patch is in another line).
func pyLaterInMinor(spec pyLib, hi string) bool {
	for _, r := range spec.releases {
		if pyCmpVersion(r, hi) > 0 && pyCmpVersion(r, pyBumpMinor(hi)) < 0 {
			return true
		}
	}
	return false
}

// fromRange reads a declared specifier (GPY-24, GPY-25): bounded above,
// admitting at least one audited release, every admitted audited release
// in one line, and no release outside that line other than patch
// releases after the line's newest audited one: EA-2 naming the line's
// newest audited release.
func (p *pyPass) fromRange(lib, req string) pyVer {
	spec := pyLibs[lib]
	if req == "" {
		return pyVer{why: lib + " is declared without a version range (GPY-25)"}
	}
	type clause struct{ op, v string }
	var clauses []clause
	var upper string
	upperIncl := false
	for _, part := range strings.Split(req, ",") {
		op := part[:len(part)-len(strings.TrimLeft(part, "<>=~!"))]
		v := part[len(op):]
		wild := strings.HasSuffix(v, ".*")
		v = strings.TrimSuffix(v, ".*")
		if _, ok := pyParseVersion(v); !ok || op == "" || op == "===" {
			return pyVer{why: "the requirement " + req + " is not read (GPY-25)"}
		}
		switch {
		case op == "==" && wild:
			clauses = append(clauses, clause{">=", v}, clause{"<", pyBumpLast(v)})
			upper = pyBumpLast(v)
		case op == "==":
			clauses = append(clauses, clause{"==", v})
			upper, upperIncl = v, true
		case op == "~=":
			parts := strings.Split(v, ".")
			if len(parts) < 2 {
				return pyVer{why: "the requirement " + req + " is not read (GPY-25)"}
			}
			hi := pyBumpLast(strings.Join(parts[:len(parts)-1], "."))
			clauses = append(clauses, clause{">=", v}, clause{"<", hi})
			upper = hi
		case op == ">=" || op == ">":
			clauses = append(clauses, clause{op, v})
		case op == "<" || op == "<=":
			clauses = append(clauses, clause{op, v})
			if upper == "" || pyCmpVersion(v, upper) < 0 {
				upper, upperIncl = v, op == "<="
			}
		case op == "!=" && !wild:
			clauses = append(clauses, clause{op, v})
		default:
			return pyVer{why: "the requirement " + req + " is not read (GPY-25)"}
		}
	}
	if upper == "" {
		return pyVer{why: "the requirement " + lib + req + " has no upper bound (GPY-24)"}
	}
	admits := func(r string) bool {
		for _, c := range clauses {
			d := pyCmpVersion(r, c.v)
			ok := map[string]bool{"==": d == 0, "!=": d != 0, ">=": d >= 0, ">": d > 0, "<": d < 0, "<=": d <= 0}[c.op]
			if !ok {
				return false
			}
		}
		return true
	}
	line := ""
	for _, r := range spec.releases {
		if !admits(r) {
			continue
		}
		v := pyReleaseLine(lib, r)
		if line != "" && v.line != line {
			return pyVer{why: "the requirement " + lib + req + " spans a behaviour change (GPY-24)"}
		}
		line = v.line
	}
	if line == "" {
		return pyVer{why: "the requirement " + lib + req + " admits no audited release (GPY-24)"}
	}
	first := spec.releases[0]
	for _, c := range clauses {
		if (c.op == ">=" || c.op == ">" || c.op == "==") && pyCmpVersion(c.v, first) >= 0 {
			first = ""
			break
		}
	}
	if first != "" {
		return pyVer{why: "the requirement " + lib + req + " admits releases before " + spec.releases[0] + " (GPY-24)"}
	}
	hi := p.newest(lib, line)
	// Releases above the line's newest audited release: only patches of
	// its minor (none of them audited in another line).
	capV := pyBumpMinor(hi)
	if d := pyCmpVersion(upper, capV); d > 0 || d == 0 && upperIncl || pyLaterInMinor(spec, hi) && pyCmpVersion(upper, hi) > 0 {
		return pyVer{why: "the requirement " + lib + req + " admits releases outside line " + line + " (GPY-24)"}
	}
	return pyVer{status: pyVerLine, line: line, read: hi, basis: BasisManifestRange}
}

// uvLockFor finds the uv.lock governing the project at dir (GPY-26): its
// own, or the nearest ancestor workspace root's whose members include it.
func (p *pyPass) uvLockFor(dir string) (string, bool) {
	if lock := path.Join(dir, "uv.lock"); p.in.Sources[lock] != nil {
		return lock, true
	}
	for prev, d := dir, path.Dir(dir); d != prev; prev, d = d, path.Dir(d) {
		if pr := p.pyproject(d); pr != nil {
			if p.in.Sources[path.Join(d, "uv.lock")] == nil || !pyWorkspaceMember(pr, d, dir) {
				return "", false
			}
			return path.Join(d, "uv.lock"), true
		}
		if d == "." || d == "/" {
			break
		}
	}
	return "", false
}

func pyRel(root, member string) string {
	if root == "." {
		return member
	}
	return strings.TrimPrefix(member, root+"/")
}

func pyWorkspacePatterns(pr *pyProject, key string) []string {
	if pr == nil || pr.err != nil {
		return nil
	}
	list, _ := pyTable(pr.doc, "tool", "uv", "workspace")[key].([]any)
	var out []string
	for _, m := range list {
		if s, ok := m.(string); ok {
			out = append(out, strings.TrimSuffix(s, "/"))
		}
	}
	return out
}

func pyWorkspaceMember(pr *pyProject, root, member string) bool {
	rel := pyRel(root, member)
	for _, pat := range pyWorkspacePatterns(pr, "members") {
		if ok, _ := path.Match(pat, rel); ok {
			return !pyWorkspaceExcluded(pr, root, member)
		}
	}
	return false
}

func pyWorkspaceExcluded(pr *pyProject, root, member string) bool {
	if pr == nil || pr.err != nil {
		return true
	}
	rel := pyRel(root, member)
	for _, pat := range pyWorkspacePatterns(pr, "exclude") {
		if ok, _ := path.Match(pat, rel); ok {
			return true
		}
	}
	return false
}

func pyBumpLast(v string) string {
	parts := strings.Split(v, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	parts[len(parts)-1] = strconv.Itoa(n + 1)
	return strings.Join(parts, ".")
}

// pyBumpMinor is the first release of the next minor after v.
func pyBumpMinor(v string) string {
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return pyBumpLast(v)
	}
	return pyBumpLast(strings.Join(parts[:2], "."))
}

func pyParseVersion(v string) ([]int, bool) {
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, len(out) > 0
}

// pyCmpVersion compares two release versions (missing parts are zero).
func pyCmpVersion(a, b string) int {
	x, _ := pyParseVersion(a)
	y, _ := pyParseVersion(b)
	for i := 0; i < max(len(x), len(y)); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			if p < q {
				return -1
			}
			return 1
		}
	}
	return 0
}

// pyLockSpecs reads a lock's recorded requirements (name, specifier).
func pyLockSpecs(into map[string]string, list []any) {
	for _, r := range list {
		rt, _ := r.(cargotoml.Table)
		rn, _ := rt["name"].(string)
		sp, _ := rt["specifier"].(string)
		into[pyDistName(rn)] = strings.ReplaceAll(sp, " ", "")
	}
}
