package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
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
const cacheFormat = "identity-cache-2"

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
		base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk")
}

func cacheKey(in Input) string {
	h := sha256.New()
	h.Write([]byte(cacheFormat + "\x00" + in.Version + "\x00"))
	var list []string
	for p := range in.Sources {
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
	var nodes []contract.Node
	specs := map[string]map[string]*gwSpec{}
	projects := map[string]string{}
	for _, cs := range services {
		n, ok := composeNode(cs, f, sources, known)
		if !ok {
			continue
		}
		nodes = append(nodes, n)
		family, _ := n.Attributes["gateway"].(string)
		if family == "" {
			continue
		}
		// A gateway's routing (rows SI-G1 to SI-G4): read once per group.
		key := cs.group.files[0]
		if _, ok := specs[key]; !ok {
			specs[key], projects[key] = gatewaySpecs(cs.group, sources)
			if projects[key] == "" && cs.group.dir != "." && cs.group.dir != "" {
				// Compose's default project name: the folder's name,
				// lower-cased, other characters than [a-z0-9_-] dropped.
				projects[key] = projectName(path.Base(cs.group.dir))
			}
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
	nodes = append(nodes, imageBuildNodes(sources)...)
	diags := k8s.diags
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Identity < nodes[j].Identity })
	return nodes, diags
}

func projectName(dir string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(dir) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			b.WriteRune(c)
		}
	}
	return b.String()
}
