package secretplaces

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// This file reads what gives a name a value without being a program: YAML,
// env files, Dockerfiles, properties and scripts (SO-3, SO-6, SO-7).

var (
	// shellDefault is ${NAME:-text} or ${NAME-text}, as a shell and Compose
	// read it; otherDefault is Spring's ${name:text}, whose name may hold a
	// dash.
	shellDefault = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_.-]*?)(?::-|-|:)([^{}$]*)\}`)
	otherDefault = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_.-]*?)(?::-|:)([^{}$]*)\}`)
	envName      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	// partText is name=value inside a command.
	partText = regexp.MustCompile(`(?:^|[\s"'(;&|])(-{0,2})([A-Za-z_][A-Za-z0-9_-]*)=("[^"\n]*"|'[^'\n]*'|[^\s"';&|()]+)`)
	// urlPart is an address inside a command.
	urlPart = regexp.MustCompile(`(?:^|[\s"'=])([a-z][a-z0-9+]*://[^\s"'@/:]*:[^\s"'@/]+@[^\s"']+)`)
)

// pair reads a name with its whole value. It reports whether the pair gave a
// place.
func (r *reader) pair(name, value string, line int, spaces bool) bool {
	value = strings.TrimSpace(value)
	member := given{pos: -1, within: r.within}
	r.hides.pair(r, name, value, line)
	if local, replace, ok := r.address(value); ok {
		r.hides.password(r, line, r.secret)
		r.add(Place{Row: "SO-3", Form: Address, Name: name, Line: line, Local: local, ToReplace: replace}, member)
		return true
	}
	secret := secretSetting(name)
	if secret && r.setting(name, value, spaces) {
		r.hides.text(r, line, name, value)
		r.add(Place{Row: "SO-6", Form: FixedValue, Name: name, Line: line, ToReplace: asksToReplace(name, value)}, member)
		return true
	}
	found, defaults := false, otherDefault
	if r.shell {
		defaults = shellDefault
	}
	for _, m := range defaults.FindAllStringSubmatch(value, -1) {
		setting, text := m[1], m[2]
		if text == "" || strings.IndexByte("?+=", text[0]) >= 0 {
			continue // no default: ${NAME:-}, ${NAME:?text}
		}
		whole := m[0] == value
		switch local, replace, ok := r.address(text); {
		case ok && whole:
			r.hides.password(r, line, r.secret)
			r.add(Place{Row: "SO-7", Form: Address, Name: name, Line: line, Setting: setting, Local: local, ToReplace: replace}, member)
		case (secret && whole || secretSetting(setting)) && !r.saysNone(text) && r.setting(setting, text, spaces):
			r.hides.text(r, line, setting, text)
			r.add(Place{Row: "SO-7", Form: FixedValue, Name: name, Line: line, Setting: setting, ToReplace: asksToReplace(setting, text)}, member)
		default:
			continue
		}
		found = true
	}
	return found
}

// command reads the names a line of a command or script gives a value.
func (r *reader) command(text string, line int) {
	if strings.HasPrefix(strings.TrimSpace(text), "#") {
		return
	}
	r.paired(text, line)
	shell := r.shell
	r.shell = true
	defer func() { r.shell = shell }()
	for _, m := range partText.FindAllStringSubmatch(text, -1) {
		r.pair(m[2], strings.Trim(m[3], `"'`), line, false)
	}
	for _, m := range urlPart.FindAllStringSubmatch(text, -1) {
		if strings.Contains(text, "="+m[1]) || strings.Contains(text, `="`+m[1]) || strings.Contains(text, "='"+m[1]) {
			continue // read as a pair above
		}
		if local, replace, ok := r.address(m[1]); ok {
			r.hides.password(r, line, r.secret)
			r.add(Place{Row: "SO-3", Form: Address, Line: line, Local: local, ToReplace: replace}, noMember)
		}
	}
}

// Lines: env files, Dockerfiles, properties, ini, toml and scripts.

var (
	linePair = regexp.MustCompile(`^\s*(?:(?:export|set|local|readonly)\s+)?["']?([A-Za-z_][A-Za-z0-9_.-]*)["']?\s*([:?+]?=|:\s)\s*(.*)$`)
	// dockerPair is a Dockerfile's older form: ENV NAME value.
	dockerPair = regexp.MustCompile(`(?i)^\s*ENV\s+([A-Za-z_][A-Za-z0-9_]*)[ \t]+([^=\s]\S*(?:\s.*)?)$`)
	dockerLine = regexp.MustCompile(`(?i)^\s*(?:ENV|ARG)\s`)
	// section is the head of a part of an ini or toml file.
	section    = regexp.MustCompile(`^\s*\[+\s*["']?([^\[\]"']*)["']?\s*\]+\s*(?:[#;].*)?$`)
	quotedText = regexp.MustCompile(`^("[^"]*"|'[^']*')\s*(?:[#;].*)?$`)
)

func (r *reader) lines() {
	lower := strings.ToLower(r.file)
	docker := strings.Contains(lower, "dockerfile") || strings.Contains(lower, "containerfile")
	script := shellFile.MatchString(exampleEnds.ReplaceAllString(r.file, ""))
	environment := environmentFile(r.file)
	var shown map[int]bool
	if script && r.hides == nil {
		shown = printed(r.source)
	}
	for i, text := range strings.Split(r.source, "\n") {
		line := i + 1
		trimmed := strings.TrimSpace(text)
		if trimmed == "" || trimmed[0] == '#' || trimmed[0] == ';' || trimmed[0] == '!' {
			continue
		}
		if docker || script {
			if m := dockerPair.FindStringSubmatch(text); docker && m != nil {
				r.pair(m[1], strings.Trim(m[2], `"'`), line, true)
				continue
			}
			if docker && dockerLine.MatchString(text) || !docker {
				if m := linePair.FindStringSubmatch(text); !docker && m != nil && m[2] != ": " && quotedText.MatchString(m[3]) {
					r.pair(m[1], unquote(m[3]), line, false)
					continue
				}
			}
			if shown[line] && !barePair.MatchString(text) {
				continue // an example that the script prints
			}
			r.command(text, line)
			continue
		}
		if m := section.FindStringSubmatch(text); m != nil && !environment {
			r.within = strings.TrimSpace(m[1][strings.LastIndexByte(m[1], '.')+1:])
			continue
		}
		m := linePair.FindStringSubmatch(text)
		if m == nil || strings.TrimSpace(m[2]) == ":" && !environment && !strings.HasSuffix(lower, ".properties") {
			continue // name: value is no form of ini, conf and toml
		}
		value := strings.TrimSpace(m[3])
		if quotedText.MatchString(value) {
			value = unquote(value)
		} else if k := strings.Index(value, " #"); k >= 0 {
			value = value[:k]
		} else if strings.HasPrefix(value, "#") {
			value = ""
		}
		r.pair(m[1], value, line, environment)
	}
}

// unquote drops the quotes of a value and what stands behind them.
func unquote(s string) string {
	if len(s) < 2 {
		return s
	}
	if k := strings.IndexByte(s[1:], s[0]); k >= 0 {
		return s[1 : k+1]
	}
	return s
}

// YAML.

// yaml walks every document of the file. A file the parser refuses (a Helm
// template) is read line by line.
func (r *reader) yaml() {
	if !strings.Contains(r.source, ":") {
		return
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(r.source)))
	var docs []*yaml.Node
	for len(docs) < 1000 {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			r.yamlLines()
			return
		}
		docs = append(docs, &doc)
	}
	w := &yamlWalker{r: r, lines: strings.Split(r.source, "\n"), environment: environmentFile(r.file)}
	for _, d := range docs {
		w.walk(d, "")
		if r.hides != nil {
			w.hide(d)
		}
	}
}

func (r *reader) yamlLines() {
	offset := 0
	for i, text := range strings.Split(r.source, "\n") {
		start := offset + len(text) - len(strings.TrimLeft(text, " "))
		offset += len(text) + 1
		trimmed := strings.TrimSpace(text)
		entry := strings.HasPrefix(trimmed, "- ")
		trimmed = strings.TrimPrefix(trimmed, "- ")
		// name=value is an entry of a list, as Compose writes one.
		if m := linePair.FindStringSubmatch(trimmed); m != nil && (m[2] != "=" || entry) && !strings.HasPrefix(trimmed, "#") {
			r.within = ""
			if secretSetting(m[1]) {
				r.within = r.above(start)
			}
			value := strings.TrimSpace(m[3])
			if quotedText.MatchString(value) {
				value = unquote(value)
			} else if k := strings.Index(value, " #"); k >= 0 {
				value = value[:k]
			}
			r.pair(m[1], value, i+1, false)
		}
	}
}

type yamlWalker struct {
	r           *reader
	lines       []string
	environment bool
}

// describes are the members that describe a value instead of giving one.
var describes = map[string]bool{"example": true, "examples": true, "x-example": true, "description": true, "enum": true, "securitySchemes": true, "encryptedData": true, "translations": true, "permissions": true}

// chosenKeys are mappings whose keys a person chooses, so that a service may
// be called example.
var chosenKeys = map[string]bool{"services": true, "environment": true, "env": true, "stringData": true}

// fixedText follows an alias to the scalar it stands for, at the line of the
// alias: PASSWORD: *text.
func fixedText(n *yaml.Node) *yaml.Node {
	if n.Kind != yaml.AliasNode || n.Alias == nil || n.Alias.Kind != yaml.ScalarNode {
		return n
	}
	text := *n.Alias
	text.Line, text.Style = n.Line, 0
	return &text
}

func (w *yamlWalker) walk(n *yaml.Node, key string) {
	w.r.within = key
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			w.walk(c, key)
		}
	case yaml.MappingNode:
		var name, value *yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], fixedText(n.Content[i+1])
			if k.Kind != yaml.ScalarNode || describes[k.Value] && !chosenKeys[key] {
				continue
			}
			if v.Kind == yaml.ScalarNode {
				switch k.Value {
				case "name":
					name = v
				case "value":
					value = v
				}
				w.scalar(k.Value, v, w.environment || key == "stringData" || key == "env" || key == "environment")
				continue
			}
			w.walk(v, k.Value)
			w.r.within = key
		}
		// A container's environment entry: name and value (Kubernetes).
		if name != nil && value != nil && envName.MatchString(name.Value) {
			w.r.pair(name.Value, value.Value, value.Line, true)
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if c = fixedText(c); c.Kind != yaml.ScalarNode {
				w.walk(c, key)
				w.r.within = key
				continue
			}
			// An argument and its value: --password, text.
			if flag := strings.TrimLeft(c.Value, "-"); strings.HasPrefix(c.Value, "--") && envName.MatchString(flag) && i+1 < len(n.Content) && n.Content[i+1].Kind == yaml.ScalarNode && !strings.HasPrefix(n.Content[i+1].Value, "-") {
				w.r.pair(flag, n.Content[i+1].Value, n.Content[i+1].Line, false)
				continue
			}
			if k, v, ok := strings.Cut(c.Value, "="); ok && envName.MatchString(k) {
				w.r.pair(k, v, c.Line, true)
				continue
			}
			w.text(c)
		}
	}
}

// scalar reads one member of a mapping.
func (w *yamlWalker) scalar(key string, v *yaml.Node, spaces bool) {
	if v.Tag == "!!null" || v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		w.text(v)
		return
	}
	if !w.r.pair(key, v.Value, v.Line, spaces) && strings.Contains(v.Value, " ") {
		w.text(v)
	}
}

// text reads a command: a scalar with spaces, or the lines of a block.
func (w *yamlWalker) text(v *yaml.Node) {
	if v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0 {
		w.r.command(v.Value, v.Line)
		return
	}
	indent := -1
	for i := v.Line; i < len(w.lines); i++ {
		text := w.lines[i]
		trimmed := strings.TrimLeft(text, " ")
		if trimmed == "" {
			continue
		}
		if own := len(text) - len(trimmed); indent < 0 {
			indent = own
		} else if own < indent {
			return
		}
		w.r.command(text, i+1)
	}
}
