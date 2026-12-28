package deploy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"

	"go.yaml.in/yaml/v3"
)

// ServiceSpec is what the service identity reader (internal/extract/identity)
// needs of one compose service, as written: the raw environment and
// env_file entries with their lines. It is never stored; the identity
// reader stores only names, sources and values the secret classifier
// keeps as hosts.
type ServiceSpec struct {
	Name string
	// Line is the service key's line; EndLine its last non-blank line.
	Line, EndLine int
	Image         string
	// BuildGiven reports a `build` key; Context and Dockerfile are as
	// written (Context "." when build gives none).
	BuildGiven        bool
	Context           string
	Dockerfile        string
	DockerfileWritten bool
	// Ports are the container (target) ports of `ports` entries and the
	// `expose` entries, as written; PortsUnread names entries the reader
	// cannot split (interpolated or malformed).
	Ports       []string
	PortsUnread bool
	// PortsInterpolated are the interpolated entries, as written (a short
	// entry, or a long entry's target), for a reader that interpolates.
	PortsInterpolated []string
	// Published are the literal published ports of `ports` entries, as
	// "<host port>:<container port>" (short entries with both, long
	// entries with `published` and `target`), a range as written;
	// interpolated entries are left out.
	Published []string
	// PublishedUnread is set when a published port is interpolated.
	PublishedUnread bool
	// ContainerName is `container_name`, WorkingDir `working_dir`, as
	// written ("" when absent).
	ContainerName, WorkingDir string
	// NetworkMode is `network_mode` as written ("" when absent).
	NetworkMode string
	// Extends names the service `extends` inherits from and ExtendsFile its
	// `file`, as written ("" for this file). Nothing it inherits is read.
	Extends, ExtendsFile string
	Environment          []EnvSpec
	EnvFiles             []EnvFileSpec
	// EnvFileUnread is set when `env_file` has a form the reader does not
	// read.
	EnvFileUnread bool
}

// EnvSpec is one `environment` entry; HasValue is false for a bare key.
type EnvSpec struct {
	Key, Value string
	HasValue   bool
	Line       int
}

// EnvFileSpec is one `env_file` entry: the path as written, `required`
// (default true) and `format` (default empty, the dotenv format).
type EnvFileSpec struct {
	Path     string
	Required bool
	Format   string
	Line     int
}

// ComposeServices reads the services of one compose file for the
// identity reader, with the same refusals as row DC-S1 (a file DC-S1
// refuses returns its error; a file without services returns none).
func ComposeServices(file string, source []byte) ([]ServiceSpec, error) {
	dec := yaml.NewDecoder(bytes.NewReader(source))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, fmt.Errorf("YAML refused: %w", secretclass.ParseError(err))
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("several YAML documents")
	}
	root := resolve(&doc)
	if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
		root = resolve(root.Content[0])
	}
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("the document is not a mapping")
	}
	top, err := pairs(root)
	if err != nil {
		return nil, err
	}
	var services *yaml.Node
	var bounds []int
	for _, p := range top {
		bounds = append(bounds, p.key.Line)
		if p.key.Value == "services" {
			services = p.value
		}
	}
	if services == nil || isNull(services) {
		return nil, nil
	}
	if services.Kind != yaml.MappingNode {
		return nil, errors.New("services is not a mapping")
	}
	list, err := pairs(services)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		bounds = append(bounds, p.key.Line)
	}
	sort.Ints(bounds)
	lines := sourceLines(source)
	var out []ServiceSpec
	for _, p := range list {
		s, err := serviceSpec(p)
		if err != nil {
			return nil, fmt.Errorf("service %q: %w", p.key.Value, err)
		}
		s.Line = p.key.Line
		end := len(lines)
		for _, b := range bounds {
			if b > s.Line {
				end = b - 1
				break
			}
		}
		for end > s.Line {
			trimmed := strings.TrimSpace(lines[end-1])
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				break
			}
			end--
		}
		s.EndLine = end
		out = append(out, s)
	}
	return out, nil
}

func serviceSpec(p pair) (ServiceSpec, error) {
	s := ServiceSpec{Name: p.key.Value, Context: "."}
	body := p.value
	if isNull(body) {
		return s, nil
	}
	if body.Kind != yaml.MappingNode {
		return s, errors.New("not a mapping")
	}
	fields, err := pairs(body)
	if err != nil {
		return s, err
	}
	for _, f := range fields {
		switch f.key.Value {
		case "image":
			if v, ok := scalar(f.value); ok {
				s.Image = v
			}
		case "build":
			s.BuildGiven = true
			switch v := resolve(f.value); {
			case isNull(v):
			case v.Kind == yaml.ScalarNode:
				s.Context = v.Value
			case v.Kind == yaml.MappingNode:
				build, err := pairs(v)
				if err != nil {
					return s, fmt.Errorf("build: %w", err)
				}
				for _, b := range build {
					text, ok := scalar(b.value)
					if !ok {
						continue
					}
					switch b.key.Value {
					case "context":
						s.Context = text
					case "dockerfile":
						s.Dockerfile, s.DockerfileWritten = text, true
					}
				}
			}
		case "ports":
			targets, interp, unread := portTargets(f.value)
			s.Ports = append(s.Ports, targets...)
			s.PortsInterpolated = append(s.PortsInterpolated, interp...)
			s.PortsUnread = s.PortsUnread || unread
			published, hidden := publishedPorts(f.value)
			s.Published = append(s.Published, published...)
			s.PublishedUnread = s.PublishedUnread || hidden
		case "container_name":
			if v, ok := scalar(f.value); ok {
				s.ContainerName = v
			}
		case "working_dir":
			if v, ok := scalar(f.value); ok {
				s.WorkingDir = v
			}
		case "network_mode":
			if v, ok := scalar(f.value); ok {
				s.NetworkMode = v
			}
		case "extends":
			if v, ok := scalar(f.value); ok {
				s.Extends = v
			} else if v := resolve(f.value); v != nil && v.Kind == yaml.MappingNode {
				from, err := pairs(v)
				if err != nil {
					return s, fmt.Errorf("extends: %w", err)
				}
				for _, e := range from {
					text, ok := scalar(e.value)
					if !ok {
						continue
					}
					switch e.key.Value {
					case "service":
						s.Extends = text
					case "file":
						s.ExtendsFile = text
					}
				}
			}
		case "expose":
			v := resolve(f.value)
			if v != nil && v.Kind == yaml.SequenceNode {
				for _, item := range v.Content {
					text, ok := scalar(item)
					if !ok {
						s.PortsUnread = true
						continue
					}
					if interpolated(text) {
						s.PortsInterpolated = append(s.PortsInterpolated, text)
						continue
					}
					s.Ports = append(s.Ports, PortTarget(text))
				}
			}
		case "environment":
			env, err := envSpecs(f.value)
			if err != nil {
				return s, fmt.Errorf("environment: %w", err)
			}
			s.Environment = env
		case "env_file":
			files, unread := envFileSpecs(f.value)
			s.EnvFiles, s.EnvFileUnread = files, unread
		}
	}
	return s, nil
}

// envSpecs reads `environment` in its list or mapping form, with lines.
// A mapping value that is not a scalar (null) is a bare key.
func envSpecs(value *yaml.Node) ([]EnvSpec, error) {
	value = resolve(value)
	var out []EnvSpec
	switch {
	case isNull(value):
	case value.Kind == yaml.SequenceNode:
		for _, item := range value.Content {
			text, ok := scalar(item)
			if !ok {
				return nil, errors.New("entry is not a string")
			}
			k, v, found := strings.Cut(text, "=")
			out = append(out, EnvSpec{Key: k, Value: v, HasValue: found, Line: resolve(item).Line})
		}
	case value.Kind == yaml.MappingNode:
		fields, err := pairs(value)
		if err != nil {
			return nil, err
		}
		for _, f := range fields {
			text, ok := scalar(f.value)
			out = append(out, EnvSpec{Key: f.key.Value, Value: text, HasValue: ok, Line: f.key.Line})
		}
	default:
		return nil, errors.New("neither a list nor a mapping")
	}
	return out, nil
}

// envFileSpecs reads `env_file`: a string, a list of strings, or a list
// of mappings with `path`, `required` and `format`.
func envFileSpecs(value *yaml.Node) ([]EnvFileSpec, bool) {
	value = resolve(value)
	if isNull(value) {
		return nil, false
	}
	if text, ok := scalar(value); ok {
		return []EnvFileSpec{{Path: text, Required: true, Line: value.Line}}, false
	}
	if value.Kind != yaml.SequenceNode {
		return nil, true
	}
	var out []EnvFileSpec
	unread := false
	for _, item := range value.Content {
		item = resolve(item)
		if text, ok := scalar(item); ok {
			out = append(out, EnvFileSpec{Path: text, Required: true, Line: item.Line})
			continue
		}
		if item.Kind != yaml.MappingNode {
			unread = true
			continue
		}
		fields, err := pairs(item)
		if err != nil {
			unread = true
			continue
		}
		spec := EnvFileSpec{Required: true, Line: item.Line}
		for _, f := range fields {
			text, ok := scalar(f.value)
			if !ok {
				continue
			}
			switch f.key.Value {
			case "path":
				spec.Path = text
			case "required":
				b, err := strconv.ParseBool(text)
				if err != nil {
					unread = true
					continue
				}
				spec.Required = b
			case "format":
				spec.Format = text
			}
		}
		if spec.Path == "" {
			unread = true
			continue
		}
		out = append(out, spec)
	}
	return out, unread
}

// PortTarget is the container side of a short `ports` entry
// (`[ip:][host:]target[/proto]`) or an `expose` entry.
func PortTarget(text string) string {
	text = strings.TrimSuffix(strings.TrimSuffix(text, "/tcp"), "/udp")
	if i := strings.LastIndex(text, ":"); i >= 0 {
		text = text[i+1:]
	}
	return text
}

// portSides splits a short `ports` entry at its last colon outside `${...}`:
// what stands before the container port, and the container port without its
// protocol.
func portSides(text string) (host, container string) {
	depth, at := 0, -1
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
		case ':':
			if depth == 0 {
				at = i
			}
		}
	}
	return text[:max(at, 0)], strings.TrimSuffix(strings.TrimSuffix(text[at+1:], "/tcp"), "/udp")
}

// publishedPorts reads the literal published ports of `ports`; hidden is
// set when one is interpolated.
func publishedPorts(value *yaml.Node) (out []string, hidden bool) {
	value = resolve(value)
	if isNull(value) || value.Kind != yaml.SequenceNode {
		return nil, false
	}
	port := func(s string) bool {
		lo, hi, ranged := strings.Cut(s, "-")
		_, e1 := strconv.Atoi(lo)
		_, e2 := strconv.Atoi(hi)
		return e1 == nil && lo[0] != '+' && (!ranged || e2 == nil)
	}
	for _, item := range value.Content {
		item = resolve(item)
		if text, ok := scalar(item); ok {
			if interpolated(text) {
				hidden = true
				continue
			}
			parts := strings.Split(strings.TrimSuffix(text, "/tcp"), ":")
			if len(parts) >= 2 && port(parts[len(parts)-1]) && port(parts[len(parts)-2]) {
				out = append(out, parts[len(parts)-2]+":"+parts[len(parts)-1])
			}
			continue
		}
		if item.Kind != yaml.MappingNode {
			continue
		}
		fields, err := pairs(item)
		if err != nil {
			continue
		}
		published, target := "", ""
		for _, f := range fields {
			text, ok := scalar(f.value)
			if !ok || interpolated(text) {
				hidden = hidden || f.key.Value == "published"
				continue
			}
			switch f.key.Value {
			case "published":
				published = text
			case "target":
				target = text
			}
		}
		if port(published) && port(target) {
			out = append(out, published+":"+target)
		}
	}
	return out, hidden
}

// portTargets reads the container side of `ports`: the short form
// `[host:]target[/proto]` (and `ip:host:target`), ranges as written, and
// the long form's `target`. Interpolated entries are returned apart, as
// written.
func portTargets(value *yaml.Node) ([]string, []string, bool) {
	value = resolve(value)
	if isNull(value) || value.Kind != yaml.SequenceNode {
		return nil, nil, !isNull(value)
	}
	var out, interp []string
	unread := false
	for _, item := range value.Content {
		item = resolve(item)
		if text, ok := scalar(item); ok {
			if host, target := portSides(text); interpolated(text) {
				// A variable on the host's side leaves the container's
				// port known.
				if host != "" && !interpolated(target) {
					out = append(out, target)
				} else {
					interp = append(interp, text)
				}
				continue
			}
			out = append(out, PortTarget(text))
			continue
		}
		if item.Kind != yaml.MappingNode {
			unread = true
			continue
		}
		fields, err := pairs(item)
		if err != nil {
			unread = true
			continue
		}
		found := false
		for _, f := range fields {
			if f.key.Value != "target" {
				continue
			}
			text, ok := scalar(f.value)
			if !ok {
				unread = true
				continue
			}
			if interpolated(text) {
				interp = append(interp, text)
			} else {
				out = append(out, text)
			}
			found = true
		}
		if !found {
			unread = true
		}
	}
	return out, interp, unread
}

// ResolvePath joins a relative path to a repository-relative base as row
// DC-S1 resolves build contexts: interpolated, absolute, remote, empty and
// escaping paths are refused.
func ResolvePath(base, p string) (string, bool) {
	return resolvePath(base, p)
}

// Interpolated reports whether s holds a compose interpolation (`$NAME`,
// `${...}`; `$$` is literal).
func Interpolated(s string) bool {
	return interpolated(s)
}

// OfficialImage strips the Docker Hub registry and the `library/`
// namespace from a parsed image name.
func OfficialImage(name string) string {
	return officialImage(name)
}

// ImageName splits an image reference as row DC-S1 does and returns its
// name and tag; ok is false for an interpolated or malformed reference.
func ImageName(ref string) (name, tag string, ok bool) {
	r, ok := parseImage(ref)
	return r.name, r.tag, ok
}

// DockerfileStage is one build stage of a Dockerfile with its `ENV`
// instructions, for the identity reader.
type DockerfileStage struct {
	Line  int
	Alias string
	// Image is the FROM image as written (empty when FromStage is set).
	Image     string
	FromStage string
	Env       []EnvSpec
	// EnvUnread is set when an ENV instruction has a form the reader does
	// not split.
	EnvUnread bool
	// Expose are the stage's literal EXPOSE ports (`/tcp` dropped; `/udp`
	// and interpolated entries left out), and Commands its CMD and
	// ENTRYPOINT instructions as written (for the listen port reader).
	Expose   []DockerfileLine
	Commands []DockerfileLine
}

// DockerfileLine is one value of a Dockerfile instruction and its line.
type DockerfileLine struct {
	Line int
	Text string
}

// DockerfileEnv reads the stages of a Dockerfile and their `ENV`
// instructions (`ENV K=V [K2=V2 ...]`, values quoted or not, and the
// legacy `ENV K V` form), with the refusals of row DC-F1. Values are as
// BuildKit's word splitting gives them, before variable substitution.
func DockerfileEnv(source []byte) ([]DockerfileStage, error) {
	lines := sourceLines(source)
	list, err := logicalLines(lines)
	if err != nil {
		return nil, err
	}
	var stages []DockerfileStage
	for _, in := range list {
		if !instructions[in.word] {
			return nil, fmt.Errorf("line %d: unknown instruction %q", in.line, in.word)
		}
		switch in.word {
		case "from":
			var earlier []*stage
			for i := range stages {
				earlier = append(earlier, &stage{alias: stages[i].Alias})
			}
			s, err := fromStage(in, earlier)
			if err != nil {
				return nil, err
			}
			st := DockerfileStage{Line: in.line, Alias: s.alias, FromStage: s.fromStage}
			if s.fromStage == "" {
				st.Image = s.image
			}
			stages = append(stages, st)
		case "env":
			if len(stages) == 0 {
				return nil, fmt.Errorf("line %d: ENV before the first FROM", in.line)
			}
			env, ok := envInstruction(in.rest, in.line)
			st := &stages[len(stages)-1]
			st.Env = append(st.Env, env...)
			st.EnvUnread = st.EnvUnread || !ok
		case "arg":
		case "expose", "cmd", "entrypoint":
			if len(stages) == 0 {
				return nil, fmt.Errorf("line %d: %s before the first FROM", in.line, strings.ToUpper(in.word))
			}
			st := &stages[len(stages)-1]
			if in.word != "expose" {
				st.Commands = append(st.Commands, DockerfileLine{Line: in.line, Text: in.rest})
				break
			}
			for _, f := range strings.Fields(in.rest) {
				if strings.HasSuffix(f, "/udp") || Interpolated(f) {
					continue
				}
				st.Expose = append(st.Expose, DockerfileLine{Line: in.line, Text: strings.TrimSuffix(f, "/tcp")})
			}
		default:
			if len(stages) == 0 {
				return nil, fmt.Errorf("line %d: %s before the first FROM", in.line, strings.ToUpper(in.word))
			}
		}
	}
	if len(stages) == 0 {
		return nil, errors.New("no FROM instruction")
	}
	return stages, nil
}

// envInstruction splits the arguments of one ENV instruction. The
// `K=V ...` form is split into shell-like words (double quotes with `\`
// escapes, single quotes literal); a first word without `=` is the
// legacy form `ENV K V`, whose value is the rest of the line.
func envInstruction(rest string, line int) ([]EnvSpec, bool) {
	words, err := shellWords(rest)
	if err != nil || len(words) == 0 {
		return nil, false
	}
	first := strings.TrimSpace(rest)
	key, _, hasEq := strings.Cut(words[0], "=")
	if !hasEq {
		value := strings.TrimSpace(strings.TrimPrefix(first, key))
		if value == "" {
			return nil, false
		}
		unquoted, err := shellWords(value)
		if err != nil {
			return nil, false
		}
		return []EnvSpec{{Key: key, Value: strings.Join(unquoted, " "), HasValue: true, Line: line}}, true
	}
	var out []EnvSpec
	for _, w := range words {
		k, v, ok := strings.Cut(w, "=")
		if !ok || k == "" {
			return out, false
		}
		out = append(out, EnvSpec{Key: k, Value: v, HasValue: true, Line: line})
	}
	return out, true
}
