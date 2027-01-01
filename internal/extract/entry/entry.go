// Package entry links the entry points a repository is entered by from
// outside that are not HTTP routes (T104, ADR 0103): the commands of
// command-line programs (cli_command nodes) and the tools of MCP servers
// (mcp_tool nodes), with the handler edges exposes_cli_command and
// exposes_tool and the command tree edge has_subcommand.
//
// The package is shared by every language family. This file and builder.go
// hold what every family needs (the kinds, the identity rule, the attribute
// vocabularies, the shared diagnostic codes, the record builders and the
// contract-row hook; claim rows EF-1..EF-12 of
// docs/contract/claims/entry-points.md). Each family reads its own cached
// syntax in its own pass file (pass_typescript.go, pass_python.go,
// pass_go.go, pass_rust.go, pass_declared.go) and claims only through a
// Builder, so the families never edit each other's files.
//
// Callers are not modelled: shells, scripts and MCP clients invoke these
// entry points from outside the repository, so no call node or call edge
// is ever made for them and no view reports one as "never called".
package entry

import (
	"fmt"
	"log/slog"
	"runtime/debug"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/lang/rust"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Node and edge kinds (ADR 0103). They are extensible kinds within
// contract v1 (docs/contract/v1.md), so contract_version stays 1.
const (
	KindCommand = "cli_command"
	KindTool    = "mcp_tool"
	// EdgeExposesCommand runs from the handler function or method to the
	// cli_command it handles.
	EdgeExposesCommand = "exposes_cli_command"
	// EdgeSubcommand runs from a parent cli_command to a child one.
	EdgeSubcommand = "has_subcommand"
	// EdgeExposesTool runs from the handler function or method to the
	// mcp_tool it handles.
	EdgeExposesTool = "exposes_tool"
)

// API transports of the two node kinds (the API view's transport names).
const (
	TransportCLI = "cli"
	TransportMCP = "mcp"
)

// familyTransports holds, per merged language family, the transports its
// pass claims records for (MarkTransportRead). A family that is not
// merged (ADR 0103 Revision 3; Revision 4 merges Go) claims no command or
// tool, so the views must not read the absence of its records as "none".
var (
	familyMu         sync.Mutex
	familyTransports = map[string]map[string]bool{}
	// familyRead is the union of familyTransports, read without a lock.
	familyRead atomic.Pointer[map[string]bool]
)

// transportsRead, when set, replaces the families' union (tests only,
// SetTransportsRead).
var transportsRead atomic.Pointer[map[string]bool]

// MarkTransportRead declares that the merged language family's pass
// (family: "go", "typescript", "python", "rust" or "declared") claims the
// records of the given transports (TransportCLI, TransportMCP). A family
// calls it once from an init function in its pass file when it merges,
// so the merge is the single switch that turns the views' "not
// extracted" answers back into counts. A transport outside the two is a
// programming error and panics at init, before anything is served.
func MarkTransportRead(family string, transports ...string) {
	familyMu.Lock()
	defer familyMu.Unlock()
	set := familyTransports[family]
	if set == nil {
		set = map[string]bool{}
		familyTransports[family] = set
	}
	for _, t := range transports {
		if t != TransportCLI && t != TransportMCP {
			panic(fmt.Sprintf("entry: family %s marks unknown transport %q as read", family, t))
		}
		set[t] = true
	}
	union := map[string]bool{}
	for _, ts := range familyTransports {
		for t := range ts {
			union[t] = true
		}
	}
	familyRead.Store(&union)
}

// TransportFamilies lists, sorted, the families that declared the
// transport read (MarkTransportRead); empty while none did.
func TransportFamilies(transport string) []string {
	familyMu.Lock()
	defer familyMu.Unlock()
	var out []string
	for family, ts := range familyTransports {
		if ts[transport] {
			out = append(out, family)
		}
	}
	sort.Strings(out)
	return out
}

// TransportRead reports whether some merged language family reads the
// transport (TransportCLI or TransportMCP), as declared by
// MarkTransportRead. While it is false the transport's records are not
// extracted: the API endpoints view leaves it out of transport=all and
// answers transport=cli or mcp with not_extracted, and the changes
// summary lists its group under not_extracted, so 0 is never shown as
// "none".
func TransportRead(transport string) bool {
	if m := transportsRead.Load(); m != nil {
		return (*m)[transport]
	}
	if m := familyRead.Load(); m != nil {
		return (*m)[transport]
	}
	return false
}

// familyLanguages names the file languages (contract.File.Language, as
// internal/scan records them) whose code each language family reads. The
// declared family (graphvein.yaml dispatch) reads no language of its own.
var familyLanguages = map[string][]string{
	"go":         {"go"},
	"python":     {"python"},
	"rust":       {"rust"},
	"typescript": {"typescript", "tsx", "javascript"},
}

// TransportReadIn answers TransportRead for one repository, given the
// languages of its files. read is true when a family that reads the
// transport reads one of those languages: a repository whose files are
// only in languages no merged family reads (TypeScript, Python or Rust
// while only Go is merged) keeps the not_extracted answers (rows EF-30,
// MC-34..MC-36), so its empty list never reads as "none". unread lists,
// sorted, the families of the repository's other languages that do not
// read the transport: a mixed repository (Go beside TypeScript) answers
// with the Go records and names the families its list leaves out (row
// EF-36), never a bare count. A test override (SetTransportsRead) decides
// alone, whatever the languages, and leaves unread empty.
func TransportReadIn(transport string, languages map[string]bool) (read bool, unread []string) {
	if m := transportsRead.Load(); m != nil {
		return (*m)[transport], nil
	}
	readers := map[string]bool{}
	for _, f := range TransportFamilies(transport) {
		readers[f] = true
	}
	families := make([]string, 0, len(familyLanguages))
	for f := range familyLanguages {
		families = append(families, f)
	}
	sort.Strings(families)
	for _, f := range families {
		present := false
		for _, l := range familyLanguages[f] {
			present = present || languages[l]
		}
		switch {
		case !present:
		case readers[f]:
			read = true
		default:
			unread = append(unread, f)
		}
	}
	if !read {
		return false, nil
	}
	return true, unread
}

// SetTransportsRead replaces the transports TransportRead reports as read,
// whatever the families declared, and returns a function that restores
// the previous state. Tests use it to serve the foundation's synthetic
// records as a merged family would (or to hide them again).
func SetTransportsRead(transports ...string) (restore func()) {
	m := map[string]bool{}
	for _, t := range transports {
		m[t] = true
	}
	previous := transportsRead.Swap(&m)
	return func() { transportsRead.Store(previous) }
}

// Frameworks is the closed vocabulary of cli_command.framework (ADR 0103
// and its Revision 1). A framework outside it is refused (row EF-11).
var Frameworks = []string{"cobra", "clap", "click", "typer", "commander", "yargs", "effect", "declared"}

// Libraries is the closed vocabulary of mcp_tool.library.
var Libraries = []string{"mcp_python", "fastmcp", "mcp_typescript", "mcp_go", "mcp_go_mark3labs", "rmcp", "effect", "declared"}

// Handler kinds, the `handler` attribute of both node kinds. Only
// HandlerFunction has a handler identity and an exposes edge.
const (
	// HandlerFunction: a repository function or method handles it.
	HandlerFunction = "function"
	// HandlerInline: the handler is written inline (a function literal, a
	// block in a dispatch arm); no node to point at.
	HandlerInline = "inline"
	// HandlerNone: the framework runs nothing for it (a cobra command
	// without Run, a click group without invoke_without_command).
	HandlerNone = "none"
	// HandlerUnproven: a handler is named but does not resolve.
	HandlerUnproven = "unproven"
	// HandlerExecutable: a separate program runs it (commander
	// executable subcommands).
	HandlerExecutable = "executable"
)

// HandlerKinds lists the handler vocabulary.
var HandlerKinds = []string{HandlerFunction, HandlerInline, HandlerNone, HandlerUnproven, HandlerExecutable}

// Version bases (Q15): what decided the library version a
// version-dependent row read. Absent on rows that hold at every version.
const (
	BasisLockfile      = "lockfile"
	BasisManifestRange = "manifest_range"
	BasisUnknown       = "unknown"
)

// VersionBases lists the version_basis vocabulary.
var VersionBases = []string{BasisLockfile, BasisManifestRange, BasisUnknown}

// Shared diagnostic codes (R1.2, row EF-10). A family that needs another
// code reports a contract change instead of inventing one.
const (
	CodeCommandDuplicate   = "cli_command_duplicate"
	CodeToolDuplicate      = "mcp_tool_duplicate"
	CodeCommandNameDynamic = "cli_name_dynamic"
	CodeToolNameDynamic    = "mcp_tool_name_dynamic"
	CodeChildUnproven      = "cli_child_unproven"
	// CodeRegistrationError: a registration provably throws or panics at
	// startup (a TypeScript SDK duplicate, a mark3labs task-tool clash).
	CodeRegistrationError = "entry_registration_error"
	// CodeToolsUnread: a hand-written tools/call handler whose tools are
	// not read.
	CodeToolsUnread = "mcp_tools_unread"
	// CodeDispatchDeadArm: a dispatch arm that never runs (a literal the
	// framework never reports, such as an alias: clap row ECL-P1).
	CodeDispatchDeadArm = "cli_dispatch_dead_arm"
	// CodeRegistrationsUnread: registrations of a read library that no
	// record holds (row EF-19).
	CodeRegistrationsUnread = "entry_registrations_unread"
	// CodeRecordRefused: the builder refused a record whose values are
	// outside the vocabularies (row EF-11): a defect of a pass, recorded
	// instead of stored.
	CodeRecordRefused = "entry_record_refused"
)

// DiagnosticCodes lists every code the package may record.
var DiagnosticCodes = []string{CodeCommandDuplicate, CodeToolDuplicate, CodeCommandNameDynamic, CodeToolNameDynamic,
	CodeChildUnproven, CodeRegistrationError, CodeToolsUnread, CodeDispatchDeadArm, CodeRegistrationsUnread, CodeRecordRefused}

// Input carries the link-time inventories the passes read: the cached
// facts of each language with the resolvers the index already builds for
// its other linkers, every retained source, the package nodes (row EF-12's
// entry_targets is reserved and not emitted yet) and the test rules. A
// pass's output is cached only whole, under a key of everything its view
// holds (Cache, cache.go).
type Input struct {
	TypeScript  map[string]facts.Facts
	Modules     *typescript.ModuleResolver
	Python      map[string]facts.Facts
	PyModules   *python.ModuleResolver
	Go          map[string]facts.Facts
	Rust        map[string]facts.Facts
	RustModules *rust.ModuleResolver
	// ResolverKey is what a pass's resolver read beyond the view's facts
	// and sources, for the cache key: the Rust pass's view sets the cargo
	// configurations the index read from disk and whether the indexed
	// root is a repository root (rust.ModuleResolver.EntryKey).
	ResolverKey string
	Sources     map[string][]byte
	// Packages are the package nodes of internal/extract/packages.
	Packages []contract.Node
	Tests    testscope.Rules
	// EffectCommands are the commands of Effect programs, parents first, and
	// EffectUnlisted counts those no program was found for. They are read
	// before the route syntax is released (internal/extract/effectrpc).
	EffectCommands []EffectCommand
	EffectUnlisted []EffectUnlisted
	// EffectTools are the tools of MCP servers written with Effect,
	// EffectUnserved counts those no server was found for.
	EffectTools    []EffectTool
	EffectUnserved []EffectUnlisted
	// GoVendor holds the vendor/modules.txt next to each go.mod or
	// go.work, keyed by that file's directory: the scanner skips vendor
	// directories, and the Go version rows (toolchain rows GT-21, GT-22)
	// read this one file.
	GoVendor map[string][]byte
	// Unread are the paths the module resolver treats as on disk but
	// unread (the scanner's skipped entries and the dropped files).
	Unread []string
	// Dirs are the directories the scan walked (scan.Result.Dirs), those
	// holding no scanned file included: the Python module resolver reads
	// each as a namespace portion, so the Python pass's view keys them.
	Dirs []string
	// Digests holds, per retained file, what its facts and source are a
	// function of; Version is the index's extractor version (with its
	// bounds). With Cache, they let Link replay a pass whose view has not
	// changed since the run that stored it (cache.go). Link runs every
	// pass when Cache, Digests or Version is missing.
	Digests map[string]FileDigest
	Version string
	Cache   Cache
	// Restore, when set, returns a view whose facts carry the entry point
	// payloads the index left out of replayed facts (they are read by the
	// passes alone, and a re-index whose passes are all replayed never
	// needs them). Link calls it only before running a pass.
	Restore func(Input) Input
	// PyEntry, when set, reads the entry point payload (PythonFacts.Entry)
	// of a Python file whose facts the index left without it, with its
	// encoded size, or returns nil for a file without one. The Python pass
	// reads each payload through it when it needs it and keeps only the
	// recently run ones between programs (pyResidentBudget), so the
	// payloads are never all held at once; Restore leaves them out.
	PyEntry func(file string) (*facts.PyEntry, int)
}

// pass is one language family's linker: it reads in and claims through b.
//
// view returns the part of the input the pass reads (with the sources it
// left blank, if any), and data the versions of the pass's own data (its
// payload, audit and inferred tier tables). The pass runs on its view
// alone, so whatever the view leaves out cannot change its output; the
// cache key digests the view and the data (cacheKey). A family that merges
// gives its pass the view of what it reads and the data it depends on. A
// pass without a view (the stubs of the families that have not merged:
// they read nothing) runs on the whole input on every run and is never
// cached.
type pass struct {
	name string
	run  func(in Input, b *Builder) error
	view func(in Input) (Input, map[string]bool)
	data func() []string
}

// passes run in this fixed order, so identities and the output order do
// not depend on map iteration.
var passes = []pass{
	{"typescript", passTypeScript, tsView, tsCacheData},
	{"effect", passEffect, nil, nil},
	{"python", passPython, pyView, pyCacheData},
	{"go", passGo, goView, goCacheData},
	{"rust", passRust, rsView, rsCacheData},
	{"declared", passDeclared, nil, nil},
}

// Link runs every family's pass and returns the records they claimed. A
// pass that fails or panics loses only its own records: the others are
// kept, and the failure is an error diagnostic (ARCHITECTURE: one failure
// never stops the rest).
//
// With a Cache, a pass whose key (cacheKey) matches the stored entry is not
// run: its stored output is used. A pass that ran and did not fail stores
// its output under its key.
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	for _, p := range passes {
		view, blank := in, map[string]bool(nil)
		if p.view != nil {
			view, blank = p.view(in)
		}
		key, keyed := "", false
		if in.Cache != nil && p.view != nil {
			key, keyed = cacheKey(p, view, blank)
		}
		if keyed {
			if out, ok := loadCached(in.Cache, p.name, key); ok {
				nodes, edges, diags = append(nodes, out.Nodes...), append(edges, out.Edges...), append(diags, out.Diagnostics...)
				continue
			}
		}
		if in.Restore != nil && p.view != nil {
			view = in.Restore(view)
		}
		n, e, d, err := linkPass(p, view)
		if err != nil {
			slog.Warn("entry point pass failed", "pass", p.name, "error", err)
			diags = append(diags, contract.Diagnostic{Type: "diagnostic", Severity: "error", Code: CodeRecordRefused,
				Message: fmt.Sprintf("the %s entry point pass failed; its commands and tools are not stored: %v", p.name, err)})
			continue
		}
		if keyed {
			saveCached(in.Cache, p.name, key, cachedOutput{Nodes: n, Edges: e, Diagnostics: d})
		}
		nodes, edges, diags = append(nodes, n...), append(edges, e...), append(diags, d...)
	}
	return nodes, edges, diags
}

// linkPass runs one pass on its view, with its fact run when it made an
// inferred record.
func linkPass(p pass, in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic, error) {
	b := NewBuilder(in.Tests)
	if err := runPass(p, in, b); err != nil {
		return nil, nil, nil, err
	}
	n, e, d := b.Output()
	switch p.name {
	case "typescript":
		handlers := map[string]bool{}
		for _, x := range d {
			handlers[x.File] = handlers[x.File] || x.Code == CodeToolsUnread
		}
		b.registrations = tsRegistrations(in.TypeScript, in.Sources, handlers)
	case "go":
		b.registrations = goRegistrations(in.Go)
	case "rust":
		b.registrations = rustRegistrations(in.Rust, in.RustModules)
	}
	unread := b.registrations.unread(n, b.held)
	// A pass that made an inferred record runs once more as the fact
	// tier: each record the fact tier claims stays a fact record and
	// the inferred tier's further parts refine it (row EF-18). A fact
	// run that fails keeps the shipped run's records, which claim
	// nothing the tables do not admit.
	//
	// The TypeScript pass has no fact tier as shipped
	// (TypeScriptFactTier), nor has the Python pass (PythonFactTier):
	// every record they make is inferred, with all its parts, and no
	// fact run splits it.
	if b.hasInferred() && (p.name != "typescript" || TypeScriptFactTier()) && (p.name != "python" || PythonFactTier()) {
		fact := NewBuilder(in.Tests)
		fact.factTier = true
		if err := runPass(p, in, fact); err != nil {
			slog.Warn("entry point fact run failed", "pass", p.name, "error", err)
		} else {
			n, e, d = refine(b, fact)
		}
	}
	return n, e, append(d, unread...), nil
}

func runPass(p pass, in Input, b *Builder) (err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("entry point pass panicked", "pass", p.name, "panic", r, "stack", string(debug.Stack()))
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return p.run(in, b)
}
