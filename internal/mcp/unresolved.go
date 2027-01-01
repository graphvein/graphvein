package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"
)

// unresolvedArgs are the unresolved tool's arguments.
type unresolvedArgs struct {
	Transport  string `json:"transport,omitempty" jsonschema:"http (default), tauri_ipc (Tauri commands and Electron messages; framework names which), server_action, rpc (remote procedures such as tRPC), cli (CLI commands) or mcp (MCP tools)"`
	Status     string `json:"status,omitempty" jsonschema:"comma-separated call statuses (default: every status but linked that the transport's summary counts)"`
	File       string `json:"file,omitempty" jsonschema:"keep only the calls in this repository-relative file, and the endpoints without a stored caller declared in it; a folder ending in / keeps everything below it"`
	Scope      string `json:"scope,omitempty" jsonschema:"production (default; documentation examples left out and counted), with_documentation (production with them), test, documentation (only them) or all"`
	Cause      string `json:"cause,omitempty" jsonschema:"the whole list behind one cause of the summary's not_read (such as route_paths) instead of calls and endpoints"`
	Detail     string `json:"detail,omitempty" jsonschema:"compact (default: a short line per call and endpoint) or full (every stored fact)"`
	Repository string `json:"repository,omitempty" jsonschema:"project mode: the member (required when the project has several)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"entries per page (default: as many as fit a short answer, at most 50; at most 500)"`
	Cursor     string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous page"`
}

// unresolvedTool answers what Graphvein could not link (rows MC-26 and
// MC-27): the calls of a transport whose status is not linked, each with
// its reasons (/api/v0/api/calls), then the endpoints the API view counts
// with caller_count 0, each worded "no stored caller" and only that. The
// two lists are one paged list; the summary has the view's counts.
func unresolvedTool(ctx context.Context, s *Server, in unresolvedArgs, e *Envelope) error {
	tagRow("MC-26")
	if err := requireIndexed(s, e); err != nil {
		return err
	}
	offset, n, err := pageParams(in.Limit, in.Cursor)
	if err != nil {
		return err
	}
	detail, err := detailParam(in.Detail)
	if err != nil {
		return err
	}
	in.File = cleanPath("", in.File)
	transport, scope := orDefault(in.Transport, "http"), orDefault(in.Scope, "production")
	tagRow("MC-2")
	e.Request["transport"], e.Request["scope"], e.Request["detail"], e.Request["limit"], e.Request["cursor"] = transport, scope, detail, n, in.Cursor
	e.Request["file"] = in.File
	if strings.HasPrefix(in.File, "/") || strings.Contains(in.File, "\\") {
		return badRequest("file must be a repository-relative path with forward slashes, not %q", in.File)
	}
	q := url.Values{"transport": {transport}, "scope": {scope}}
	if err := s.memberParam(e, q, in.Repository); err != nil {
		return err
	}
	if in.Cause != "" {
		e.Request["cause"] = in.Cause
		return s.causeEntries(ctx, e, q, scope, in, offset, n)
	}
	raw, err := s.reader.Read(ctx, "/api/v0/api/endpoints", q)
	if err != nil {
		return err
	}
	v, err := decode(raw)
	if err != nil {
		return err
	}
	ts := listOf(v["transports"])
	if len(ts) != 1 {
		return fmt.Errorf("endpoints view answered %d transports for %s", len(ts), transport)
	}
	t, _ := ts[0].(map[string]any)
	calls, _ := t["calls"].(map[string]any)
	byStatus, _ := calls["by_status"].(map[string]any)
	statuses := splitList(in.Status)
	if len(statuses) == 0 {
		for _, st := range sortedKeys(byStatus) {
			if st != "linked" {
				statuses = append(statuses, st)
			}
		}
	}
	e.Request["status"] = strings.Join(statuses, ",")
	summary := map[string]any{"transport": transport, "calls": calls}
	for _, k := range []string{"endpoint_count", "never_called", "never_called_in_project", "possibly_called_in_project", "precision", "callers_precision", "documentation_left_out"} {
		if val, ok := t[k]; ok {
			summary[k] = val
		}
	}
	if in.File == "" {
		documentationLeftOut(e, t["documentation_left_out"])
	} else if t["documentation_left_out"] != nil {
		// MC-47 with MC-46 (review finding F7): a filtered answer states
		// the hidden documentation calls of the filtered set, beside the
		// whole transport's count.
		hidden, err := s.hiddenDocumentationCalls(ctx, q, splitList(in.Status), in.File)
		if err != nil {
			return err
		}
		documentationLeftOutFiltered(e, t["documentation_left_out"], in.File, hidden)
	}
	labelPrecision(e, t["precision"])
	labelPrecision(e, t["callers_precision"])
	if t["calls_modelled"] == false {
		// MC-36 (T104 EF): CLI commands and MCP tools have no calls and
		// no caller count, so none is listed as without a caller.
		tagRow("MC-36")
		summary["calls_modelled"] = false
		e.unknown("MC-36", "callers_not_modelled", transport+": invoked from outside the repository; callers are not modelled, so no endpoint is listed as without a stored caller", nil)
		if reason, ok := t["not_extracted"].(string); ok {
			// API row EF-30: no family reads the transport in this version.
			summary["not_extracted"] = reason
			e.unknown("MC-36", "not_extracted", reason, nil)
		}
		if reason, ok := t["partial"].(string); ok {
			// API row EF-36: only the read languages' records are listed.
			summary["partial"] = reason
			e.unknown("MC-36", "languages_not_read", reason, nil)
		}
		if m, ok := t["registrations_not_read"].(map[string]any); ok {
			// API row EF-129: found in the code, not read.
			summary["registrations_not_read"] = m
		}
	}
	if transport == "http" && in.File == "" && in.Status == "" && offset == 0 {
		notRead, err := s.causesSummary(ctx, q, scope)
		if err != nil {
			return err
		}
		summary["not_read"] = notRead
	}
	e.Summary = summary
	var entries []any
	if len(statuses) > 0 {
		cq := url.Values{"status": {strings.Join(statuses, ",")}}
		for k, val := range q {
			cq[k] = val
		}
		raw, err := s.reader.Read(ctx, "/api/v0/api/calls", cq)
		if err != nil {
			return err
		}
		cv, err := decode(raw)
		if err != nil {
			return err
		}
		for _, c := range listOf(cv["calls"]) {
			if node, _ := c.(map[string]any)["node"].(map[string]any); !fileMatches(in.File, str(node["file"])) {
				continue
			}
			if detail == detailCompact {
				entries = append(entries, shortCall(e, c))
			} else {
				entries = append(entries, unlinkedCall(e, c))
			}
		}
		for _, k := range sortedKeys(cv) {
			switch k {
			case "api_version", "repository", "index", "scope", "transport", "statuses", "root", "total", "calls", "status_scope":
			case "ide":
				e.omit(k)
			default:
				e.notModelled("calls."+k, cv[k])
			}
		}
	}
	tagRow("MC-27")
	for _, r := range listOf(t["endpoints"]) {
		row, _ := r.(map[string]any)
		if !fileMatches(in.File, str(row["file"])) {
			continue
		}
		if entry := noCallerEndpoint(e, row); entry != nil {
			if detail == detailCompact {
				entry = shortEndpoint(e, row, entry)
			}
			entries = append(entries, entry)
		}
	}
	if entries == nil {
		entries = []any{}
	}
	if detail == detailCompact {
		if in.Limit == 0 {
			n = fitting(entries, offset, n, shortRows)
			e.Request["limit"] = n
		}
		shortLabels(e, entries, offset, n)
	}
	e.Results = page(e, entries, offset, n)
	if in.File != "" {
		// MC-47: the filter keeps entries; the summary stays the view's.
		tagRow("MC-47")
		e.unknown("MC-47", "summary_unfiltered", "the file filter keeps the listed calls and endpoints only: the summary counts are the whole transport's in this scope", nil)
		if len(entries) == 0 {
			e.unknown("MC-47", "no_row_matches_filter", "no unlinked call and no endpoint without a stored caller of this transport and scope is in "+in.File+": not proof that its calls all link", nil)
		}
	}
	// MC-48 (T124): the declared frameworks the endpoints listed here do
	// not cover, narrowed to the file filter's folder.
	if areas := notReadAreas(transport); areas != nil {
		if transport == "http" {
			areas = append(areas, "requests")
		}
		folder := in.File
		if folder != "" && !strings.HasSuffix(folder, "/") {
			folder = path.Dir(folder)
		}
		if err := s.notReadNote(ctx, e, q, scope, folder, areas); err != nil {
			return err
		}
	}
	registrationsUnknown(e, "MC-36", summary)
	if err := s.leftOutNote(ctx, e, q, scope, in.File); err != nil {
		return err
	}
	e.unknown("MC-26", "recognised_calls_only", "only calls the extractors recognise are listed or counted: a request made another way (an unknown client library, a computed method) is in no list", nil)
	e.unknown("MC-27", "no_stored_caller_not_proof", "an endpoint with no stored caller may still be called: by unlinked calls above, from outside the repository, or in a way no extractor reads", nil)
	return nil
}

// hiddenDocumentationCalls counts the unlinked calls (of the requested
// statuses, else of every status but linked) that production scope left
// out as documentation examples and that the file filter keeps (MC-47
// with MC-46): the calls view in documentation scope, narrowed to the
// filter.
func (s *Server) hiddenDocumentationCalls(ctx context.Context, q url.Values, statuses []string, filter string) (int, error) {
	dq := url.Values{}
	for k, val := range q {
		dq[k] = val
	}
	dq.Set("scope", scopeDocumentation)
	if len(statuses) == 0 {
		raw, err := s.reader.Read(ctx, "/api/v0/api/endpoints", dq)
		if err != nil {
			return 0, err
		}
		v, err := decode(raw)
		if err != nil {
			return 0, err
		}
		for _, tr := range listOf(v["transports"]) {
			t, _ := tr.(map[string]any)
			calls, _ := t["calls"].(map[string]any)
			byStatus, _ := calls["by_status"].(map[string]any)
			for _, st := range sortedKeys(byStatus) {
				if st != "linked" {
					statuses = append(statuses, st)
				}
			}
		}
	}
	if len(statuses) == 0 {
		return 0, nil
	}
	dq.Set("status", strings.Join(statuses, ","))
	raw, err := s.reader.Read(ctx, "/api/v0/api/calls", dq)
	if err != nil {
		return 0, err
	}
	cv, err := decode(raw)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range listOf(cv["calls"]) {
		if node, _ := c.(map[string]any)["node"].(map[string]any); fileMatches(filter, str(node["file"])) {
			n++
		}
	}
	return n, nil
}

// documentationLeftOutFiltered is documentationLeftOut for a file-filtered
// unresolved answer: the count it leads with is the filtered set's hidden
// documentation calls (results_in_filter), the transport's counts follow
// and are named as the whole transport's.
func documentationLeftOutFiltered(e *Envelope, val any, filter string, hidden int) {
	m, ok := val.(map[string]any)
	if !ok {
		return
	}
	tagRow("MC-46")
	text := fmt.Sprintf("%d unlinked calls in documentation examples in %s not listed (production scope); the whole transport leaves out %v calls in documentation examples: call again with scope with_documentation to include them", hidden, filter, m["calls"])
	e.unknown("MC-46", "documentation_scope_hidden", text, map[string]any{"results_in_filter": hidden, "calls": m["calls"], "called_only_by_documentation": m["called_only_by_documentation"], "how": "scope: with_documentation"})
}

// unlinkedCall maps one call of the calls view: location and owner, its
// status, method and URL expression as stored, its paths' candidates and
// the view's reasons. It is never a link (MC-26).
func unlinkedCall(e *Envelope, raw any) map[string]any {
	m, _ := raw.(map[string]any)
	node, _ := m["node"].(map[string]any)
	out := compactNode(e, node)
	out["entry"] = "unlinked_call"
	attrs, _ := node["attributes"].(map[string]any)
	status := str(attrs["status"])
	out["status"] = status
	e.label("call_status", status)
	// The call's stored attributes are its facts (R7): every known key
	// is kept (a null value says nothing and is left out), any other is
	// MC-D.
	for k, val := range e.mapKeys("calls.attributes", attrs, callAttributeKeys, callAttributeOmitted) {
		if val != nil && k != "status" && k != "paths" {
			out[k] = val
		}
	}
	// An alternative linked under an origin assumption (LF-1) keeps it,
	// in the call's fields and in the envelope.
	if texts := originAssumptions(attrs, ""); len(texts) > 0 {
		e.originAssumed(texts, "MC-26")
	}
	var paths []any
	for _, p := range listOf(attrs["paths"]) {
		pm, _ := p.(map[string]any)
		paths = append(paths, e.mapKeys("calls.paths", pm, callPathKeys, nil))
	}
	if paths != nil {
		out["paths"] = paths
	}
	// The call's own name repeats in its qualified name and the owner's
	// identity says all its kind and name do.
	for _, k := range []string{"end_line", "source_root", "file_state"} {
		if _, ok := out[k]; ok && (k != "file_state" || out[k] == "unchanged") {
			delete(out, k)
			e.omitHow("calls end_line, source_root and an unchanged file_state", "the find tool with the call's identity")
		}
	}
	if str(out["qualified_name"]) != "" && strings.HasSuffix(str(out["qualified_name"]), str(out["name"])) {
		delete(out, "qualified_name")
		e.omitHow("calls.qualified_name (owner name and call name)", "it is the owner's name and the call's name")
	}
	for _, k := range sortedKeys(m) {
		switch k {
		case "node":
		case "owner":
			if om, ok := m[k].(map[string]any); ok {
				out[k] = om["id"]
				e.omitHow("calls.owner kind and qualified name", "both are in the owner's identity")
			} else {
				out[k] = m[k]
			}
		case "reasons", "targets", "project", "possible_routes":
			out[k] = m[k]
		default:
			e.notModelled("call."+k, m[k])
		}
	}
	return out
}

// noCallerEndpoint is an endpoint row the API view counts with
// caller_count 0 (MC-27): "no stored caller" in this scope, never "dead"
// or "not called". A row with an unread use is "may be called"; in
// project mode a row with project callers is left out and one with
// possible project callers is "may be called from another member".
func noCallerEndpoint(e *Envelope, row map[string]any) map[string]any {
	cc, ok := row["caller_count"].(json.Number)
	if !ok || cc.String() != "0" {
		return nil
	}
	if pc, ok := row["project_caller_count"].(json.Number); ok && pc.String() != "0" {
		return nil
	}
	out := map[string]any{"entry": "endpoint_no_stored_caller"}
	for k, val := range e.mapKeys("endpoints_no_caller", row, noCallerKeys, noCallerOmitted) {
		if k == "service" {
			// MC-52: the key only; its evidence is in the endpoints summary.
			e.label("service", "key")
		}
		if val != nil {
			out[k] = val
		}
	}
	claim := "no stored caller"
	if row["prefix_unknown"] != nil {
		e.label("path", "prefix_unknown")
	}
	for _, f := range listOf(row["flags"]) {
		e.label("flag", str(f))
		if str(f) == "unread_use" {
			claim = "may be called (an unread use may reach it)"
		}
	}
	if dc, ok := row["documentation_caller_count"].(json.Number); ok && dc.String() != "0" {
		// Row DS-M2 (MC-46): called only by documentation examples,
		// which production scope leaves out.
		claim = "no stored caller in this scope; called by " + dc.String() + " documentation examples (scope with_documentation includes them)"
		tagRow("MC-46")
	}
	if pp, ok := row["project_possible_caller_count"].(json.Number); ok && pp.String() != "0" {
		claim = "may be called from another member (ambiguous or incomplete project link outcome)"
		tagRow("MC-18")
	}
	out["claim"] = claim
	e.label("claim", "no stored caller")
	return out
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// The unresolved tool's known view keys (R7): kept, or left out with how;
// any other key is MC-D.
var (
	callAttributeKeys = keySet("status", "method", "url_expression", "library", "wrapper", "command", "action", "base", "base_expression",
		"method_expression", "conditional", "alternatives", "candidates", "form", "framework", "transport", "scope", "plugin", "plugin_command",
		"operation", "hook", "boundary", "paths", "helpers", "helper_count", "assumes", "origin", "origin_resolution", "path_template",
		"trailing_slash", "match", "candidate_count", "security", "project_link", "nextjs_origin", "nextjs_rewrite", "nextjs_rewrite_destination",
		"nextjs_rewrite_phase", "generated_output", "origin_assumptions", "helper_call_sites", "build_guards", "element",
		// The calls of a server to a service or another host (outbound-http.md).
		"language", "base_env", "base_env_default", "authority", "authority_host", "authority_host_env", "authority_port", "service_identity",
		"unplaced_reason", "external_host", "suggested_target", "branch", "branch_assumes", "helper", "client_expression", "gateway_route", "declared_base",
		"path", "procedure_type", "declared_type", "direction", "bridge", "channels", "assumption_texts", "declared_env_base", "declared_service", "declared_request_helper", "server_side", "base_join", "may_call_one_of", "url_parameter")
	// callAttributeOmitted are the call facts left out for size, with
	// where they are served.
	callAttributeOmitted = map[string]string{
		"sends": "the keys and shape the call sends (T029, compared with a linked route's shape): GET /api/v0/api/calls (graphvein serve)",
	}
	callPathKeys = keySet("template", "resolution", "status", "candidates", "candidate_count", "conditional", "base", "match", "origin",
		"trailing_slash", "origin_resolution", "nextjs_origin", "nextjs_rewrite", "nextjs_rewrite_destination", "nextjs_rewrite_phase", "origin_assumption", "assumes", "route_prefix",
		"base_expression", "base_join", "page_base", "page_root", "base_setting", "base_path", "base_path_file", "base_path_removed", "base_form", "base_not_dropped", "routes_without_base",
		"possible_routes", "possible_route_count", "possible_route_unread", "possible_route_missing", "possible_route_missing_count", "server_assumption", "route_base_setting", "route_base_path", "route_base_path_file", "same_base_setting",
		"form", "branch", "branch_assumes", "service_identity", "unplaced_reason", "external_host", "suggested_target", "base_env", "base_env_default", "authority",
		"authority_host", "authority_host_env", "authority_port", "helper", "url_parameter", "confidence", "segment_starts", "gateway_route")
	noCallerKeys    = keySet("id", "name", "method", "path", "prefix_unknown", "served_paths", "command", "action", "file", "line", "flags", "project_possible_caller_count", "documentation_caller_count", "uncalled", "service")
	noCallerOmitted = map[string]string{
		"caller_count":         "always 0 here (that is why the row is listed)",
		"project_caller_count": "always 0 here (that is why the row is listed)",
		"path_count":           "the endpoints tool lists the row with detail full",
		"pattern":              "the endpoints tool lists the row with detail full",
		"framework":            "the endpoints tool lists the row with detail full",
		"scope":                "the endpoints tool lists the row with detail full",
		"documented":           "the endpoints tool lists the row with detail full",
		"shape":                "the endpoint tool shows the route's shape",
		"login_check":          "the endpoint tool shows the route's login check",
	}
)

// fileMatches is the unresolved tool's file filter (MC-47): no filter
// keeps every file; any other keeps that file or the files below that
// folder, with or without a final /.
func fileMatches(filter, file string) bool {
	if filter == "" {
		return true
	}
	if strings.HasSuffix(filter, "/") {
		return strings.HasPrefix(file, filter)
	}
	return file == filter || strings.HasPrefix(file, filter+"/")
}
