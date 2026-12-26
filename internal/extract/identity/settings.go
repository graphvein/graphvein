package identity

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds what may set a variable where a call runs when no
// deployment of the repository is known to run it: a code default is used
// only if none of these sets the variable (rows SI-15, SI-E2 and SI-D5).

// KindFolderEnv is the node kind of the environment a folder states for the
// code in it: the ENV of an application folder's Dockerfile (row CE-17; only
// where no Compose service is built, whose node holds it already), or the
// folder's env files (row CE-21).
const KindFolderEnv = "folder_environment"

// KindAppFolders is the node kind of the list of application folders (a
// Dockerfile or a package manifest), stored once where a rule about a
// caller's folder needs it.
const KindAppFolders = "application_folders"

// Sources of a folder_environment.
const (
	folderDockerfile = "dockerfile"
	folderDotenv     = "dotenv"
)

type folderEnv struct {
	folder, source string
	env            map[string][]*envView
}

// localEnvNames are the env files looked for in an application folder that
// Git may ignore.
var localEnvNames = []string{".env", ".env.local", ".env.development", ".env.development.local", ".env.production", ".env.production.local"}

// codeEnvFile reports a name a program loads its environment from: `.env`,
// `.env.local` and `.env.<mode>`, no example, sample or template.
func codeEnvFile(base string) bool {
	rest, ok := strings.CutPrefix(base, ".env")
	if !ok || rest != "" && rest[0] != '.' {
		return false
	}
	for _, part := range strings.Split(rest, ".") {
		switch part {
		case "example", "sample", "template", "dist":
			return false
		}
	}
	return true
}

// AppFolders are the application folders of a repository: those with a
// Dockerfile or a package manifest, sorted.
func AppFolders(sources map[string][]byte) []string {
	var out []string
	for p := range sources {
		if deploy.DockerfileName(p) || manifestNames[path.Base(p)] {
			out = append(out, path.Dir(p))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// folderEnvNodes reads what the folders of the repository set for their
// code. Env files are read in the application folders, in the services'
// folders and in the folders inside them.
func folderEnvNodes(sources map[string][]byte, services []*composeService, f *files, known map[string]bool) []contract.Node {
	apps := AppFolders(sources)
	dirs, envFiles := map[string]bool{}, map[string]map[string]bool{}
	for _, dir := range apps {
		dirs[dir] = true
	}
	for _, cs := range services {
		if cs.folder != "" {
			dirs[cs.folder] = true
		}
	}
	add := func(p string) {
		dir := path.Dir(p)
		if envFiles[dir] == nil {
			envFiles[dir] = map[string]bool{}
		}
		envFiles[dir][p] = true
	}
	for p := range sources {
		if codeEnvFile(path.Base(p)) {
			add(p)
		}
	}
	for dir := range dirs {
		for _, name := range localEnvNames {
			p := path.Join(dir, name)
			if _, committed := sources[p]; committed || f.local == nil {
				continue
			}
			if _, ok := f.local(p); ok {
				add(p)
			} else if f.read[p] == "" {
				f.read[p] = originAbsent
			}
		}
	}
	var out []contract.Node
	node := func(dir, source, file string, env []any) {
		if len(env) == 0 {
			return
		}
		attrs := map[string]any{"folder": dir, "source": source, "env": env}
		data, _ := json.Marshal(attrs)
		line := max(1, attrInt(env[0].(map[string]any), "line"))
		name := source + " environment of " + dir
		out = append(out, contract.Node{Type: "node", Kind: KindFolderEnv, Level: 3, Identity: facts.ID(KindFolderEnv, file, name), Name: name,
			QualifiedName: name, File: file, Span: &contract.Span{StartLine: line, EndLine: line}, ContentHash: contract.ContentHash(data), Attributes: attrs})
	}
	dockerfiles := map[string][]string{}
	for p := range sources {
		if deploy.DockerfileName(p) {
			dockerfiles[path.Dir(p)] = append(dockerfiles[path.Dir(p)], p)
		}
	}
	for dir, list := range dockerfiles {
		if slices.ContainsFunc(services, func(cs *composeService) bool { return cs.folder != "" && within(dir, cs.folder) }) {
			continue
		}
		sort.Strings(list)
		var env []any
		for _, p := range list {
			entries, _, _ := dockerfileEnv(p, sources)
			for _, e := range entries {
				env = append(env, entryAttrs(e, known))
			}
		}
		node(dir, folderDockerfile, list[0], env)
	}
	for dir, list := range envFiles {
		inside := dir != "."
		if !inside {
			// At the root only an application of its own: Compose and tools
			// keep files there too.
			inside = dirs["."]
		}
		if !inside {
			continue
		}
		var env []any
		first := ""
		for _, p := range slices.Sorted(maps.Keys(list)) {
			file := f.get(p)
			if file.origin != originCommitted && file.origin != originLocal {
				continue
			}
			values, lines := map[string]val{}, map[string]int{}
			for _, e := range file.entries {
				if v := dotenvValue(e, file, func(name string) (val, bool) { got, ok := values[name]; return got, ok }); v != nil {
					values[e.key], lines[e.key] = *v, e.line
				}
			}
			for _, k := range slices.Sorted(maps.Keys(values)) {
				env = append(env, entryAttrs(&envEntry{name: k, layer: layerEnvFile, file: p, line: lines[k], set: true, v: values[k]}, known))
			}
			if first == "" && len(values) > 0 {
				first = p
			}
		}
		node(dir, folderDotenv, first, env)
	}
	return out
}

// appFoldersNode lists the application folders, on the first file that makes
// one; ok is false without any.
func appFoldersNode(sources map[string][]byte) (contract.Node, bool) {
	apps := AppFolders(sources)
	if len(apps) == 0 {
		return contract.Node{}, false
	}
	file := ""
	for p := range sources {
		if (deploy.DockerfileName(p) || manifestNames[path.Base(p)]) && (file == "" || p < file) {
			file = p
		}
	}
	attrs := map[string]any{"folders": anyStrings(apps)}
	data, _ := json.Marshal(attrs)
	return contract.Node{Type: "node", Kind: KindAppFolders, Level: 3, Identity: facts.ID(KindAppFolders, file, "application folders"), Name: "application folders",
		QualifiedName: "application folders", File: file, Span: &contract.Span{StartLine: 1, EndLine: 1}, ContentHash: contract.ContentHash(data), Attributes: attrs}, true
}

// appFolder is the application folder that holds a file or folder: the
// deepest of the list, "" for none.
func (m *Model) appFolder(file string) string {
	best := ""
	for _, f := range m.apps {
		if within(file, f) && (best == "" || within(f, best)) {
			best = f
		}
	}
	return best
}

// dockerfileSettings are the ENV entries for a variable of the nearest
// Dockerfile above the caller, in its application folder.
func (m *Model) dockerfileSettings(file, x string) []placeLink {
	var out []placeLink
	app := m.appFolder(file)
	for _, f := range m.settings {
		if f.source != folderDockerfile || f.folder != app {
			continue
		}
		for _, e := range f.env[x] {
			out = append(out, placeLink{row: outbound.RowDockerfileEnv, x: x, entry: e, file: f.folder})
		}
	}
	return out
}

// envFileSettings are the entries for a variable of the env files beside
// the caller's code (row CE-21): those of the nearest folder that has one, up
// to the folder of the caller's Compose service, or up to its application
// folder. A file the service's build context leaves out is not there.
func (m *Model) envFileSettings(file string, caller *composeView, x string) []placeLink {
	top := ""
	if caller != nil {
		top = caller.folder
	} else if top = m.appFolder(file); top == "" {
		top, _, _ = strings.Cut(file, "/")
	}
	var near *folderEnv
	var out []placeLink
	for i := range m.settings {
		f := &m.settings[i]
		if f.source != folderDotenv || !within(file, f.folder) || !within(f.folder, top) || near != nil && !within(f.folder, near.folder) {
			continue
		}
		var here []placeLink
		there := false
		for name, list := range f.env {
			for _, e := range list {
				if caller != nil && slices.Contains(caller.ignoredEnv, e.file) {
					continue
				}
				there = true
				if name != x {
					continue
				}
				l := placeLink{row: outbound.RowEnvFile, caller: caller, x: x, entry: e, file: file}
				if len(e.local) > 0 {
					l.row = outbound.RowEnvLocal
				}
				here = append(here, l)
			}
		}
		if there {
			near, out = f, here
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].entry.file < out[j].entry.file })
	return out
}

// otherSettings are the entries that set a variable where the caller may
// run without its deployment being known: a Compose service without a known
// folder, a workload container whose image nothing here builds, the
// Dockerfile of the caller's folder and the env files beside its code.
func (m *Model) otherSettings(q Query) []placeLink {
	var out []placeLink
	for _, c := range m.compose {
		if c.folder != "" {
			continue
		}
		l := placeLink{row: outbound.RowComposeEnv, caller: c, x: q.Env, entry: c.env[q.Env], container: true}
		if e, ex := l.entry, c.examples[q.Env]; ex != nil && (e == nil || !e.read()) {
			l.row, l.entry = outbound.RowEnvExample, ex
			if len(ex.example) > 0 {
				l.template = ex.example[0]
			}
		}
		if e := l.entry; e != nil {
			switch {
			case l.row == outbound.RowEnvExample:
			case len(e.local) > 0:
				l.row = outbound.RowEnvLocal
			case e.layer == layerEnvFile:
				l.row = outbound.RowEnvFile
			}
			out = append(out, l)
		}
	}
	for _, w := range m.workloads {
		for _, c := range w.containers {
			e := c.env[q.Env]
			if e == nil {
				continue
			}
			if _, _, built := m.imageFolder(c); !built {
				out = append(out, placeLink{row: outbound.RowKubernetes, x: q.Env, entry: e, file: w.name, service: k8sHostName(q, e), namespace: namespaceText(w.namespace), container: true})
			}
		}
	}
	out = append(out, m.dockerfileSettings(q.File, q.Env)...)
	for i := range out {
		out[i].container = true
	}
	return append(out, m.envFileSettings(q.File, nil, q.Env)...)
}

// unreadEnvironment reports a deployment whose environment is not fully read
// and that is the caller's by its name: the service, its container or the
// last part of its image has the name of the caller's folder.
func (m *Model) unreadEnvironment(q Query) bool {
	folder := m.appFolder(q.File)
	if folder == "" {
		folder, _, _ = strings.Cut(q.File, "/")
	}
	name := path.Base(folder)
	return name != "." && m.unreadDeployment(q.Env, func(_ string, names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) })
	})
}

// declaredUnread is unreadEnvironment for a folder the user named as the
// deployment (services.folders).
func (m *Model) declaredUnread(file, x string) bool {
	return m.unreadDeployment(x, func(reference string, _ ...string) bool {
		return slices.ContainsFunc(m.declared, func(s outbound.NamedService) bool { return s.Reference == reference && holdsFile(s, file) })
	})
}

// unreadDeployment reports a Compose service without a known folder, or a
// container whose image nothing here builds, that is accepted by its
// services.folders reference or its names, does not state the variable and
// has an environment that is not fully read.
func (m *Model) unreadDeployment(x string, is func(reference string, names ...string) bool) bool {
	for _, c := range m.compose {
		if c.folder == "" && (len(c.blocked) > 0 || c.envFilesUnread) && c.env[x] == nil && c.examples[x] == nil &&
			is(config.ServiceCompose+c.service, c.service, c.containerName, path.Base(c.imageName)) {
			return true
		}
	}
	for _, w := range m.workloads {
		for _, c := range w.containers {
			if len(c.blocked) == 0 || c.env[x] != nil {
				continue
			}
			if _, _, built := m.imageFolder(c); built {
				continue
			}
			if is(config.ServiceKubernetes+namespaceName(w.namespace)+"/"+w.name, w.name, c.name, path.Base(c.imageName)) {
				return true
			}
		}
	}
	return false
}

// chartSets reports a Helm chart that sets a variable, unless the chart lies
// in the folder of another application.
func (m *Model) chartSets(file, x string) bool {
	return slices.ContainsFunc(m.charts, func(c chartView) bool {
		app := m.appFolder(c.dir)
		return c.names[x] && (app == "" || app == "." || within(file, app))
	})
}

// read reports an entry whose value is known.
func (e *envView) read() bool {
	return e.set && len(e.shell) == 0 && !e.failed && !e.uncertain
}

// defaultSetting is what a code default rests on where no deployment is
// known to run the caller: the default itself (SI-V3) when nothing sets the
// variable, or the first of the settings when all of them give the
// default's host, port and path. ok is false when one gives another value
// or was not read; reason then says so where the refusal has one of its own.
func (m *Model) defaultSetting(q Query, host, port, scheme, path string) (l placeLink, reason string, ok bool) {
	if m.unreadEnvironment(q) {
		return placeLink{}, outbound.ReasonEnvValueNotFound, false
	}
	l = placeLink{row: outbound.RowEnvDefault, x: q.Env, def: host, file: q.File}
	return m.agreed(m.otherSettings(q), l, q, host, port, scheme, path)
}

// agreed is none without settings, else the first of them when all give the
// host, port and path of the default.
func (m *Model) agreed(list []placeLink, none placeLink, q Query, host, port, scheme, path string) (l placeLink, reason string, ok bool) {
	if len(list) == 0 {
		return none, "", true
	}
	for _, l := range list {
		refuse := ""
		if l.entry.layer == layerEnvFile && !l.container {
			refuse = outbound.ReasonEnvValueNotFound
		}
		if !l.entry.read() {
			return placeLink{}, refuse, false
		}
		h, p, s, base, why := readBase(l.entry.value, q)
		if why != "" || config.URLAddress(h, p, s) != config.URLAddress(host, port, scheme) || base != path {
			return placeLink{}, refuse, false
		}
		// Inside a container localhost is the container.
		if l.container && outbound.LoopbackHost(h) {
			return placeLink{}, refuse, false
		}
		if l.row == outbound.RowKubernetes && !outbound.PublicHost(h) && len(m.kubernetesNamed(h)) == 0 {
			return placeLink{}, refuse, false
		}
	}
	return list[0], "", true
}

// k8sHostName is the Service name of the host a workload's value gives.
func k8sHostName(q Query, e *envView) string {
	host, _, _, _, _ := readBase(e.value, q)
	name, _, _ := strings.Cut(host, ".")
	return name
}
