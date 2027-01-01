package server

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/localdeps"
	"github.com/graphvein/graphvein/internal/extract/notread"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/scan"
)

// This file is the closed list of the diagnostics an index run can store, with
// the place where a user reads each (ADR 0147, row CR-64 of
// docs/contract/claims/couldnt-read.md). TestStoredCodes reads the codes from
// the source of the indexer, so a new one needs a decision here: a page, a
// note on "Couldn't read" or the reason why it is not shown.

// codePlace is where a stored code is read.
type codePlace string

const (
	// placeUnread: a list of "Couldn't read" shows it.
	placeUnread codePlace = "couldn't read"
	// placeNote: "Couldn't read" shows it as a note, in the words of the row.
	placeNote codePlace = "note"
	// placeSchema: the Schema page shows it with its migrations or models.
	placeSchema codePlace = "schema"
	// placeSecurity and placeExplorer: these pages show it.
	placeSecurity codePlace = "security"
	placeExplorer codePlace = "explorer"
	// placeCalls: the reasons of calls and of routes without a caller.
	placeCalls codePlace = "callers"
	// placeNowhere: it is not shown; the row says why.
	placeNowhere codePlace = "nowhere"
)

// noteKind says which cause of "Couldn't read" holds a note.
type noteKind int

const (
	// noteRoutes may hide routes, noteSource is about code, noteSettings
	// about configuration and other files that are no code.
	noteRoutes noteKind = iota + 1
	noteSource
	noteSettings
)

// storedCode is one row of the list.
type storedCode struct {
	code  string
	place codePlace
	kind  noteKind
	// text is what a note says behind the number of files ("with imports
	// that lead to no file"), or why the code is not shown.
	text string
}

func shownAt(place codePlace, codes ...string) []storedCode {
	out := make([]storedCode, len(codes))
	for i, c := range codes {
		out[i] = storedCode{code: c, place: place}
	}
	return out
}

func noted(kind noteKind, text string, codes ...string) []storedCode {
	out := make([]storedCode, len(codes))
	for i, c := range codes {
		out[i] = storedCode{c, placeNote, kind, text}
	}
	return out
}

func notShown(why string, codes ...string) []storedCode {
	out := make([]storedCode, len(codes))
	for i, c := range codes {
		out[i] = storedCode{code: c, place: placeNowhere, text: why}
	}
	return out
}

// storedCodes is the closed list. Notes with one text form one group.
var storedCodes = slices.Concat(
	shownAt(placeUnread, sortedKeys(fileNotReadCodes)...),
	shownAt(placeUnread, scannerGapCodes()...),
	shownAt(placeUnread, codeSyntaxError, codeDynamicPattern, codeDynamicMethods, codeGoRoutesUnread, codeRecordDropped, codeGoRoutesFailed, codeMountUnresolved, codeRegistrationUnread, codeTSStructure,
		entrypoint.CodeRegistrationsUnread, entrypoint.CodeToolsUnread, notread.Code, routepaths.CodeUnlisted, routepaths.CodeFewRoutes, clients.CodeGeneratedMissing,
		scan.CodeLeftOut, scan.CodeNotChecked, scan.CodeAddsNothing),
	shownAt(placeExplorer, "route_unmounted", "route_prefix_unresolved"),
	shownAt(placeSecurity, "secret_places_unread"),
	shownAt(placeCalls, "client_not_read"),

	noted(noteRoutes, "with Next.js settings or routes that aren't read", "nextjs_config_unread", "nextjs_rewrites_unread", "nextjs_project_unread", "nextjs_route_unread", "nextjs_route_exports_unknown"),
	noted(noteRoutes, "with errors while reading routes", "fastapi_routes_failed", "spring_routes_failed", "route_unknown_prefix_failed"),
	noted(noteRoutes, "with route paths that aren't read", "route_invalid_pattern", "route_pattern_invalid", "route_pattern_unmodelled"),
	noted(noteRoutes, "with tRPC or Effect RPC procedures that aren't read", "trpc_procedure_unproven", "trpc_router_unproven", "trpc_subrouter_unresolved", "effect_rpc_group_unread", "effect_rpc_tag_unread"),
	noted(noteRoutes, "with routes of Effect servers that aren't listed", "effect_http_path_unread", "effect_http_not_served", "effect_http_handlers_unread"),
	noted(noteRoutes, "with Tauri commands that aren't read", "tauri_app_ambiguous", "tauri_command_invalid", "tauri_entry_unresolved", "tauri_handler_invalid", "tauri_registry_unproven"),
	noted(noteRoutes, "with Electron channels that aren't read", "electron_channel_unread"),
	noted(noteSource, "with functions for a page that no call was read for", "electron_bridge_unread"),
	noted(noteRoutes, "with server actions that aren't read", "server_action_unread", "server_action_use_unread"),
	noted(noteRoutes, "with commands or MCP tools that aren't read", "cli_name_dynamic", "cli_child_unproven", "mcp_tool_name_dynamic", "entry_record_refused"),

	noted(noteSource, "with requests that aren't read", "outbound_calls_unread", "swr_call_unread", "axios_file_not_followed", "base_path_not_known"),
	noted(noteSource, "with page routes that aren't read", typescript.CodePageRoutesUnread),
	noted(noteSource, "with generated clients that aren't read", "generated_client_absent", "generated_client_mismatch", "generated_client_model_unproven", "generated_client_operation_unmodeled", "generated_client_override", "generated_client_transport_unproven", "generated_client_unproven"),
	noted(noteSource, "with declarations or imports that aren't read", "go_structure_unread", "python_structure_unread", "rust_structure_unread", "python_syntax_rejected"),
	noted(noteSource, "with unresolved imports", "unresolved_import", "unresolved_module", localdeps.Code),
	noted(noteSource, "with ambiguous imports", "ambiguous_import", "ambiguous_module", "duplicate_crate_name", "duplicate_workspace_package"),
	noted(noteSource, "outside every crate", "structure_unrooted"),
	noted(noteSource, "with errors while reading code", "model_syntax_capture_failed", "python_model_capture_failed", "angular_syntax_capture_failed", "table_access_internal_error", "login_check_failed", "client_sends_refused"),
	noted(noteSource, "with requests or responses that aren't read", "route_shape_failed", "route_shape_invalid", "route_shape_refused"),
	noted(noteSource, "with Angular code that isn't read", "angular_decorator_conflict", "angular_decorator_indirect", "angular_decorator_invalid", "angular_decorator_unproven", "angular_duplicate_declaration", "angular_imports_not_standalone",
		"angular_injection_invalid", "angular_injection_unresolved", "angular_metadata_partial", "angular_pipe_invalid_context", "angular_route_cycle", "angular_route_entry_unresolved", "angular_route_for_root_lazy", "angular_route_invalid", "angular_route_root_unproven", "angular_route_target_invalid",
		"angular_scope_entry_invalid", "angular_scope_entry_unresolved", "angular_selector_unmodeled", "angular_template_absent", "angular_template_inline_unparsed", "angular_template_missing", "angular_template_multiple_components", "angular_template_scope_unknown", "angular_template_structure_unknown",
		"angular_template_unmatched", "angular_template_unresolved", "angular_value_unevaluated", "angular_value_wrong_type", "angular_version_unknown"),

	noted(noteSettings, "with dependencies that aren't read", "component_manifest_unread", notread.PartialCode, "python_workspace_member_unread"),
	noted(noteSettings, "with deployment settings that aren't read", "deploy_compose_unread", "deploy_compose_named_unread", "deploy_dockerfile_unread", "kubernetes_manifest_unread"),
	noted(noteSettings, "with OpenAPI parts that aren't read", "openapi_invalid_operation", "openapi_invalid_path", "openapi_not_a_spec", "openapi_parse_error", "openapi_ref_unresolved", "openapi_shape_failed", "openapi_unsupported_version"),
	noted(noteSettings, "with tool settings that aren't read", "config_parse_error", "angular_config_parse_error", "sveltekit_config_unread", "supabase_config_unread"),
	noted(noteSettings, "with settings that have no effect", "client_wrapper_invalid", "client_wrapper_not_found", "client_wrapper_refused", "route_prefix_not_used", "declared_address_not_used", "declared_folder_without_records"),

	notShown("counted per file on Couldn't read from the file's own numbers (rows CR-24 to CR-27)", "unresolved_calls"),
	notShown("nothing is missing: the route's own page says it", "route_shadowed", "route_duplicate_registration", "route_trailing_slash_unproven"),
	notShown("nothing is missing: it counts what the API page lists", "openapi_coverage"),
	notShown("nothing is missing: it says that an answer in graphvein.yaml was used", "client_wrapper_proven"),
	notShown("nothing is missing: the program itself refuses or never runs this code", "trpc_duplicate_key", "trpc_reserved_key", "trpc_separator_key", "tauri_command_duplicate", "cli_command_duplicate", "mcp_tool_duplicate", "entry_registration_error", "cli_dispatch_dead_arm"),
	notShown("nothing is missing: the link is listed with this limit", "tauri_acl_possible", "angular_injection_overridden"),
	notShown("nothing is missing: the requests are listed from the sources of the build output", "client_calls_generated_output"),
	notShown("the record belongs to no file of the index: the run prints it", "invalid_reference"),
)

// schemaCode reports a code the Schema page reads: all start the same way.
func schemaCode(code string) bool { return strings.HasPrefix(code, "schema_") }

// noteCodes are the codes shown as notes.
func noteCodes() []string {
	var out []string
	for _, c := range storedCodes {
		if c.place == placeNote {
			out = append(out, c.code)
		}
	}
	return out
}

// fileNotes are the notes of one text.
type fileNotes struct {
	kind  noteKind
	text  string
	items []unreadFile
}

// groupNotes puts files with a note under their texts, in the order of the
// list.
func groupNotes(files []unreadFile) []fileNotes {
	byCode := map[string][]unreadFile{}
	for _, f := range files {
		byCode[f.Code] = append(byCode[f.Code], f)
	}
	var out []fileNotes
	for _, c := range storedCodes {
		if len(byCode[c.code]) == 0 || c.place != placeNote {
			continue
		}
		if n := len(out); n == 0 || out[n-1].text != c.text {
			out = append(out, fileNotes{kind: c.kind, text: c.text})
		}
		g := &out[len(out)-1]
		g.items = append(g.items, byCode[c.code]...)
	}
	for _, g := range out {
		sort.SliceStable(g.items, func(i, j int) bool { return g.items[i].File < g.items[j].File })
	}
	return out
}

func (g fileNotes) files() int {
	return fileCount(g.items, func(f unreadFile) string { return f.File })
}

func (g fileNotes) title() string { return amount(g.files(), "file", "files") + " " + g.text }

func (g fileNotes) causeItems() []causeItem {
	return fileItems(g.items, func(f unreadFile) string { return noteText(f.Message) })
}

// noteText is a stored message for people: the forms a reader counts by name
// are written in words.
func noteText(message string) string {
	text, _ := structureText(message)
	return text
}

// storedNotes reads the notes in scope.
func storedNotes(rd *reader, keep func(file string) bool, item func(contract.Diagnostic) unreadFile) ([]unreadFile, error) {
	list, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, noteCodes(), nil)
	if err != nil {
		return nil, fmt.Errorf("reading the notes on files: %w", err)
	}
	var out []unreadFile
	for _, d := range list {
		if d.File == "." {
			d.File = ""
		}
		if keep(d.File) {
			out = append(out, item(d))
		}
	}
	return out, nil
}

// settingsInPart is the cause of the files that are no code and are read only
// in part (row CR-64).
func (b *causeBuilder) settingsInPart() {
	var groups []causeGroup
	var all []unreadFile
	for _, g := range groupNotes(b.all.notes) {
		if g.kind == noteSettings {
			all = append(all, g.items...)
			groups = append(groups, b.group(g.title(), "", "", g.causeItems()))
		}
	}
	n := fileCount(all, func(f unreadFile) string { return f.File })
	if n == 0 {
		return
	}
	first := fileItems(all, func(f unreadFile) string { return noteText(f.Message) })
	b.out = append(b.out, pageCause{ID: causeSettings, Count: n, Title: amount(n, "configuration file is", "configuration files are") + " read only in part", Meaning: "Some of " + pluralWord(n, "its", "their") + " settings may be missing.",
		About: "Packages, services or routes from " + pluralWord(n, "it", "them") + " may be missing.",
		First: causeView{firstLabel(n, "file", "files"), []causeGroup{b.group("", "", "", firstFew(first))}},
		All:   &causeView{allLabel(n, "file", "files"), groups}})
}
