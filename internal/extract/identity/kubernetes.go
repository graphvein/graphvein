package identity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/secretclass"
	"go.yaml.in/yaml/v3"
)

// Node kinds of the Kubernetes plain manifests (rows KS-1 to KS-15) and
// of Helm charts (KS-16).
const (
	KindKubernetesService  = "kubernetes_service"
	KindKubernetesWorkload = "kubernetes_workload"
	KindHelmChart          = "helm_chart"
)

// ManifestUnreadCode is the diagnostic of a file that looks like a
// Kubernetes manifest (`apiVersion:` and `kind:`) and whose YAML the
// reader refuses.
const ManifestUnreadCode = "kubernetes_manifest_unread"

// workloadKinds are the workload kinds whose pod template the reader
// reads, and the path to it.
var workloadKinds = map[string][]string{
	"Deployment":  {"spec", "template"},
	"StatefulSet": {"spec", "template"},
	"DaemonSet":   {"spec", "template"},
	"ReplicaSet":  {"spec", "template"},
	"Job":         {"spec", "template"},
	"CronJob":     {"spec", "jobTemplate", "spec", "template"},
	"Pod":         nil,
}

// k8sDoc is one manifest object.
type k8sDoc struct {
	file      string
	line      int
	kind      string
	name      string
	namespace string
	node      *yaml.Node
	// dup marks an object its file defines more than once.
	dup bool
}

// configMap is one ConfigMap's literal data with each key's line.
type configMap struct {
	doc   k8sDoc
	data  map[string]string
	lines map[string]int
}

// manifestFile reports a YAML file that may hold manifests: not a compose
// file and not under a Helm chart's templates folder.
func manifestFile(p string, charts map[string]bool, compose map[string]bool) bool {
	ext := path.Ext(p)
	if (ext != ".yaml" && ext != ".yml") || compose[p] {
		return false
	}
	for dir := path.Dir(p); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if path.Base(dir) == "templates" && charts[path.Dir(dir)] {
			return false
		}
	}
	return true
}

var looksLikeManifest = regexp.MustCompile(`(?m)^apiVersion:\s*\S+[\s\S]*^kind:\s*\S+|^kind:\s*\S+[\s\S]*^apiVersion:\s*\S+`)

// readManifests decodes every YAML document of a file and keeps the
// objects with `apiVersion`, `kind` and `metadata.name`. A file whose
// YAML is refused states nothing; it gets a diagnostic only when it looks
// like a manifest.
func readManifests(file string, source []byte) ([]k8sDoc, error) {
	dec := yaml.NewDecoder(bytes.NewReader(source))
	var out []k8sDoc
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("YAML refused: %w", secretclass.ParseError(err))
		}
		root := resolve(&doc)
		if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
			root = resolve(root.Content[0])
		}
		if root == nil || root.Kind != yaml.MappingNode {
			continue
		}
		api, kind := str(get(root, "apiVersion")), str(get(root, "kind"))
		if api == "" || kind == "" {
			continue
		}
		meta := get(root, "metadata")
		name := str(get(meta, "name"))
		if name == "" {
			continue
		}
		out = append(out, k8sDoc{file: file, line: root.Line, kind: kind, name: name, namespace: str(get(meta, "namespace")), node: root})
	}
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// get returns a mapping's value for key, or nil.
func get(n *yaml.Node, key string) *yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := resolve(n.Content[i]); k.Kind == yaml.ScalarNode && k.Value == key {
			return resolve(n.Content[i+1])
		}
	}
	return nil
}

func path2(n *yaml.Node, keys ...string) *yaml.Node {
	for _, k := range keys {
		n = get(n, k)
	}
	return n
}

// str returns a scalar's text, "" for anything else.
func str(n *yaml.Node) string {
	n = resolve(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return ""
	}
	return n.Value
}

func items(n *yaml.Node) []*yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]*yaml.Node, 0, len(n.Content))
	for _, c := range n.Content {
		out = append(out, resolve(c))
	}
	return out
}

// stringMap reads a mapping of scalars (labels, selectors, ConfigMap
// data) with each key's line.
func stringMap(n *yaml.Node) (map[string]string, map[string]int) {
	n = resolve(n)
	out, lines := map[string]string{}, map[string]int{}
	if n == nil || n.Kind != yaml.MappingNode {
		return out, lines
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := resolve(n.Content[i]), resolve(n.Content[i+1])
		if k.Kind != yaml.ScalarNode || v == nil || v.Kind != yaml.ScalarNode {
			continue
		}
		out[k.Value], lines[k.Value] = v.Value, k.Line
	}
	return out, lines
}

func anyMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// k8sRead is the plain manifests and charts of the repository.
type k8sRead struct {
	docs   []k8sDoc
	charts []string
	diags  []contract.Diagnostic
}

// readKubernetes decodes the manifests of every YAML file that is not a
// compose file or a chart template, and finds the Helm charts.
func readKubernetes(sources map[string][]byte, compose map[string]bool) k8sRead {
	var out k8sRead
	charts := map[string]bool{}
	for p := range sources {
		if path.Base(p) == "Chart.yaml" {
			charts[path.Dir(p)] = true
			out.charts = append(out.charts, path.Dir(p))
		}
	}
	sort.Strings(out.charts)
	var files []string
	for p := range sources {
		if manifestFile(p, charts, compose) {
			files = append(files, p)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		found, err := readManifests(f, sources[f])
		if err != nil {
			if looksLikeManifest.Match(sources[f]) {
				tag("KS-U/refused")
				out.diags = append(out.diags, contract.Diagnostic{Type: "diagnostic", File: f, Severity: "info", Code: ManifestUnreadCode,
					Message: fmt.Sprintf("%s: %v; no Kubernetes facts from this file", f, err)})
			}
			continue
		}
		out.docs = append(out.docs, found...)
	}
	return out
}

// kubernetesNodes states the Services, workloads (their containers'
// environment resolved against the repository's ConfigMaps, rows KS-7 to
// KS-13) and Helm charts.
func kubernetesNodes(r k8sRead, sources map[string][]byte, known map[string]bool) []contract.Node {
	docs := r.docs
	maps := map[string][]configMap{}
	for _, d := range docs {
		if d.kind != "ConfigMap" {
			continue
		}
		data, lines := stringMap(get(d.node, "data"))
		key := d.namespace + "/" + d.name
		maps[key] = append(maps[key], configMap{doc: d, data: data, lines: lines})
	}
	var nodes []contract.Node
	seen := map[string]bool{}
	for i := range docs {
		key := docs[i].file + "\x00" + docs[i].kind + "\x00" + docs[i].namespace + "\x00" + docs[i].name
		if seen[key] {
			docs[i].dup = true
		}
		seen[key] = true
	}
	for _, d := range docs {
		var n contract.Node
		var ok bool
		switch {
		case d.kind == "Service":
			n, ok = serviceNode(d)
		case d.kind == "Secret":
			tag("KS-12/object")
			continue
		case d.kind == "Kustomization":
			tag("KS-17")
			continue
		case d.kind == "Ingress":
			n, ok = ingressNode(d)
		default:
			if _, workload := workloadKinds[d.kind]; workload {
				n, ok = workloadNode(d, maps, known)
			} else if d.kind != "ConfigMap" {
				tag("KS-U")
			}
		}
		if !ok {
			continue
		}
		nodes = append(nodes, n)
	}
	for _, dir := range r.charts {
		nodes = append(nodes, chartNode(dir, sources))
	}
	return nodes
}

// k8sQualified is a manifest object's qualified name: kind, namespace
// ("-" when none is written) and name, and the document's line when the
// file defines the same object twice.
func k8sQualified(d k8sDoc) string {
	ns := d.namespace
	if ns == "" {
		ns = "-"
	}
	q := d.kind + "/" + ns + "/" + d.name
	if d.dup {
		q += fmt.Sprintf("@%d", d.line)
	}
	return q
}

func docSpan(d k8sDoc) *contract.Span {
	end := d.line
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		if n.Line > end {
			end = n.Line
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(d.node)
	return &contract.Span{StartLine: d.line, EndLine: end}
}

func finishNode(kind string, d k8sDoc, attrs map[string]any) (contract.Node, bool) {
	q := k8sQualified(d)
	id, err := contract.Identity(kind, d.file, q)
	if err != nil {
		return contract.Node{}, false
	}
	data, _ := json.Marshal(attrs)
	return contract.Node{Type: "node", Identity: id, Kind: kind, Level: 3, Name: d.name, QualifiedName: q, File: d.file,
		Span: docSpan(d), ContentHash: contract.ContentHash(data), Attributes: attrs}, true
}

// serviceNode is rows KS-1, KS-2, KS-4 and KS-5's facts of one Service.
func serviceNode(d k8sDoc) (contract.Node, bool) {
	tag("KS-1")
	spec := get(d.node, "spec")
	selector, _ := stringMap(get(spec, "selector"))
	var ports []any
	for _, p := range items(get(spec, "ports")) {
		entry := map[string]any{"port": str(get(p, "port")), "target_port": str(get(p, "targetPort")), "name": str(get(p, "name")), "protocol": str(get(p, "protocol"))}
		if entry["target_port"] == "" {
			entry["target_port"] = entry["port"]
		}
		ports = append(ports, entry)
	}
	if ports == nil {
		ports = []any{}
	}
	attrs := map[string]any{"name": d.name, "namespace": nullable(d.namespace), "selector": anyMap(selector), "selector_given": get(spec, "selector") != nil,
		"ports": ports, "type": nullable(str(get(spec, "type"))), "headless": str(get(spec, "clusterIP")) == "None"}
	return finishNode(KindKubernetesService, d, attrs)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var refPattern = regexp.MustCompile(`\$\$|\$\(([A-Za-z_][A-Za-z0-9_.-]*)\)`)

// workloadNode reads one workload's pod template: labels and, per
// container, the image and the environment by Kubernetes's precedence
// (KS-11: `env` over `envFrom`, the last `envFrom` source over earlier
// ones), ConfigMap values resolved when every definition of the map in
// the repository agrees (KS-9, KS-10), Secrets never opened (KS-12).
func workloadNode(d k8sDoc, maps map[string][]configMap, known map[string]bool) (contract.Node, bool) {
	tmpl := d.node
	if p := workloadKinds[d.kind]; p != nil {
		tmpl = path2(d.node, p...)
	}
	labelNode := path2(tmpl, "metadata", "labels")
	if d.kind == "Pod" {
		labelNode = path2(d.node, "metadata", "labels")
	}
	labels, _ := stringMap(labelNode)
	podSpec := get(tmpl, "spec")
	var containers []any
	for _, c := range items(get(podSpec, "containers")) {
		containers = append(containers, containerAttrs(d, c, maps, known))
	}
	if containers == nil {
		containers = []any{}
	}
	attrs := map[string]any{"workload_kind": d.kind, "name": d.name, "namespace": nullable(d.namespace), "pod_labels": anyMap(labels), "containers": containers}
	return finishNode(KindKubernetesWorkload, d, attrs)
}

func containerAttrs(d k8sDoc, c *yaml.Node, maps map[string][]configMap, known map[string]bool) map[string]any {
	image := str(get(c, "image"))
	out := map[string]any{"name": str(get(c, "name")), "image": nullable(image), "image_name": nil, "image_tag": nil}
	if name, imageTag, ok := deploy.ImageName(image); ok {
		out["image_name"] = name
		if imageTag != "" {
			out["image_tag"] = imageTag
		}
	}
	type kenv struct {
		attrs map[string]any
		text  string
		ok    bool
	}
	final := map[string]kenv{}
	var blocked []any
	for _, src := range items(get(c, "envFrom")) {
		prefix := str(get(src, "prefix"))
		if ref := get(src, "secretRef"); ref != nil {
			tag("KS-12/env_from")
			blocked = append(blocked, "secret:"+str(get(ref, "name")))
			continue
		}
		ref := get(src, "configMapRef")
		if ref == nil {
			continue
		}
		tag("KS-10")
		cm, state := lookupConfigMap(maps, d.namespace, str(get(ref, "name")))
		if state != "" {
			if !(state == "absent" && str(get(ref, "optional")) == "true") {
				blocked = append(blocked, "config_map:"+str(get(ref, "name"))+":"+state)
			}
			continue
		}
		keys := make([]string, 0, len(cm.data))
		for k := range cm.data {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !envName.MatchString(prefix + k) {
				continue
			}
			name := prefix + k
			a := map[string]any{"name": name, "source": "env_from", "config_map": cm.doc.name, "file": cm.doc.file, "line": cm.lines[k]}
			final[name] = kenv{attrs: a, text: cm.data[k], ok: true}
		}
	}
	defined := map[string]string{}
	for _, e := range items(get(c, "env")) {
		name := str(get(e, "name"))
		if name == "" {
			continue
		}
		if _, fromEnvFrom := final[name]; fromEnvFrom {
			tag("KS-11")
		}
		a := map[string]any{"name": name, "file": d.file, "line": e.Line, "config_map": nil}
		vf := get(e, "valueFrom")
		switch {
		case vf == nil:
			tag("KS-7")
			text := str(get(e, "value"))
			if refPattern.MatchString(text) {
				tag("KS-8")
				text = refPattern.ReplaceAllStringFunc(text, func(m string) string {
					if m == "$$" {
						return "$"
					}
					ref := m[2 : len(m)-1]
					if v, ok := defined[ref]; ok {
						return v
					}
					return m
				})
			}
			a["source"] = "value"
			final[name] = kenv{attrs: a, text: text, ok: true}
			defined[name] = text
		case get(vf, "configMapKeyRef") != nil:
			tag("KS-9")
			ref := get(vf, "configMapKeyRef")
			a["source"], a["config_map"] = "config_map", str(get(ref, "name"))
			cm, state := lookupConfigMap(maps, d.namespace, str(get(ref, "name")))
			key := str(get(ref, "key"))
			if state == "" {
				if v, ok := cm.data[key]; ok {
					a["file"], a["line"] = cm.doc.file, cm.lines[key]
					final[name] = kenv{attrs: a, text: v, ok: true}
					defined[name] = v
					continue
				}
				state = "key_absent"
			}
			a["unread"] = state
			if state == "key_absent" && str(get(ref, "optional")) == "true" {
				delete(final, name)
				continue
			}
			final[name] = kenv{attrs: a}
		case get(vf, "secretKeyRef") != nil:
			tag("KS-12")
			a["source"], a["unread"] = "secret", "secret"
			final[name] = kenv{attrs: a}
		default:
			tag("KS-13")
			a["source"], a["unread"] = "runtime", "runtime"
			final[name] = kenv{attrs: a}
		}
	}
	names := make([]string, 0, len(final))
	for k := range final {
		names = append(names, k)
	}
	sort.Strings(names)
	env := []any{}
	for _, k := range names {
		e := final[k]
		a := e.attrs
		a["value"], a["withheld"] = nil, nil
		if _, has := a["unread"]; !has {
			a["unread"] = nil
		}
		if e.ok {
			var v map[string]any
			var w any
			if shown, rule, withheld := outbound.Redact(k, e.text); withheld {
				v, w = map[string]any{"kind": outbound.ShapeOther}, rule
			} else {
				v, w = shapeValue(k, shown, known)
			}
			a["value"], a["withheld"] = v, w
		}
		env = append(env, a)
	}
	out["env"] = env
	if blocked == nil {
		blocked = []any{}
	}
	out["blocked_by"] = blocked
	return out
}

var envName = regexp.MustCompile(`^[-._a-zA-Z][-._a-zA-Z0-9]*$`)

// lookupConfigMap finds the ConfigMap a reference names in the workload's
// namespace; state is "absent" when the repository defines none and
// "ambiguous" when its definitions disagree.
func lookupConfigMap(maps map[string][]configMap, namespace, name string) (configMap, string) {
	defs := maps[namespace+"/"+name]
	if len(defs) == 0 {
		return configMap{}, "absent"
	}
	first := defs[0]
	for _, other := range defs[1:] {
		if len(other.data) != len(first.data) {
			return configMap{}, "ambiguous"
		}
		for k, v := range first.data {
			if other.data[k] != v {
				return configMap{}, "ambiguous"
			}
		}
	}
	return first, ""
}

var helmEnvName = regexp.MustCompile(`(?m)^\s*-\s*name:\s*["']?([A-Z_][A-Z0-9_]*)["']?\s*$`)

// helmKey is a key written as an environment variable is: in a values file, a
// ConfigMap or an env mapping.
var helmKey = regexp.MustCompile(`(?m)^\s*(?:-\s*)?["']?([A-Z_][A-Z0-9_]*)["']?:`)

// chartNode records a Helm chart (row KS-16): its templates are not
// rendered; the names its templates give container variables, and the keys
// of its templates and values files written like one,
// tell an unplaced call that its value would come from the chart
// (`helm_not_evaluable`).
func chartNode(dir string, sources map[string][]byte) contract.Node {
	tag("KS-16")
	chart := path.Join(dir, "Chart.yaml")
	names := map[string]bool{}
	templates := 0
	prefix := path.Join(dir, "templates") + "/"
	if dir == "." {
		prefix = "templates/"
	}
	for p, src := range sources {
		if values := path.Base(p); path.Dir(p) == dir && strings.HasPrefix(values, "values") && (path.Ext(p) == ".yaml" || path.Ext(p) == ".yml") {
			for _, m := range helmKey.FindAllSubmatch(src, -1) {
				names[string(m[1])] = true
			}
		}
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		for _, m := range helmKey.FindAllSubmatch(src, -1) {
			names[string(m[1])] = true
		}
		templates++
		for _, m := range helmEnvName.FindAllSubmatch(src, -1) {
			names[string(m[1])] = true
		}
	}
	var list []string
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	attrs := map[string]any{"chart_dir": dir, "templates": templates, "env_names": anyStrings(list)}
	id, _ := contract.Identity(KindHelmChart, chart, dir)
	data, _ := json.Marshal(attrs)
	lines := strings.Count(string(sources[chart]), "\n") + 1
	return contract.Node{Type: "node", Identity: id, Kind: KindHelmChart, Level: 3, Name: dir, QualifiedName: dir, File: chart,
		Span: &contract.Span{StartLine: 1, EndLine: lines}, ContentHash: contract.ContentHash(data), Attributes: attrs}
}

// KindIngress is the node kind of one Kubernetes Ingress
// (networking.k8s.io/v1) of the plain manifests: its host rules and paths
// (row SI-G5), or the form that stops it from being read.
const KindIngress = "kubernetes_ingress"

// ingressAnnotationUnread reports a controller annotation that can rewrite,
// redirect or split a request (no controller is audited).
func ingressAnnotationUnread(key string) bool {
	k := strings.ToLower(key)
	for _, w := range []string{"rewrite", "regex", "snippet", "redirect", "app-root", "middlewares", "actions.", "conditions.", "canary", "configuration"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

func ingressNode(d k8sDoc) (contract.Node, bool) {
	tag("KS-18")
	api := str(get(d.node, "apiVersion"))
	spec := get(d.node, "spec")
	unread := ""
	if api != "networking.k8s.io/v1" {
		unread = "Ingress " + api + " (only networking.k8s.io/v1 is read)"
	}
	annotations, _ := stringMap(get(get(d.node, "metadata"), "annotations"))
	var keys []string
	for k := range annotations {
		if ingressAnnotationUnread(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) > 0 && unread == "" {
		unread = "controller annotation " + strings.Join(keys, ", ") + " (no Ingress controller is audited)"
	}
	var rules []any
	for _, r := range items(get(spec, "rules")) {
		var paths []any
		for _, p := range items(get(get(r, "http"), "paths")) {
			svc := get(get(p, "backend"), "service")
			entry := map[string]any{"path": str(get(p, "path")), "type": str(get(p, "pathType")), "service": str(get(svc, "name")),
				"port": str(get(get(svc, "port"), "number")), "config": fmt.Sprintf("%s:%d", d.file, p.Line)}
			switch {
			case svc == nil:
				entry["unread"] = "a resource backend"
			case entry["port"] == "":
				entry["unread"] = "a named service port"
			}
			if entry["path"] == "" {
				entry["path"] = "/"
			}
			paths = append(paths, entry)
		}
		if paths == nil {
			paths = []any{}
		}
		rules = append(rules, map[string]any{"host": str(get(r, "host")), "paths": paths})
	}
	if rules == nil {
		rules = []any{}
		if get(spec, "defaultBackend") != nil && unread == "" {
			unread = "an Ingress with only a defaultBackend"
		}
	}
	attrs := map[string]any{"name": d.name, "namespace": nullable(d.namespace), "class": nullable(str(get(spec, "ingressClassName"))),
		"rules": rules, "default_backend": get(spec, "defaultBackend") != nil, "unread": nullable(unread)}
	return finishNode(KindIngress, d, attrs)
}
