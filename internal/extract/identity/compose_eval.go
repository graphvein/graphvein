package identity

import (
	"path"

	"github.com/graphvein/graphvein/internal/extract/deploy"
)

// Layers of a container's environment, by Compose's precedence (rows
// CE-1 to CE-4, CE-17): `environment` over `env_file`, and the image's
// Dockerfile `ENV` only for a key Compose sets nowhere.
const (
	layerEnvironment = "environment"
	layerEnvFile     = "env_file"
	layerImage       = "image"
)

// envEntry is one key of a service's resolved environment.
type envEntry struct {
	name  string
	layer string
	file  string
	line  int
	bare  bool
	// set is false for a bare `environment` key that no file read
	// resolves (the shell would give it).
	set bool
	v   val
	// uncertain is set when an env_file that is absent or unread follows
	// the file that set the key: it could set the key again.
	uncertain bool
}

// fileState is one `env_file` entry of a service after reading.
type fileState struct {
	path, asWritten   string
	required          bool
	format            string
	origin            string
	template          string
	templates         []string
	line              int
	file              string
	pathFromShell     bool
	unsupportedFormat bool
}

// serviceEnv is a service's environment as Compose would give it.
type serviceEnv struct {
	entries map[string]*envEntry
	files   []fileState
	// blocked lists the required env files the reader could not read
	// (absent and without a usable template, or unread): a key no other
	// source sets may be set by them.
	blocked []string
	// usedTemplate lists the templates that stood for absent files.
	usedTemplate []string
}

func (pe projectEnv) lookup(name string) (val, bool) {
	v, ok := pe.values[name]
	return v, ok
}

// evalService resolves a merged service's environment (compose-go
// resolveEnvironment): bare `environment` keys from the project
// environment, then each env_file in order into the same map (its
// interpolation reads the project environment, then the service's
// `environment`, then the keys read so far), then `environment` over
// everything. With example set, an absent env file reads its one
// template instead (SI-12).
func evalService(m *mergedService, pe projectEnv, f *files, example bool) serviceEnv {
	out := serviceEnv{entries: map[string]*envEntry{}}
	explicit := map[string]*envEntry{}
	var explicitOrder []string
	for _, e := range m.environment {
		en := &envEntry{name: e.Key, layer: layerEnvironment, file: e.file, line: e.Line, set: true}
		if e.HasValue {
			en.v = interpolate(e.Value, pe.lookup)
		} else {
			en.bare = true
			if v, ok := pe.lookup(e.Key); ok {
				en.v = v
			} else {
				en.set = false
				en.v = val{shell: []string{e.Key}}
			}
		}
		if _, dup := explicit[e.Key]; !dup {
			explicitOrder = append(explicitOrder, e.Key)
		}
		explicit[e.Key] = en
	}
	vars := map[string]*envEntry{}
	for k, en := range explicit {
		if en.set {
			copy := *en
			vars[k] = &copy
		}
	}
	resolveFn := func(name string) (val, bool) {
		if v, ok := pe.lookup(name); ok {
			return v, true
		}
		if en, ok := explicit[name]; ok && en.set {
			return en.v, true
		}
		return val{}, false
	}
	var blockedAt []int
	setBy := map[string]int{}
	if len(m.envFiles) > 1 {
		tag("CE-4")
	}
	for i, spec := range m.envFiles {
		st := fileState{asWritten: spec.Path, required: spec.Required, format: spec.Format, line: spec.Line, file: spec.file}
		pv := interpolate(spec.Path, pe.lookup)
		resolved, ok := deploy.ResolvePath(path.Dir(spec.file), pv.text)
		tag("CE-5")
		switch {
		case len(pv.shell) > 0 || pv.failed || !ok:
			st.pathFromShell = true
			st.origin = originUnread
		case spec.Format != "" && spec.Format != ".env":
			st.path, st.unsupportedFormat, st.origin = resolved, true, originUnread
		default:
			st.path = resolved
			ef := f.get(resolved)
			st.origin, st.templates = ef.origin, ef.templates
			src := ef
			if ef.origin == originAbsent && example && ef.template != "" {
				src = f.templateFile(ef.template)
				st.template = ef.template
				out.usedTemplate = appendUnique(out.usedTemplate, ef.template)
			}
			if src.origin == originCommitted || src.origin == originLocal || src.origin == originTemplate {
				for _, e := range src.entries {
					var v *val
					if e.inherited {
						tag("CE-8")
						got, ok := resolveFn(e.key)
						if !ok {
							continue
						}
						v = &got
						switch src.origin {
						case originLocal:
							v.local = appendUnique(v.local, src.path)
						case originTemplate:
							v.example = appendUnique(v.example, src.path)
						}
					} else {
						v = dotenvValue(e, src, func(name string) (val, bool) {
							if got, ok := resolveFn(name); ok {
								return got, true
							}
							if en, ok := vars[name]; ok {
								return en.v, true
							}
							return val{}, false
						})
					}
					vars[e.key] = &envEntry{name: e.key, layer: layerEnvFile, file: src.path, line: e.line, bare: e.inherited, set: true, v: *v}
					setBy[e.key] = i
				}
				out.files = append(out.files, st)
				continue
			}
		}
		out.files = append(out.files, st)
		if st.origin == originAbsent && !spec.Required {
			continue
		}
		out.blocked = append(out.blocked, st.asWritten)
		blockedAt = append(blockedAt, i)
	}
	for k, en := range vars {
		if en.layer != layerEnvFile {
			continue
		}
		for _, b := range blockedAt {
			if b > setBy[k] {
				en.uncertain = true
			}
		}
	}
	for _, k := range explicitOrder {
		vars[k] = explicit[k]
	}
	out.entries = vars
	return out
}
