package routes

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Rule lists of Spring Security that take their addresses from the
// application's own configuration (row LC-14):
//
//	for (String url : ignoreUrls.getUrls()) rules.requestMatchers(url).permitAll();
//
// with ignoreUrls a @ConfigurationProperties class or a @Value list. Each
// entry of the list in the application's configuration file is a rule of its
// own; every check then rests on that list (LC-V9).

// springListed names a list of the configuration.
type springListed struct {
	// key is the setting in canonical spelling, name as the code gives it.
	key, name string
	// usual is the default of @Value; given says there is one.
	usual string
	given bool
}

var (
	springPrefixed  = regexp.MustCompile(`@ConfigurationProperties\s*\(\s*(?:(?:prefix|value)\s*=\s*)?"([^"$#]+)"\s*\)`)
	springValueList = regexp.MustCompile(`@Value\s*\(\s*"\$\{([\w.\-]+)(?::([^{}"]*))?\}"\s*\)\s*(?:(?:private|protected|public|final)\s+)*(?:List\s*<\s*String\s*>|Set\s*<\s*String\s*>|String\s*\[\s*\])\s+(\w+)\s*;`)
)

// listOf is the list an expression of the configuring class reads: a getter
// of a @ConfigurationProperties field, or a @Value field.
func (r *springChainReader) listOf(c *facts.JavaCode) *springListed {
	if c == nil {
		return nil
	}
	name, getter := "", ""
	switch {
	case c.Kind == facts.JavaValueCode && c.Value != nil:
		name = c.Value.Text
	case c.Kind == facts.JavaCallCode && len(c.Args) == 0 && c.Object != nil && c.Object.Kind == facts.JavaValueCode && c.Object.Value != nil && strings.HasPrefix(c.Name, "get") && len(c.Name) > 3:
		name, getter = c.Object.Value.Text, strings.ToLower(c.Name[3:4])+c.Name[4:]
	default:
		return nil
	}
	name = strings.TrimPrefix(name, "this.")
	if name == "" || strings.Contains(name, ".") {
		return nil
	}
	if getter == "" {
		var hit *springListed
		for _, m := range springValueList.FindAllStringSubmatch(string(springComment.ReplaceAll(r.l.sources[r.at.file], nil)), -1) {
			if m[3] == name {
				hit = &springListed{key: springCanonical(m[1]), name: m[1], usual: m[2], given: strings.Contains(m[0], m[1]+":")}
			}
		}
		return hit
	}
	for _, m := range r.at.Members {
		if m.Kind != facts.JavaField || m.Name != name {
			continue
		}
		d := r.l.resolve(r.at, m.Type.Name)
		if d.typ == nil {
			return nil
		}
		text := string(springComment.ReplaceAll(r.l.sources[d.typ.file], nil))
		prefix := springPrefixed.FindAllStringSubmatch(text, -1)
		if len(prefix) != 1 || strings.Contains(text, ".add") || strings.Contains(text, "afterPropertiesSet") || strings.Contains(text, "@PostConstruct") {
			return nil
		}
		for _, f := range d.typ.Members {
			if f.Kind == facts.JavaField && f.Name == getter && (f.Type.Name == "List" || f.Type.Name == "Set" || f.Type.Name == "String" && f.Type.Dims == 1) {
				key := prefix[0][1] + "." + getter
				return &springListed{key: springCanonical(key), name: key}
			}
		}
	}
	return nil
}

// springEntry is one entry of a list with its place.
type springEntry struct {
	text, file string
	line       int
}

// springListedKey is a list as the modules of one application read it, springListRead
// what entries found.
type springListedKey struct {
	list    springListed
	modules string
}

type springListRead struct {
	entries []springEntry
	file    string
	ok      bool
}

// entriesOf is entries, read once for all routes of an application.
func (s *springLogin) entriesOf(list *springListed, modules []string) ([]springEntry, string, bool) {
	key := springListedKey{*list, strings.Join(modules, "\x00")}
	l, ok := s.lists[key]
	if !ok {
		l.entries, l.file, l.ok = s.entries(list, modules)
		s.lists[key] = l
	}
	return l.entries, l.file, l.ok
}

// entries reads a list from the configuration files of the application's
// modules. ok is false when no file or more than one sets it, or an entry is
// not literal.
func (s *springLogin) entries(list *springListed, modules []string) (out []springEntry, file string, ok bool) {
	found := 0
	var files []string
	for f := range s.l.sources {
		base := path.Base(f)
		if (strings.HasPrefix(base, "application") || strings.HasPrefix(base, "bootstrap")) && slices.Contains([]string{".yml", ".yaml", ".properties"}, path.Ext(f)) &&
			s.l.scope(f) != testscope.Test && slices.Contains(modules, s.l.moduleDir(f)) {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		items, set, whole := springListIn(f, string(s.l.sources[f]), list.key)
		if !set {
			continue
		}
		found++
		out, file, ok = items, f, whole
	}
	if found == 0 && list.given && !strings.ContainsAny(list.usual, "$#") {
		for _, item := range strings.Split(list.usual, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, springEntry{text: item})
			}
		}
		return out, "", true
	}
	return out, file, ok && found == 1
}

// springListIn reads one list of a configuration file. set says that the file
// sets it, whole that every entry is literal.
func springListIn(file, text, key string) (out []springEntry, set, whole bool) {
	whole = true
	literal := func(v string, line int) {
		if strings.ContainsAny(v, "$#@{}") && !strings.HasPrefix(v, "/") || strings.Contains(v, "${") {
			whole = false
			return
		}
		for _, item := range strings.Split(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, springEntry{item, file, line})
			}
		}
	}
	if path.Ext(file) == ".properties" {
		for i, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			name, value, ok := strings.Cut(line, "=")
			if !ok || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
				continue
			}
			name = springCanonical(strings.TrimSpace(name))
			if name == key || strings.HasPrefix(name, key+"[") {
				set = true
				whole = whole && !strings.HasSuffix(value, "\\")
				literal(strings.TrimSpace(value), i+1)
			}
		}
		return out, set, whole
	}
	d := yaml.NewDecoder(strings.NewReader(springFilter.ReplaceAllString(text, springFiltered+"$1")))
	for {
		var doc yaml.Node
		if err := d.Decode(&doc); err != nil {
			if err.Error() != "EOF" {
				return nil, true, false
			}
			return out, set, whole
		}
		var walk func(n *yaml.Node, name string, depth int)
		walk = func(n *yaml.Node, name string, depth int) {
			if n.Kind != yaml.MappingNode || depth > 32 {
				return
			}
			for i := 0; i+1 < len(n.Content); i += 2 {
				full := springCanonical(n.Content[i].Value)
				if name != "" {
					full = name + "." + full
				}
				v := n.Content[i+1]
				if full != key {
					walk(v, full, depth+1)
					continue
				}
				whole = whole && !set
				set = true
				switch v.Kind {
				case yaml.ScalarNode:
					literal(v.Value, v.Line)
				case yaml.SequenceNode:
					for _, c := range v.Content {
						if c.Kind != yaml.ScalarNode {
							whole = false
							continue
						}
						literal(c.Value, c.Line)
					}
				default:
					whole = false
				}
			}
		}
		for _, c := range doc.Content {
			walk(c, "", 0)
		}
	}
}

// expand puts the entries of the configuration into the chain's rules, for
// the application of one route.
func (s *springLogin) expand(c *springChain, modules []string) *springChain {
	if !slices.ContainsFunc(c.rules, func(r springRule) bool {
		return slices.ContainsFunc(r.matches, func(m springMatch) bool { return m.listed != nil })
	}) {
		return c
	}
	out := *c
	out.rules = nil
	for _, r := range c.rules {
		for _, m := range r.matches {
			one := r
			one.matches = []springMatch{m}
			if m.listed == nil {
				out.rules = append(out.rules, one)
				continue
			}
			entries, file, ok := s.entriesOf(m.listed, modules)
			if !ok {
				one.matches = []springMatch{{unread: true}}
				out.rules = append(out.rules, one)
				continue
			}
			for _, e := range entries {
				one.matches = []springMatch{{method: m.method, pattern: e.text}}
				if !strings.HasPrefix(e.text, "/") {
					one.matches = []springMatch{{unread: true}}
				}
				one.line, one.file = r.line, r.file
				if e.file != "" {
					one.line, one.file = e.line, e.file
				}
				out.rules = append(out.rules, one)
			}
			value := m.listed.name + " in " + file
			if file == "" {
				value = m.listed.name + " in " + r.at(c) + ", its default"
			}
			a := logincheck.Assume(logincheck.AssumesValue, value)
			if !slices.Contains(out.assumes, a) {
				out.assumes = append(out.assumes, a)
			}
		}
	}
	return &out
}

// at is the file of a rule of the chain.
func (r springRule) at(c *springChain) string {
	if r.file != "" {
		return r.file
	}
	return c.at.file
}

// manager decides the argument of access(x): a manager of Spring Security, a
// class of the application under LC-V1, or a choice between two of them. ok
// is false for every other form.
func (r *springChainReader) manager(a *facts.JavaCode) (assumes []logincheck.Assumption, ok bool) {
	class := func(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }
	typeName := ""
	switch a.Kind {
	case facts.JavaOtherCode:
		if a.Name != "?:" || len(a.Body) != 3 {
			return nil, false
		}
		one, ok1 := r.manager(&a.Body[1])
		two, ok2 := r.manager(&a.Body[2])
		return append(one, two...), ok1 && ok2
	case facts.JavaCallCode:
		if a.Object == nil {
			typeName = r.l.returnsType(r.at, a.Name)
			break
		}
		if a.Object.Kind != facts.JavaValueCode || a.Object.Value == nil {
			return nil, false
		}
		switch class(a.Object.Value.Text) {
		case "AuthenticatedAuthorizationManager":
			return nil, a.Name == "authenticated" || a.Name == "fullyAuthenticated" || a.Name == "rememberMe"
		case "AuthorityAuthorizationManager":
			return nil, strings.HasPrefix(a.Name, "has") && !strings.Contains(strings.ToUpper(springCallText(a)), "ANONYMOUS")
		}
		return nil, false
	case facts.JavaNewCode:
		typeName = a.Name
	case facts.JavaValueCode:
		if a.Value == nil {
			return nil, false
		}
		for _, m := range r.at.Members {
			if m.Kind == facts.JavaField && m.Name == strings.TrimPrefix(a.Value.Text, "this.") {
				typeName = m.Type.Name
			}
		}
	}
	if typeName == "" {
		return nil, false
	}
	d := r.l.resolve(r.at, typeName)
	if d.typ == nil || !slices.ContainsFunc(d.typ.Supers, func(n string) bool { return class(n) == "AuthorizationManager" }) {
		return nil, false
	}
	method := "authorize"
	if regexp.MustCompile(`\bAuthorizationDecision\s+check\s*\(`).Match(r.l.sources[d.typ.file]) {
		method = "check"
	}
	return []logincheck.Assumption{logincheck.Assume(logincheck.AssumesMethod, d.typ.Path+"."+method)}, true
}
