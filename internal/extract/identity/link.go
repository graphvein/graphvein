package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/entry"
)

// Input is what the identity pass reads.
type Input struct {
	// Sources are the retained sources (committed files of the snapshot).
	Sources map[string][]byte
	// Local reads a file the scan did not retain (ignored by Git or by
	// the project's ignore rules) from the working tree, for the env files
	// Compose would read there (row CE-19); nil reads none. Its content is
	// never stored.
	Local func(string) ([]byte, bool)
	// Cache keeps the pass's output between runs (ADR 0006 Revision 1);
	// nil runs the pass every time.
	Cache   entry.Cache
	Version string
}

// CachePass is the pass's name in the re-index cache.
const CachePass = "identity"

// cacheFormat changes with the stored output or the key's layout.
const cacheFormat = "identity-cache-7"

// cached is the pass's stored output with the env files it read: the
// files outside the key (env files and templates, committed or local)
// with their content hash, "absent" when looked for and not found.
type cached struct {
	Reads       map[string]string     `json:"reads"`
	Nodes       []contract.Node       `json:"nodes"`
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
}

// keyed reports the sources whose content decides what the pass reads:
// compose files and the command sources that name them, Dockerfiles,
// every YAML file (manifests, charts) and Chart.yaml, and the listen port
// sources (Procfile, package.json, systemd units, pm2 configurations and
// a committed `.env`), and gateway configuration files (`.conf`,
// `.template`; any other file a gateway reads is recorded among the
// entry's reads).
func keyed(p string) bool {
	base := path.Base(p)
	ext := path.Ext(base)
	return ext == ".yml" || ext == ".yaml" || ext == ".conf" || ext == ".template" || deploy.DockerfileName(p) || base == "Procfile" || base == "package.json" ||
		ext == ".service" || pm2Config(base) || base == ".env" || strings.HasSuffix(base, ".sh") || base == "Makefile" ||
		base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk") || strings.HasSuffix(base, ".dockerignore") || codeEnvFile(base)
}

func cacheKey(in Input) string {
	h := sha256.New()
	h.Write([]byte(cacheFormat + "\x00" + in.Version + "\x00"))
	h.Write([]byte(strings.Join(folderNames(in.Sources), "\x00") + "\x00"))
	var list []string
	for p := range in.Sources {
		if manifestNames[path.Base(p)] {
			list = append(list, "manifest "+p)
		}
		if keyed(p) {
			list = append(list, p)
		}
	}
	sort.Strings(list)
	for _, p := range list {
		h.Write([]byte(p + "\x00" + contract.ContentHash(in.Sources[p]) + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// readState is the hash a cached entry recorded for an env file.
func readState(in Input, p string) string {
	if src, ok := in.Sources[p]; ok {
		return "committed:" + contract.ContentHash(src)
	}
	if in.Local != nil {
		if src, ok := in.Local(p); ok {
			return "local:" + contract.ContentHash(src)
		}
	}
	return "absent"
}

// Link reads the identity facts of a repository: one compose_identity
// node per Compose service, the Kubernetes Services and workloads of the
// plain manifests, and the Helm charts. A cached output is replayed when
// the keyed sources and every env file it read are unchanged.
func Link(in Input) ([]contract.Node, []contract.Diagnostic) {
	key := ""
	if in.Cache != nil {
		key = cacheKey(in)
		if data, ok := in.Cache.Load(CachePass, key); ok {
			var c cached
			if json.Unmarshal(data, &c) == nil {
				fresh := true
				for p, state := range c.Reads {
					if readState(in, p) != state {
						fresh = false
						break
					}
				}
				if fresh {
					return c.Nodes, c.Diagnostics
				}
			}
		}
	}
	f := &files{sources: in.Sources, local: in.Local, cache: map[string]*envFile{}, read: map[string]string{}}
	nodes, diags := link(in.Sources, f)
	if in.Cache != nil {
		reads := map[string]string{}
		for p := range f.read {
			reads[p] = readState(in, p)
		}
		if data, err := json.Marshal(cached{Reads: reads, Nodes: nodes, Diagnostics: diags}); err == nil {
			in.Cache.Save(CachePass, key, data)
		}
	}
	return nodes, diags
}

func link(sources map[string][]byte, f *files) ([]contract.Node, []contract.Diagnostic) {
	named := deploy.NamedComposeFiles(sources)
	compose := map[string]bool{}
	for p := range sources {
		if deploy.ComposeFile(p) || named[p] {
			compose[p] = true
		}
	}
	services := composeServices(sources, named, f)
	known := map[string]bool{}
	for _, cs := range services {
		known[cs.m.name] = true
	}
	// Kubernetes Service names are known names too.
	k8s := readKubernetes(sources, compose)
	for _, d := range k8s.docs {
		if d.kind == "Service" {
			known[d.name] = true
		}
	}
	for _, name := range folderNames(sources) {
		known[folderKey+name] = true
	}
	var nodes []contract.Node
	specs := map[string]map[string]*gwSpec{}
	projects := map[string]string{}
	for _, cs := range services {
		// A gateway's routing (rows SI-G1 to SI-G4) and the mounts of every
		// service are read once per group.
		key := cs.group.files[0]
		if _, ok := specs[key]; !ok {
			specs[key], projects[key] = gatewaySpecs(cs.group, sources)
			if projects[key] == "" && cs.group.dir != "." && cs.group.dir != "" {
				// Compose's default project name: the folder's name,
				// lower-cased, other characters than [a-z0-9_-] dropped.
				projects[key] = projectName(path.Base(cs.group.dir))
			}
		}
		cs.mounts, cs.worksIn = codeMounts(cs, specs[key][cs.m.name], sources)
		cs.ignoredEnv = ignoredEnvFiles(cs, specs[key][cs.m.name], f)
		n, ok := composeNode(cs, f, sources, known)
		if !ok {
			continue
		}
		nodes = append(nodes, n)
		family, _ := n.Attributes["gateway"].(string)
		if family == "" {
			continue
		}
		var group []*composeService
		for _, other := range services {
			if other.group.files[0] == key {
				group = append(group, other)
			}
		}
		image, _ := n.Attributes["image"].(string)
		nodes = append(nodes, gatewayNode(cs, family, image, group, specs[key], projects[key], f, sources, known))
	}
	nodes = append(nodes, kubernetesNodes(k8s, sources, known)...)
	nodes = append(nodes, listenerNodes(sources)...)
	settings := folderEnvNodes(sources, services, f, known)
	nodes = append(nodes, settings...)
	needed := len(settings) > 0
	for _, n := range nodes {
		// The rules that ask for a caller's application folder: charts,
		// mounts and environments that are not fully read.
		blocked, _ := n.Attributes["blocked_by"].([]any)
		needed = needed || n.Kind == KindHelmChart || n.Kind == KindCompose && (n.Attributes["mounts"] != nil || n.Attributes["env_files_unread"] == true || len(blocked) > 0)
		for _, c := range attrMaps(n.Attributes, "containers") {
			needed = needed || len(attrStrings(c, "blocked_by")) > 0
		}
	}
	if n, ok := appFoldersNode(sources); ok && needed {
		nodes = append(nodes, n)
	}
	nodes = append(nodes, imageBuildNodes(sources)...)
	diags := k8s.diags
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Identity < nodes[j].Identity })
	return nodes, diags
}

// codeMounts are the repository folders with code that a service's container
// mounts, beside its own folder: their code runs in that container (row
// SI-D5, an address on localhost). worksIn is the mounted folder its
// working_dir is, "" when it names none.
func codeMounts(cs *composeService, spec *gwSpec, sources map[string][]byte) (mounts []string, worksIn string) {
	if spec == nil {
		return nil, ""
	}
	for _, mt := range spec.volumes {
		if !mt.bind {
			continue
		}
		dir, ok := deploy.ResolvePath(path.Dir(mt.file), mt.source)
		if !ok {
			continue
		}
		if work := cs.m.workingDir; work != "" && within(path.Clean(work), mt.target) {
			worksIn = path.Join(dir, strings.TrimPrefix(path.Clean(work), strings.TrimSuffix(mt.target, "/")))
		}
		if cs.folder != "" && within(dir, cs.folder) {
			continue
		}
		for p := range sources {
			if codeFile[path.Ext(p)] && within(p, dir) {
				mounts = appendUnique(mounts, dir)
				break
			}
		}
	}
	sort.Strings(mounts)
	return mounts, worksIn
}

// ignoredEnvFiles are the env files beside the service's code that its
// build context's .dockerignore leaves out, unless a bind mount brings them
// back.
func ignoredEnvFiles(cs *composeService, spec *gwSpec, f *files) []string {
	if cs.folder == "" || cs.context == "" {
		return nil
	}
	var rules []byte
	for _, p := range []string{cs.dockerfile + ".dockerignore", path.Join(cs.context, ".dockerignore")} {
		if src, ok := f.sources[p]; ok {
			rules = src
			break
		}
	}
	if rules == nil {
		return nil
	}
	list := map[string]bool{}
	for p := range f.sources {
		if codeEnvFile(path.Base(p)) && within(p, cs.folder) {
			list[p] = true
		}
	}
	for _, name := range localEnvNames {
		list[path.Join(cs.folder, name)] = true
	}
	var out []string
	for p := range list {
		rel := p
		if cs.context != "." {
			rel = strings.TrimPrefix(p, cs.context+"/")
		}
		mounted := spec != nil && slices.ContainsFunc(spec.volumes, func(mt gwMount) bool {
			dir, ok := deploy.ResolvePath(path.Dir(mt.file), mt.source)
			return mt.bind && ok && within(p, dir)
		})
		if !mounted && dockerIgnored(string(rules), rel) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// dockerIgnored reports a path of a build context that a .dockerignore
// leaves out: the last pattern that matches it or a folder above it decides,
// `!` brings it back.
func dockerIgnored(rules, p string) bool {
	ignored := false
	for _, line := range strings.Split(rules, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		pattern, back := strings.CutPrefix(line, "!")
		pattern = strings.Trim(path.Clean(strings.TrimSpace(pattern)), "/")
		for at := p; at != "."; at = path.Dir(at) {
			if globPath(strings.Split(pattern, "/"), strings.Split(at, "/")) {
				ignored = !back
				break
			}
		}
	}
	return ignored
}

// globPath matches path segments; ** stands for any number of them.
func globPath(pattern, segments []string) bool {
	if len(pattern) == 0 {
		return len(segments) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(segments); i++ {
			if globPath(pattern[1:], segments[i:]) {
				return true
			}
		}
		return false
	}
	if len(segments) == 0 {
		return false
	}
	ok, _ := path.Match(pattern[0], segments[0])
	return ok && globPath(pattern[1:], segments[1:])
}

var codeFile = map[string]bool{".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".ts": true, ".mts": true, ".cts": true, ".tsx": true, ".py": true, ".go": true, ".rs": true}

func projectName(dir string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(dir) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			b.WriteRune(c)
		}
	}
	return b.String()
}
