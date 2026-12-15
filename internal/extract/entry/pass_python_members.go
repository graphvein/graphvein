package entry

import (
	"slices"
	"strings"
	"sync"
)

// The methods of the read objects as the API audit classes them
// (pyMemberData, generated): a method the audit classes no-effect at every
// release of the program's line is read as no effect (it registers,
// renames and removes nothing); a read method is a row of the claim
// contract; a refused one, or one the audit does not list, makes the object
// unread.

// pyMember is one audit row of a method.
type pyMember struct {
	class  string // read, refuse, no-effect
	ranges [][2]string
	row    string
	source string
}

var (
	pyMemberOnce  sync.Once
	pyMemberTable map[string][]pyMember
)

func pyMemberLoad() {
	pyMemberTable = map[string][]pyMember{}
	for _, line := range strings.Split(pyMemberData, "\n") {
		head, member, ok := strings.Cut(line, ": ")
		f := strings.Fields(head)
		if !ok || len(f) != 6 {
			continue
		}
		m := pyMember{class: f[2], row: f[4], source: f[5]}
		for _, r := range strings.Split(f[3], ",") {
			lo, hi, ok := strings.Cut(r, "..")
			if !ok {
				lo, hi = r, r
			}
			m.ranges = append(m.ranges, [2]string{lo, hi})
		}
		key := f[0] + " " + f[1] + " " + member
		pyMemberTable[key] = append(pyMemberTable[key], m)
	}
}

// pyClasses is the class chain of a read object as the audit names the
// classes (the method resolution order of every admitted release).
func pyClasses(o *pyObj) []string {
	switch o.kind {
	case pyKClick:
		if o.group {
			return []string{"Group", "MultiCommand", "Command", "BaseCommand"}
		}
		return []string{"Command", "BaseCommand"}
	case pyKTyper:
		return []string{"Typer"}
	case pyKMCP:
		if o.name == "MV" {
			return []string{"MCPServer"}
		}
		return []string{"FastMCP"}
	case pyKFastMCP:
		// fastmcp's FastMCP inherits these from 3.0 (the rows' releases).
		return []string{"FastMCP", "TransportMixin", "LifespanMixin", "MCPOperationsMixin", "ExtensionsMixin", "AggregateProvider", "Provider"}
	}
	return nil
}

// pyNoEffect returns the audit rows of a method of o when every row the
// audit lists for it on o's classes is no-effect (no class reads or
// refuses it), and false otherwise.
func pyNoEffect(o *pyObj, method string) ([]pyMember, bool) {
	pyMemberOnce.Do(pyMemberLoad)
	var rows []pyMember
	for _, c := range pyClasses(o) {
		for _, m := range pyMemberTable[o.lib+" "+c+" "+method] {
			if m.class != "no-effect" {
				return nil, false
			}
			rows = append(rows, m)
		}
	}
	return rows, len(rows) > 0
}

// pyMembersCover reports whether the no-effect rows of a method cover
// every audited release of a line of lib (the method exists, with no
// effect, whichever release of the line runs).
func pyMembersCover(lib, line string, rows []pyMember) bool {
	l, ok := pyLibs[lib]
	if !ok {
		return false
	}
	var lo, hi string
	for _, x := range l.lines {
		if x.id == line {
			lo, hi = x.lo, x.hi
		}
	}
	i, j := slices.Index(l.releases, lo), slices.Index(l.releases, hi)
	if i < 0 || j < i {
		return false
	}
	for _, rel := range l.releases[i : j+1] {
		k := slices.Index(l.releases, rel)
		in := false
		for _, m := range rows {
			for _, r := range m.ranges {
				a, b := slices.Index(l.releases, r[0]), slices.Index(l.releases, r[1])
				if a >= 0 && b >= a && k >= a && k <= b {
					in = true
				}
			}
		}
		if !in {
			return false
		}
	}
	return true
}

// PythonMemberRow returns the class, releases, row and source the
// generated member table gives a method of a read class, and whether it
// lists it; PythonMemberRows the number of rows it lists. The private
// audit test keeps the table equal to the API audit through them.
func PythonMemberRow(library, class, method string) (string, string, string, string, bool) {
	pyMemberOnce.Do(pyMemberLoad)
	rows := pyMemberTable[library+" "+class+" "+method]
	if len(rows) != 1 {
		return "", "", "", "", false
	}
	var rs []string
	for _, r := range rows[0].ranges {
		if r[0] == r[1] {
			rs = append(rs, r[0])
		} else {
			rs = append(rs, r[0]+".."+r[1])
		}
	}
	return rows[0].class, strings.Join(rs, ","), rows[0].row, rows[0].source, true
}

// PythonMemberRows is the number of rows the member table lists.
func PythonMemberRows() int {
	pyMemberOnce.Do(pyMemberLoad)
	n := 0
	for _, rows := range pyMemberTable {
		n += len(rows)
	}
	return n
}

// PythonNoEffectMethods lists the methods the member table classes
// no-effect on a read class, "<library> <Class>.<method>" (tests generate
// a program per method).
func PythonNoEffectMethods() []string {
	pyMemberOnce.Do(pyMemberLoad)
	var out []string
	for key, rows := range pyMemberTable {
		for _, m := range rows {
			if m.class == "no-effect" {
				f := strings.Fields(key)
				out = append(out, f[0]+" "+f[1]+"."+f[2])
			}
		}
	}
	slices.Sort(out)
	return out
}

// PythonNoEffectCovers reports whether the pass reads a method of a read
// class as no effect for a program whose library release is release (the
// method's no-effect rows cover the release's line): class is the audit's
// class name (click Command or Group, typer Typer, FastMCP of mcp or
// fastmcp, MCPServer). Tests derive their expectation from it.
func PythonNoEffectCovers(library, class, method, release string) bool {
	o := &pyObj{lib: library}
	switch class {
	case "Command", "BaseCommand":
		o.kind = pyKClick
	case "Group", "MultiCommand":
		o.kind, o.group = pyKClick, true
	case "Typer":
		o.kind = pyKTyper
	case "MCPServer":
		o.kind, o.name = pyKMCP, "MV"
	case "FastMCP":
		o.kind, o.name = pyKMCP, "MC"
		if library == "fastmcp" {
			o.kind = pyKFastMCP
		}
	}
	rows, ok := pyNoEffect(o, method)
	if !ok {
		return false
	}
	for _, l := range pyLibs[library].lines {
		rs := pyLibs[library].releases
		if i, a, b := slices.Index(rs, release), slices.Index(rs, l.lo), slices.Index(rs, l.hi); i >= a && i <= b && a >= 0 {
			return pyMembersCover(library, l.id, rows)
		}
	}
	return false
}
