// Package javabuild reads Maven and Gradle build files as text (ADR 0117):
// the modules of a build, the dependencies they declare, the versions the
// repository itself writes, and the Spring Boot and Spring Framework major
// versions those prove. No build is ever run. What a build tool would
// compute (a remote parent's or an imported BOM's versions, a profile, a
// variable of a build script) is unknown, and what is left out is counted.
//
// The rows (JB-*) are those of docs/lang/java-builds.md; Rows is the code
// table a test keeps equal to that document.
package javabuild

import (
	"path"
	"sort"
	"strconv"
	"strings"
)

// Row is one row of the build file contract.
type Row struct{ ID, Form string }

// Rows lists the contract's rows in document order.
var Rows = []Row{
	{"JB-M1", "project coordinates"},
	{"JB-M2", "dependency"},
	{"JB-M3", "property"},
	{"JB-M4", "parent in the repository"},
	{"JB-M5", "managed version"},
	{"JB-M6", "modules"},
	{"JB-M7", "profile"},
	{"JB-G1", "settings"},
	{"JB-G2", "string notation"},
	{"JB-G3", "map notation"},
	{"JB-G4", "version catalog"},
	{"JB-G5", "platform"},
	{"JB-G6", "plugin"},
	{"JB-P1", "project dependency"},
	{"JB-S1", "Spring Boot major"},
	{"JB-S2", "Spring Framework major"},
	{"JB-D", "unknown"},
}

// Tag is a test-only hook: every branch reports its row.
var Tag func(row string)

func tag(row string) {
	if Tag != nil {
		Tag(row)
	}
}

// Where a dependency's version comes from.
const (
	FromLiteral  = "literal"
	FromProperty = "property"
	FromManaged  = "managed"
	FromCatalog  = "catalog"
	// FromUnread: the version is absent (a parent or BOM outside the
	// repository manages it) or computed.
	FromUnread = "not_read"
)

// The forms of declarations that are not read (row JB-D). The not-read
// notice counts them (docs/extract/frameworks-not-read.md, row FN-P).
const (
	FormMalformed     = "malformed"
	FormProperty      = "property_reference"
	FormIncomplete    = "incomplete_coordinate"
	FormProfile       = "profile_dependency"
	FormCatalog       = "version_catalog"
	FormPlatform      = "platform"
	FormInterpolation = "interpolation"
	FormMap           = "map_notation"
	FormFiles         = "local_files"
	FormOther         = "other_form"
	FormUnclosed      = "unclosed_literal"
)

// Dependency is one declared dependency. Version is empty when the
// repository does not write it.
type Dependency struct {
	Group, Artifact string
	Version, From   string
	// Written is the version as written when it names no one version: a
	// range, `2.+`, `latest.release`, a Gradle strict version or a computed
	// one. Version is then empty.
	Written string
	// Scope is the Maven scope or the Gradle configuration as written.
	Scope string
	// Own is set for a dependency of the module's own project: false for
	// one in a Gradle block that is not the script's top-level
	// `dependencies` block (`subprojects { ... }`, a condition).
	Own bool
	// plainJar is set for a Maven dependency of type jar without a
	// classifier.
	plainJar bool
	// optional marks <optional>true</optional>; excludes are the
	// coordinates its <exclusions> leave out ("*" for any part).
	optional bool
	excludes []string
}

// atRunTime reports a Maven dependency that is on the class path of the
// running application: scope compile or runtime, not optional.
func (d Dependency) atRunTime() bool {
	return d.plainJar && !d.optional && (d.Scope == "" || d.Scope == "compile" || d.Scope == "runtime")
}

func (d Dependency) leavesOut(name string) bool {
	group, artifact, _ := strings.Cut(name, ":")
	for _, x := range d.excludes {
		g, a, _ := strings.Cut(x, ":")
		if (g == "*" || g == group) && (a == "*" || a == artifact) {
			return true
		}
	}
	return false
}

// Name is the dependency's group:artifact coordinate.
func (d Dependency) Name() string { return d.Group + ":" + d.Artifact }

// Unread is one form of declaration that was not read. N is 0 when a whole
// file or the rest of a script was not read.
type Unread struct {
	Form string
	N    int
}

// Module is one build file: a pom.xml, build.gradle or build.gradle.kts.
type Module struct {
	File, Dir string
	// Ecosystem is "maven" or "gradle".
	Ecosystem string
	// Name is the module's name: groupId:artifactId for Maven, the name a
	// settings file gives for Gradle, empty when no file gives one.
	Name    string
	Version string
	// Aggregator is a Maven project of packaging `pom` with modules: it
	// builds no artifact of its own.
	Aggregator bool
	// Malformed is set when nothing in the file could be read.
	Malformed bool
	// Parent is the coordinate group:artifact:version the pom's parent
	// element names; ParentFile its file when it is in the repository.
	Parent, ParentFile string
	// Modules are the directories of the modules the build names.
	Modules []string
	// Projects are the directories of the modules of the same build it
	// depends on by project reference (Gradle `project(":lib")`).
	Projects []string
	// Dependencies are the declarations of the file, then those of its
	// parents in the repository.
	Dependencies []Dependency
	// Declared is the number of Dependencies the file itself writes.
	Declared int
	Unread   []Unread
	// BootMajor and FrameworkMajor are the proven majors, 0 when unknown;
	// their From fields say which declaration proves them.
	BootMajor, FrameworkMajor int
	BootFrom, FrameworkFrom   string
	// BootVersion is the version BootMajor comes from.
	BootVersion string
}

// Names returns the sorted distinct coordinates of every dependency.
func (m *Module) Names() []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range m.Dependencies {
		if d.Own && !seen[d.Name()] {
			seen[d.Name()] = true
			out = append(out, d.Name())
		}
	}
	sort.Strings(out)
	return out
}

// Has reports whether the module declares the coordinate.
func (m *Module) Has(name string) bool {
	for _, d := range m.Dependencies {
		if d.Own && d.Name() == name {
			return true
		}
	}
	return false
}

func (m *Module) unread(form string, n int) {
	tag("JB-D")
	for i := range m.Unread {
		if m.Unread[i].Form == form {
			m.Unread[i].N += n
			return
		}
	}
	m.Unread = append(m.Unread, Unread{form, n})
}

// Model is every build file of a repository, by path.
type Model struct {
	Modules map[string]*Module
	byDir   map[string]*Module
}

// Has reports a coordinate, group:artifact, that a module of the repository
// builds.
func (m *Model) Has(name string) bool {
	for _, x := range m.Modules {
		if x.Name == name {
			return true
		}
	}
	return false
}

// DeclaredNames returns the coordinates the file itself declares, in
// order, whatever block they are in.
func (m *Module) DeclaredNames() []string {
	var out []string
	for _, d := range m.Dependencies[:m.Declared] {
		out = append(out, d.Name())
	}
	return out
}

// IsBuildFile reports the file names Read reads as modules.
func IsBuildFile(file string) bool {
	switch path.Base(file) {
	case "pom.xml", "build.gradle", "build.gradle.kts":
		return true
	}
	return false
}

// Read reads every build file of sources.
func Read(sources map[string][]byte) *Model {
	model := &Model{Modules: map[string]*Module{}, byDir: map[string]*Module{}}
	readMaven(model, sources)
	readGradle(model, sources)
	files := make([]string, 0, len(model.Modules))
	for f := range model.Modules {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		m := model.Modules[f]
		// A directory with both builds (a repository keeping Maven and
		// Gradle side by side) is described by its pom.xml, one with both
		// Gradle scripts by build.gradle, which Gradle reads first.
		if old := model.byDir[m.Dir]; old == nil || old.Ecosystem == "gradle" && m.Ecosystem == "maven" {
			model.byDir[m.Dir] = m
		}
	}
	return model
}

// Owner returns the module of the nearest directory at or above file that
// has a build file, or nil.
func (m *Model) Owner(file string) *Module {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if mod := m.byDir[dir]; mod != nil {
			return mod
		}
		if dir == "." || dir == "/" {
			return nil
		}
	}
}

// DependsOn reports whether the module in dir from provably has the module
// in dir to on its class path at run time: a declared dependency that names
// it, directly or through modules of the repository (row
// JB-P1).
func (m *Model) DependsOn(from, to string) bool {
	byName := map[string][]*Module{}
	for _, mod := range m.byDir {
		if mod.Ecosystem == "maven" && mod.Name != "" {
			byName[mod.Name] = append(byName[mod.Name], mod)
		}
	}
	target := ""
	if m.byDir[to] != nil {
		target = m.byDir[to].Name
	}
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		at := m.byDir[queue[0]]
		queue = queue[1:]
		if at == nil {
			continue
		}
		next := append([]string(nil), at.Projects...)
		for _, d := range at.Dependencies {
			if list := byName[d.Name()]; d.Own && at.Ecosystem == "maven" && d.atRunTime() && len(list) == 1 && (list[0].Dir == to || !d.leavesOut(target)) {
				next = append(next, list[0].Dir)
			}
		}
		for _, dir := range next {
			if dir == to {
				tag("JB-P1")
				return true
			}
			if !seen[dir] {
				seen[dir] = true
				queue = append(queue, dir)
			}
		}
	}
	return false
}

// dynamicVersion reports a version text that names no one version: a Maven
// range, a Gradle prefix or strict version, or a moving name.
func dynamicVersion(v string) bool {
	return strings.ContainsAny(v, "+[](),!$") || strings.HasPrefix(v, "latest.") || v == "LATEST" || v == "RELEASE"
}

// setVersion fills the version a declaration writes.
func (d *Dependency) setVersion(v, from string) {
	d.Version, d.From, d.Written = v, from, ""
	if dynamicVersion(v) {
		tag("JB-D")
		d.Version, d.From, d.Written = "", FromUnread, v
	}
}

// InDir returns the module whose build file is in dir, or nil.
func (m *Model) InDir(dir string) *Module { return m.byDir[dir] }

// Major is the leading integer of a literal version, 0 when it has none.
func Major(version string) int {
	head, _, dotted := strings.Cut(version, ".")
	if !dotted {
		return 0
	}
	n, err := strconv.Atoi(head)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// frameworkOfBoot is the Spring Framework major each Spring Boot major's
// dependency management names (row JB-S2).
var frameworkOfBoot = map[int]int{1: 4, 2: 5, 3: 6, 4: 7}

// evidence collects the majors several declarations prove.
type evidence struct {
	major   int
	from    string
	version string
	mixed   bool
}

func (e *evidence) add(version, from string) {
	n := Major(version)
	if n == 0 || dynamicVersion(version) {
		// A version that is written but not read could be any major.
		e.mixed = true
		return
	}
	if e.major != 0 && e.major != n {
		e.mixed = true
		return
	}
	if e.major == 0 {
		e.major, e.from, e.version = n, from, version
	}
}

func (e *evidence) result() (int, string) {
	if e.mixed || e.major == 0 {
		return 0, ""
	}
	return e.major, e.from
}

const (
	bootGroup      = "org.springframework.boot"
	bootParent     = "spring-boot-starter-parent"
	bootBOM        = "spring-boot-dependencies"
	frameworkGroup = "org.springframework"
)

// frameworkArtifacts are the Spring Framework artifacts whose own version
// is the framework's.
var frameworkArtifacts = map[string]bool{"spring-framework-bom": true, "spring-web": true, "spring-webmvc": true, "spring-webflux": true, "spring-core": true, "spring-context": true}

// setSpring applies rows JB-S1 and JB-S2 from the collected evidence.
func (m *Module) setSpring(boot, framework evidence, frameworkUnknown bool) {
	if n, from := boot.result(); n != 0 {
		tag("JB-S1")
		m.BootMajor, m.BootFrom, m.BootVersion = n, from, boot.version
	}
	switch {
	case frameworkUnknown || framework.mixed:
	case framework.major != 0 && m.BootMajor != 0 && frameworkOfBoot[m.BootMajor] != framework.major:
		// The two do not belong together: one of the declarations is not
		// what the application runs with.
		tag("JB-D")
	case framework.major != 0:
		tag("JB-S2")
		m.FrameworkMajor, m.FrameworkFrom = framework.major, framework.from
	case frameworkOfBoot[m.BootMajor] != 0:
		tag("JB-S2")
		m.FrameworkMajor, m.FrameworkFrom = frameworkOfBoot[m.BootMajor], m.BootFrom
	}
}
