package entry

import (
	"slices"
	"strings"
)

// GoAPIRow is one read row of the Go library API audit: a library symbol
// the Go rows read, with the audited releases that have it (lo..hi of the
// library's audited releases) and the claim row that reads it (section
// "API audit" of docs/contract/claims/entry-go.md).
type GoAPIRow struct {
	Library, Package, Symbol string
	Lo, Hi                   string
	Row                      string
}

// GoAPIRead lists the read rows of the API audit, one per symbol;
// TestEntryAPIAuditGo keeps it 1:1 with the claim file and checks that
// every library name the pass matches is one of them at the release the
// module selects.
var GoAPIRead = []GoAPIRow{
	{"cobra", ".", "Command.Aliases", "v1.0.0", "v1.10.2", "ECB-R1"},
	{"cobra", ".", "Command.CompletionOptions", "v1.2.0", "v1.10.2", "ECB-R2"},
	{"cobra", ".", "Command.Deprecated", "v1.0.0", "v1.10.2", "ECB-R1"},
	{"cobra", ".", "Command.GroupID", "v1.6.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "Command.Hidden", "v1.0.0", "v1.10.2", "ECB-R1"},
	{"cobra", ".", "Command.Run", "v1.0.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "Command.RunE", "v1.0.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "Command.Use", "v1.0.0", "v1.10.2", "ECB-K1"},
	{"cobra", ".", "CompletionOptions.DisableDefaultCmd", "v1.2.0", "v1.10.2", "ECB-R2"},
	{"cobra", ".", "Group.ID", "v1.6.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "CheckErr", "v1.1.2", "v1.10.2", "exit (GG exit rows)"},
	{"cobra", ".", "WriteStringAndCheck", "v1.1.2", "v1.10.2", "exit (GG exit rows)"},
	{"cobra", ".", "(*Command).AddCommand", "v1.0.0", "v1.10.2", "ECB-C1, ECB-P2"},
	{"cobra", ".", "(*Command).AddGroup", "v1.6.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "(*Command).Execute", "v1.0.0", "v1.10.2", "ECB-K3"},
	{"cobra", ".", "(*Command).ExecuteC", "v1.0.0", "v1.10.2", "ECB-K3"},
	{"cobra", ".", "(*Command).ExecuteContext", "v1.0.0", "v1.10.2", "ECB-K3"},
	{"cobra", ".", "(*Command).ExecuteContextC", "v1.2.0", "v1.10.2", "ECB-K3"},
	{"cobra", ".", "(*Command).InitDefaultCompletionCmd", "v1.6.0", "v1.10.2", "ECB-R2"},
	{"cobra", ".", "(*Command).InitDefaultHelpCmd", "v1.0.0", "v1.10.2", "ECB-R2"},
	{"cobra", ".", "(*Command).RemoveCommand", "v1.0.0", "v1.10.2", "ECB-C1"},
	{"cobra", ".", "(*Command).ResetCommands", "v1.0.0", "v1.10.2", "ECB-C1, ECB-R2"},
	{"cobra", ".", "(*Command).SetArgs", "v1.0.0", "v1.10.2", "ECB-K3"},
	{"cobra", ".", "(*Command).SetCompletionCommandGroupID", "v1.6.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "(*Command).SetGlobalNormalizationFunc", "v1.0.0", "v1.10.2", "ECB-U1"},
	{"cobra", ".", "(*Command).SetHelpCommand", "v1.0.0", "v1.10.2", "ECB-R2"},
	{"cobra", ".", "(*Command).SetHelpCommandGroupID", "v1.6.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "Command", "v1.0.0", "v1.10.2", "ECB-K1"},
	{"cobra", ".", "CompletionOptions", "v1.2.0", "v1.10.2", "ECB-R2"},
	{"cobra", ".", "Group", "v1.6.0", "v1.10.2", "ECB-H1"},
	{"cobra", ".", "EnableCaseInsensitive", "v1.6.0", "v1.10.2", "ECB-U1"},
	{"cobra", ".", "EnablePrefixMatching", "v1.0.0", "v1.10.2", "ECB-U1"},
	{"go-sdk", "mcp", "ServerOptions.PageSize", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P5)"},
	{"go-sdk", "mcp", "ServerOptions.SubscribeHandler", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P5)"},
	{"go-sdk", "mcp", "ServerOptions.UnsubscribeHandler", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P5)"},
	{"go-sdk", "mcp", "Tool.Annotations", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "Tool.InputSchema", "v1.8.0-pre.1", "v1.9.1", "EMG-P2 (P5)"},
	{"go-sdk", "mcp", "Tool.Name", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "Tool.OutputSchema", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P5)"},
	{"go-sdk", "mcp", "Tool.Title", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "ToolAnnotations.DestructiveHint", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "ToolAnnotations.ReadOnlyHint", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "ToolAnnotations.Title", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "AddTool", "v1.8.0-pre.1", "v1.9.1", "EMG-R1, EMG-P2"},
	{"go-sdk", "mcp", "NewSSEHandler", "v1.8.0-pre.1", "v1.9.1", "serving (d)"},
	{"go-sdk", "mcp", "NewServer", "v1.8.0-pre.1", "v1.9.1", "EMG-K1, EMG-H1 (P5)"},
	{"go-sdk", "mcp", "NewStreamableHTTPHandler", "v1.8.0-pre.1", "v1.9.1", "serving (d)"},
	{"go-sdk", "mcp", "(*Server).AddReceivingMiddleware", "v1.8.0-pre.1", "v1.9.1", "EMG-H1, EMG-U1 (P8)"},
	{"go-sdk", "mcp", "(*Server).AddSendingMiddleware", "v1.8.0-pre.1", "v1.9.1", "EMG-H1, EMG-U1 (P8)"},
	{"go-sdk", "mcp", "(*Server).AddTool", "v1.8.0-pre.1", "v1.9.1", "EMG-R1, EMG-P2"},
	{"go-sdk", "mcp", "(*Server).Connect", "v1.8.0-pre.1", "v1.9.1", "serving (not a root event)"},
	{"go-sdk", "mcp", "(*Server).RemoveTools", "v1.8.0-pre.1", "v1.9.1", "EMG-U1"},
	{"go-sdk", "mcp", "(*Server).Run", "v1.8.0-pre.1", "v1.9.1", "root event (P3')"},
	{"go-sdk", "mcp", "Implementation", "v1.8.0-pre.1", "v1.9.1", "EMG-K1"},
	{"go-sdk", "mcp", "MethodHandler", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P8)"},
	{"go-sdk", "mcp", "Middleware", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P8)"},
	{"go-sdk", "mcp", "Server", "v1.8.0-pre.1", "v1.9.1", "EMG-K1"},
	{"go-sdk", "mcp", "ServerOptions", "v1.8.0-pre.1", "v1.9.1", "EMG-H1 (P5)"},
	{"go-sdk", "mcp", "Tool", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "ToolAnnotations", "v1.8.0-pre.1", "v1.9.1", "EMG-R1"},
	{"go-sdk", "mcp", "ToolHandler", "v1.8.0-pre.1", "v1.9.1", "EMG-H1"},
	{"go-sdk", "mcp", "ToolHandlerFor", "v1.8.0-pre.1", "v1.9.1", "EMG-H1"},
	{"mcp-go", "mcp", "NewStructuredToolHandler", "v0.44.0", "v1.8.0", "EMG-H1"},
	{"mcp-go", "mcp", "NewTool", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "NewTypedToolHandler", "v0.44.0", "v1.8.0", "EMG-H1"},
	{"mcp-go", "mcp", "WithDestructiveHintAnnotation", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "WithReadOnlyHintAnnotation", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "WithTitleAnnotation", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "WithToolAnnotation", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "WithToolTitle", "v0.54.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "WithoutDefaultAnnotations", "v1.6.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "ToolAnnotation", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "mcp", "ToolOption", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "server", "NewMCPServer", "v0.44.0", "v1.8.0", "EMG-K1, EMG-H1 (P8)"},
	{"mcp-go", "server", "NewSSEServer", "v0.44.0", "v1.8.0", "serving (c)"},
	{"mcp-go", "server", "NewStdioServer", "v0.44.0", "v1.8.0", "serving (c)"},
	{"mcp-go", "server", "NewStreamableHTTPServer", "v0.44.0", "v1.8.0", "serving (c)"},
	{"mcp-go", "server", "NewTestServer", "v0.44.0", "v1.0.0-beta.1", "serving (c), no root event"},
	{"mcp-go", "server", "NewTestStreamableHTTPServer", "v0.44.0", "v1.0.0-beta.1", "serving (c), no root event"},
	{"mcp-go", "server", "ServeStdio", "v0.44.0", "v1.8.0", "root event (P3')"},
	{"mcp-go", "server", "WithHooks", "v0.44.0", "v1.8.0", "EMG-H1, EMG-U1 (P8)"},
	{"mcp-go", "server", "WithToolFilter", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "WithToolHandlerMiddleware", "v0.44.0", "v1.8.0", "EMG-H1 (P8)"},
	{"mcp-go", "server", "(*MCPServer).AddSessionTool", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "(*MCPServer).AddSessionTools", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "(*MCPServer).AddTaskTool", "v0.44.0", "v1.8.0", "EMG-R3"},
	{"mcp-go", "server", "(*MCPServer).AddTaskTools", "v0.44.0", "v1.8.0", "EMG-R3, EMG-P2"},
	{"mcp-go", "server", "(*MCPServer).AddTool", "v0.44.0", "v1.8.0", "EMG-R2"},
	{"mcp-go", "server", "(*MCPServer).AddTools", "v0.44.0", "v1.8.0", "EMG-R3, EMG-P2"},
	{"mcp-go", "server", "(*MCPServer).DeleteSessionTools", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "(*MCPServer).DeleteTools", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "(*MCPServer).GetHooks", "v0.45.0", "v1.8.0", "EMG-H1, EMG-U1 (P8)"},
	{"mcp-go", "server", "(*MCPServer).RegisterSession", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "(*MCPServer).SetTools", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "(*MCPServer).Use", "v0.47.0", "v1.8.0", "EMG-H1 (P8)"},
	{"mcp-go", "server", "(*SSEServer).Start", "v0.44.0", "v1.8.0", "root event (P3')"},
	{"mcp-go", "server", "(*StdioServer).Listen", "v0.44.0", "v1.8.0", "root event (P3')"},
	{"mcp-go", "server", "(*StreamableHTTPServer).Start", "v0.44.0", "v1.8.0", "root event (P3')"},
	{"mcp-go", "server", "Hooks", "v0.44.0", "v1.8.0", "EMG-H1, EMG-U1 (P8)"},
	{"mcp-go", "server", "MCPServer", "v0.44.0", "v1.8.0", "EMG-K1"},
	{"mcp-go", "server", "ServerTaskTool", "v0.44.0", "v1.8.0", "EMG-R3"},
	{"mcp-go", "server", "ServerTool", "v0.44.0", "v1.8.0", "EMG-R3"},
	{"mcp-go", "server", "ToolFilterFunc", "v0.44.0", "v1.8.0", "EMG-U1"},
	{"mcp-go", "server", "ToolHandlerFunc", "v0.44.0", "v1.8.0", "EMG-H1"},
	{"mcp-go", "server", "ToolHandlerMiddleware", "v0.44.0", "v1.8.0", "EMG-H1 (P8)"},
}

// goAPIModules maps an audit library name to its module path.
var goAPIModules = map[string]string{
	"cobra":  "github.com/spf13/cobra",
	"go-sdk": "github.com/modelcontextprotocol/go-sdk",
	"mcp-go": "github.com/mark3labs/mcp-go",
}

// GoAPIReadAt reports whether a library symbol (package-qualified import
// path and name, a method as "(*T).M" or a field as "T.F") is a read row
// at a release.
func GoAPIReadAt(importPath, symbol, release string) bool {
	for _, r := range GoAPIRead {
		module := goAPIModules[r.Library]
		pkgPath := module
		if r.Package != "." {
			pkgPath = module + "/" + r.Package
		}
		if pkgPath != importPath || r.Symbol != symbol {
			continue
		}
		if release == "" || goSemverCompare(release, r.Lo) >= 0 && goSemverCompare(release, r.Hi) <= 0 {
			return true
		}
	}
	return false
}

// GoAPIName is one library name the Go pass names in its tables, with
// the class the pass gives it: "read" (a row decides it) or "no-effect"
// (an audited occurrence that changes no claim).
type GoAPIName struct {
	ImportPath, Symbol, Class string
}

// GoAPINames lists the names of the pass's method and option tables (the
// names the pass matches by name on a proven object or in an option list)
// with their classes, for the API audit tests.
func GoAPINames() []GoAPIName {
	var out []GoAPIName
	add := func(importPath, typ string, names map[string]bool, class func(string) string) {
		for n := range names {
			sym := n
			if typ != "" {
				sym = "(*" + typ + ")." + n
			}
			out = append(out, GoAPIName{importPath, sym, class(n)})
		}
	}
	fixed := func(c string) func(string) string { return func(string) string { return c } }
	add(goCobra, "Command", cobraReadMethods, fixed("read"))
	add(goCobra, "Command", cobraOtherMethods, func(n string) string {
		if cobraFields[n] {
			// A func-typed field called as a method.
			return "field"
		}
		return "no-effect"
	})
	sdkRead := map[string]bool{"AddTool": true, "RemoveTools": true, "Run": true, "Connect": true, "AddReceivingMiddleware": true, "AddSendingMiddleware": true}
	add(goSDK, "Server", goSDKMethods, func(n string) string {
		if sdkRead[n] {
			return "read"
		}
		return "no-effect"
	})
	m3Read := map[string]bool{"AddTool": true, "AddTools": true, "AddTaskTool": true, "AddTaskTools": true, "SetTools": true, "DeleteTools": true,
		"AddSessionTool": true, "AddSessionTools": true, "DeleteSessionTools": true, "RegisterSession": true, "Use": true, "GetHooks": true}
	add(goM3Server, "MCPServer", goM3Methods, func(n string) string {
		if m3Read[n] {
			return "read"
		}
		return "no-effect"
	})
	add(goM3Server, "", goM3Serving, fixed("read"))
	add(goM3Server, "", goM3HarmlessOptions, func(n string) string {
		if n == "WithToolFilter" {
			// Harmless for the handler; read by EMG-U1 for the listing.
			return "read"
		}
		return "no-effect"
	})
	m3Options := map[string]bool{}
	for _, m := range []map[string]bool{goM3Inert, goM3HeaderSafeOptions, goM3PropertyOptions, goM3Properties} {
		for n := range m {
			m3Options[n] = true
		}
	}
	m3ReadOptions := map[string]bool{"WithTitleAnnotation": true, "WithReadOnlyHintAnnotation": true, "WithDestructiveHintAnnotation": true,
		"WithToolTitle": true, "WithToolAnnotation": true, "WithoutDefaultAnnotations": true}
	add(goM3MCP, "", m3Options, func(n string) string {
		if m3ReadOptions[n] {
			return "read"
		}
		return "no-effect"
	})
	slices.SortFunc(out, func(a, b GoAPIName) int {
		return strings.Compare(a.ImportPath+" "+a.Symbol, b.ImportPath+" "+b.Symbol)
	})
	return out
}

var apiHook func(file, importPath, name string)

// SetAPIHook installs (or, with nil, removes) the hook every library name
// the pass matches by import path (isLib) is reported to, with the file
// it is written in. Tests only, as SetTagHook.
func SetAPIHook(hook func(file, importPath, name string)) { apiHook = hook }
