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

// transportsRead holds the transports a merged language family pass can
// claim records for. It is empty while every family is shelved (ADR 0103
// Revision 3): no pass claims a command or a tool, so the views must not
// read the absence of records as "none".
var transportsRead atomic.Pointer[map[string]bool]

// TransportRead reports whether some merged language family reads the
// transport (TransportCLI or TransportMCP). While it is false the
// transport's records are not extracted: the API endpoints view leaves it
// out of transport=all and answers transport=cli or mcp with not_extracted,
// and the changes summary lists its group under not_extracted, so 0 is
// never shown as "none". The change that merges a family adds its
// transport to the default here.
func TransportRead(transport string) bool {
	if m := transportsRead.Load(); m != nil {
		return (*m)[transport]
	}
	return false
}

// SetTransportsRead replaces the transports TransportRead reports as read
// and returns a function that restores the previous set. Tests use it to
// serve the foundation's synthetic records as a merged family would.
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
var Frameworks = []string{"cobra", "clap", "click", "typer", "commander", "yargs", "declared"}

// Libraries is the closed vocabulary of mcp_tool.library.
var Libraries = []string{"mcp_python", "fastmcp", "mcp_typescript", "mcp_go", "mcp_go_mark3labs", "rmcp", "declared"}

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
	// CodeRecordRefused: the builder refused a record whose values are
	// outside the vocabularies (row EF-11): a defect of a pass, recorded
	// instead of stored.
	CodeRecordRefused = "entry_record_refused"
)

// DiagnosticCodes lists every code the package may record.
var DiagnosticCodes = []string{CodeCommandDuplicate, CodeToolDuplicate, CodeCommandNameDynamic, CodeToolNameDynamic,
	CodeChildUnproven, CodeRegistrationError, CodeToolsUnread, CodeRecordRefused}

// Input carries the link-time inventories the passes read: the cached
// facts of each language with the resolvers the index already builds for
// its other linkers, every retained source, the package nodes (row EF-12's
// entry_targets is reserved and not emitted yet) and the test rules. Nothing a pass decides is
// cached.
type Input struct {
	TypeScript  map[string]facts.Facts
	Modules     *typescript.ModuleResolver
	Python      map[string]facts.Facts
	PyModules   *python.ModuleResolver
	Go          map[string]facts.Facts
	Rust        map[string]facts.Facts
	RustModules *rust.ModuleResolver
	Sources     map[string][]byte
	// Packages are the package nodes of internal/extract/packages.
	Packages []contract.Node
	Tests    testscope.Rules
}

// pass is one language family's linker: it reads in and claims through b.
type pass struct {
	name string
	run  func(in Input, b *Builder) error
}

// passes run in this fixed order, so identities and the output order do
// not depend on map iteration.
var passes = []pass{
	{"typescript", passTypeScript},
	{"python", passPython},
	{"go", passGo},
	{"rust", passRust},
	{"declared", passDeclared},
}

// Link runs every family's pass and returns the records they claimed. A
// pass that fails or panics loses only its own records: the others are
// kept, and the failure is an error diagnostic (ARCHITECTURE: one failure
// never stops the rest).
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	for _, p := range passes {
		b := NewBuilder(in.Tests)
		if err := runPass(p, in, b); err != nil {
			slog.Warn("entry point pass failed", "pass", p.name, "error", err)
			diags = append(diags, contract.Diagnostic{Type: "diagnostic", Severity: "error", Code: CodeRecordRefused,
				Message: fmt.Sprintf("the %s entry point pass failed; its commands and tools are not stored: %v", p.name, err)})
			continue
		}
		n, e, d := b.Output()
		nodes, edges, diags = append(nodes, n...), append(edges, e...), append(diags, d...)
	}
	return nodes, edges, diags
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
