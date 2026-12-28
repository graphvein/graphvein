package config

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
	"go.yaml.in/yaml/v3"
)

// This file holds the index-input declarations of "Help Graphvein read
// more" (ADR 0108, docs/contract/claims/help-read-more.md): the user's
// answers to the questions of the "What Graphvein couldn't read" page that
// feed the index. Each is a statement, never a proof: every record or link
// that rests on one is labelled "declared by you" and carries the kind's
// assumption id. clients.wrappers (ADR 0097) is the precedent and stays in
// client_wrappers.go.

// maxDeclarations bounds each declaration list, as explorer.path_values.
const maxDeclarations = 2000

// Routes holds the routes declarations.
type Routes struct {
	// Prefixes are the routes.prefixes declarations, in file order.
	Prefixes []RoutePrefix
}

// RoutePrefix is one routes.prefixes entry: the part a route hop the code
// does not read adds to the paths below it (an unresolved_mounts key, the
// same key explorer.path_values uses). Unlike a path value it feeds the
// index: the routes below the hop get full paths, labelled declared, and
// the client matcher links to them.
type RoutePrefix struct {
	Hop   string `json:"hop"`
	Value string `json:"value"`
	// Registration is the hop's content hash when the answer was given: a
	// declaration whose hop changed since is not used (row HR-12).
	Registration string `json:"registration"`
	Line         int    `json:"-"`
}

// EnvBase is one clients.env_bases entry: the value an unresolved client
// base expression holds per environment, and the environment the index
// links with (one per repository, row HR-21).
type EnvBase struct {
	// Expression is the stored base_expression of the calls, exactly.
	Expression   string     `json:"expression"`
	Environments []EnvValue `json:"environments"`
	Use          string     `json:"use"`
	Line         int        `json:"-"`
}

// EnvValue is one environment's value of an EnvBase.
type EnvValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// UsedValue is the value of the environment Use names.
func (b EnvBase) UsedValue() string {
	for _, e := range b.Environments {
		if e.Name == b.Use {
			return e.Value
		}
	}
	return ""
}

// LinkPath is the path the used value implies for links: a path value
// itself, and for an http(s) origin its path part ("/" when it has none),
// so an origin answer such as http://localhost:7860 links the calls that
// already carry the whole path. "" when the used value implies no valid
// path.
func (b EnvBase) LinkPath() string {
	return EnvBaseLinkPath(b.UsedValue())
}

// EnvBaseLinkPath is LinkPath for one value.
func EnvBaseLinkPath(v string) string {
	if ValidPrefixValue(v) {
		return v
	}
	if !originValue.MatchString(v) {
		return ""
	}
	rest := v[strings.Index(v, "://")+3:]
	path := "/"
	if i := strings.Index(rest, "/"); i >= 0 {
		path = rest[i:]
	}
	if path != "/" {
		path = strings.TrimRight(path, "/")
		if path == "" {
			path = "/"
		}
	}
	if !ValidPrefixValue(path) {
		return ""
	}
	return path
}

// Index input keys of the declarations (recorded only when set, as
// clients.wrappers: a version that did not know a key refused a file that
// set it).
const (
	RoutePrefixesInputKey = "routes.prefixes"
	EnvBasesInputKey      = "clients.env_bases"
	ExternalBasesInputKey = "clients.external_bases"
	ExampleBasesInputKey  = "clients.example_bases"
	RequestHelpersKey     = "clients.request_helpers"
	ServiceBasesInputKey  = "clients.service_bases"
	// DocsIncludeInputKey and DocsExcludeInputKey are the documentation
	// scope patterns (T124, ADR 0109).
	DocsIncludeInputKey = "docs.include"
	DocsExcludeInputKey = "docs.exclude"
)

// declarationKeys are the index-input declarations outside the Settings
// form, compared by DeclarationsChanged and CompareIndexInputs.
// services.folders is one only through what links by it (row ST-52).
var declarationKeys = []string{WrappersInputKey, RoutePrefixesInputKey, EnvBasesInputKey, ExternalBasesInputKey, ExampleBasesInputKey, RequestHelpersKey, ServiceBasesInputKey, ServiceFoldersKey, DocsIncludeInputKey, DocsExcludeInputKey, AcceptedFoldersKey}

// decodeExternalBases reads clients.external_bases: the base keys (an
// environment variable, a literal host or a base expression) the user
// declared external services, not in the project. The Go and Python
// outbound passes read it (row SI-D of the outbound claim contract).
func decodeExternalBases(n *yaml.Node) ([]string, error) {
	return decodeKeyList(n, "clients.external_bases")
}

// decodeKeyList reads a list of one-line keys (clients.external_bases,
// clients.example_bases: base keys; clients.request_helpers: a Go helper's
// name or a Python function's node identity). The Go and Python outbound
// passes read them at link time.
func decodeKeyList(n *yaml.Node, key string) ([]string, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s must be a list", key)
	}
	if len(n.Content) > maxDeclarations {
		return nil, fmt.Errorf("%s holds at most %d entries", key, maxDeclarations)
	}
	out := []string{}
	seen := map[string]bool{}
	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || item.Value == "" || len(item.Value) > 500 || strings.ContainsAny(item.Value, "\x00\r\n") {
			return nil, fmt.Errorf("line %d: a %s entry must be a nonempty one-line string", item.Line, key)
		}
		// A file an earlier version wrote may name the key with the
		// credential the stored one no longer holds (ADR 0122).
		value := secretclass.StoredText(item.Value)
		if seen[value] {
			return nil, fmt.Errorf("line %d: %s lists %s twice", item.Line, key, value)
		}
		seen[value] = true
		out = append(out, value)
	}
	return out, nil
}

// SetExternalBase adds a base key to clients.external_bases.
func SetExternalBase(data []byte, key string) ([]byte, error) {
	return SetListKey(data, ExternalBasesInputKey, key)
}

// SetListKey adds value to the key list section.key (one of the
// declarations decodeKeyList reads), creating it when absent.
func SetListKey(data []byte, key, value string) ([]byte, error) {
	section, leaf, _ := strings.Cut(key, ".")
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, section, leaf)
		if err != nil {
			return err
		}
		replaceOrAppend(list, str(value), func(n *yaml.Node) bool { return EntryField(n, "") == secretclass.StoredText(value) })
		return nil
	})
}

// RemoveDeclaration removes, from the list section.key, every entry for
// which match is true, and the list and section when they empty; an
// absent entry is an error (row HR-36: removing restores the question).
func RemoveDeclaration(data []byte, key string, match func(entry *yaml.Node) bool) ([]byte, error) {
	section, leaf, _ := strings.Cut(key, ".")
	return editConfig(data, func(root *yaml.Node) error {
		sec := mappingValue(root, section)
		var list *yaml.Node
		if sec != nil && sec.Kind == yaml.MappingNode {
			list = mappingValue(sec, leaf)
		}
		if list == nil || list.Kind != yaml.SequenceNode {
			return fmt.Errorf("%s declares nothing", key)
		}
		kept := list.Content[:0]
		removed := 0
		for _, n := range list.Content {
			if match(n) {
				removed++
				continue
			}
			kept = append(kept, n)
		}
		if removed == 0 {
			return fmt.Errorf("%s has no such entry", key)
		}
		list.Content = kept
		if len(list.Content) == 0 {
			removeKey(sec, leaf)
			if len(sec.Content) == 0 {
				removeKey(root, section)
			}
		}
		return nil
	})
}

// EntryField reads a string field of a declaration entry (a scalar
// entry's value for field "").
func EntryField(n *yaml.Node, field string) string {
	if field == "" {
		if n.Kind == yaml.ScalarNode {
			return secretclass.StoredText(n.Value)
		}
		return ""
	}
	return secretclass.StoredText(scalarField(n, field))
}

func canonicalList(list []string) []string {
	out := append([]string(nil), list...)
	sort.Strings(out)
	return out
}

var (
	envName      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	prefixValue  = regexp.MustCompile(`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`)
	originValue  = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*)?$`)
	hashValue    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	mountKeyForm = regexp.MustCompile(`^mount:[^\x00\r\n]+$`)
)

// ValidPrefixValue reports a routes.prefixes value: "/" (the hop adds
// nothing) or a path starting with "/", without a query, fragment, space
// or template syntax, not ending with "/".
func ValidPrefixValue(v string) bool {
	if v == "/" {
		return true
	}
	return prefixValue.MatchString(v) && !strings.HasSuffix(v, "/") && !strings.Contains(v, "//")
}

// ValidEnvBaseValue reports a clients.env_bases value: a path as
// ValidPrefixValue, or an http(s) origin with an optional path, without
// user information, query or fragment.
func ValidEnvBaseValue(v string) bool {
	return ValidPrefixValue(v) || originValue.MatchString(v)
}

func decodeRoutes(n *yaml.Node) (Routes, error) {
	var r Routes
	if n.Kind != yaml.MappingNode {
		return r, fmt.Errorf("routes must be a mapping")
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Value != "prefixes" {
			return r, fmt.Errorf("unknown routes key %s (expected prefixes)", k.Value)
		}
		if r.Prefixes != nil {
			return r, fmt.Errorf("duplicate routes key prefixes")
		}
		list, err := decodePrefixes(v)
		if err != nil {
			return r, err
		}
		r.Prefixes = list
	}
	return r, nil
}

func decodePrefixes(n *yaml.Node) ([]RoutePrefix, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("routes.prefixes must be a list")
	}
	if len(n.Content) > maxDeclarations {
		return nil, fmt.Errorf("routes.prefixes holds at most %d entries", maxDeclarations)
	}
	out := []RoutePrefix{}
	seen := map[string]int{}
	for _, item := range n.Content {
		fields, err := stringFields(item, "routes.prefixes", []string{"hop", "value", "registration"}, nil)
		if err != nil {
			return nil, err
		}
		p := RoutePrefix{Hop: fields["hop"], Value: fields["value"], Registration: fields["registration"], Line: item.Line}
		switch {
		case !mountKeyForm.MatchString(p.Hop):
			return nil, fmt.Errorf("line %d: routes.prefixes hop %q is not a mount key (mount:<file>#<function> <hop>)", item.Line, p.Hop)
		case !ValidPrefixValue(p.Value):
			return nil, fmt.Errorf("line %d: routes.prefixes value %q must be / or a path starting with / (no trailing /, query or template)", item.Line, p.Value)
		case !hashValue.MatchString(p.Registration):
			return nil, fmt.Errorf("line %d: routes.prefixes registration must be sha256:<64 hex digits>", item.Line)
		}
		if at, dup := seen[p.Hop]; dup {
			return nil, fmt.Errorf("line %d: routes.prefixes declares %s again (first at line %d)", item.Line, p.Hop, at)
		}
		seen[p.Hop] = item.Line
		out = append(out, p)
	}
	return out, nil
}

func decodeEnvBases(n *yaml.Node) ([]EnvBase, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("clients.env_bases must be a list")
	}
	if len(n.Content) > maxDeclarations {
		return nil, fmt.Errorf("clients.env_bases holds at most %d entries", maxDeclarations)
	}
	out := []EnvBase{}
	seen := map[string]int{}
	for _, item := range n.Content {
		var envNode *yaml.Node
		fields, err := stringFields(item, "clients.env_bases", []string{"expression", "use"}, map[string]**yaml.Node{"environments": &envNode})
		if err != nil {
			return nil, err
		}
		b := EnvBase{Expression: secretclass.StoredText(fields["expression"]), Use: fields["use"], Line: item.Line}
		if len(b.Expression) > 500 || strings.ContainsAny(b.Expression, "\x00\r\n") {
			return nil, fmt.Errorf("line %d: clients.env_bases expression must be one line of at most 500 bytes", item.Line)
		}
		if envNode == nil || envNode.Kind != yaml.MappingNode || len(envNode.Content) == 0 {
			return nil, fmt.Errorf("line %d: clients.env_bases environments must be a nonempty mapping of environment name to base", item.Line)
		}
		names := map[string]bool{}
		for j := 0; j+1 < len(envNode.Content); j += 2 {
			ek, ev := envNode.Content[j], envNode.Content[j+1]
			if ek.Kind != yaml.ScalarNode || ek.Tag != "!!str" || !envName.MatchString(ek.Value) {
				return nil, fmt.Errorf("line %d: clients.env_bases environment name %q must be lower-case letters, digits, - or _", ek.Line, ek.Value)
			}
			if names[ek.Value] {
				return nil, fmt.Errorf("line %d: duplicate environment %s", ek.Line, ek.Value)
			}
			names[ek.Value] = true
			if ev.Kind != yaml.ScalarNode || ev.Tag != "!!str" || !ValidEnvBaseValue(ev.Value) {
				return nil, fmt.Errorf("line %d: clients.env_bases value of %s must be a path starting with / or an http(s) origin, without a query or user information", ev.Line, ek.Value)
			}
			b.Environments = append(b.Environments, EnvValue{Name: ek.Value, Value: ev.Value})
		}
		if !names[b.Use] {
			return nil, fmt.Errorf("line %d: clients.env_bases use %q must name one of its environments", item.Line, b.Use)
		}
		if at, dup := seen[b.Expression]; dup {
			return nil, fmt.Errorf("line %d: clients.env_bases declares %s again (first at line %d)", item.Line, b.Expression, at)
		}
		seen[b.Expression] = item.Line
		out = append(out, b)
	}
	return out, nil
}

// stringFields reads a mapping whose keys are exactly want (string values)
// plus the keys of nodes (any value): unknown, duplicate and missing keys
// are errors.
func stringFields(n *yaml.Node, section string, want []string, nodes map[string]**yaml.Node) (map[string]string, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: a %s entry must be a mapping with %s", n.Line, section, strings.Join(append(append([]string{}, want...), sortedNodeKeys(nodes)...), ", "))
	}
	out := map[string]string{}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return nil, fmt.Errorf("line %d: %s keys must be strings", k.Line, section)
		}
		if seen[k.Value] {
			return nil, fmt.Errorf("line %d: duplicate key %s", k.Line, k.Value)
		}
		seen[k.Value] = true
		if p, ok := nodes[k.Value]; ok {
			*p = v
			continue
		}
		known := false
		for _, w := range want {
			known = known || w == k.Value
		}
		if !known {
			return nil, fmt.Errorf("line %d: unknown %s key %s", k.Line, section, k.Value)
		}
		if v.Kind != yaml.ScalarNode || v.Tag != "!!str" || v.Value == "" {
			return nil, fmt.Errorf("line %d: %s %s must be a nonempty string", v.Line, section, k.Value)
		}
		out[k.Value] = v.Value
	}
	for _, w := range append(append([]string{}, want...), sortedNodeKeys(nodes)...) {
		if !seen[w] {
			return nil, fmt.Errorf("line %d: %s entry is missing %s", n.Line, section, w)
		}
	}
	return out, nil
}

func sortedNodeKeys(m map[string]**yaml.Node) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Writers. Each returns graphvein.yaml text (nil data: no file yet) with
// one declaration set: the entry with the same anchor is replaced, else one
// is appended; sections are created when absent. Like the path value
// writer, yaml.v3 re-encodes the document (comments kept, two-space
// indentation); the guarded edit's preview shows the diff and any lost
// comment, and the caller validates the result with Parse.

// SetRoutePrefix declares the prefix of hop.
func SetRoutePrefix(data []byte, p RoutePrefix) ([]byte, error) {
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "routes", "prefixes")
		if err != nil {
			return err
		}
		item := mappingNode("hop", str(p.Hop), "value", str(p.Value), "registration", str(p.Registration))
		replaceOrAppend(list, item, func(n *yaml.Node) bool { return scalarField(n, "hop") == p.Hop })
		return nil
	})
}

// SetEnvBase declares the bases of an expression.
func SetEnvBase(data []byte, b EnvBase) ([]byte, error) {
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "clients", "env_bases")
		if err != nil {
			return err
		}
		envs := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, e := range b.Environments {
			envs.Content = append(envs.Content, str(e.Name), str(e.Value))
		}
		item := mappingNode("expression", str(b.Expression), "environments", envs, "use", str(b.Use))
		replaceOrAppend(list, item, func(n *yaml.Node) bool { return EntryField(n, "expression") == secretclass.StoredText(b.Expression) })
		return nil
	})
}

// SetClientWrapper declares a function an HTTP client wrapper (ADR 0097).
func SetClientWrapper(data []byte, w ClientWrapper) ([]byte, error) {
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "clients", "wrappers")
		if err != nil {
			return err
		}
		url := intNode(w.URL.Argument)
		if w.URL.Attribute != "" {
			url = mappingNode("attribute", str(w.URL.Attribute))
		} else if w.URL.Property != "" {
			url = mappingNode("argument", intNode(w.URL.Argument), "property", str(w.URL.Property))
		}
		var method *yaml.Node
		switch {
		case w.Method.Argument != nil:
			arg := mappingNode("argument", intNode(w.Method.Argument.Argument))
			if w.Method.Argument.Attribute != "" {
				arg = mappingNode("attribute", str(w.Method.Argument.Attribute))
			} else if w.Method.Argument.Property != "" {
				arg.Content = append(arg.Content, str("property"), str(w.Method.Argument.Property))
			}
			arg.Content = append(arg.Content, str("default"), str(w.Method.Default))
			method = arg
		default:
			method = str(w.Method.Fixed)
		}
		item := mappingNode("module", str(w.Module), "function", str(w.Function), "url", url, "method", method)
		if w.Prefix != "" {
			item.Content = append(item.Content, str("prefix"), str(w.Prefix))
		}
		replaceOrAppend(list, item, func(n *yaml.Node) bool {
			return scalarField(n, "module") == w.Module && scalarField(n, "function") == w.Function
		})
		// Two entries for one function are both unused (row UD-C3): the one
		// written now is the only one left.
		found := false
		list.Content = slices.DeleteFunc(list.Content, func(n *yaml.Node) bool {
			if scalarField(n, "module") != w.Module || scalarField(n, "function") != w.Function {
				return false
			}
			again := found
			found = true
			return again
		})
		return nil
	})
}

func intNode(i int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(i)}
}

func mappingNode(kv ...any) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for i := 0; i+1 < len(kv); i += 2 {
		m.Content = append(m.Content, str(kv[i].(string)), kv[i+1].(*yaml.Node))
	}
	return m
}

func scalarField(n *yaml.Node, key string) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	if v := mappingValue(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

func replaceOrAppend(list, item *yaml.Node, same func(*yaml.Node) bool) {
	for i, n := range list.Content {
		if same(n) {
			item.HeadComment, item.LineComment, item.FootComment = n.HeadComment, n.LineComment, n.FootComment
			list.Content[i] = item
			return
		}
	}
	list.Content = append(list.Content, item)
}

// declarationList is the section.key list of root, created when absent.
func declarationList(root *yaml.Node, section, key string) (*yaml.Node, error) {
	sec := mappingValue(root, section)
	if sec == nil {
		sec = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content, str(section), sec)
	}
	if sec.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: %s must be a mapping", sec.Line, section)
	}
	list := mappingValue(sec, key)
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		sec.Content = append(sec.Content, str(key), list)
	}
	if list.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("line %d: %s.%s must be a list", list.Line, section, key)
	}
	return list, nil
}

// canonicalPrefixes and canonicalEnvBases are the order-free forms of the
// declarations an index run records (lines left out).
func canonicalPrefixes(list []RoutePrefix) []RoutePrefix {
	out := append([]RoutePrefix(nil), list...)
	for i := range out {
		out[i].Line = 0
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hop < out[j].Hop })
	return out
}

func canonicalEnvBases(list []EnvBase) []EnvBase {
	out := make([]EnvBase, 0, len(list))
	for _, b := range list {
		b.Line = 0
		b.Environments = append([]EnvValue(nil), b.Environments...)
		sort.Slice(b.Environments, func(i, j int) bool { return b.Environments[i].Name < b.Environments[j].Name })
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Expression < out[j].Expression })
	return out
}

// ServiceBase is one clients.service_bases entry: a base key (as
// clients.external_bases names it) the user declared to be one of the
// project's own services. Service is `compose:<service>` (a Compose
// service of this repository's files), `kubernetes:<namespace>/<name>` (a
// Kubernetes Service of its plain manifests), `named:<name>` (a free name
// of services.folders) or `member:<repository>` (a project member, linked
// by the project pass).
type ServiceBase struct {
	Base    string `json:"base"`
	Service string `json:"service"`
	Line    int    `json:"-"`
}

// Service value prefixes of clients.service_bases.
const (
	ServiceCompose    = "compose:"
	ServiceKubernetes = "kubernetes:"
	ServiceMember     = "member:"
	// ServiceNamed is a free name of services.folders (row HR-47).
	ServiceNamed = "named:"
)

// ValidServiceValue reports a clients.service_bases service value.
func ValidServiceValue(v string) bool {
	if len(v) > 300 || strings.ContainsAny(v, "\x00\r\n \t") {
		return false
	}
	if name, ok := strings.CutPrefix(v, ServiceNamed); ok {
		return ServiceNameProblem(name) == ""
	}
	for _, p := range []string{ServiceCompose, ServiceKubernetes, ServiceMember} {
		if rest, ok := strings.CutPrefix(v, p); ok && rest != "" {
			if p == ServiceKubernetes {
				ns, name, ok := strings.Cut(rest, "/")
				return ok && ns != "" && name != "" && !strings.Contains(name, "/")
			}
			return !strings.Contains(rest, "/") || p == ServiceMember
		}
	}
	return false
}

func decodeServiceBases(n *yaml.Node) ([]ServiceBase, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("clients.service_bases must be a list")
	}
	if len(n.Content) > maxDeclarations {
		return nil, fmt.Errorf("clients.service_bases holds at most %d entries", maxDeclarations)
	}
	out := []ServiceBase{}
	seen := map[string]int{}
	for _, item := range n.Content {
		fields, err := stringFields(item, "clients.service_bases", []string{"base", "service"}, nil)
		if err != nil {
			return nil, err
		}
		b := ServiceBase{Base: secretclass.StoredText(fields["base"]), Service: fields["service"], Line: item.Line}
		if b.Base == "" || len(b.Base) > 500 || strings.ContainsAny(b.Base, "\x00\r\n") {
			return nil, fmt.Errorf("line %d: clients.service_bases base must be a nonempty line of at most 500 bytes", item.Line)
		}
		if !ValidServiceValue(b.Service) {
			return nil, fmt.Errorf("line %d: clients.service_bases service must be compose:<service>, kubernetes:<namespace>/<name>, named:<name> or member:<repository>", item.Line)
		}
		if at, dup := seen[b.Base]; dup {
			return nil, fmt.Errorf("line %d: clients.service_bases declares %s again (first at line %d)", item.Line, b.Base, at)
		}
		seen[b.Base] = item.Line
		out = append(out, b)
	}
	return out, nil
}

// SetServiceBase declares a base key one of the project's services
// (clients.service_bases), replacing an entry of the same base.
func SetServiceBase(data []byte, b ServiceBase) ([]byte, error) {
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "clients", "service_bases")
		if err != nil {
			return err
		}
		item := mappingNode("base", str(b.Base), "service", str(b.Service))
		replaceOrAppend(list, item, func(n *yaml.Node) bool { return EntryField(n, "base") == secretclass.StoredText(b.Base) })
		return nil
	})
}

func canonicalServiceBases(list []ServiceBase) []ServiceBase {
	out := append([]ServiceBase(nil), list...)
	for i := range out {
		out[i].Line = 0
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Base < out[j].Base })
	return out
}
