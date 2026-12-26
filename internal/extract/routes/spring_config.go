package routes

import (
	"bytes"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file is row SM-P4: where the committed configuration of a Spring
// Boot application serves its controllers. The prefix is decided over
// every document the module commits, each with the condition it applies
// under, in the order Spring Boot applies them.

// springKeys are the settings that move every controller.
type springKeys struct{ context, servlet string }

// springKeysOf names the settings a Spring Boot major reads, in canonical
// spelling; an unproven major (0) reads those from Spring Boot 2 on.
func springKeysOf(major int, webflux bool) springKeys {
	switch {
	case major == 1:
		return springKeys{"server.contextpath", "server.servletpath"}
	case webflux:
		return springKeys{"spring.webflux.basepath", ""}
	}
	return springKeys{"server.servlet.contextpath", "spring.mvc.servlet.path"}
}

// springOldKeys are Spring Boot 1's names, which later majors do not read.
var springOldKeys = []string{"server.contextpath", "server.servletpath"}

func springCanonical(name string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(name))
}

// springDoc is one document of a configuration file.
type springDoc struct {
	file string
	// values holds the settings by canonical name, as written.
	values map[string]string
	// profile is the profile of the file name (application-<profile>.yml).
	profile string
	// on holds the profile expressions of the document; each must hold.
	on []string
	// platform is set for a condition other than a profile.
	platform bool
	imports  []*springDoc
}

// springOther is a prefix another profile sets (assumption SM-V7).
type springOther struct{ profile, file, prefix string }

// springPlace is what the configuration says about an application.
type springPlace struct {
	prefix string
	// file is the file that sets the prefix, "" when none is set.
	file string
	// unknown says why the prefix is not known.
	unknown string
	// server is a file that names a configuration server, whose settings are
	// not in the repository (assumption SM-V8).
	server string
	// missing are the imports whose target is not in the repository
	// (assumption SM-V9).
	missing []string
	others  []springOther
	// set are the values the run uses, by setting.
	set map[string]string
	// eval gives the prefix under other profiles; settled is false when it
	// is not decided.
	eval func(profiles []string) (prefix string, settled bool)
	// conditional says that a prefix depends on the active profiles.
	conditional bool
}

// springPlacing is what place needs beside the configuration files: the
// Spring Boot version, the kind of application, the property files code
// adds, and the settings its deployment gives it, which stand over the
// files.
type springPlacing struct {
	major    int
	version  string
	webflux  bool
	extra    []string
	override map[string]springSetting
}

// springConfigReader reads the configuration of one module.
type springConfigReader struct {
	sources map[string][]byte
	root    string
	// bad names a file that could not be parsed and holds one of the
	// settings' names.
	bad string
	// server is a file that imports from a configuration server; missing
	// are the imports of files that are not in the repository, as shown;
	// unread is a file with an import whose target the repository may hold.
	server, unread string
	missing        []string
	// all are the files of the repository.
	all     map[string][]byte
	reading map[string]bool
	// real gives the repository path of a file seen at a place of the class
	// path; placed holds every file read.
	real   map[string]string
	placed map[string]bool
}

var springConfigFile = regexp.MustCompile(`^(application)(?:-(.+))?\.(ya?ml|properties)$`)

// springExtensions is the order of one place's files: Spring Boot reads the
// later ones over the earlier ones.
var springExtensions = []string{".yaml", ".yml", ".properties"}

// springModuleConfig is every configuration document of one module.
type springModuleConfig struct {
	reader *springConfigReader
	// docs are the documents by place (the resources folder, its config
	// folder) and profile, "" for the default files.
	docs map[string]map[string][]*springDoc
	// profiles are the profiles a file or a condition names, sorted.
	profiles []string
}

// springClassPath lays the resource folders of the modules an application
// has at run time over each other: a file of the application's own module
// hides one of the same name. A name two other modules give is left out;
// the search for mentions (row SM-P6) then finds what it sets.
func springClassPath(dir string, modules []string, sources map[string][]byte) (files map[string][]byte, real map[string]string, hidden map[string]bool) {
	files, real, hidden = map[string][]byte{}, map[string]string{}, map[string]bool{}
	root := path.Join(dir, "src/main/resources")
	owners := map[string][]string{}
	for file := range sources {
		if rest, ok := strings.CutPrefix(file, root+"/"); ok {
			files[file], real[file] = sources[file], file
			owners[rest] = []string{file}
		}
	}
	others := map[string][]string{}
	for _, m := range modules {
		prefix := path.Join(m, "src/main/resources") + "/"
		for file := range sources {
			if rest, ok := strings.CutPrefix(file, prefix); ok && m != dir {
				others[rest] = append(others[rest], file)
			}
		}
	}
	for rest, list := range others {
		switch {
		case owners[rest] != nil:
			for _, file := range list {
				hidden[file] = true
			}
		case len(list) == 1:
			at := root + "/" + rest
			files[at], real[at] = sources[list[0]], list[0]
		}
	}
	return files, real, hidden
}

// readSpringConfig reads the configuration files on the class path of the
// application of the module at dir.
func readSpringConfig(dir string, modules []string, all map[string][]byte) *springModuleConfig {
	sources, real, hidden := springClassPath(dir, modules, all)
	r := &springConfigReader{sources: sources, root: path.Join(dir, "src/main/resources"), all: all, reading: map[string]bool{}, real: real, placed: hidden}
	c := &springModuleConfig{reader: r, docs: map[string]map[string][]*springDoc{}}
	profiles := map[string]bool{}
	for _, place := range []string{r.root, path.Join(r.root, "config")} {
		var files []string
		for _, name := range springFilesIn(place, sources) {
			if springConfigFile.MatchString(name) {
				files = append(files, name)
			}
		}
		sort.SliceStable(files, func(i, j int) bool {
			return slices.Index(springExtensions, path.Ext(files[i])) < slices.Index(springExtensions, path.Ext(files[j]))
		})
		for _, name := range files {
			m := springConfigFile.FindStringSubmatch(name)
			docs := r.read(path.Join(place, name), m[2])
			if c.docs[place] == nil {
				c.docs[place] = map[string][]*springDoc{}
			}
			c.docs[place][m[2]] = append(c.docs[place][m[2]], docs...)
			if m[2] != "" {
				profiles[m[2]] = true
			}
		}
	}
	c.each(func(d *springDoc) {
		for _, e := range d.on {
			for _, name := range springProfileNames(e) {
				profiles[name] = true
			}
		}
	})
	for p := range profiles {
		c.profiles = append(c.profiles, p)
	}
	sort.Strings(c.profiles)
	return c
}

// springFilesIn lists the names of the files directly in a folder.
func springFilesIn(dir string, sources map[string][]byte) []string {
	var out []string
	for _, stem := range []string{"application"} {
		for _, ext := range springExtensions {
			if _, ok := sources[path.Join(dir, stem+ext)]; ok {
				out = append(out, stem+ext)
			}
		}
	}
	prefix := dir + "/"
	if dir == "." {
		prefix = ""
	}
	for file := range sources {
		if rest, ok := strings.CutPrefix(file, prefix); ok && !strings.Contains(rest, "/") && strings.Contains(rest, "-") && springConfigFile.MatchString(rest) {
			out = append(out, rest)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

func (c *springModuleConfig) each(visit func(*springDoc)) {
	var walk func(list []*springDoc)
	walk = func(list []*springDoc) {
		for _, d := range list {
			visit(d)
			walk(d.imports)
		}
	}
	places := make([]string, 0, len(c.docs))
	for p := range c.docs {
		places = append(places, p)
	}
	sort.Strings(places)
	for _, p := range places {
		names := make([]string, 0, len(c.docs[p]))
		for name := range c.docs[p] {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			walk(c.docs[p][name])
		}
	}
}

// read reads one file as documents, with the files they import.
func (r *springConfigReader) read(file, profile string) []*springDoc {
	if r.reading[file] {
		return nil
	}
	r.reading[file] = true
	defer delete(r.reading, file)
	data := r.sources[file]
	at := r.real[file]
	r.placed[at] = true
	var documents []map[string]string
	if strings.HasSuffix(file, ".properties") {
		documents = springProperties(string(data))
	} else {
		var err error
		if documents, err = springYAML(data); err != nil {
			// A file that is not YAML the reader accepts hides a prefix or a
			// profile only when it names one of the settings.
			text := springCanonical(string(data))
			for _, word := range []string{"contextpath", "basepath", "servlet", "import"} {
				if strings.Contains(text, word) {
					r.bad = at
				}
			}
			return nil
		}
	}
	var out []*springDoc
	for _, values := range documents {
		d := &springDoc{file: at, profile: profile, values: values}
		for name, value := range values {
			switch {
			case name == "spring.config.activate.onprofile" || name == "spring.profiles":
				d.on = append(d.on, value)
			case strings.HasPrefix(name, "spring.config.activate."):
				d.platform = true
			}
		}
		sort.Strings(d.on)
		for _, location := range springList(values["spring.config.import"]) {
			d.imports = append(d.imports, r.load(file, location)...)
		}
		out = append(out, d)
	}
	return out
}

// load reads a file spring.config.import names: a literal class path
// resource, or a path relative to the importing file. Anything else (a
// config server, a file outside the repository, a placeholder) is open.
func (r *springConfigReader) load(from, location string) []*springDoc {
	location, optional := strings.CutPrefix(strings.TrimSpace(location), "optional:")
	file := ""
	if rest, ok := strings.CutPrefix(location, "classpath:"); ok {
		file = path.Join(r.root, rest)
	} else if !strings.Contains(location, ":") && !strings.HasPrefix(location, "/") {
		file = path.Join(path.Dir(from), location)
	}
	ext := path.Ext(file)
	if file == "" || !slices.Contains(springExtensions, ext) || strings.ContainsAny(file, "*$@[") {
		if at := r.real[from]; springServerLocation(location) {
			r.server = at
		} else {
			r.absent(at, location)
		}
		return nil
	}
	if _, ok := r.sources[file]; !ok {
		if !optional {
			r.absent(r.real[from], location)
		}
		return nil
	}
	// The profile variants of an imported file (web-dev.properties) are read
	// with it under their profile; their order among the other profile files
	// is not modelled: one that names a setting is not read.
	stem := strings.TrimSuffix(file, ext) + "-"
	for other := range r.sources {
		if strings.HasPrefix(other, stem) && path.Ext(other) == ext && path.Dir(other) == path.Dir(file) && len(springMentionsIn(other, ext, string(r.sources[other]))) > 0 {
			r.unread = r.real[from]
		}
	}
	return r.read(file, "")
}

// absent records an import that is not read: its target is not in the
// repository, or the repository has files it may mean.
func (r *springConfigReader) absent(from, location string) {
	if location == "?" {
		r.unread = from
		return
	}
	scheme, rest, ok := strings.Cut(location, ":")
	if !ok {
		scheme, rest = "", location
	}
	// The part before the first placeholder or wildcard.
	known := rest
	if i := strings.IndexAny(known, "*$@["); i >= 0 {
		known = known[:i]
	}
	computed := known != rest || strings.HasSuffix(rest, "/")
	in, start := r.sources, path.Join(r.root, known)
	if scheme == "file" || scheme == "" {
		in, start = r.all, path.Clean(known)
	}
	if strings.HasSuffix(known, "/") {
		start += "/"
	}
	if (scheme == "" || scheme == "classpath" || scheme == "classpath*" || scheme == "file" && !strings.HasPrefix(rest, "/")) && (known != "" || computed) {
		for file := range in {
			if file == start || computed && (start == "./" || start == "." || strings.HasPrefix(file, start)) {
				r.unread = from
				return
			}
		}
	}
	r.missing = append(r.missing, from+"\x00"+springShown(location))
}

// springServerLocation reports an import from a configuration server.
func springServerLocation(location string) bool {
	for _, scheme := range []string{"configserver:", "nacos:", "consul:", "zookeeper:", "apollo:", "kubernetes:", "aws-parameterstore:", "aws-secretsmanager:", "azureAppConfiguration"} {
		if strings.HasPrefix(location, scheme) {
			return true
		}
	}
	return false
}

// springList splits a comma-separated setting.
func springList(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

var springDefaulted = regexp.MustCompile(`^\$\{[^${}:]+:([^${}]*)\}$`)

// springProfileList reads a profile setting; a placeholder with a default
// counts as that default. ok is false when a value is not read.
func springProfileList(value string) (list []string, ok bool) {
	ok = true
	if m := springDefaulted.FindStringSubmatch(strings.TrimSpace(value)); m != nil {
		value = m[1]
	}
	for _, item := range springList(value) {
		if strings.Contains(item, "${") || strings.Contains(item, springFiltered) {
			ok = false
			continue
		}
		list = append(list, item)
	}
	return list, ok
}

// condition evaluates a document's conditions under the active profiles.
func (d *springDoc) applies(active []string) (holds, read bool) {
	if d.platform {
		return false, true
	}
	if d.profile != "" && !slices.Contains(active, d.profile) {
		return false, true
	}
	for _, e := range d.on {
		v, ok := springProfileExpression(e, active)
		if !ok {
			return false, false
		}
		if !v {
			return false, true
		}
	}
	return true, true
}

// sequence lists the documents in the order Spring Boot applies them, the
// last one winning: the default files of the two places, then the files of
// each active profile; an import stands right after its document (Spring
// Boot from 2.4).
func (c *springModuleConfig) sequence(active []string) []*springDoc {
	var out []*springDoc
	var add func(list []*springDoc)
	add = func(list []*springDoc) {
		for _, d := range list {
			out = append(out, d)
			add(d.imports)
		}
	}
	places := []string{c.reader.root, path.Join(c.reader.root, "config")}
	for _, p := range places {
		add(c.docs[p][""])
	}
	for _, profile := range active {
		for _, p := range places {
			add(c.docs[p][profile])
		}
	}
	return out
}

// springSetting is the value of one setting and the file that sets it.
type springSetting struct{ value, file string }

// settings evaluates the wanted settings under the active profiles; read is
// false when a condition is not read.
func (c *springModuleConfig) settings(active []string, base []*springDoc, wanted ...string) (out map[string]springSetting, read bool) {
	out, read = map[string]springSetting{}, true
	for _, d := range append(append([]*springDoc(nil), base...), c.sequence(active)...) {
		holds, ok := d.applies(active)
		sets := false
		for _, name := range wanted {
			_, has := d.values[name]
			sets = sets || has && name != ""
		}
		if !ok && sets {
			read = false
		}
		if !holds {
			continue
		}
		for _, name := range wanted {
			if v, has := d.values[name]; has && name != "" {
				out[name] = springSetting{v, d.file}
			}
		}
	}
	return out, read
}

// springPrefixOf reads the prefix the two settings make. ok is false for a
// value that is not a literal path Spring Boot starts with.
func springPrefixOf(keys springKeys, s map[string]springSetting) (prefix, file, written string, ok bool) {
	ok = true
	for _, key := range []string{keys.context, keys.servlet} {
		set, has := s[key]
		if key == "" || !has {
			continue
		}
		v := strings.TrimSpace(set.value)
		if m := springDefaulted.FindStringSubmatch(v); m != nil {
			v = m[1] // SM-V1 says that no environment variable changes it
		}
		written += v
		if v == "" || v == "/" {
			continue
		}
		if key == "spring.webflux.basepath" && !strings.HasPrefix(v, "/") {
			v = "/" + v
		}
		if !strings.HasPrefix(v, "/") || strings.ContainsAny(v, "{}*?$# ") || strings.Contains(v, springFiltered) || strings.Contains(v, "//") {
			ok = false
			file = set.file
			continue
		}
		prefix += strings.TrimSuffix(v, "/")
		file = set.file
	}
	return prefix, file, written, ok
}

// place decides the prefix over the files on the class path (row SM-P4)
// and the settings its deployment gives the application.
func (c *springModuleConfig) place(in springPlacing) springPlace {
	keys := springKeysOf(in.major, in.webflux)
	out := springPlace{set: map[string]string{}}
	if c.reader.bad != "" {
		out.unknown = c.reader.bad + " has a syntax error, so the app's path prefix is not known"
		return out
	}
	var base []*springDoc
	for _, location := range in.extra {
		file, spec, _ := strings.Cut(location, "\x00")
		at := path.Join(c.reader.root, "x")
		c.reader.real[at] = file
		if rest, ok := strings.CutPrefix(spec, "classpath:"); ok && !strings.HasSuffix(spec, ".properties") && c.reader.sources[path.Join(c.reader.root, rest)] != nil {
			// A file of another format in the repository: what it means
			// depends on the factory that reads it. One that names no
			// setting changes nothing, and row SM-P6 finds one that does.
			continue
		}
		if !strings.HasSuffix(spec, ".properties") {
			c.reader.absent(file, spec)
			continue
		}
		base = append(base, c.reader.load(at, spec)...)
	}
	if in.major == 0 {
		old := ""
		c.each(func(d *springDoc) {
			for _, k := range springOldKeys {
				if _, has := d.values[k]; has {
					old = d.file
				}
			}
		})
		if old != "" {
			out.unknown = old + " sets the path prefix with a Spring Boot 1 setting, and the Spring Boot version is not known"
			return out
		}
	}
	if c.reader.unread != "" {
		out.unknown = c.reader.unread + " chooses the app's configuration files, so its path prefix is not known"
		return out
	}
	if len(c.reader.missing) > 0 {
		// What is not in the repository is assumed to add no prefix (SM-V9),
		// but not beside one that is known to be set.
		file, what, _ := strings.Cut(c.reader.missing[0], "\x00")
		if len(in.override) > 0 || c.setter(keys, base) != "" {
			out.unknown = file + " imports configuration that is not in the repository (" + what + ")"
			return out
		}
		for _, m := range c.reader.missing {
			_, what, _ := strings.Cut(m, "\x00")
			if !slices.Contains(out.missing, what) {
				out.missing = append(out.missing, what)
			}
		}
		sort.Strings(out.missing)
	}
	active, readActive := c.active()
	type answer struct {
		prefix, file, written string
		ok                    bool
	}
	with := func(s map[string]springSetting) map[string]springSetting {
		for k, v := range in.override {
			s[k] = v
		}
		return s
	}
	eval := func(profiles []string) (answer, bool) {
		var first answer
		for i, list := range [][]string{profiles, reversedList(profiles)} {
			s, read := c.settings(list, base, keys.context, keys.servlet)
			a := answer{}
			a.prefix, a.file, a.written, a.ok = springPrefixOf(keys, with(s))
			a.ok = a.ok && read
			if i == 0 {
				first = a
			} else if a.prefix != first.prefix || a.ok != first.ok {
				return first, false
			}
		}
		return first, true
	}
	_, contextGiven := in.override[keys.context]
	_, servletGiven := in.override[keys.servlet]
	if springBefore24(in.version) != no && !c.plain(keys, base) && !(contextGiven && servletGiven) {
		// Spring Boot before 2.4 applied profile documents in an order of
		// its own, which is not modelled.
		out.unknown = "several configuration documents set the path prefix, and Spring Boot before 2.4 combines them in its own order"
		return out
	}
	run, settled := eval(active)
	switch {
	case !settled:
		out.unknown = "two active profiles set different path prefixes"
		return out
	case !run.ok:
		out.unknown = run.file + " sets the path prefix to " + strconv.Quote(springShown(run.written)) + ", which is not a fixed path"
		if run.file == "" {
			out.unknown = "the configuration has a profile condition Graphvein can't read"
		}
		return out
	}
	out.prefix, out.file, out.server = run.prefix, run.file, c.reader.server
	if run.prefix == "" {
		out.file = ""
	}
	used, _ := c.settings(active, base, keys.context, keys.servlet)
	for k, v := range with(used) {
		out.set[k] = v.value
	}
	out.conditional = c.conditional(keys)
	out.eval = func(profiles []string) (string, bool) {
		a, settled := eval(c.expand(append(slices.Clone(profiles), c.included()...)))
		return a.prefix, settled && a.ok
	}
	seen := map[string]bool{}
	for _, d := range base {
		c.other(d, keys, active, run.prefix, seen, &out)
	}
	c.each(func(d *springDoc) { c.other(d, keys, active, run.prefix, seen, &out) })
	sort.Slice(out.others, func(i, j int) bool {
		a, b := out.others[i], out.others[j]
		return a.profile+"\x00"+a.file < b.profile+"\x00"+b.file
	})
	if out.unknown == "" && out.file == "" && len(out.others) == 0 && out.conditional && (!readActive || c.sets(keys, base)) {
		// The run without other input has no prefix, but another choice of
		// profiles uncovers one.
		out.unknown = c.setter(keys, base) + " sets another path prefix for some profiles"
	}
	if out.unknown != "" {
		out.prefix, out.file = "", ""
	}
	return out
}

// other adds what a document that does not apply to the run would change:
// a prefix of another profile (SM-V7), or an unknown prefix.
func (c *springModuleConfig) other(d *springDoc, keys springKeys, active []string, run string, seen map[string]bool, out *springPlace) {
	sets := false
	for _, k := range []string{keys.context, keys.servlet} {
		_, has := d.values[k]
		sets = sets || has && k != ""
	}
	if !sets {
		return
	}
	if d.platform {
		s := map[string]springSetting{}
		for _, k := range []string{keys.context, keys.servlet} {
			if v, has := d.values[k]; has {
				s[k] = springSetting{v, d.file}
			}
		}
		if prefix, _, _, ok := springPrefixOf(keys, s); (!ok || prefix != run) && out.file == "" {
			out.unknown = d.file + " sets another path prefix when the app runs on a cloud platform"
		}
		return
	}
	if holds, _ := d.applies(active); holds {
		return
	}
	some := d.file + " sets another path prefix for some profiles"
	var set []string
	if d.profile != "" {
		set = append(set, d.profile)
	}
	for _, e := range d.on {
		for _, name := range springProfileNames(e) {
			if !slices.Contains(set, name) {
				set = append(set, name)
			}
		}
	}
	// The least set of the named profiles the document applies under.
	for _, name := range slices.Clone(set) {
		if holds, _ := d.applies([]string{name}); holds {
			set = []string{name}
			break
		}
	}
	if holds, _ := d.applies(set); !holds {
		// Only the absence of a profile turns it on.
		if out.file == "" {
			out.unknown = some
		}
		return
	}
	prefix, settled := out.eval(set)
	if settled && (prefix == run || prefix == "") {
		return // nothing changes, or SM-V1 names the file that sets it
	}
	s, _ := c.settings(c.expand(append(slices.Clone(set), c.included()...)), nil, keys.context, keys.servlet)
	_, _, written, ok := springPrefixOf(keys, s)
	if !settled && ok {
		if out.file == "" {
			out.unknown = some
		}
		return
	}
	o := springOther{profile: strings.Join(set, " and "), file: d.file, prefix: springShown(written)}
	if settled {
		o.prefix = prefix
	}
	if key := o.profile + "\x00" + o.file; !seen[key] {
		seen[key] = true
		out.others = append(out.others, o)
	}
}

// setter is a file that sets a prefix.
func (c *springModuleConfig) setter(keys springKeys, base []*springDoc) string {
	found := ""
	visit := func(d *springDoc) {
		for _, k := range []string{keys.context, keys.servlet} {
			if v := strings.TrimSpace(d.values[k]); k != "" && v != "" && v != "/" && found == "" {
				found = d.file
			}
		}
	}
	c.each(visit)
	for _, d := range base {
		visit(d)
	}
	return found
}

func reversedList(list []string) []string {
	out := slices.Clone(list)
	slices.Reverse(out)
	return out
}

// sets reports a document that sets a prefix other than none.
func (c *springModuleConfig) sets(keys springKeys, base []*springDoc) bool {
	found := false
	visit := func(d *springDoc) {
		for _, k := range []string{keys.context, keys.servlet} {
			if v := strings.TrimSpace(d.values[k]); k != "" && v != "" && v != "/" {
				found = true
			}
		}
	}
	c.each(visit)
	for _, d := range base {
		visit(d)
	}
	return found
}

// plain reports a configuration whose prefix does not depend on the order
// of its documents: the unconditional ones set each setting to one value,
// and what a profile sets waits for a profile nothing committed activates.
func (c *springModuleConfig) plain(keys springKeys, base []*springDoc) bool {
	values := map[string]string{}
	activates, conditional, ok := false, false, true
	byProfile := map[string]string{} // profile and setting to value
	visit := func(d *springDoc) {
		free := d.profile == "" && len(d.on) == 0 && !d.platform
		for _, k := range []string{"spring.profiles.active", "spring.profiles.include", "spring.profiles.default"} {
			activates = activates || d.values[k] != ""
		}
		for _, k := range []string{keys.context, keys.servlet} {
			v, has := d.values[k]
			if !has || k == "" {
				continue
			}
			if !free {
				conditional = true
				if holds, read := d.applies([]string{"default"}); holds || !read {
					ok = false
				}
				names := []string{d.profile}
				for _, e := range d.on {
					names = append(names, springProfileNames(e)...)
				}
				for _, name := range names {
					at := name + "\x00" + k
					if old, seen := byProfile[at]; name != "" && seen && old != v {
						ok = false // two documents of one profile disagree
					}
					byProfile[at] = v
				}
				continue
			}
			v = strings.TrimSuffix(strings.TrimSpace(v), "/")
			if old, seen := values[k]; seen && old != v {
				ok = false
			}
			values[k] = v
		}
	}
	c.each(visit)
	for _, d := range base {
		visit(d)
	}
	return ok && !(conditional && activates)
}

// conditional reports a document with a condition that sets one of the
// settings.
func (c *springModuleConfig) conditional(keys springKeys) bool {
	found := false
	c.each(func(d *springDoc) {
		_, a := d.values[keys.context]
		_, b := d.values[keys.servlet]
		found = found || (a || b) && (d.profile != "" || len(d.on) > 0 || d.platform)
	})
	return found
}

// springShown is a configuration value as a text shows it.
func springShown(v string) string {
	return secretclass.MaskURLText(strings.ReplaceAll(v, springFiltered, "@"))
}

// active are the profiles a run without other input has: those the default
// documents name with spring.profiles.active and include, their groups
// expanded; else spring.profiles.default, else "default". read is false
// when one of the settings is not read.
func (c *springModuleConfig) active() (list []string, read bool) {
	s, _ := c.settings(nil, nil, "spring.profiles.active", "spring.profiles.default")
	read = true
	add := func(value string) {
		names, ok := springProfileList(value)
		read = read && ok
		for _, n := range names {
			if !slices.Contains(list, n) {
				list = append(list, n)
			}
		}
	}
	add(s["spring.profiles.active"].value)
	list = append(list, c.included()...)
	list = c.expand(list)
	if len(list) == 0 {
		add(s["spring.profiles.default"].value)
		if len(list) == 0 {
			list = []string{"default"}
		}
		return c.expand(list), read
	}
	return list, read
}

// included are the profiles the default documents add to any others.
func (c *springModuleConfig) included() []string {
	var out []string
	for _, d := range c.sequence(nil) {
		if holds, _ := d.applies(nil); holds {
			names, _ := springProfileList(d.values["spring.profiles.include"])
			out = append(out, names...)
		}
	}
	return out
}

// expand adds the members of spring.profiles.group.<name>.
func (c *springModuleConfig) expand(list []string) []string {
	var out []string
	groups := map[string][]string{}
	for _, d := range c.sequence(nil) {
		if holds, _ := d.applies(nil); !holds {
			continue
		}
		for name, value := range d.values {
			if group, ok := strings.CutPrefix(name, "spring.profiles.group."); ok {
				groups[group] = springList(value)
			}
		}
	}
	var add func(name string)
	add = func(name string) {
		if slices.Contains(out, name) {
			return
		}
		out = append(out, name)
		for _, member := range groups[springCanonical(name)] {
			add(member)
		}
	}
	for _, name := range list {
		add(name)
	}
	return out
}

type answerOf int

const (
	no answerOf = iota
	yes
	perhaps
)

// springBefore24 says whether a version is one before Spring Boot 2.4,
// which applied the documents of a profile in another order.
func springBefore24(version string) answerOf {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return perhaps
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	switch {
	case err1 != nil || err2 != nil:
		return perhaps
	case major < 2 || major == 2 && minor < 4:
		return yes
	}
	return no
}

// springProfileNames lists the profile names of an expression.
func springProfileNames(expression string) []string {
	return strings.FieldsFunc(expression, func(r rune) bool { return strings.ContainsRune("!&|(), \t\n", r) })
}

// springProfileExpression evaluates a profile condition: a comma-separated
// list, one of which holds, of expressions with !, &, | and parentheses, as
// Spring's Profiles.of reads them (& and | mixed only with parentheses).
func springProfileExpression(text string, active []string) (value, ok bool) {
	if strings.Contains(text, "${") || strings.Contains(text, springFiltered) {
		return false, false
	}
	items := strings.Split(text, ",")
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		p := &springExpressionParser{text: item, active: active}
		v, good := p.expression()
		p.space()
		if !good || p.i != len(p.text) {
			return false, false
		}
		value = value || v
	}
	return value, true
}

type springExpressionParser struct {
	text   string
	i      int
	active []string
}

func (p *springExpressionParser) space() {
	for p.i < len(p.text) && strings.IndexByte(" \t\n", p.text[p.i]) >= 0 {
		p.i++
	}
}

func (p *springExpressionParser) expression() (bool, bool) {
	value, ok := p.term()
	var operator byte
	for ok {
		p.space()
		if p.i >= len(p.text) || p.text[p.i] != '&' && p.text[p.i] != '|' {
			break
		}
		if operator != 0 && operator != p.text[p.i] {
			return false, false
		}
		operator = p.text[p.i]
		p.i++
		next, good := p.term()
		if !good {
			return false, false
		}
		if operator == '&' {
			value = value && next
		} else {
			value = value || next
		}
	}
	return value, ok
}

func (p *springExpressionParser) term() (bool, bool) {
	p.space()
	if p.i >= len(p.text) {
		return false, false
	}
	switch p.text[p.i] {
	case '!':
		p.i++
		v, ok := p.term()
		return !v, ok
	case '(':
		p.i++
		v, ok := p.expression()
		p.space()
		if !ok || p.i >= len(p.text) || p.text[p.i] != ')' {
			return false, false
		}
		p.i++
		return v, true
	}
	start := p.i
	for p.i < len(p.text) && strings.IndexByte("!&|() \t\n", p.text[p.i]) < 0 {
		p.i++
	}
	return slices.Contains(p.active, p.text[start:p.i]), p.i > start
}

// springProperties reads the documents of a .properties file, split by
// `#---` or `!---`, by canonical name; an indexed name (`a[0]`) is one item
// of the list `a`.
func springProperties(text string) []map[string]string {
	text = springFilter.ReplaceAllString(text, springFiltered+"$1")
	document := map[string]string{}
	out := []map[string]string{document}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		if trimmed := strings.TrimRight(lines[i], " \t"); trimmed == "#---" || trimmed == "!---" {
			document = map[string]string{}
			out = append(out, document)
			continue
		}
		line := strings.TrimLeft(lines[i], " \t\f")
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		for continued(line) && i+1 < len(lines) {
			i++
			line = strings.TrimSuffix(line, `\`) + strings.TrimLeft(lines[i], " \t\f")
		}
		end := strings.IndexAny(line, "=: \t\f")
		name, value := line, ""
		if end >= 0 {
			name = line[:end]
			value = strings.TrimLeft(line[end:], " \t\f")
			if value != "" && (value[0] == '=' || value[0] == ':') {
				value = value[1:]
			}
		}
		springSet(document, name, unescapeProperty(strings.TrimLeft(value, " \t\f")))
	}
	return out
}

// continued reports a line that ends in an odd number of backslashes.
func continued(line string) bool {
	n := len(line) - len(strings.TrimRight(line, `\`))
	return n%2 == 1
}

func unescapeProperty(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			i++
			switch v[i] {
			case 't':
				b.WriteByte('\t')
				continue
			case 'n', 'r', 'f':
				b.WriteByte('\n')
				continue
			case 'u':
				// A Unicode escape is not decoded: the value is then no
				// literal path.
				b.WriteString("${")
				continue
			}
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

var springIndexed = regexp.MustCompile(`^(.*)\[[0-9]+\]$`)

func springSet(document map[string]string, name, value string) {
	name = springCanonical(name)
	if m := springIndexed.FindStringSubmatch(name); m != nil {
		if old := document[m[1]]; old != "" {
			value = old + "," + value
		}
		name = m[1]
	}
	document[name] = value
}

// springFiltered stands for a value Maven's or Gradle's resource filtering
// writes at build time (`@project.version@`), which is not YAML as it
// stands.
const springFiltered = "filtered-by-the-build:"

var springFilter = regexp.MustCompile(`@([A-Za-z0-9._-]+)@`)

func springYAML(data []byte) ([]map[string]string, error) {
	data = springFilter.ReplaceAll(data, []byte(springFiltered+"$1"))
	d := yaml.NewDecoder(bytes.NewReader(data))
	var out []map[string]string
	for {
		var doc yaml.Node
		err := d.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		values := map[string]string{}
		scalar := func(n *yaml.Node) string {
			if n.Tag == "!!null" {
				return ""
			}
			return n.Value
		}
		var walk func(n *yaml.Node, prefix string, depth int)
		walk = func(n *yaml.Node, prefix string, depth int) {
			if n.Kind == yaml.AliasNode {
				n = n.Alias
			}
			if depth > 32 {
				return
			}
			name := strings.TrimSuffix(prefix, ".")
			switch n.Kind {
			case yaml.ScalarNode:
				values[springCanonical(name)] = scalar(n)
			case yaml.SequenceNode:
				var items []string
				for i, item := range n.Content {
					if item.Kind == yaml.ScalarNode {
						items = append(items, scalar(item))
					} else {
						walk(item, name+"["+strconv.Itoa(i)+"].", depth+1)
					}
				}
				values[springCanonical(name)] = strings.Join(items, ",")
			case yaml.MappingNode:
				for i := 0; i+1 < len(n.Content); i += 2 {
					if n.Content[i].Value == "<<" {
						walk(n.Content[i+1], prefix, depth+1)
					}
				}
				for i := 0; i+1 < len(n.Content); i += 2 {
					if n.Content[i].Value != "<<" {
						walk(n.Content[i+1], prefix+n.Content[i].Value+".", depth+1)
					}
				}
			}
		}
		for _, c := range doc.Content {
			walk(c, "", 0)
		}
		out = append(out, values)
	}
}
