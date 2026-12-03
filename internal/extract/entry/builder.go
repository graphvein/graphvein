package entry

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Builder makes the cli_command and mcp_tool records of one pass. Every
// claim of a family goes through it, so the identity rule (EF-1, EF-2,
// EF-3), the attribute vocabularies, the edges (EF-4..EF-7), the test scope
// (EF-8) and the version basis (EF-9) are the same for every family. A
// record whose values are outside the vocabularies is refused with a
// diagnostic (EF-11), never stored.
//
// A pass must call the builder in source order within a file: repeated
// names take @2, @3 in call order (EF-3).
type Builder struct {
	tests testscope.Rules
	nodes []contract.Node
	edges []contract.Edge
	diags []contract.Diagnostic
	// seen counts the qualified names of each file for the @n suffix.
	seen map[string]int
	// kinds maps an identity this builder made to its kind, so an edge
	// between two of its records is checked.
	kinds map[string]string
}

// NewBuilder returns an empty builder applying the test rules.
func NewBuilder(tests testscope.Rules) *Builder {
	return &Builder{tests: tests, seen: map[string]int{}, kinds: map[string]string{}}
}

// Site is where a registration is written: its file, the enclosing
// emitted owner (identity and qualified name, both empty at file level),
// the span of the registration and the content hash of that span.
type Site struct {
	File      string
	Owner     string
	OwnerName string
	Span      contract.Span
	Hash      string
}

// Handler is how a command or tool is handled: Kind is one of
// HandlerKinds; Identity is the handler function's or method's node
// identity, set exactly when Kind is HandlerFunction.
type Handler struct {
	Kind     string
	Identity string
}

// Command is one proven command of a command-line program (row EF-1).
type Command struct {
	Site
	// Row is the family's contract row that claims the command; it is
	// reported to the tag hook.
	Row string
	// Path is the command names below the program, in order; empty for
	// the root command.
	Path      []string
	Framework string
	// Program is the program name when proven ("" when not).
	Program                         string
	Aliases                         []string
	Hidden, Deprecated, Conditional bool
	// Runnable is false when the framework runs nothing for the command.
	Runnable bool
	Handler  Handler
	// VersionBasis is set only when the row is version-dependent.
	VersionBasis string
	// Extra holds the family's own attributes from its contract table
	// (shadowed, default_commands, matching_unread, ...). A key the
	// builder sets itself is refused.
	Extra map[string]any
}

// Tool is one proven tool name of an MCP server (row EF-2).
type Tool struct {
	Site
	Row     string
	Name    string
	Library string
	Title   string
	// ReadOnly and Destructive are set only from literals (nil: not
	// known).
	ReadOnly, Destructive *bool
	Conditional           bool
	Handler               Handler
	// ServedNames lists the names the tool is served under through a
	// proven composition (Q12); nil when only its own name is known.
	ServedNames []string
	// Served is nil unless the family proves whether a server serves the
	// tool (rmcp routers).
	Served *bool
	// RuntimeChanged marks a literal run-time change of the tool table.
	RuntimeChanged bool
	Tags           []string
	Task           bool
	VersionBasis   string
	Extra          map[string]any
}

// builderKeys are the attributes the builder writes itself.
var builderKeys = map[string]bool{
	"framework": true, "library": true, "name": true, "path": true, "program": true, "aliases": true, "hidden": true,
	"deprecated": true, "runnable": true, "handler": true, "handler_identity": true, "conditional": true, "scope": true,
	"version_basis": true, "title": true, "read_only": true, "destructive": true, "served_names": true, "served": true,
	"runtime_changed": true, "tags": true, "task": true, "transport": true,
}

// Command adds one cli_command node with its contains edge and, for a
// function handler, its exposes_cli_command edge. It returns the node's
// identity, or "" when the record was refused.
func (b *Builder) Command(c Command) string {
	label := "CLI"
	if len(c.Path) > 0 {
		label += " " + strings.Join(c.Path, " ")
	}
	problem := b.checkSite(c.Site, c.Row)
	switch {
	case problem != "":
	case !slices.Contains(Frameworks, c.Framework):
		problem = fmt.Sprintf("framework %q is not in the vocabulary", c.Framework)
	case slices.ContainsFunc(c.Path, func(p string) bool { return p == "" }):
		problem = "an empty command name in the path"
	default:
		problem = checkCommon(c.Handler, c.VersionBasis, c.Extra)
	}
	if problem != "" {
		b.refuse(c.Site, KindCommand, label, problem)
		return ""
	}
	tag("EF-1")
	name := ""
	if len(c.Path) > 0 {
		name = c.Path[len(c.Path)-1]
	}
	attrs := map[string]any{
		"transport": TransportCLI, "framework": c.Framework, "name": nullable(name), "path": list(c.Path),
		"program": nullable(c.Program), "aliases": list(c.Aliases), "hidden": c.Hidden, "deprecated": c.Deprecated,
		"runnable": c.Runnable, "conditional": c.Conditional,
	}
	b.common(attrs, c.Handler, c.VersionBasis, c.Extra)
	return b.emit(KindCommand, c.Site, label, c.Row, attrs, c.Handler, EdgeExposesCommand)
}

// Tool adds one mcp_tool node with its contains edge and, for a function
// handler, its exposes_tool edge. It returns the node's identity, or ""
// when the record was refused.
func (b *Builder) Tool(t Tool) string {
	label := "TOOL " + t.Name
	problem := b.checkSite(t.Site, t.Row)
	switch {
	case problem != "":
	case t.Name == "":
		problem = "an empty tool name"
	case !slices.Contains(Libraries, t.Library):
		problem = fmt.Sprintf("library %q is not in the vocabulary", t.Library)
	default:
		problem = checkCommon(t.Handler, t.VersionBasis, t.Extra)
	}
	if problem != "" {
		b.refuse(t.Site, KindTool, label, problem)
		return ""
	}
	tag("EF-2")
	attrs := map[string]any{
		"transport": TransportMCP, "library": t.Library, "name": t.Name, "title": nullable(t.Title),
		"conditional": t.Conditional, "runtime_changed": t.RuntimeChanged, "task": t.Task,
	}
	if t.ReadOnly != nil {
		attrs["read_only"] = *t.ReadOnly
	}
	if t.Destructive != nil {
		attrs["destructive"] = *t.Destructive
	}
	if t.ServedNames != nil {
		attrs["served_names"] = list(t.ServedNames)
	}
	if t.Served != nil {
		attrs["served"] = *t.Served
	}
	if len(t.Tags) > 0 {
		attrs["tags"] = list(t.Tags)
	}
	b.common(attrs, t.Handler, t.VersionBasis, t.Extra)
	return b.emit(KindTool, t.Site, label, t.Row, attrs, t.Handler, EdgeExposesTool)
}

// Subcommand adds the has_subcommand edge from parent to child (row
// EF-5), both cli_command identities this builder returned, with the
// registration site of the child as evidence. It reports false when
// either end is not such a command.
func (b *Builder) Subcommand(parent, child, file string, span contract.Span) bool {
	if b.kinds[parent] != KindCommand || b.kinds[child] != KindCommand || parent == child {
		return false
	}
	tag("EF-5")
	b.edges = append(b.edges, facts.Edge(EdgeSubcommand, parent, child, file, span))
	return true
}

// Diagnose records one diagnostic of the shared codes (row EF-10); a code
// outside DiagnosticCodes is refused (false).
func (b *Builder) Diagnose(file, severity, code, message string) bool {
	if !slices.Contains(DiagnosticCodes, code) || message == "" || file != "" && !contract.ValidPath(file, false) || (severity != "info" && severity != "warning" && severity != "error") {
		return false
	}
	tag("EF-10")
	b.diags = append(b.diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: severity, Code: code, Message: message})
	return true
}

// Tag reports that a family's row ran for a form that claims nothing (a
// refusal, an unknown or the default), so the contract test sees it.
func (b *Builder) Tag(row string) { tag(row) }

// Output returns the records in the order they were made.
func (b *Builder) Output() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	return b.nodes, b.edges, b.diags
}

func (b *Builder) checkSite(s Site, row string) string {
	switch {
	case row == "":
		return "no contract row"
	case !contract.ValidPath(s.File, false):
		return fmt.Sprintf("file %q is not a repository path", s.File)
	case s.Hash == "":
		return "no content hash"
	case s.Owner == "" && s.OwnerName != "", s.Owner != "" && s.OwnerName == "":
		return "owner identity and owner name must be given together"
	case s.Span.StartLine < 1 || s.Span.EndLine < s.Span.StartLine:
		return "no source span"
	}
	return ""
}

func checkCommon(h Handler, basis string, extra map[string]any) string {
	switch {
	case !slices.Contains(HandlerKinds, h.Kind):
		return fmt.Sprintf("handler kind %q is not in the vocabulary", h.Kind)
	case (h.Kind == HandlerFunction) != (h.Identity != ""):
		return "a handler identity is given exactly for a function handler"
	case basis != "" && !slices.Contains(VersionBases, basis):
		return fmt.Sprintf("version basis %q is not in the vocabulary", basis)
	}
	if h.Identity != "" {
		if _, _, _, err := contract.ParseIdentity(h.Identity); err != nil {
			return fmt.Sprintf("handler identity %q is not canonical", h.Identity)
		}
	}
	for k := range extra {
		if builderKeys[k] {
			return fmt.Sprintf("attribute %q is the builder's own", k)
		}
	}
	return ""
}

// common writes the handler, version basis and family attributes.
func (b *Builder) common(attrs map[string]any, h Handler, basis string, extra map[string]any) {
	attrs["handler"] = h.Kind
	attrs["handler_identity"] = nullable(h.Identity)
	if basis != "" {
		tag("EF-9")
		attrs["version_basis"] = basis
	}
	for k, v := range extra {
		attrs[k] = v
	}
}

// emit appends the node, its contains edge (EF-7) and its exposes edge.
func (b *Builder) emit(kind string, s Site, label, row string, attrs map[string]any, h Handler, expose string) string {
	tag(row)
	qualified := facts.Join(s.OwnerName, label)
	key := s.File + "\x00" + qualified
	b.seen[key]++
	if n := b.seen[key]; n > 1 {
		tag("EF-3")
		qualified += fmt.Sprintf("@%d", n)
		label += fmt.Sprintf("@%d", n)
	}
	if testscope.Classify(s.File, b.tests) == testscope.Test {
		tag("EF-8")
		attrs["scope"] = "test"
	}
	identity := facts.ID(kind, s.File, qualified)
	span := s.Span
	b.nodes = append(b.nodes, contract.Node{Type: "node", Kind: kind, Level: 4, Identity: identity, Name: label, QualifiedName: qualified,
		File: s.File, Span: &span, ContentHash: s.Hash, Attributes: attrs})
	b.kinds[identity] = kind
	owner := s.Owner
	if owner == "" {
		owner = facts.ID("file", s.File, s.File)
	}
	tag("EF-7")
	b.edges = append(b.edges, facts.Edge("contains", owner, identity, s.File, span))
	if h.Kind == HandlerFunction {
		if kind == KindCommand {
			tag("EF-4")
		} else {
			tag("EF-6")
		}
		b.edges = append(b.edges, facts.Edge(expose, h.Identity, identity, s.File, span))
	}
	return identity
}

// refuse records a refused record (EF-11).
func (b *Builder) refuse(s Site, kind, label, problem string) {
	tag("EF-11")
	file := s.File
	if !contract.ValidPath(file, false) {
		file = ""
	}
	b.diags = append(b.diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "warning", Code: CodeRecordRefused,
		Message: fmt.Sprintf("%s %q was not stored: %s", kind, label, problem)})
}

// nullable is nil for "", else the string.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// list is a stored list ([]any) of the strings, never nil.
func list(items []string) []any {
	out := make([]any, 0, len(items))
	for _, s := range items {
		out = append(out, s)
	}
	return out
}
