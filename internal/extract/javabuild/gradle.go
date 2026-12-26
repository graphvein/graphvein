package javabuild

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// GradleConfigurations are the dependency configurations that are read:
// Gradle's Java plugin, its deprecated predecessors, and Spring Boot's
// developmentOnly. Every other configuration is not read.
var GradleConfigurations = []string{"implementation", "api", "compile", "compileOnly", "runtimeOnly", "runtime", "testImplementation", "testCompile",
	"testRuntimeOnly", "developmentOnly"}

// gradleLiteral is a declaration whose argument is one string literal
// (Groovy quotes or a Kotlin call), optionally followed by a configuration
// block or a line comment.
var gradleLiteral = regexp.MustCompile(`^\s*([A-Za-z]+)\s*(\(\s*)?(['"])([^'"\\]*)(['"])\s*(\))?\s*(\{.*)?$`)

// gradleCoordinate is group:name with an optional version and classifier
// or extension.
var gradleCoordinate = regexp.MustCompile(`^([A-Za-z0-9_.-]+):([A-Za-z0-9_.-]+)(?::([^:\s@]*))?(:[^:\s@]*)*(@[A-Za-z0-9]+)?$`)

// gradleDeclaration is a line that starts with a configuration of the
// closed list and goes on as a dependency declaration does (an argument,
// not a block, a property or an assignment).
var gradleDeclaration = regexp.MustCompile(`^\s*([A-Za-z]+)\s*(\(|['"$A-Za-z])`)

// gradleProject is a dependency on another project of the build: no
// package, nothing to read.
var gradleProject = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?\s*projects?\s*[(.]`)

var gradleMap = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?\s*group\s*[:=]`)
var gradleMapArgs = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?((?:\s*[A-Za-z]+\s*[:=]\s*(?:'[^'\\]*'|"[^"\\]*")\s*,?)+)\)?\s*$`)
var gradleMapArg = regexp.MustCompile(`([A-Za-z]+)\s*[:=]\s*(?:'([^'\\]*)'|"([^"\\]*)")`)
var gradleCatalogRef = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?\s*libs\.([A-Za-z0-9_.]+?)\s*\)?\s*(\{.*)?$`)
var gradlePlatform = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?\s*(?:enforcedPlatform|platform)\s*\(\s*(.*?)\s*\)\s*\)?\s*$`)
var gradleQuoted = regexp.MustCompile(`^(?:'([^'\\]*)'|"([^"\\]*)")$`)
var gradleLibs = regexp.MustCompile(`^libs\.([A-Za-z0-9_.]+)$`)
var gradlePlugin = regexp.MustCompile(`^\s*(?:id\s*\(?\s*['"]([^'"$]+)['"]\s*\)?|alias\s*\(?\s*libs\.plugins\.([A-Za-z0-9_.]+?)\s*\)?)(?:\s+version\s*\(?\s*['"]([^'"]+)['"]\s*\)?)?(\s+apply\s*\(?\s*false\s*\)?)?\s*$`)
var gradleClasspath = regexp.MustCompile(`^\s*classpath\s*\(?\s*['"]org\.springframework\.boot:spring-boot-gradle-plugin:([^'"]+)['"]`)
var gradleBOM = regexp.MustCompile(`^\s*mavenBom\s*\(?\s*['"]([^'"]+)['"]`)
var gradleInclude = regexp.MustCompile(`^\s*include\s*\(?((?:\s*['"][^'"$]+['"]\s*,?)+)\)?\s*$`)
var gradleRootName = regexp.MustCompile(`^\s*rootProject\.name\s*=\s*(?:'([^'\\]+)'|"([^"\\$]+)")\s*$`)
var gradleString = regexp.MustCompile(`['"]([^'"]+)['"]`)

// catalog is a version catalog (gradle/libs.versions.toml): the libraries,
// bundles and plugins by accessor, `-` and `_` read as `.`.
type catalog struct {
	libraries map[string]Dependency
	bundles   map[string][]string
	plugins   map[string]Dependency
}

func accessor(alias string) string {
	return strings.NewReplacer("-", ".", "_", ".").Replace(alias)
}

// readCatalog reads row JB-G4's file; nil when it is not TOML the reader
// accepts.
// overrides are the versions a settings file sets over the file's; unread
// is set when the settings file changes the catalog in another way: no
// version of it is then known.
func readCatalog(source string, overrides map[string]string, unread bool) *catalog {
	doc, err := cargotoml.Parse(source)
	if err != nil {
		return nil
	}
	versions, _ := doc["versions"].(cargotoml.Table)
	merged := cargotoml.Table{}
	for k, v := range versions {
		merged[k] = v
	}
	for k, v := range overrides {
		merged[k] = v
	}
	versions = merged
	// version reads a version string, a rich version or a version.ref.
	version := func(entry cargotoml.Table) string {
		switch v := entry["version"].(type) {
		case string:
			return v
		case cargotoml.Table:
			if ref, ok := v["ref"].(string); ok {
				if s, ok := versions[ref].(string); ok {
					return s
				}
			}
		}
		return ""
	}
	c := &catalog{libraries: map[string]Dependency{}, bundles: map[string][]string{}, plugins: map[string]Dependency{}}
	add := func(into map[string]Dependency, alias, group, name, v string) {
		if group == "" || name == "" {
			return
		}
		d := Dependency{Group: group, Artifact: name, From: FromUnread}
		if v != "" && !unread {
			d.setVersion(v, FromCatalog)
		}
		into[accessor(alias)] = d
	}
	libraries, _ := doc["libraries"].(cargotoml.Table)
	for alias, raw := range libraries {
		switch e := raw.(type) {
		case string:
			if m := gradleCoordinate.FindStringSubmatch(e); m != nil {
				add(c.libraries, alias, m[1], m[2], m[3])
			}
		case cargotoml.Table:
			group, _ := e["group"].(string)
			name, _ := e["name"].(string)
			if module, ok := e["module"].(string); ok {
				group, name, _ = strings.Cut(module, ":")
			}
			add(c.libraries, alias, group, name, version(e))
		}
	}
	bundles, _ := doc["bundles"].(cargotoml.Table)
	for alias, raw := range bundles {
		list, _ := raw.([]any)
		for _, item := range list {
			if s, ok := item.(string); ok {
				c.bundles[accessor(alias)] = append(c.bundles[accessor(alias)], accessor(s))
			}
		}
	}
	plugins, _ := doc["plugins"].(cargotoml.Table)
	for alias, raw := range plugins {
		switch e := raw.(type) {
		case string:
			id, v, _ := strings.Cut(e, ":")
			add(c.plugins, alias, id, id, v)
		case cargotoml.Table:
			id, _ := e["id"].(string)
			add(c.plugins, alias, id, id, version(e))
		}
	}
	return c
}

// gradleBuild is one settings file's build.
type gradleBuild struct {
	dir     string
	names   map[string]string // project directory to its name
	modules []string
	catalog *catalog
	// bootPlugin is the Spring Boot plugin version the settings file or
	// the root script writes for the projects that apply it by id alone.
	bootPlugin string
	// frameworkOverride is set when a file of the build names the
	// spring-framework.version property, which replaces the version the
	// Spring Boot BOM gives.
	frameworkOverride bool
}

var gradleProjectPath = regexp.MustCompile(`\bproject\s*\(\s*(?:path\s*[:=]\s*)?['"]([^'"$]+)['"]\s*\)`)
var gradleProjectName = regexp.MustCompile(`\bprojects\.([A-Za-z0-9_.]+)`)

// project finds the directory of the project a dependency line names:
// `project(":a:b")`, or the type-safe `projects.a.b` when one project of
// the build has that accessor.
func (b *gradleBuild) project(line string) (string, bool) {
	if m := gradleProjectPath.FindStringSubmatch(line); m != nil {
		parts := strings.FieldsFunc(m[1], func(r rune) bool { return r == ':' })
		dir := path.Join(append([]string{b.dir}, parts...)...)
		return dir, len(parts) > 0 && slices.Contains(b.modules, dir)
	}
	if m := gradleProjectName.FindStringSubmatch(line); m != nil {
		found := ""
		for _, dir := range b.modules {
			rel := strings.TrimPrefix(strings.TrimPrefix(dir, b.dir), "/")
			if b.dir == "." {
				rel = dir
			}
			name := strings.ReplaceAll(rel, "/", ".")
			if plain := strings.NewReplacer("-", "", "_", "").Replace; strings.EqualFold(plain(name), plain(m[1])) {
				if found != "" {
					return "", false
				}
				found = dir
			}
		}
		return found, found != ""
	}
	return "", false
}

type gradleLineAt struct {
	text   string
	blocks []string
}

// declares reports a line that declares a dependency in a configuration of
// the closed list.
func declares(line string) bool {
	m := gradleDeclaration.FindStringSubmatch(line)
	return m != nil && slices.Contains(GradleConfigurations, m[1])
}

var gradleOpener = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.]*)\s*(\([^(){}]*\))?\s*$`)

// gradleLines splits a masked script into lines with the names of the
// blocks each starts in. A brace inside a single-line string is no block.
func gradleLines(masked string) []gradleLineAt {
	var out []gradleLineAt
	var blocks []string
	for _, line := range strings.Split(masked, "\n") {
		line = strings.TrimSuffix(line, "\r")
		at := append([]string(nil), blocks...)
		code := line
		start := 0
		var quote byte
		for i := 0; i < len(line); i++ {
			ch := line[i]
			switch {
			case quote != 0:
				if ch == '\\' {
					i++
				} else if ch == quote {
					quote = 0
				}
			case ch == '\'' || ch == '"':
				quote = ch
			case ch == '{':
				name := "{"
				if m := gradleOpener.FindStringSubmatch(line[start:i]); m != nil {
					name = m[1]
				}
				blocks = append(blocks, name)
				start = i + 1
				// A block and its content on one line: the content is a line
				// of its own.
				if strings.TrimSpace(line[i+1:]) != "" && !declares(line[:i]) {
					code = line[i+1:]
					at = append([]string(nil), blocks...)
				}
			case ch == '}':
				if len(blocks) > 0 {
					blocks = blocks[:len(blocks)-1]
				}
				start = i + 1
			}
		}
		if n := strings.LastIndex(code, "}"); n >= 0 && strings.Count(code, "}") > strings.Count(code, "{") {
			code = code[:n]
		}
		out = append(out, gradleLineAt{strings.TrimRight(strings.TrimRight(code, " \t"), ";"), at})
	}
	return out
}

func readGradle(model *Model, sources map[string][]byte) {
	var settings, scripts []string
	for file := range sources {
		switch path.Base(file) {
		case "settings.gradle", "settings.gradle.kts":
			settings = append(settings, file)
		case "build.gradle", "build.gradle.kts":
			scripts = append(scripts, file)
		}
	}
	sort.Strings(settings)
	sort.Strings(scripts)
	builds := map[string]*gradleBuild{}
	for _, file := range settings {
		dir := path.Dir(file)
		b := &gradleBuild{dir: dir, names: map[string]string{}}
		masked, _ := MaskGradle(string(sources[file]), strings.HasSuffix(file, ".kts"))
		for _, l := range gradleLines(masked) {
			if m := gradleRootName.FindStringSubmatch(l.text); m != nil && len(l.blocks) == 0 {
				tag("JB-G1")
				b.names[dir] = m[1] + m[2]
			}
			if m := gradleInclude.FindStringSubmatch(l.text); m != nil && len(l.blocks) == 0 {
				tag("JB-G1")
				for _, s := range gradleString.FindAllStringSubmatch(m[1], -1) {
					parts := strings.FieldsFunc(s[1], func(r rune) bool { return r == ':' })
					if len(parts) == 0 {
						continue
					}
					project := path.Join(append([]string{dir}, parts...)...)
					b.names[project] = parts[len(parts)-1]
					b.modules = append(b.modules, project)
				}
			}
			if m := gradlePlugin.FindStringSubmatch(l.text); m != nil && m[1] == bootGroup && m[3] != "" {
				b.bootPlugin = m[3]
			}
		}
		if strings.Contains(masked, "projectDir") {
			// A script that moves projects: the directories of the included
			// ones are not what their paths say.
			tag("JB-D")
			root := b.names[dir]
			b.names, b.modules = map[string]string{}, nil
			if root != "" {
				b.names[dir] = root
			}
		}
		file, overrides, unreadCatalog := settingsCatalog(masked)
		if data, ok := sources[path.Join(dir, file)]; ok {
			b.catalog = readCatalog(string(data), overrides, unreadCatalog)
		}
		b.frameworkOverride = strings.Contains(string(sources[path.Join(dir, "gradle.properties")]), "spring-framework.version")
		builds[dir] = b
	}
	buildOf := func(dir string) *gradleBuild {
		for {
			if b := builds[dir]; b != nil {
				return b
			}
			if dir == "." || dir == "/" {
				return &gradleBuild{dir: ".", names: map[string]string{}}
			}
			dir = path.Dir(dir)
		}
	}
	// The root script comes first: it may write the plugin version its
	// projects use.
	sort.SliceStable(scripts, func(i, j int) bool {
		return strings.Count(scripts[i], "/") < strings.Count(scripts[j], "/")
	})
	for _, file := range scripts {
		dir := path.Dir(file)
		b := buildOf(dir)
		m := gradleModule(file, string(sources[file]), b)
		m.Name = b.names[dir]
		if dir == b.dir {
			m.Modules = b.modules
		}
		model.Modules[file] = m
	}
}

var gradleCatalogVersion = regexp.MustCompile(`^\s*version\s*\(?\s*['"]([^'"$]+)['"]\s*,\s*['"]([^'"$]+)['"]\s*\)?\s*$`)
var gradleCatalogFrom = regexp.MustCompile(`^\s*from\s*\(?\s*files\s*\(\s*['"]([^'"$]+)['"]\s*\)\s*\)?\s*$`)
var gradleCatalogOpen = regexp.MustCompile(`^\s*(?:libs|(?:create|register)\s*\(?\s*['"]libs['"]\s*\)?|versionCatalogs|dependencyResolutionManagement)\s*\{?\s*$`)

// settingsCatalog reads the versionCatalogs block of a settings script (row
// JB-G4): the file the libs catalog comes from, the versions the script
// sets over it, and whether it holds a statement that is not read.
func settingsCatalog(masked string) (file string, overrides map[string]string, unread bool) {
	file, overrides = "gradle/libs.versions.toml", map[string]string{}
	for _, l := range gradleLines(masked) {
		if !slices.Contains(l.blocks, "versionCatalogs") {
			continue
		}
		text := strings.TrimSpace(strings.Trim(strings.TrimSpace(l.text), "}"))
		if text == "" || gradleCatalogOpen.MatchString(text) {
			continue
		}
		if m := gradleCatalogVersion.FindStringSubmatch(text); m != nil {
			tag("JB-G4")
			overrides[m[1]] = m[2]
			continue
		}
		if m := gradleCatalogFrom.FindStringSubmatch(text); m != nil {
			tag("JB-G4")
			file = path.Clean(m[1])
			continue
		}
		tag("JB-D")
		unread = true
	}
	return file, overrides, unread
}

func gradleModule(file, source string, b *gradleBuild) *Module {
	m := &Module{File: file, Dir: path.Dir(file), Ecosystem: "gradle"}
	masked, complete := MaskGradle(source, strings.HasSuffix(file, ".kts"))
	if !complete {
		m.unread(FormUnclosed, 0)
	}
	var boot, framework evidence
	add := func(l gradleLineAt, scope string, d Dependency) {
		d.Scope = scope
		d.Own = len(l.blocks) == 1 && l.blocks[0] == "dependencies"
		m.Dependencies = append(m.Dependencies, d)
		m.Declared++
	}
	applied, pluginVersion := false, ""
	for _, l := range gradleLines(masked) {
		top := ""
		if len(l.blocks) > 0 {
			top = l.blocks[0]
		}
		if p := gradlePlugin.FindStringSubmatch(l.text); p != nil && top == "plugins" {
			id, version := p[1], p[3]
			if p[2] != "" && b.catalog != nil {
				d := b.catalog.plugins[p[2]]
				id, version = d.Group, d.Version
			}
			if id == bootGroup {
				tag("JB-G6")
				if version != "" {
					pluginVersion = version
					if m.Dir == b.dir {
						b.bootPlugin = version
					}
				}
				applied = applied || p[4] == ""
			}
			continue
		}
		if c := gradleClasspath.FindStringSubmatch(l.text); c != nil && top == "buildscript" {
			tag("JB-G6")
			pluginVersion = c[1]
			if m.Dir == b.dir {
				b.bootPlugin = c[1]
			}
			continue
		}
		if strings.Contains(l.text, "apply plugin:") && strings.Contains(l.text, bootGroup) {
			applied = true
			continue
		}
		if g := gradleBOM.FindStringSubmatch(l.text); g != nil {
			if c := gradleCoordinate.FindStringSubmatch(g[1]); c != nil {
				tag("JB-G5")
				springPlatform(&boot, &framework, Dependency{Group: c[1], Artifact: c[2], Version: c[3]})
			} else if strings.HasPrefix(g[1], bootGroup+":") {
				boot.mixed = true
			}
			continue
		}
		gradleDependency(m, l, b.catalog, b.project, add, &boot, &framework)
	}
	if applied {
		if pluginVersion == "" {
			pluginVersion = b.bootPlugin
		}
		if pluginVersion != "" {
			boot.add(pluginVersion, "plugin "+bootGroup+" "+pluginVersion)
		}
	}
	for _, d := range m.Dependencies {
		if d.Own && d.Version != "" {
			springPlatform(&boot, &framework, d)
		}
	}
	m.setSpring(boot, framework, b.frameworkOverride || strings.Contains(source, "spring-framework.version"))
	return m
}

func springPlatform(boot, framework *evidence, d Dependency) {
	from := d.Name() + ":" + d.Version
	switch {
	case d.Group == bootGroup && strings.HasPrefix(d.Artifact, "spring-boot"):
		boot.add(d.Version, from)
	case d.Group == frameworkGroup && frameworkArtifacts[d.Artifact]:
		framework.add(d.Version, from)
	}
}

// gradleDependency reads one line of a script as a dependency declaration
// (rows JB-G2 to JB-G5); a declaration no row covers is counted (JB-D).
func gradleDependency(m *Module, l gradleLineAt, libs *catalog, projects func(string) (string, bool), add func(gradleLineAt, string, Dependency), boot, framework *evidence) {
	line := l.text
	if !declares(line) {
		return
	}
	scope := gradleDeclaration.FindStringSubmatch(line)[1]
	if gradleProject.MatchString(line) {
		// A project of the same build: no package. The class path of the
		// running application gets it from these configurations only.
		own := len(l.blocks) == 1 && l.blocks[0] == "dependencies"
		if dir, ok := projects(line); ok && own && slices.Contains([]string{"implementation", "api", "runtimeOnly", "compile", "runtime"}, scope) {
			m.Projects = append(m.Projects, dir)
		}
		return
	}
	coordinate := func(text string) (Dependency, bool) {
		c := gradleCoordinate.FindStringSubmatch(text)
		if c == nil {
			// The version alone may be computed ("g:a:$v").
			head, tail, found := strings.Cut(text, "$")
			if !found || strings.Count(head, ":") != 2 || !strings.HasSuffix(head, ":") || strings.Contains(tail, ":") {
				return Dependency{}, false
			}
			if c = gradleCoordinate.FindStringSubmatch(strings.TrimSuffix(head, ":")); c == nil {
				return Dependency{}, false
			}
		}
		d := Dependency{Group: c[1], Artifact: c[2], From: FromUnread}
		if c[3] != "" {
			d.setVersion(c[3], FromLiteral)
		} else if i := strings.IndexByte(text, '$'); i >= 0 {
			d.Written = text[i:]
		}
		return d, true
	}
	if p := gradlePlatform.FindStringSubmatch(line); p != nil {
		if q := gradleQuoted.FindStringSubmatch(p[1]); q != nil {
			if d, ok := coordinate(q[1] + q[2]); ok {
				tag("JB-G5")
				springPlatform(boot, framework, d)
				return
			}
		}
		if q := gradleLibs.FindStringSubmatch(p[1]); q != nil && libs != nil {
			if d, ok := libs.libraries[q[1]]; ok {
				tag("JB-G5")
				springPlatform(boot, framework, d)
				return
			}
		}
		m.unread(FormPlatform, 1)
		return
	}
	if lit := gradleLiteral.FindStringSubmatch(line); lit != nil && lit[3] == lit[5] && (lit[2] == "") == (lit[6] == "") {
		if lit[3] == "'" && strings.Contains(lit[4], "$") {
			m.unread(FormOther, 1) // a Groovy '...' string has no templates
			return
		}
		if d, ok := coordinate(lit[4]); ok {
			tag("JB-G2")
			add(l, scope, d)
			return
		}
		if strings.Contains(lit[4], "$") {
			m.unread(FormInterpolation, 1)
			return
		}
		m.unread(FormOther, 1)
		return
	}
	if ref := gradleCatalogRef.FindStringSubmatch(line); ref != nil && libs != nil {
		if d, ok := libs.libraries[ref[1]]; ok {
			tag("JB-G4")
			add(l, scope, d)
			return
		}
		if bundle, ok := strings.CutPrefix(ref[1], "bundles."); ok && len(libs.bundles[bundle]) > 0 {
			tag("JB-G4")
			for _, name := range libs.bundles[bundle] {
				if d, ok := libs.libraries[name]; ok {
					add(l, scope, d)
				} else {
					m.unread(FormCatalog, 1)
				}
			}
			return
		}
	}
	if gradleMap.MatchString(line) {
		if args := gradleMapArgs.FindStringSubmatch(line); args != nil {
			d, version := Dependency{From: FromUnread}, ""
			for _, a := range gradleMapArg.FindAllStringSubmatch(args[1], -1) {
				switch v := a[2] + a[3]; a[1] {
				case "group":
					d.Group = v
				case "name":
					d.Artifact = v
				case "version":
					version = v
				}
			}
			if !strings.Contains(d.Name(), "$") && d.Group != "" && d.Artifact != "" {
				tag("JB-G3")
				if version != "" {
					d.setVersion(version, FromLiteral)
				}
				add(l, scope, d)
				return
			}
		}
	}
	m.unread(gradleForm(line), 1)
}

// gradleForm names the form of a declaration line that is not read.
func gradleForm(line string) string {
	switch {
	case strings.Contains(line, "libs."):
		return FormCatalog
	case strings.Contains(line, "platform(") || strings.Contains(line, "Platform("):
		return FormPlatform
	case strings.Contains(line, "$"):
		return FormInterpolation
	case gradleMap.MatchString(line):
		return FormMap
	case strings.Contains(line, "files(") || strings.Contains(line, "fileTree("):
		return FormFiles
	}
	return FormOther
}
