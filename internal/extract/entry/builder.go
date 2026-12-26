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
	// inferred maps the identity of an inferred record this builder made
	// to its edge confidence, so an edge with an inferred end is inferred.
	inferred map[string]float64
	// factTier makes this builder's run the fact tier: no assumption set
	// of any family is admitted, whatever the tables or the test override
	// say (admitted). Link runs a pass once more with it to split the
	// records (row EF-18).
	factTier bool
	// held are the registration sites records rest on beside their own
	// (Hold), registrations what the pass's files register (row EF-19).
	held          map[string]bool
	registrations registrationSet
}

// admitted returns the band a family's records resting on the sets carry
// and whether the sets are admitted for this builder's run: never in the
// fact run, else as inferredConfidence decides from the table.
func (b *Builder) admitted(table []InferredFamily, family string, sets ...string) (inferredBand, bool) {
	if b.factTier {
		return inferredBand{}, false
	}
	return inferredConfidence(table, family, sets...)
}

// NewBuilder returns an empty builder applying the test rules.
func NewBuilder(tests testscope.Rules) *Builder {
	return &Builder{tests: tests, seen: map[string]int{}, kinds: map[string]string{}, inferred: map[string]float64{}}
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

// Inference makes a record inferred (rows EF-13..EF-16): a record that
// holds only under the named assumptions (Assumptions). The zero value is
// a fact record.
type Inference struct {
	// Assumes lists the assumption ids the record rests on; empty for a
	// fact record. An id outside Assumptions refuses the record (EF-11).
	Assumes []string
	// VersionRead is the audited release the record was read at,
	// "<module>@<release>": set exactly when Assumes names EA-2.
	VersionRead string
	// ReleasesRead lists, for a record resting on the releases of more
	// than one library read under EA-2 (a tool a command's handler starts:
	// the SDK's and the command library's), every one of them as
	// "<module>@<release>", VersionRead among them (developer decision
	// 2026-12-09); empty otherwise.
	ReleasesRead []string
	// Confidence is the confidence of the record's edges, from the
	// family's inferred tier table: above 0 and below 1.
	Confidence float64
	// Evidence is the record's evidence band (EvidenceChecked,
	// EvidenceLimited, EvidenceUnchecked: the weakest of its sets) and
	// Adjudicated the number of adjudicated claims that band rests on
	// (row EF-17).
	Evidence    string
	Adjudicated int
}

// Command is one proven command of a command-line program (row EF-1).
type Command struct {
	Site
	Inference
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
	Inference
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
	"runtime_changed": true, "tags": true, "task": true, "transport": true, "tier": true, "assumes": true, "version_read": true,
	"releases_read": true, "evidence": true, "adjudicated": true, RefinementKey: true,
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
	if problem == "" {
		problem = checkInference(c.Inference)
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
		"program": nullable(c.Program), "conditional": c.Conditional,
	}
	// Unknown is absent, never a default (EF-1): a fact the family marks
	// unknown is not stored, so no reader takes the zero value for a fact.
	if !marked(c.Extra, "aliases_unknown") {
		attrs["aliases"] = list(c.Aliases)
	}
	if !marked(c.Extra, "hidden_unknown") {
		attrs["hidden"] = c.Hidden
	}
	if !marked(c.Extra, "deprecated_unknown") {
		attrs["deprecated"] = c.Deprecated
	}
	if !marked(c.Extra, "runnable_unknown") {
		attrs["runnable"] = c.Runnable
	}
	b.common(attrs, c.Handler, c.VersionBasis, c.Extra)
	b.tier(attrs, c.Inference)
	return b.emit(KindCommand, c.Site, label, c.Row, attrs, c.Handler, EdgeExposesCommand, c.Inference)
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
	if problem == "" {
		problem = checkInference(t.Inference)
	}
	if problem != "" {
		b.refuse(t.Site, KindTool, label, problem)
		return ""
	}
	tag("EF-2")
	attrs := map[string]any{
		"transport": TransportMCP, "library": t.Library, "name": t.Name, "title": nullable(t.Title),
		"conditional": t.Conditional, "task": t.Task,
	}
	// As EF-1: a family that cannot prove whether the tool table changes
	// at run time marks runtime_changed_unknown, and no false is stored.
	if !marked(t.Extra, "runtime_changed_unknown") {
		attrs["runtime_changed"] = t.RuntimeChanged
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
	b.tier(attrs, t.Inference)
	return b.emit(KindTool, t.Site, label, t.Row, attrs, t.Handler, EdgeExposesTool, t.Inference)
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
	e := facts.Edge(EdgeSubcommand, parent, child, file, span)
	// An edge is never more certain than its weaker end (EF-16).
	pc, pInferred := b.inferred[parent]
	cc, cInferred := b.inferred[child]
	if pInferred || cInferred {
		tag("EF-16")
		e.Provenance, e.Confidence = "inferred", 1.0
		if pInferred {
			e.Confidence = pc
		}
		if cInferred && cc < e.Confidence {
			e.Confidence = cc
		}
	}
	b.edges = append(b.edges, e)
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

// checkInference checks an inferred record's assumptions (EF-13..EF-15);
// a fact record must carry none of the inferred fields.
func checkInference(in Inference) string {
	if len(in.Assumes) == 0 {
		if in.VersionRead != "" || len(in.ReleasesRead) > 0 || in.Confidence != 0 || in.Evidence != "" || in.Adjudicated != 0 {
			return "a fact record carries a version read, a confidence or an evidence band"
		}
		return ""
	}
	ea2 := false
	for i, id := range in.Assumes {
		if _, ok := AssumptionText(id); !ok {
			return fmt.Sprintf("assumption %q is not in the list", id)
		}
		if slices.Contains(in.Assumes[:i], id) {
			return fmt.Sprintf("assumption %q is named twice", id)
		}
		ea2 = ea2 || id == "EA-2"
	}
	// The release follows the last "@": a scoped npm name
	// (`@modelcontextprotocol/server@2.4.0`) starts with one.
	module, release, ok := "", "", false
	if i := strings.LastIndex(in.VersionRead, "@"); i >= 0 {
		module, release, ok = in.VersionRead[:i], in.VersionRead[i+1:], true
	}
	switch {
	case ea2 && (!ok || module == "" || release == "" || strings.ContainsAny(in.VersionRead, " \t")):
		return fmt.Sprintf("EA-2 without a version read (%q)", in.VersionRead)
	case !ea2 && (in.VersionRead != "" || len(in.ReleasesRead) > 0):
		return "a version read without EA-2"
	case len(in.ReleasesRead) == 1 || len(in.ReleasesRead) > 1 && !slices.Contains(in.ReleasesRead, in.VersionRead):
		return fmt.Sprintf("releases read %q: more than one, the version read among them", in.ReleasesRead)
	case !(in.Confidence > 0 && in.Confidence < 1):
		return fmt.Sprintf("confidence %v of an inferred record is not between 0 and 1", in.Confidence)
	case EvidenceRank(in.Evidence) > EvidenceRank(EvidenceUnchecked) || in.Adjudicated < 0:
		return fmt.Sprintf("evidence band %q (%d adjudicated) is not one of checked, limited, unchecked", in.Evidence, in.Adjudicated)
	}
	return ""
}

// tier writes an inferred record's tier, assumptions (in id order) and
// version read (EF-13..EF-15). A fact record stores no tier attribute: a
// record without one is a fact (EF-13).
func (b *Builder) tier(attrs map[string]any, in Inference) {
	if len(in.Assumes) == 0 {
		return
	}
	tag("EF-13")
	attrs["tier"] = TierInferred
	ids := slices.Clone(in.Assumes)
	slices.Sort(ids)
	tag("EF-14")
	attrs["assumes"] = list(ids)
	if in.VersionRead != "" {
		tag("EF-15")
		attrs["version_read"] = in.VersionRead
	}
	if len(in.ReleasesRead) > 1 {
		// One entry per library whose release EA-2 reads (EF-15).
		var rel []any
		for _, r := range in.ReleasesRead {
			i := strings.LastIndex(r, "@")
			rel = append(rel, map[string]any{"library": r[:i], "release": r[i+1:]})
		}
		attrs["releases_read"] = rel
	}
	tag("EF-17")
	attrs["evidence"] = in.Evidence
	attrs["adjudicated"] = in.Adjudicated
}

// emit appends the node, its contains edge (EF-7) and its exposes edge.
func (b *Builder) emit(kind string, s Site, label, row string, attrs map[string]any, h Handler, expose string, in Inference) string {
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
	if len(in.Assumes) > 0 {
		b.inferred[identity] = in.Confidence
	}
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
		e := facts.Edge(expose, h.Identity, identity, s.File, span)
		if len(in.Assumes) > 0 {
			// The handler edge of an inferred record holds under the
			// record's assumptions (EF-16).
			tag("EF-16")
			e.Provenance, e.Confidence = "inferred", in.Confidence
		}
		b.edges = append(b.edges, e)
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

// marked reports a family attribute set to true: an `_unknown` marker
// that withholds the builder's own field of the same fact.
func marked(extra map[string]any, key string) bool {
	v, ok := extra[key].(bool)
	return ok && v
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
