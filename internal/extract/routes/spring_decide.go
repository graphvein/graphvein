package routes

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// springApplication is what the repository says about how one module's
// application is served.
type springApplication struct {
	springPlace
	// framework is the proven Spring Framework major.
	framework int
}

// runtimeModules are the module directories an application of the module at
// dir has at run time (row JB-P1).
func (l *springLinker) runtimeModules(dir string) []string {
	if list, ok := l.runtime[dir]; ok {
		return list
	}
	var out []string
	for _, m := range l.moduleDirs {
		if m != dir && l.builds.DependsOn(dir, m) {
			out = append(out, m)
		}
	}
	l.runtime[dir] = out
	return out
}

// homeOf is the directory of the module a file that is no Java source
// belongs to: the nearest module above it, "" when there is none.
func (l *springLinker) homeOf(file string) string {
	if strings.Contains("/"+file, "/src/main/") || strings.Contains("/"+file, "/src/test/") {
		return l.moduleDir(file)
	}
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if slices.Contains(l.moduleDirs, dir) {
			return dir
		}
		if dir == "." || dir == "/" {
			return ""
		}
	}
}

// shared reports a file that belongs to no one module: outside every
// module, or beside the sources of a build that only groups modules.
func (l *springLinker) shared(file string) bool {
	if strings.Contains("/"+file, "/src/main/") {
		return false
	}
	home := l.homeOf(file)
	m := l.builds.InDir(home)
	return home == "" || m != nil && (m.Aggregator || len(m.Modules) > 0)
}

func springWithin(dir, in string) bool {
	return in == "." || dir == in || strings.HasPrefix(dir, in+"/")
}

// reaches reports whether a mention can concern the application of the
// module at dir. Without a registering application only the module's own
// files do: the path then rests on SM-V5.
func (l *springLinker) reaches(m springMention, dir string, registered bool) bool {
	at := m.at()
	if folders := l.services.folders[at]; len(folders) > 0 && !l.services.unknown[at] {
		// The effective environment of Compose services with known folders.
		return slices.ContainsFunc(folders, func(f string) bool { return springWithin(dir, f) || springWithin(f, dir) })
	}
	home := l.homeOf(m.file)
	if !l.shared(m.file) && home == dir {
		return true
	}
	for _, in := range l.resourceFolders(dir) {
		if strings.HasPrefix(m.file, in) {
			return true
		}
	}
	if !registered {
		return false
	}
	return l.shared(m.file) || springWithin(dir, home) || slices.Contains(l.runtimeModules(dir), home)
}

var springResourceDir = regexp.MustCompile(`<directory>\s*([^<]+?)\s*</directory>|srcDirs?\s*(?:=|\(|\+=)?\s*\[?\s*["']([^"']+)["']`)

// resourceFolders are the folders a module's build file names as
// resources, up to the first part it computes.
func (l *springLinker) resourceFolders(dir string) []string {
	var out []string
	m := l.builds.InDir(dir)
	if m == nil {
		return nil
	}
	for _, found := range springResourceDir.FindAllStringSubmatch(string(l.sources[m.File]), -1) {
		folder := strings.NewReplacer("${project.basedir}/", "", "${basedir}/", "", "$projectDir/", "").Replace(found[1] + found[2])
		folder, _, computed := strings.Cut(folder, "$")
		full := path.Join(dir, folder)
		if !computed {
			full += "/"
		} else if strings.HasSuffix(folder, "/") {
			full += "/"
		}
		out = append(out, strings.TrimPrefix(full, "./"))
	}
	return out
}

// decide applies rows SM-P4 and SM-P6 to the application of the module at
// dir.
func (l *springLinker) decide(dir string, registered bool) springApplication {
	key := dir + "\x00" + strconv.FormatBool(registered)
	if out, ok := l.decided[key]; ok {
		return out
	}
	out := l.decision(dir, registered)
	l.decided[key] = out
	return out
}

func (l *springLinker) decision(dir string, registered bool) springApplication {
	out := springApplication{}
	refuse := func(why string) springApplication {
		out.springPlace = springPlace{unknown: why}
		return out
	}
	in := springPlacing{override: map[string]springSetting{}}
	web, reactive := false, false
	if m := l.builds.InDir(dir); m != nil {
		out.framework, in.major, in.version = m.FrameworkMajor, m.BootMajor, m.BootVersion
		web = m.Has("org.springframework.boot:spring-boot-starter-web") || m.Has("org.springframework.boot:spring-boot-starter-webmvc") || m.Has("org.springframework:spring-webmvc")
		in.webflux = !web && m.Has("org.springframework.boot:spring-boot-starter-webflux")
		for _, d := range m.Dependencies {
			reactive = reactive || d.Own && !web && (strings.Contains(d.Artifact, "gateway") && !strings.Contains(d.Artifact, "mvc") || strings.Contains(d.Artifact, "webflux"))
		}
	}
	modules := []string{dir}
	if registered {
		modules = append(modules, l.runtimeModules(dir)...)
	}
	for _, m := range modules {
		for _, e := range l.extra[m] {
			if m == dir && !registered || slices.ContainsFunc(l.apps, func(a springApp) bool { return l.moduleDir(a.file) == dir && !a.partial && a.scans(e.pkg) }) {
				in.extra = append(in.extra, e.file+"\x00"+e.location)
			}
		}
	}
	config := l.config(dir, modules[1:])
	// What the deployment gives this application itself.
	var left []springMention
	rank := map[string]int{}
	for _, m := range l.mentions {
		if !l.reaches(m, dir, registered) || config.reader.placed[m.file] {
			continue
		}
		level := l.placedAt(m, dir)
		if m.kind != mentionPath || !m.literal || level == 0 {
			left = append(left, m)
			continue
		}
		if old, ok := in.override[m.key]; ok && rank[m.key] == level && strings.Trim(old.value, "/") != strings.Trim(m.value, "/") {
			return refuse(old.file + " and " + m.file + " give the app different path prefixes")
		}
		if level >= rank[m.key] {
			in.override[m.key], rank[m.key] = springSetting{m.value, m.file}, level
		}
	}
	keys := springKeysOf(in.major, in.webflux)
	place := config.place(in)
	out.springPlace = place
	if place.unknown != "" {
		return out
	}
	if len(place.missing) > 0 {
		// A prefix any file of the repository sets may be in the settings
		// that are loaded from elsewhere.
		for _, m := range l.mentions {
			if m.kind == mentionPath && !(m.literal && springSame(m.value, "")) && !l.anotherApps(m, dir, registered) {
				return refuse(m.at() + " sets a path prefix, and Graphvein can't tell whether it applies to this app")
			}
		}
	}
	// Whether the application is a WebFlux one decides which settings count.
	kindOf := func(name string) string {
		if name == "spring.webflux.basepath" {
			return "webflux"
		}
		return "servlet"
	}
	relevant := func(name string) bool {
		if name == "" {
			return true
		}
		if slices.Contains(springOldKeys, name) {
			return in.major <= 1
		}
		if in.major == 1 {
			return false
		}
		if web || in.webflux {
			return name == keys.context || name == keys.servlet
		}
		return true
	}
	if !web && !in.webflux {
		file := ""
		config.each(func(d *springDoc) {
			for name, v := range d.values {
				if v = strings.TrimSpace(v); springSettingNames[name] == mentionPath && v != "" && v != "/" && (kindOf(name) == "webflux" || reactive) && in.major != 1 && !slices.Contains(springOldKeys, name) {
					file = d.file
				}
			}
		})
		if file != "" {
			return refuse(file + " sets a path prefix, and Graphvein can't tell whether the app uses Spring MVC or WebFlux")
		}
	}
	paths := place.file != "" || len(place.others) > 0
	for _, m := range left {
		if m.kind != mentionPath || !relevant(m.key) {
			continue
		}
		if m.literal && m.key != "" && springSame(place.set[m.key], m.value) {
			paths = paths || strings.Trim(m.value, "/") != ""
			continue
		}
		if strings.HasSuffix(m.file, ".java") {
			return refuse("the app sets its path prefix in code (" + m.key + ", " + m.at() + ")")
		}
		return refuse(m.at() + " sets a path prefix, and Graphvein can't tell whether it applies to this app")
	}
	for _, m := range left {
		switch m.kind {
		case mentionFiles:
			if m.key == "spring.config.import" && springServerLocation(strings.TrimPrefix(m.value, "optional:")) {
				out.server = m.file
				continue
			}
			local := m.key == "spring.config.name" || !slices.ContainsFunc(springList(m.value), func(v string) bool {
				return !strings.HasPrefix(strings.TrimPrefix(v, "optional:"), "classpath:")
			})
			if m.key == "spring.application.json" {
				local = !strings.Contains(strings.ToLower(m.text), "path")
			}
			if m.literal && local && !paths {
				continue // read, and nothing on the class path sets a prefix
			}
			return refuse(m.at() + " chooses the app's configuration files, so its path prefix is not known")
		case mentionProfiles:
			if why := l.activated(config, place, m); why != "" {
				return refuse(why)
			}
		case mentionServer:
			if path.Base(m.file) != "Dockerfile" && !strings.HasPrefix(path.Base(m.file), "bootstrap") && !strings.HasPrefix(strings.ToLower(m.key), "spring_") && !m.argument {
				continue // a client setting outside the files that start one
			}
			if m.key != "spring.cloud.config.enabled" {
				out.server = m.file
			}
		}
	}
	for _, d := range modules {
		if m := l.builds.InDir(d); m != nil && out.server == "" {
			for _, dep := range m.Dependencies {
				if dep.Own && slices.Contains(springServerStarters, dep.Artifact) {
					out.server = m.File
				}
			}
		}
	}
	if out.server != "" {
		if files, found := l.nativeServer(dir, config); found {
			prefix, file, ok := l.served(files, keys, place)
			switch {
			case !ok:
				return refuse("the configuration server's files set a path prefix Graphvein can't place (" + file + ")")
			case file != "":
				out.prefix, out.file = prefix, file
			}
			out.server = ""
		}
	}
	return out
}

// anotherApps reports a mention that is another application's own: it stands
// in that one's module, does not reach this one, and is no loose
// configuration file, which may be the one that is loaded from elsewhere.
func (l *springLinker) anotherApps(m springMention, dir string, registered bool) bool {
	if l.reaches(m, dir, registered) || l.shared(m.file) {
		return false
	}
	home := l.homeOf(m.file)
	if slices.Contains(springExtensions, path.Ext(m.file)) {
		rest, ok := strings.CutPrefix(m.file, path.Join(home, "src/main/resources")+"/")
		if !ok || !springConfigFile.MatchString(strings.TrimPrefix(rest, "config/")) {
			return false
		}
	}
	return slices.ContainsFunc(l.apps, func(a springApp) bool { return l.moduleDir(a.file) == home })
}

func springSame(a, b string) bool {
	return strings.Trim(strings.TrimSpace(a), "/") == strings.Trim(strings.TrimSpace(b), "/")
}

// placedAt says how a deployment file gives a setting to the application of
// the module at dir: 1 an ENV of its Dockerfile, 2 the environment of its
// Compose service, 3 an argument of its Dockerfile's command, 0 when it is
// not known to be this application's.
func (l *springLinker) placedAt(m springMention, dir string) int {
	at := m.at()
	if folders := l.services.folders[at]; len(folders) > 0 && !l.services.unknown[at] {
		for _, f := range folders {
			if f != dir && !(springWithin(dir, f) && l.onlyApp(dir, f)) {
				return 0
			}
		}
		if strings.HasPrefix(path.Base(m.file), "Dockerfile") {
			return 1
		}
		return 2
	}
	if !strings.HasPrefix(path.Base(m.file), "Dockerfile") || l.shared(m.file) || l.homeOf(m.file) != dir {
		return 0
	}
	stages, last := 0, 0
	line := ""
	for i, text := range strings.Split(string(l.sources[m.file]), "\n") {
		word, _, _ := strings.Cut(strings.TrimSpace(text), " ")
		if strings.EqualFold(word, "FROM") {
			stages, last = stages+1, i+1
		}
		if i+1 == m.line {
			line = strings.ToUpper(word)
		}
	}
	if stages > 1 && m.line < last {
		return 0
	}
	switch {
	case m.argument && (line == "CMD" || line == "ENTRYPOINT"):
		return 3
	case line == "ENV" && !m.argument:
		return 1
	}
	return 0
}

// onlyApp reports that the module at dir is the only one with an
// application class below folder.
func (l *springLinker) onlyApp(dir, folder string) bool {
	for _, a := range l.apps {
		if d := l.moduleDir(a.file); d != dir && springWithin(d, folder) {
			return false
		}
	}
	return true
}

// activated says why a committed choice of profiles changes the prefix the
// configuration files alone give; "" when it does not.
func (l *springLinker) activated(config *springModuleConfig, place springPlace, m springMention) string {
	var names []string
	if m.literal {
		names = springList(m.value)
	}
	words := strings.FieldsFunc(m.text+" "+m.value, func(r rune) bool { return strings.ContainsRune(" \t\"'=:,;{}[]()$|&<>/", r) })
	for _, w := range words {
		if w = strings.TrimLeft(w, "-"); slices.Contains(config.profiles, w) && !slices.Contains(names, w) {
			names = append(names, w)
		}
	}
	if len(names) == 0 {
		if place.conditional && (m.value == "?" || strings.HasSuffix(m.file, ".java")) && (len(place.others) > 0 || place.file != "") {
			return m.at() + " chooses the app's profiles in code, and a profile sets another path prefix"
		}
		return ""
	}
	if !place.conditional {
		return ""
	}
	prefix, settled := place.eval(names)
	if settled && prefix == place.prefix {
		return ""
	}
	plural := "profile "
	if len(names) > 1 {
		plural = "profiles "
	}
	return m.file + " runs the app with the " + plural + strings.Join(names, ", ") + ", which changes the path prefix"
}

// nativeServer finds the files a configuration server of the repository
// serves to this application, when exactly one server reads them from the
// repository and the application's name is written.
func (l *springLinker) nativeServer(dir string, config *springModuleConfig) (files []string, found bool) {
	name := ""
	names := 0
	for _, stem := range []string{"bootstrap", "application"} {
		for _, ext := range springExtensions {
			file := path.Join(dir, "src/main/resources", stem+ext)
			data, ok := l.sources[file]
			if !ok {
				continue
			}
			for _, d := range springDocuments(file, data) {
				if v := strings.TrimSpace(d["spring.application.name"]); v != "" && v != name {
					name, names = v, names+1
				}
			}
		}
	}
	if names != 1 || strings.Contains(name, "$") || strings.Contains(name, springFiltered) {
		return nil, false
	}
	servers := 0
	for _, module := range l.moduleDirs {
		for _, stem := range []string{"bootstrap", "application"} {
			for _, ext := range springExtensions {
				file := path.Join(module, "src/main/resources", stem+ext)
				for _, d := range springDocuments(file, l.sources[file]) {
					locations := d["spring.cloud.config.server.native.searchlocations"]
					if locations == "" {
						continue
					}
					servers++
					for _, location := range springList(locations) {
						folder, ok := l.searchFolder(module, location)
						if !ok {
							return nil, false
						}
						for _, at := range springNamesIn(folder, l.sources) {
							base := path.Base(at)
							if stem := strings.TrimSuffix(base, path.Ext(base)); slices.Contains(springExtensions, path.Ext(base)) &&
								(stem == "application" || stem == name || strings.HasPrefix(stem, "application-") || strings.HasPrefix(stem, name+"-")) {
								files = append(files, at)
							}
						}
					}
				}
			}
		}
	}
	return files, servers == 1 && len(files) > 0
}

// searchFolder resolves a native search location to a folder with files in
// the repository.
func (l *springLinker) searchFolder(module, location string) (string, bool) {
	if strings.ContainsAny(location, "${}*") {
		return "", false
	}
	var tries []string
	if rest, ok := strings.CutPrefix(location, "classpath:"); ok {
		tries = []string{path.Join(module, "src/main/resources", rest)}
	} else {
		rest := strings.TrimPrefix(location, "file:")
		if strings.HasPrefix(rest, "/") {
			return "", false
		}
		tries = []string{path.Join(module, rest), path.Clean(rest)}
	}
	for _, folder := range tries {
		if len(springNamesIn(folder, l.sources)) > 0 {
			return folder, true
		}
	}
	return "", false
}

// springNamesIn lists the files directly in a folder, sorted.
func springNamesIn(folder string, sources map[string][]byte) []string {
	var out []string
	for file := range sources {
		if path.Dir(file) == folder {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return out
}

func springDocuments(file string, data []byte) []map[string]string {
	if len(data) == 0 {
		return nil
	}
	if strings.HasSuffix(file, ".properties") {
		return springProperties(string(data))
	}
	docs, err := springYAML(data)
	if err != nil {
		return nil
	}
	return docs
}

// served reads the prefix the files of a configuration server give: they
// stand over the application's own. ok is false when a file sets one only
// for a profile, or two give different ones.
func (l *springLinker) served(files []string, keys springKeys, own springPlace) (prefix, file string, ok bool) {
	set := map[string]springSetting{}
	for k, v := range own.set {
		set[k] = springSetting{v, own.file}
	}
	given := false
	for _, at := range files {
		base := strings.TrimSuffix(path.Base(at), path.Ext(at))
		for _, d := range springDocuments(at, l.sources[at]) {
			for _, k := range []string{keys.context, keys.servlet} {
				v, has := d[k]
				if !has || k == "" {
					continue
				}
				if strings.Contains(base, "-") || d["spring.config.activate.onprofile"] != "" || d["spring.profiles"] != "" || given && !springSame(set[k].value, v) {
					return "", at, false
				}
				set[k], given = springSetting{v, at}, true
			}
		}
	}
	if !given {
		return "", "", true
	}
	prefix, file, _, ok = springPrefixOf(keys, set)
	return prefix, file, ok
}
