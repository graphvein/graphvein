package identity

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// File origins of the env files a value comes from.
const (
	originCommitted = "committed"
	originLocal     = "local"
	originAbsent    = "absent"
	originUnread    = "unread"
	originTemplate  = "template"
)

// templateSuffixes name a template of an env file: `<file>.example` and
// the like (`.env.example` for `.env`). A template is an example of the
// file's content, never read as the file itself (row CE-19, SI-12).
var templateSuffixes = []string{".example", ".sample", ".template", ".dist"}

// TemplateFile reports whether a path is an env file template.
func TemplateFile(p string) bool {
	for _, s := range templateSuffixes {
		if strings.HasSuffix(p, s) {
			return true
		}
	}
	return false
}

// envFile is one env file as the reader sees it.
type envFile struct {
	path    string
	origin  string
	source  []byte
	entries []dotenvEntry
	err     error
	// template is the template that stands for an absent file in the
	// example evaluation, and templates every template found for it.
	template  string
	templates []string
}

// files gives the env files of the repository: committed sources, local
// files read at indexing, and templates.
type files struct {
	sources map[string][]byte
	local   func(string) ([]byte, bool)
	cache   map[string]*envFile
	// read lists every env file and template looked up, with its origin
	// (the pass's view, for the re-index cache).
	read map[string]string
}

func (f *files) get(p string) *envFile {
	if e, ok := f.cache[p]; ok {
		return e
	}
	e := &envFile{path: p, origin: originAbsent}
	if src, ok := f.sources[p]; ok {
		e.origin, e.source = originCommitted, src
	} else if f.local != nil {
		if src, ok := f.local(p); ok {
			e.origin, e.source = originLocal, src
		}
	}
	if e.source != nil {
		e.entries, e.err = parseDotenv(e.source)
		if e.err != nil {
			tag("CE-11/refused")
			e.origin = originUnread
		} else {
			tag("CE-11")
		}
	}
	if e.origin == originAbsent {
		for _, s := range templateSuffixes {
			if _, ok := f.sources[p+s]; ok {
				e.templates = append(e.templates, p+s)
			} else {
				f.read[p+s] = originAbsent
			}
		}
		if len(e.templates) == 1 {
			e.template = e.templates[0]
		}
	}
	f.cache[p] = e
	f.read[p] = e.origin
	for _, t := range e.templates {
		f.read[t] = originTemplate
	}
	return e
}

// templateFile returns a template's parsed entries.
func (f *files) templateFile(p string) *envFile {
	key := "template:" + p
	if e, ok := f.cache[key]; ok {
		return e
	}
	e := &envFile{path: p, origin: originTemplate, source: f.sources[p]}
	e.entries, e.err = parseDotenv(e.source)
	if e.err != nil {
		e.origin = originUnread
	}
	f.cache[key] = e
	return e
}

// val is a resolved environment value with what it rests on. text is
// never stored: only its classified shape is.
type val struct {
	text string
	// shell lists variables no file read sets: the value holds what
	// Compose gives when the shell does not set them either.
	shell []string
	// dotenv is the project `.env` when a variable came from it (SI-V8),
	// and dotenvVars the variables taken from it.
	dotenv     string
	dotenvVars []string
	// local and example list the local files and the templates whose
	// content gave the value (SI-V10, SI-V13).
	local, example []string
	// failed is set when Compose fails on the value (a `?` form with its
	// variable missing, an invalid interpolation).
	failed bool
	// secretRule is the classifier rule that withheld an interpolated
	// variable's value (its name or its value), or "".
	secretRule string
}

func (v *val) absorb(o val) {
	v.shell = appendUnique(v.shell, o.shell...)
	if o.dotenv != "" {
		v.dotenv = o.dotenv
	}
	v.dotenvVars = appendUnique(v.dotenvVars, o.dotenvVars...)
	v.local = appendUnique(v.local, o.local...)
	v.example = appendUnique(v.example, o.example...)
	v.failed = v.failed || o.failed
	if v.secretRule == "" {
		v.secretRule = o.secretRule
	}
}

// appendUnique returns a new list with the items list does not hold yet
// appended; list itself is never written to (values share slices).
func appendUnique(list []string, items ...string) []string {
	list = append([]string(nil), list...)
	for _, it := range items {
		found := false
		for _, l := range list {
			if l == it {
				found = true
				break
			}
		}
		if !found {
			list = append(list, it)
		}
	}
	return list
}

// interpolate substitutes s with lookup and collects the provenance of
// every variable read; a variable lookup does not find is a shell
// variable (assumed unset).
func interpolate(s string, lookup func(string) (val, bool)) val {
	out := val{}
	text, err := substitute(s, func(name string) (string, bool) {
		v, ok := lookup(name)
		if !ok {
			out.shell = appendUnique(out.shell, name)
			return "", false
		}
		out.absorb(v)
		if rule, withheld := outbound.ClassifyValue(name, v.text); withheld && out.secretRule == "" {
			out.secretRule = rule
		}
		return v.text, true
	})
	out.text = text
	if err != nil {
		out.failed = true
	}
	if strings.Contains(s, "$") {
		tag("CE-13")
	}
	return out
}

// composeGroup is the compose files Compose loads together: a directory's
// default file and its override (Compose's default discovery), or one
// other file on its own.
type composeGroup struct {
	files []string
	dir   string
}

// composeGroups forms the groups from the compose files among the
// sources (named holds the files a committed command names with -f).
func composeGroups(sources map[string][]byte, named map[string]bool) []composeGroup {
	var list []string
	for p := range sources {
		if deploy.ComposeFile(p) || named[p] {
			list = append(list, p)
		}
	}
	sort.Strings(list)
	used := map[string]bool{}
	var out []composeGroup
	dirs := map[string]bool{}
	for _, p := range list {
		dirs[path.Dir(p)] = true
	}
	var dirList []string
	for d := range dirs {
		dirList = append(dirList, d)
	}
	sort.Strings(dirList)
	exists := func(p string) bool { _, ok := sources[p]; return ok }
	for _, d := range dirList {
		base, override := deploy.DefaultPair(d, exists)
		if base == "" {
			continue
		}
		g := composeGroup{files: []string{base}, dir: d}
		used[base] = true
		if override != "" {
			g.files = append(g.files, override)
			used[override] = true
		}
		out = append(out, g)
	}
	for _, p := range list {
		if !used[p] {
			out = append(out, composeGroup{files: []string{p}, dir: path.Dir(p)})
		}
	}
	return out
}

// mergedService is one service of a group after Compose's merge of the
// default file and its override: `environment` by key (the override
// wins), `env_file` appended without repeats, `build`, `image` and the
// ports of the later file.
type mergedService struct {
	name                     string
	file                     string // the first file defining the service
	files                    []string
	line, endLine            int
	image                    string
	buildGiven               bool
	context, dockerfile      string
	dockerfileWritten        bool
	contextFile              string // the file whose build was used
	ports                    []string
	portsInterpolated        []string
	portsUnread              bool
	published                []string
	publishedUnread          bool
	containerName            string
	workingDir               string
	networkMode              string
	extends, extendsFile     string // the service `extends` names, and its file resolved ("" when it is this project's or does not resolve)
	extendsUnread            bool   // `extends.file` does not resolve inside the repository
	environment              []envSpec
	envFiles                 []envFileSpec
	envFileUnread            bool
	envFileDir               string
	readFailed, otherRefused bool
}

type envSpec struct {
	deploy.EnvSpec
	file string
}

type envFileSpec struct {
	deploy.EnvFileSpec
	file string
}

func mergeGroup(g composeGroup, sources map[string][]byte) ([]*mergedService, bool) {
	byName := map[string]*mergedService{}
	var order []string
	for _, f := range g.files {
		specs, err := deploy.ComposeServices(f, sources[f])
		if err != nil {
			// Row DC-S1 refuses the file; nothing of the group is read, as
			// Compose fails to load it.
			return nil, false
		}
		for _, s := range specs {
			m := byName[s.Name]
			if m == nil {
				m = &mergedService{name: s.Name, file: f, line: s.Line, endLine: s.EndLine, context: "."}
				byName[s.Name] = m
				order = append(order, s.Name)
			}
			m.files = append(m.files, f)
			if s.Image != "" {
				m.image = s.Image
			}
			if s.BuildGiven {
				m.buildGiven, m.contextFile = true, f
				m.context = s.Context
				if s.DockerfileWritten {
					m.dockerfile, m.dockerfileWritten = s.Dockerfile, true
				}
			}
			m.ports = append(m.ports, s.Ports...)
			m.portsInterpolated = append(m.portsInterpolated, s.PortsInterpolated...)
			m.portsUnread = m.portsUnread || s.PortsUnread
			m.published = append(m.published, s.Published...)
			m.publishedUnread = m.publishedUnread || s.PublishedUnread
			if s.ContainerName != "" {
				m.containerName = s.ContainerName
			}
			if s.WorkingDir != "" {
				m.workingDir = s.WorkingDir
			}
			if s.NetworkMode != "" {
				m.networkMode = s.NetworkMode
			}
			if s.Extends != "" {
				m.extends, m.extendsFile, m.extendsUnread = s.Extends, "", false
				if s.ExtendsFile != "" {
					p, ok := deploy.ResolvePath(path.Dir(f), s.ExtendsFile)
					m.extendsFile, m.extendsUnread = p, !ok
				}
			}
			for _, e := range s.Environment {
				replaced := false
				for i := range m.environment {
					if m.environment[i].Key == e.Key {
						m.environment[i] = envSpec{e, f}
						replaced = true
					}
				}
				if !replaced {
					m.environment = append(m.environment, envSpec{e, f})
				}
			}
			for _, e := range s.EnvFiles {
				dup := false
				for _, have := range m.envFiles {
					if have.Path == e.Path {
						dup = true
					}
				}
				if !dup {
					m.envFiles = append(m.envFiles, envFileSpec{e, f})
				}
			}
			m.envFileUnread = m.envFileUnread || s.EnvFileUnread
		}
	}
	out := make([]*mergedService, 0, len(order))
	for _, n := range order {
		out = append(out, byName[n])
	}
	return out, true
}

// projectEnv is the project's interpolation environment: the `.env` of
// the project directory (row CE-13, CE-14), read with the shell assumed
// not to set anything (SI-V8).
type projectEnv struct {
	file   *envFile
	values map[string]val
}

func readProjectEnv(f *files, dir string, example bool) projectEnv {
	p := path.Join(dir, ".env")
	ef := f.get(p)
	pe := projectEnv{file: ef, values: map[string]val{}}
	src := ef
	if ef.origin == originAbsent && example && ef.template != "" {
		src = f.templateFile(ef.template)
	}
	if src.origin != originCommitted && src.origin != originLocal && src.origin != originTemplate {
		return pe
	}
	tag("CE-14")
	for _, e := range src.entries {
		v := dotenvValue(e, src, func(name string) (val, bool) {
			got, ok := pe.values[name]
			return got, ok
		})
		if v == nil {
			continue
		}
		if src == ef {
			v.dotenv = p
			v.dotenvVars = []string{e.key}
		}
		pe.values[e.key] = *v
	}
	return pe
}

// dotenvValue evaluates one dotenv statement with lookup; an inherited
// key that lookup does not find sets nothing (nil).
func dotenvValue(e dotenvEntry, from *envFile, lookup func(string) (val, bool)) *val {
	var v val
	switch {
	case e.inherited:
		got, ok := lookup(e.key)
		if !ok {
			return nil
		}
		v = got
	case e.expand:
		if strings.Contains(e.raw, "$") {
			tag("CE-9")
		}
		v = interpolate(e.raw, lookup)
	default:
		tag("CE-10")
		v = val{text: e.raw}
	}
	switch from.origin {
	case originLocal:
		v.local = appendUnique(v.local, from.path)
	case originTemplate:
		v.example = appendUnique(v.example, from.path)
	}
	return &v
}
