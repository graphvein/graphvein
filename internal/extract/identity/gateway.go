package identity

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/gateway"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// KindGateway is the node kind of one gateway service's read routing
// (rows SI-G1 to SI-G4): the route table the gateway reader built from
// the configuration the container loads, or the form that stops it.
const KindGateway = "gateway_routes"

// unreadValue stands for a template variable whose value is not read or
// not kept by the secret classifier: a route or cluster that uses it is
// not read (NG-16, EV-16).
const unreadValue = gateway.UnreadValue

// gwSpec is what the gateway readers need of a Compose service beyond
// the identity facts: mounts, labels, command and entrypoint.
type gwSpec struct {
	name, file      string
	line            int
	volumes         []gwMount
	labels          map[string]string
	deployLabels    map[string]string
	command         []string
	commandGiven    bool
	entrypointGiven bool
	// targetGiven is a build target: another stage than the last.
	targetGiven bool
	// overlays are the targets of configs, secrets and tmpfs mounts:
	// paths whose files no reader knows. volumesFrom is set when the
	// service takes another container's mounts.
	overlays    []string
	volumesFrom bool
	// ports are the container sides of the `ports` entries, as written.
	ports []string
}

// overlay names the first configs, secrets or tmpfs mount at, under or
// above a container path, "" when there is none.
func (s *gwSpec) overlay(p string) string {
	if s.volumesFrom {
		return "volumes_from"
	}
	for _, o := range s.overlays {
		if within(o, p) || within(p, o) {
			return "the mount at " + o
		}
	}
	return ""
}

type gwMount struct {
	source, target string
	bind           bool
	file           string
}

// gatewaySpecs reads the services of a group's compose files, later files
// overriding earlier ones as Compose merges them (labels by key, mounts
// by target, command and entrypoint replaced).
func gatewaySpecs(g composeGroup, sources map[string][]byte) (map[string]*gwSpec, string) {
	out := map[string]*gwSpec{}
	project := ""
	for _, file := range g.files {
		var doc yaml.Node
		if yaml.NewDecoder(bytes.NewReader(sources[file])).Decode(&doc) != nil {
			continue
		}
		root := &doc
		if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
			root = root.Content[0]
		}
		top := ymapOf(root)
		if n, ok := yscalar(top["name"]); ok {
			project = n
		}
		svcs := top["services"]
		if svcs == nil || svcs.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(svcs.Content); i += 2 {
			name := svcs.Content[i].Value
			s := out[name]
			if s == nil {
				s = &gwSpec{name: name, file: file, line: svcs.Content[i].Line, labels: map[string]string{}, deployLabels: map[string]string{}}
				out[name] = s
			}
			m := ymapOf(svcs.Content[i+1])
			for k, v := range labelMap(m["labels"]) {
				s.labels[k] = v
			}
			for k, v := range labelMap(ymapOf(m["deploy"])["labels"]) {
				s.deployLabels[k] = v
			}
			if c, ok := commandOf(m["command"]); ok {
				s.command, s.commandGiven = c, true
			}
			if m["entrypoint"] != nil {
				s.entrypointGiven = true
			}
			if b := ymapOf(m["build"]); b["target"] != nil || b["dockerfile_inline"] != nil {
				s.targetGiven = true
			}
			s.overlays = append(s.overlays, overlaysOf(m)...)
			s.volumesFrom = s.volumesFrom || len(ysequence(m["volumes_from"])) > 0
			for _, p := range ysequence(m["ports"]) {
				s.ports = append(s.ports, containerPort(p))
			}
			for _, v := range ysequence(m["volumes"]) {
				mt, ok := mountOf(v, file)
				if !ok {
					continue
				}
				kept := s.volumes[:0]
				for _, old := range s.volumes {
					if old.target != mt.target {
						kept = append(kept, old)
					}
				}
				s.volumes = append(kept, mt)
			}
		}
	}
	return out, project
}

// overlaysOf are the container paths of a service's configs, secrets and
// tmpfs mounts, with Compose's default targets.
func overlaysOf(m map[string]*yaml.Node) []string {
	var out []string
	for key, folder := range map[string]string{"configs": "/", "secrets": "/run/secrets"} {
		for _, n := range ysequence(m[key]) {
			target, ok := yscalar(n)
			if !ok {
				long := ymapOf(n)
				if target, ok = yscalar(long["target"]); !ok {
					target, _ = yscalar(long["source"])
				}
			}
			if !strings.HasPrefix(target, "/") {
				target = path.Join(folder, target)
			}
			out = append(out, path.Clean(target))
		}
	}
	tmpfs := ysequence(m["tmpfs"])
	if m["tmpfs"] != nil && m["tmpfs"].Kind == yaml.ScalarNode {
		tmpfs = []*yaml.Node{m["tmpfs"]}
	}
	for _, n := range tmpfs {
		target, _, _ := strings.Cut(n.Value, ":")
		out = append(out, path.Clean(target))
	}
	for _, n := range ysequence(m["volumes"]) {
		long := ymapOf(n)
		if kind, _ := yscalar(long["type"]); kind == "tmpfs" {
			target, _ := yscalar(long["target"])
			out = append(out, path.Clean(target))
		}
	}
	sort.Strings(out)
	return out
}

// containerPort is the container side of a `ports` entry as written: the
// long form's target, or the text after the last colon outside `${}`.
func containerPort(n *yaml.Node) string {
	text, ok := yscalar(n)
	if !ok {
		target, _ := yscalar(ymapOf(n)["target"])
		return target
	}
	depth, start := 0, 0
	for i := range text {
		switch {
		case text[i] == '{':
			depth++
		case text[i] == '}':
			depth--
		case text[i] == ':' && depth == 0:
			start = i + 1
		}
	}
	return text[start:]
}

// publishes reports whether an entry of `ports` publishes a container
// port; unread names an entry whose value the repository does not give.
func (s *gwSpec) publishes(port string, pe projectEnv) (published bool, unread string) {
	want, err := strconv.Atoi(port)
	if err != nil {
		return false, ""
	}
	for _, p := range s.ports {
		text := p
		if deploy.Interpolated(p) {
			v := interpolate(p, pe.lookup)
			if len(v.shell) > 0 || v.failed || len(v.local) > 0 {
				unread = p
				continue
			}
			text = v.text[strings.LastIndex(v.text, ":")+1:]
		}
		text, protocol, given := strings.Cut(text, "/")
		if given && protocol != "tcp" {
			continue
		}
		low, high, ranged := strings.Cut(text, "-")
		if !ranged {
			high = low
		}
		from, err1 := strconv.Atoi(low)
		to, err2 := strconv.Atoi(high)
		if err1 != nil || err2 != nil {
			unread = p
			continue
		}
		if from <= want && want <= to {
			return true, ""
		}
	}
	return false, unread
}

func ymapOf(n *yaml.Node) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	if n == nil || n.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		out[n.Content[i].Value] = n.Content[i+1]
	}
	return out
}

func ysequence(n *yaml.Node) []*yaml.Node {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

func yscalar(n *yaml.Node) (string, bool) {
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Value, true
}

func labelMap(n *yaml.Node) map[string]string {
	out := map[string]string{}
	if n == nil {
		return out
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = n.Content[i+1].Value
		}
	case yaml.SequenceNode:
		for _, c := range n.Content {
			if k, v, ok := strings.Cut(c.Value, "="); ok {
				out[k] = v
			}
		}
	}
	return out
}

func commandOf(n *yaml.Node) ([]string, bool) {
	if n == nil {
		return nil, false
	}
	switch n.Kind {
	case yaml.ScalarNode:
		return splitWords(n.Value), true
	case yaml.SequenceNode:
		var out []string
		for _, c := range n.Content {
			out = append(out, c.Value)
		}
		return out, true
	}
	return nil, false
}

// splitWords splits a shell-form command on blanks, keeping quoted words.
func splitWords(s string) []string {
	var out []string
	var b strings.Builder
	quote := byte(0)
	inWord := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				b.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote, inWord = c, true
		case c == ' ' || c == '\t' || c == '\n':
			if inWord {
				out = append(out, b.String())
				b.Reset()
				inWord = false
			}
		default:
			b.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		out = append(out, b.String())
	}
	return out
}

func mountOf(n *yaml.Node, file string) (gwMount, bool) {
	switch n.Kind {
	case yaml.ScalarNode:
		parts := strings.Split(n.Value, ":")
		if len(parts) < 2 {
			return gwMount{}, false
		}
		src, target := parts[0], parts[1]
		bind := strings.HasPrefix(src, ".") || strings.HasPrefix(src, "/") || strings.HasPrefix(src, "~") || strings.HasPrefix(src, "$")
		return gwMount{source: src, target: path.Clean(target), bind: bind, file: file}, true
	case yaml.MappingNode:
		m := ymapOf(n)
		typ, _ := yscalar(m["type"])
		src, _ := yscalar(m["source"])
		target, ok := yscalar(m["target"])
		if !ok {
			return gwMount{}, false
		}
		return gwMount{source: src, target: path.Clean(target), bind: typ == "bind", file: file}, true
	}
	return gwMount{}, false
}

// dockerStage is the final stage of a Dockerfile as a gateway reader needs
// it: the files it copies from the build context and its entrypoint and
// command.
type dockerStage struct {
	copies        []dockerCopy
	entrypoint    []string
	cmd           []string
	entrypointSet bool
	cmdSet        bool
	file          string
	workdir       string
}

type dockerCopy struct {
	src  []string
	dest string
}

// stageNames reads the words after FROM: the image or stage a stage is
// built from and the stage's own name, "" without one.
func stageNames(rest string) (base, name string) {
	words := strings.Fields(rest)
	for len(words) > 0 && strings.HasPrefix(words[0], "--") {
		words = words[1:]
	}
	if len(words) > 0 {
		base = strings.ToLower(words[0])
	}
	if len(words) == 3 {
		name = strings.ToLower(words[2])
	}
	return base, name
}

var jsonArray = regexp.MustCompile(`^\s*\[`)

// dockerLines are a Dockerfile's instructions, continuation lines joined
// and comments dropped.
func dockerLines(src []byte) []string {
	var lines []string
	cur := ""
	for _, l := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#") && cur == "" {
			continue
		}
		if strings.HasSuffix(t, "\\") {
			cur += strings.TrimSuffix(t, "\\") + " "
			continue
		}
		cur += t
		if strings.TrimSpace(cur) != "" {
			lines = append(lines, cur)
		}
		cur = ""
	}
	return lines
}

// dockerWords are the words of a command in exec or shell form.
func dockerWords(rest string) []string {
	if jsonArray.MatchString(rest) {
		var arr []string
		if json.Unmarshal([]byte(rest), &arr) == nil {
			return arr
		}
	}
	return []string{"/bin/sh", "-c", rest}
}

func readDockerStage(file string, src []byte) dockerStage {
	st := dockerStage{file: file, workdir: "/"}
	workdir := "/"
	words := dockerWords
	// A stage built from an earlier one starts with its files and commands.
	stages, name := map[string]dockerStage{}, ""
	for _, l := range dockerLines(src) {
		instr, rest, _ := strings.Cut(l, " ")
		rest = strings.TrimSpace(rest)
		switch strings.ToUpper(instr) {
		case "FROM":
			stages[name] = st
			var base string
			base, name = stageNames(rest)
			var earlier bool
			if st, earlier = stages[base]; !earlier || base == "" {
				st = dockerStage{file: file, workdir: "/"}
			}
			st.copies = append([]dockerCopy{}, st.copies...)
			workdir = st.workdir
		case "WORKDIR":
			if strings.HasPrefix(rest, "/") {
				workdir = path.Clean(rest)
			} else {
				workdir = path.Join(workdir, rest)
			}
			st.workdir = workdir
		case "COPY", "ADD":
			ws := words(rest)
			if len(ws) >= 3 && ws[0] == "/bin/sh" && ws[1] == "-c" {
				ws = splitWords(rest)
			}
			var args []string
			from := false
			for _, w := range ws {
				if strings.HasPrefix(w, "--") {
					if strings.HasPrefix(w, "--from") {
						from = true
					}
					continue
				}
				args = append(args, w)
			}
			if from || len(args) < 2 {
				continue
			}
			dest := args[len(args)-1]
			if !strings.HasPrefix(dest, "/") {
				dest = path.Join(workdir, dest) + map[bool]string{true: "/", false: ""}[strings.HasSuffix(dest, "/")]
			}
			st.copies = append(st.copies, dockerCopy{src: args[:len(args)-1], dest: dest})
		case "ENTRYPOINT":
			st.entrypoint, st.entrypointSet = words(rest), true
			st.cmd, st.cmdSet = nil, false
		case "CMD":
			st.cmd, st.cmdSet = words(rest), true
		}
	}
	return st
}

// containerFiles maps the container paths of the files a gateway service
// loads to their repository files: the files its Dockerfile copies from
// the build context, then the bind mounts of its Compose files, which
// hide what the image holds under their target. unread names a mount or
// copy whose repository file is not there.
type containerFiles struct {
	files  map[string]string
	hidden []string
	unread string
}

func gatewayFiles(cs *composeService, spec *gwSpec, stage *dockerStage, sources map[string][]byte, pe projectEnv) containerFiles {
	cf := containerFiles{files: map[string]string{}}
	under := func(dir string) []string {
		var out []string
		prefix := strings.TrimSuffix(dir, "/") + "/"
		for p := range sources {
			if dir == "." || strings.HasPrefix(p, prefix) {
				out = append(out, p)
			}
		}
		sort.Strings(out)
		return out
	}
	if stage != nil && cs.context != "" {
		for _, c := range stage.copies {
			for _, s := range c.src {
				rp, ok := deploy.ResolvePath(cs.context, s)
				if !ok {
					continue
				}
				if _, isFile := sources[rp]; isFile {
					dest := c.dest
					if strings.HasSuffix(dest, "/") || len(c.src) > 1 {
						dest = path.Join(dest, path.Base(rp))
					}
					cf.files[path.Clean(dest)] = rp
					continue
				}
				for _, f := range under(rp) {
					rel := strings.TrimPrefix(f, strings.TrimSuffix(rp, "/")+"/")
					if rp == "." {
						rel = f
					}
					cf.files[path.Join(c.dest, rel)] = f
				}
			}
		}
	}
	for _, m := range spec.volumes {
		if !m.bind {
			continue
		}
		src := m.source
		if deploy.Interpolated(src) {
			v := interpolate(src, pe.lookup)
			if len(v.shell) > 0 || v.failed || len(v.local) > 0 {
				if gatewayPath(m.target) {
					cf.unread = "the mount " + m.source + " is set by the shell"
				}
				continue
			}
			src = v.text
		}
		rp, ok := deploy.ResolvePath(cs.group.dir, src)
		if !ok {
			// A mount outside the repository (the Docker socket, a
			// certificate folder) matters only where the gateway reads
			// its configuration; anywhere else an include or a provider
			// path the readers cannot resolve refuses on its own.
			if gatewayPath(m.target) {
				cf.unread = "the mount " + m.source + " is outside the repository"
			}
			continue
		}
		cf.hidden = append(cf.hidden, m.target)
		for k := range cf.files {
			if k == m.target || strings.HasPrefix(k, m.target+"/") {
				delete(cf.files, k)
			}
		}
		if _, isFile := sources[rp]; isFile {
			cf.files[m.target] = rp
			continue
		}
		fs := under(rp)
		if len(fs) == 0 {
			if gatewayPath(m.target) {
				cf.unread = "the mounted " + rp + " is not in the repository"
			}
			continue
		}
		for _, f := range fs {
			cf.files[path.Join(m.target, strings.TrimPrefix(f, rp+"/"))] = f
		}
	}
	return cf
}

// gatewayFolders are the folders the gateways read their configuration
// from.
var gatewayFolders = map[string]string{gateway.Nginx: "/etc/nginx", gateway.Envoy: "/etc/envoy", gateway.Traefik: "/etc/traefik"}

// gatewayPath reports the container paths a gateway reads its
// configuration from.
func gatewayPath(p string) bool {
	return strings.HasPrefix(p, "/etc/nginx") || strings.HasPrefix(p, "/etc/envoy") || strings.HasPrefix(p, "/etc/traefik")
}

// configPath reports a container file a gateway may read as
// configuration (not static content, scripts or keys).
func configPath(cp string) bool {
	if gatewayPath(cp) && !strings.HasPrefix(cp, "/etc/nginx/ssl") {
		ext := path.Ext(cp)
		return ext == ".conf" || ext == ".template" || ext == ".yaml" || ext == ".yml" || ext == ".toml" || ext == ""
	}
	ext := path.Ext(cp)
	return ext == ".yaml" || ext == ".yml" || strings.HasSuffix(cp, ".template")
}

// renderer substitutes a template's variables with the gateway service's
// environment as the container gets it.
type renderer struct {
	env   map[string]*envEntry
	image map[string]bool
	known map[string]bool
	vars  []templateVar
	seen  map[string]bool
}

type templateVar struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

var placeholder = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// shown is a value the classifier keeps and the node may store: a port
// number, or a host, host:port or URL whose single-label host names a
// service.
func (r *renderer) shown(name, v string) (string, bool) {
	if _, withheld := outbound.ClassifyValue(name, v); withheld {
		return "", false
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 && v == strconv.Itoa(n) {
		return v, true
	}
	sh := outbound.ValueShape(v)
	switch sh.Kind {
	case outbound.ShapeHost, outbound.ShapeHostPort, outbound.ShapeURL:
		if !strings.Contains(sh.Host, ".") && !knownHost(r.known, name, sh.Host) {
			return "", false
		}
		return v, true
	}
	return "", false
}

// render substitutes text; all substitutes every placeholder (envsubst
// without a list: an undefined variable becomes empty), otherwise only
// variables the environment defines (the nginx image's template step).
func (r *renderer) render(text string, all bool) (string, map[int][]string) {
	lines := strings.Split(text, "\n")
	vars := map[int][]string{}
	for i, l := range lines {
		lines[i] = placeholder.ReplaceAllStringFunc(l, func(m string) string {
			sub := placeholder.FindStringSubmatch(m)
			name := sub[1]
			if name == "" {
				name = sub[2]
			}
			e, defined := r.env[name]
			if !defined && !r.image[name] {
				if all {
					return ""
				}
				return m
			}
			vars[i+1] = append(vars[i+1], name)
			if !defined || e.layer == layerImage || !usable(e) || len(e.v.local) > 0 {
				return "$" + unreadValue + name
			}
			v, ok := r.shown(name, e.v.text)
			if !ok {
				return "$" + unreadValue + name
			}
			if !r.seen[name] {
				r.seen[name] = true
				src := e.file
				if e.v.dotenv != "" {
					src = e.v.dotenv
				}
				r.vars = append(r.vars, templateVar{Name: name, Value: v, Source: src})
			}
			return v
		})
	}
	return strings.Join(lines, "\n"), vars
}

// gatewayNode reads the routing of a gateway service and states it.
func gatewayNode(cs *composeService, family string, image string, groupServices []*composeService, specs map[string]*gwSpec, project string,
	f *files, sources map[string][]byte, known map[string]bool) contract.Node {
	spec := specs[cs.m.name]
	if spec == nil {
		spec = &gwSpec{name: cs.m.name, file: cs.m.file, labels: map[string]string{}, deployLabels: map[string]string{}}
	}
	// Compose interpolates the command before the container starts; an
	// argument the shell or a withheld value decides is not read.
	spec.command = interpolateArgs(spec.command, cs.pe)
	real := evalService(cs.m, cs.pe, f, false)
	imageEnv, _, _ := dockerfileEnv(cs.dockerfile, sources)
	r := &renderer{env: real.entries, image: map[string]bool{}, known: known, seen: map[string]bool{}}
	for _, e := range imageEnv {
		r.image[e.name] = true
	}
	var stage *dockerStage
	if cs.dockerfile != "" {
		if src, ok := sources[cs.dockerfile]; ok {
			s := readDockerStage(cs.dockerfile, src)
			stage = &s
		}
	}
	cf := gatewayFiles(cs, spec, stage, sources, cs.pe)
	for cp, p := range cf.files {
		if configPath(cp) {
			f.read[p] = "config"
		}
	}
	if dir := gatewayFolders[family]; dir != "" && cf.unread == "" {
		cf.unread = spec.overlay(dir)
	}
	var t *gateway.Table
	var tmpl, served map[string]any
	script := ""
	switch {
	case cf.unread != "":
		t = &gateway.Table{Family: family, Unread: cf.unread, UnreadRow: "SI-G4"}
		if family == gateway.Nginx {
			served = unreadPages(cs, spec, cf.unread, sources)
		}
	case family == gateway.Nginx:
		n := nginxTable(cs, spec, stage, cf, image, sources, r, real)
		t, tmpl, script = n.table, n.template, n.script
		served = servedFiles(cs, spec, cf, n, f, sources)
	case family == gateway.Envoy:
		t, tmpl = envoyTable(spec, stage, cf, sources, r)
	case family == gateway.Traefik:
		t = traefikTable(cs, spec, cf, groupServices, specs, project, sources)
	default:
		t = &gateway.Table{Family: family, Unread: family + " configuration (no audit reads it)", UnreadRow: "SI-G4"}
	}
	tag(map[string]string{gateway.Nginx: "SI-G1/read", gateway.Envoy: "SI-G3/read", gateway.Traefik: "SI-G2/read"}[family])
	var configs []string
	for cp, p := range cf.files {
		if configPath(cp) {
			configs = append(configs, p)
		}
	}
	sort.Strings(configs)
	tableJSON, _ := json.Marshal(t)
	var table any
	_ = json.Unmarshal(tableJSON, &table)
	attrs := map[string]any{"service": cs.m.name, "compose_file": cs.group.files[0], "gateway": family, "config_files": anyStrings(configs),
		"table": table, "template": nil}
	if tmpl != nil {
		attrs["template"] = tmpl
	}
	if script != "" {
		attrs["entrypoint"] = script
		f.read[script] = "config"
	}
	if served != nil {
		attrs["static"] = served
	}
	data, _ := json.Marshal(attrs)
	id, _ := contract.Identity(KindGateway, cs.m.file, cs.m.name)
	span := contract.Span{StartLine: cs.m.line, EndLine: cs.m.endLine}
	return contract.Node{Type: "node", Identity: id, Kind: KindGateway, Level: 3, Name: cs.m.name, QualifiedName: cs.m.name,
		File: cs.m.file, Span: &span, ContentHash: contract.ContentHash(data), Attributes: attrs}
}

func templateAttrs(file, renderer string, vars []templateVar) map[string]any {
	var vs []any
	for _, v := range vars {
		vs = append(vs, map[string]any{"name": v.Name, "value": v.Value, "source": v.Source})
	}
	if vs == nil {
		vs = []any{}
	}
	return map[string]any{"file": file, "renderer": renderer, "vars": vs}
}

// nginxRead is what the reader knows of an nginx service: its routing, the
// template it was rendered from, the entrypoint script read (rows EP) and
// what the script wrote, and its static files side.
type nginxRead struct {
	table    *gateway.Table
	template map[string]any
	script   string
	static   gateway.NginxStatic
	written  map[string]epWritten
}

func nginxTable(cs *composeService, spec *gwSpec, stage *dockerStage, cf containerFiles, image string, sources map[string][]byte, r *renderer, env serviceEnv) nginxRead {
	unread := func(form string) nginxRead {
		return nginxRead{table: &gateway.Table{Family: gateway.Nginx, Unread: form, UnreadRow: "NG-16"}, static: gateway.NginxStatic{Unread: form}}
	}
	if spec.entrypointGiven {
		return unread("the service's entrypoint is not read")
	}
	port := "80"
	if strings.Contains(image, "unprivileged") {
		port = "8080"
	}
	cmd := spec.command
	if !spec.commandGiven && stage != nil && stage.cmdSet {
		cmd = stage.cmd
	}
	if stage != nil && stage.entrypointSet {
		out, reason := scriptedNginx(cs, spec, stage, cf, cmd, port, sources, r, env)
		if reason != "" {
			return unread("the image's entrypoint " + strings.Join(stage.entrypoint, " ") + " (" + stage.file + ") is not read" + reason)
		}
		return out
	}
	if len(cmd) > 0 && path.Base(cmd[0]) != "nginx" && path.Base(cmd[0]) != "nginx-debug" {
		return unread("the command " + strings.Join(cmd, " ") + " is not read")
	}
	for _, a := range cmd {
		if a == "-c" || a == "-p" {
			return unread("the command line's configuration path is not read")
		}
	}
	files := map[string]gateway.NginxFile{}
	var tmpl map[string]any
	for cp, rp := range cf.files {
		src := sources[rp]
		if strings.HasPrefix(cp, "/etc/nginx/templates/") && strings.HasSuffix(cp, ".template") {
			text, vars := r.render(string(src), false)
			out := path.Join("/etc/nginx/conf.d", strings.TrimSuffix(strings.TrimPrefix(cp, "/etc/nginx/templates/"), ".template"))
			files[out] = gateway.NginxFile{Repo: rp, Content: []byte(text), Vars: vars}
			tmpl = templateAttrs(rp, "the nginx image's template step", r.vars)
			continue
		}
		if strings.HasPrefix(cp, "/etc/nginx/") {
			files[cp] = gateway.NginxFile{Repo: rp, Content: src}
		}
	}
	return nginxRead{table: gateway.ReadNginx(files, port, cf.hidden), template: tmpl, static: gateway.ReadNginxStatic(files, port, cf.hidden)}
}

var envsubstStep = regexp.MustCompile(`^envsubst\s*<\s*(\S+)\s*>\s*(\S+)$`)

func envoyTable(spec *gwSpec, stage *dockerStage, cf containerFiles, sources map[string][]byte, r *renderer) (*gateway.Table, map[string]any) {
	unread := func(form string) *gateway.Table {
		return &gateway.Table{Family: gateway.Envoy, Unread: form, UnreadRow: "EV-16"}
	}
	if spec.entrypointGiven {
		return unread("the service's entrypoint is not read"), nil
	}
	var cmd []string
	workdir := "/"
	switch {
	case spec.commandGiven:
		cmd = append([]string{"envoy"}, spec.command...)
		if len(spec.command) > 0 && path.Base(spec.command[0]) == "envoy" {
			cmd = spec.command
		}
	case stage != nil && stage.entrypointSet:
		cmd = append(append([]string{}, stage.entrypoint...), stage.cmd...)
	case stage != nil && stage.cmdSet:
		cmd = stage.cmd
	default:
		cmd = []string{"envoy", "-c", "/etc/envoy/envoy.yaml"}
	}
	if stage != nil {
		workdir = stage.workdir
	}
	steps := [][]string{cmd}
	if len(cmd) == 3 && (cmd[0] == "/bin/sh" || cmd[0] == "sh") && cmd[1] == "-c" {
		steps = nil
		for _, part := range strings.Split(strings.TrimSuffix(strings.TrimSpace(cmd[2]), ";"), "&&") {
			steps = append(steps, splitWords(strings.TrimSpace(part)))
		}
	}
	abs := func(p string) string {
		if strings.HasPrefix(p, "/") {
			return path.Clean(p)
		}
		return path.Join(workdir, p)
	}
	rendered := map[string]string{}
	config := ""
	for _, s := range steps {
		if len(s) == 0 {
			continue
		}
		joined := strings.Join(s, " ")
		if m := envsubstStep.FindStringSubmatch(joined); m != nil {
			rendered[abs(m[2])] = abs(m[1])
			continue
		}
		if path.Base(s[0]) != "envoy" {
			return unread("the step " + joined + " is not read"), nil
		}
		for i := 1; i < len(s); i++ {
			switch {
			case (s[i] == "-c" || s[i] == "--config-path") && i+1 < len(s):
				config = abs(s[i+1])
				i++
			case strings.HasPrefix(s[i], "--config-yaml"):
				return unread("--config-yaml is not read"), nil
			}
		}
	}
	if config == "" {
		return unread("no configuration path"), nil
	}
	if from, ok := rendered[config]; ok {
		rp, ok := cf.files[from]
		if !ok {
			return unread("the template " + from + " is not in the repository"), nil
		}
		text, vars := r.render(string(sources[rp]), true)
		return gateway.ReadEnvoy(rp, []byte(text), vars), templateAttrs(rp, "envsubst in "+stage.file, r.vars)
	}
	rp, ok := cf.files[config]
	if !ok {
		return &gateway.Table{Family: gateway.Envoy, Unread: "the configuration " + config + " is not in the repository", UnreadRow: "SI-G4"}, nil
	}
	return gateway.ReadEnvoy(rp, sources[rp], nil), nil
}

func traefikTable(cs *composeService, spec *gwSpec, cf containerFiles, group []*composeService, specs map[string]*gwSpec, project string, sources map[string][]byte) *gateway.Table {
	if spec.entrypointGiven {
		return &gateway.Table{Family: gateway.Traefik, Unread: "the service's entrypoint is not read", UnreadRow: "TR-U"}
	}
	filesUnder := func(cp string) []gateway.TraefikFile {
		var out []gateway.TraefikFile
		cp = path.Clean(cp)
		var keys []string
		for k := range cf.files {
			if k == cp || strings.HasPrefix(k, cp+"/") {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, gateway.TraefikFile{File: cf.files[k], Content: sources[cf.files[k]]})
		}
		return out
	}
	var st gateway.TraefikStatic
	static := ""
	for _, p := range []string{"/etc/traefik/traefik.yml", "/etc/traefik/traefik.yaml", "/etc/traefik/traefik.toml"} {
		if _, ok := cf.files[p]; ok {
			static = p
		}
	}
	switch {
	case len(spec.command) > 0 && strings.HasPrefix(spec.command[0], "--"):
		st = gateway.ParseTraefikArgs(spec.command, filesUnder)
	case len(spec.command) > 0 && path.Base(spec.command[0]) == "traefik":
		st = gateway.ParseTraefikArgs(spec.command[1:], filesUnder)
	case len(spec.command) > 0:
		return &gateway.Table{Family: gateway.Traefik, Unread: "the command " + strings.Join(spec.command, " ") + " is not read", UnreadRow: "TR-U"}
	case static != "":
		return &gateway.Table{Family: gateway.Traefik, Unread: "the static configuration file " + cf.files[static] + " is not read", UnreadRow: "TR-U"}
	default:
		st = gateway.ParseTraefikArgs(nil, filesUnder)
	}
	var containers []gateway.TraefikContainer
	for _, other := range group {
		s := specs[other.m.name]
		if s == nil {
			continue
		}
		containers = append(containers, gateway.TraefikContainer{Service: other.m.name, Config: s.file + ":" + strconv.Itoa(s.line),
			Labels: interpolateLabels(s.labels, other.pe), DeployLabels: interpolateLabels(s.deployLabels, other.pe)})
	}
	return gateway.ReadTraefik(st, containers, project)
}

// interpolateLabels applies Compose interpolation to label values (TR-18);
// a value the shell sets, or one the classifier withholds, is not read.
func interpolateLabels(labels map[string]string, pe projectEnv) map[string]string {
	out := map[string]string{}
	for k, v := range labels {
		if !strings.HasPrefix(strings.ToLower(k), "traefik.") {
			continue
		}
		if deploy.Interpolated(v) {
			iv := interpolate(v, pe.lookup)
			if len(iv.shell) > 0 || iv.failed || len(iv.local) > 0 || iv.secretRule != "" {
				v = unreadValue
			} else {
				v = iv.text
			}
		}
		out[k] = v
	}
	return out
}

func interpolateArgs(args []string, pe projectEnv) []string {
	var out []string
	for _, a := range args {
		if deploy.Interpolated(a) {
			iv := interpolate(a, pe.lookup)
			if len(iv.shell) > 0 || iv.failed || len(iv.local) > 0 || iv.secretRule != "" {
				a = unreadValue
			} else {
				a = iv.text
			}
		}
		out = append(out, a)
	}
	return out
}
