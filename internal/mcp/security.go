package mcp

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// securityArgs are the security tool's arguments.
type securityArgs struct {
	Kind       string `json:"kind,omitempty" jsonschema:"list the rows of one kind: login_checks, passwords, outside_systems, ports or uncalled_routes; without it the answer is what to look at first"`
	State      string `json:"state,omitempty" jsonschema:"login_checks only: none_seen (default), not_known, seen, declared or all"`
	Tests      bool   `json:"tests,omitempty" jsonschema:"passwords, outside_systems and ports: list rows in test files too"`
	Detail     string `json:"detail,omitempty" jsonschema:"compact (default) or full (every field of the view, all keys of an entry, the files not searched)"`
	Repository string `json:"repository,omitempty" jsonschema:"project mode: the member (required when the project has several)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"results per page (default 50, at most 500)"`
	Cursor     string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous page"`
}

const (
	securityLoginKind    = "login_checks"
	securityOutsideKind  = "outside_systems"
	securityUncalledKind = "uncalled_routes"
	// securityKeys is how many keys of an entry a compact answer has.
	securityKeys = 5
)

// securityTool answers what the code and the deployment files declare about
// security (row MC-60, claim contract security-overview.md, ADR 0142): what to
// look at first in the order /api/v0/security gives it, or the rows of one
// kind; the routes of the login checks come from /api/v0/access. A place of a
// password is its name, file and line. The views hold no value.
func securityTool(ctx context.Context, s *Server, in securityArgs, e *Envelope) error {
	tagRow("MC-60")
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
	switch in.Kind {
	case "", securityLoginKind, "passwords", securityOutsideKind, "ports", securityUncalledKind:
	default:
		return badRequest("kind must be login_checks, passwords, outside_systems, ports or uncalled_routes, not %q", in.Kind)
	}
	if in.State != "" && in.Kind != securityLoginKind {
		return badRequest("state is for kind login_checks")
	}
	if in.Tests && (in.Kind == securityLoginKind || in.Kind == securityUncalledKind) {
		return badRequest("%s lists no route of a test; leave tests out", in.Kind)
	}
	e.Request["detail"], e.Request["limit"], e.Request["cursor"] = detail, n, in.Cursor
	q := url.Values{}
	if err := s.memberParam(e, q, in.Repository); err != nil {
		return err
	}
	if in.Tests {
		e.Request["tests"] = true
		q.Set("tests", "true")
	}
	v, err := decisionView(ctx, s, "/api/v0/security", q)
	if err != nil {
		return err
	}
	summary := map[string]any{"known": v["known"], "reason": v["reason"], "files": v["files"]}
	e.Summary, e.Results = summary, []any{}
	if v["known"] != true {
		e.unknown("MC-60", "security_not_read", "the last index run did not store these facts: index again with this version", nil)
		return nil
	}
	if text := str(v["config_error"]); text != "" {
		e.unknown("MC-60", "config_not_read", "graphvein.yaml does not load, so its test and documentation folders and login marks are not applied: "+text, nil)
	}
	full := detail == detailFull
	var kinds, rows []any
	notes, assumptions := map[string]any{}, map[string]any{}
	for _, raw := range listOf(v["kinds"]) {
		k, _ := raw.(map[string]any)
		name := str(k["kind"])
		if in.Kind != "" && in.Kind != name {
			continue
		}
		kinds = append(kinds, securityCounts(k))
		for _, x := range listOf(k["notes"]) {
			m, _ := x.(map[string]any)
			notes[str(m["id"])] = m["text"]
		}
		for _, x := range listOf(k["assumptions"]) {
			m, _ := x.(map[string]any)
			assumptions[str(m["id"])] = m
		}
		if name == in.Kind {
			// The calls whose address is not known follow the systems.
			rows = append(listOf(k["rows"]), listOf(k["calls_not_known"])...)
		}
		securityNotSearched(e, name, k, full)
	}
	summary["kinds"] = kinds
	if in.Kind == securityLoginKind {
		return securityLogins(ctx, s, in, e, q, full, offset, n)
	}
	what := in.Kind
	if in.Kind == "" {
		what, rows = "first", listOf(v["first"])
		if more := str(v["first_more"]); more != "" && more != "0" {
			e.omitHow("first", more+" more causes: call security with a kind for all rows")
		}
	}
	out := make([]any, 0, len(rows))
	for _, raw := range rows {
		m, _ := raw.(map[string]any)
		out = append(out, securityRow(e, what, m, full))
	}
	listed := page(e, out, offset, n)
	e.Results = listed
	named := map[string]any{}
	for _, raw := range listed {
		m, _ := raw.(map[string]any)
		for _, id := range listOf(m["notes"]) {
			named[str(id)] = notes[str(id)]
		}
		if a, ok := assumptions[str(m["assumption"])].(map[string]any); ok {
			e.addAssumption(Assumption{ID: str(a["id"]), Text: assumptionBasis(a), Row: "MC-60"})
		}
	}
	if len(named) > 0 {
		summary["notes"] = named
	}
	e.unknown("MC-60", "declared_not_tested", "this is what the code and the deployment files declare; Graphvein tests nothing, and what it did not see may still exist", nil)
	return nil
}

// assumptionBasis is the text of an assumption with what it was checked on.
func assumptionBasis(a map[string]any) string {
	if judged := str(a["judged"]); judged != "" && judged != "0" {
		return fmt.Sprintf("%s (%s of %s judged places held one)", str(a["text"]), str(a["right"]), judged)
	}
	return str(a["text"]) + " (not yet checked on public repositories)"
}

// securityCounts is one kind of the summary: its numbers and its line.
func securityCounts(k map[string]any) map[string]any {
	out := map[string]any{}
	for _, f := range []string{"kind", "count", "in_files", "not_known", "to_replace", "public_by_design", "groups", "text", "about", "login"} {
		if k[f] != nil {
			out[f] = k[f]
		}
	}
	return out
}

// securityNotSearched says which files a kind does not cover.
func securityNotSearched(e *Envelope, kind string, k map[string]any, full bool) {
	read, _ := k["read"].(map[string]any)
	var texts []string
	var causes []any
	for _, raw := range listOf(read["left_out"]) {
		m, _ := raw.(map[string]any)
		texts = append(texts, str(m["text"]))
		cause := map[string]any{"cause": m["cause"], "count": m["count"]}
		if files := listOf(m["files"]); full {
			cause["files"] = files
		} else if len(files) > 0 {
			e.omitHow("unknowns.files_not_searched.files", "the files themselves: security with detail full")
		}
		causes = append(causes, cause)
	}
	if len(texts) > 0 {
		e.unknown("MC-60", "files_not_searched", kind+": "+strings.Join(texts, " "), map[string]any{"kind": kind, "causes": causes})
	}
}

// securityRow is an entry of the first list or a row of a kind.
func securityRow(e *Envelope, what string, m map[string]any, full bool) map[string]any {
	out := map[string]any{}
	if m["row"] == "SO-11" {
		out["address"] = "not known"
	}
	for _, k := range sortedKeys(m) {
		switch {
		case k == "ide", k == "source":
			e.omit("ide")
		case k == "places" && full:
			out[k] = withoutEditor(e, listOf(m[k]))
		case k == "places":
			// One call is the row's own place.
			if n := len(listOf(m[k])); n > 1 {
				out["calls"] = n
				e.omitHow(what+".places", "each call with its method, path and address: security with detail full")
			}
		case k == "routes" && !full:
			if routes := listOf(m[k]); len(routes) > 0 {
				var names []any
				for _, raw := range routes[:min(len(routes), securityKeys)] {
					r, _ := raw.(map[string]any)
					names = append(names, strings.TrimSpace(str(r["method"])+" "+str(r["path"])))
				}
				out["reached_from"], out["reached_from_count"] = names, len(routes)
			}
		case full:
			out[k] = m[k]
		case k == "file" && m["line"] != nil:
			out["at"] = str(m["file"]) + ":" + str(m["line"])
		case k == "line":
		case k == "key", k == "row", k == "step":
			e.omitHow(what+"."+k, "the identity of a row, its claim row or its place in the fixed order: security with detail full")
		case k == "keys":
			keys := listOf(m[k])
			if len(keys) > securityKeys {
				out["key_count"] = len(keys)
				keys = keys[:securityKeys]
				e.omitHow("first.keys", fmt.Sprintf("an entry shows %d; all: security with its kind, or detail full", securityKeys))
			}
			out[k] = keys
		default:
			out[k] = m[k]
		}
	}
	if p := str(m["provenance"]); p != "" {
		e.label("security_place", p)
	}
	return out
}

// withoutEditor are the calls of an outside system without their editor links.
func withoutEditor(e *Envelope, list []any) []any {
	out := make([]any, 0, len(list))
	for _, raw := range list {
		m, _ := raw.(map[string]any)
		p := map[string]any{}
		for k, v := range m {
			if k == "ide" || k == "source" {
				e.omit("ide")
				continue
			}
			p[k] = v
		}
		out = append(out, p)
	}
	return out
}

// securityLogins lists the routes, server actions and procedures of one state
// as /api/v0/access orders them.
func securityLogins(ctx context.Context, s *Server, in securityArgs, e *Envelope, q url.Values, full bool, offset, n int) error {
	state := orDefault(in.State, "none_seen")
	e.Request["state"] = state
	aq := url.Values{}
	if r := q.Get("repository"); r != "" {
		aq.Set("repository", r)
	}
	if state != "all" {
		aq.Set("state", state)
	}
	v, err := decisionView(ctx, s, "/api/v0/access", aq)
	if err != nil {
		return err
	}
	texts := map[string]map[string]any{}
	for _, raw := range listOf(v["assumptions"]) {
		m, _ := raw.(map[string]any)
		texts[str(m["id"])] = m
	}
	reasons := map[string]any{}
	for _, raw := range listOf(v["causes"]) {
		m, _ := raw.(map[string]any)
		reason, _ := m["reason"].(map[string]any)
		reasons[str(m["id"])] = map[string]any{"text": placedReason(reason), "routes": m["routes"]}
	}
	named := map[string]any{}
	listed := page(e, listOf(v["rows"]), offset, n)
	rows := make([]any, 0, len(listed))
	for _, raw := range listed {
		m, _ := raw.(map[string]any)
		for _, id := range listOf(m["assumption_ids"]) {
			if a := texts[str(id)]; a != nil {
				e.addAssumption(Assumption{ID: str(id), Text: str(a["text"]), Row: "MC-60"})
			}
		}
		e.label("login_check", str(m["state"]))
		if full {
			rows = append(rows, m)
			continue
		}
		row := securityLogin(e, m)
		if ids := listOf(m["reason_ids"]); len(ids) > 0 && reasons[str(ids[0])] != nil {
			row["reason_id"], named[str(ids[0])] = ids[0], reasons[str(ids[0])]
		} else if why := str(m["why"]); why != "" && m["state"] == "not_known" {
			row["why"] = why
		}
		rows = append(rows, row)
	}
	e.Results = rows
	if summary, ok := e.Summary.(map[string]any); ok && len(named) > 0 {
		summary["login_check_reasons"] = named
	}
	e.unknown("MC-60", "declared_not_tested", "the state says what the code shows; Graphvein tests nothing, and a check in a proxy or gateway outside the repository is not part of it", nil)
	return nil
}

func securityLogin(e *Envelope, m map[string]any) map[string]any {
	front, _ := m["front"].(map[string]any)
	out := map[string]any{"id": m["id"], "name": strings.TrimSpace(str(m["method"]) + " " + str(m["path"])), "at": str(m["file"]) + ":" + str(m["line"]), "state": m["state"]}
	set := func(key string, val any) {
		if s, ok := val.(string); val != nil && val != false && (!ok || s != "") {
			out[key] = val
		}
	}
	if m["kind"] != "route" {
		set("kind", m["kind"])
	}
	set("front", front["line"])
	set("only_behind_checks", front["only_behind_checks"])
	if m["opened"] != nil || m["open_by_you"] != nil {
		out["open_on_purpose"] = true
	}
	var checks, tables []any
	for _, raw := range listOf(m["checks"]) {
		c, _ := raw.(map[string]any)
		if text := str(c["confidence"]); text != "" && text != "1" {
			out["provenance"], out["confidence"] = "inferred", c["confidence"]
		}
		checks = append(checks, fmt.Sprintf("%s (%s:%s)", str(c["name"]), str(c["file"]), str(c["line"])))
	}
	for _, raw := range listOf(m["tables_written"]) {
		t, _ := raw.(map[string]any)
		tables = append(tables, t["name"])
	}
	if checks != nil {
		out["checks"] = checks
	}
	if tables != nil {
		out["writes"] = tables
	}
	switch unread := str(m["tables_unread"]); {
	case unread != "":
		if tables == nil {
			out["writes"] = "not known"
		}
		e.unknown("MC-60", "writes_not_read", unread+" A route without a table can still write to one.", nil)
	case m["tables_read_complete"] == false:
		out["writes_complete"] = false
	}
	if ids := listOf(m["assumption_ids"]); len(ids) > 0 {
		out["assumption_ids"] = ids
	}
	e.omitHow("rows.reasons, steps, reads, asks, front", "what was read on the way and who calls the route: security with detail full, or endpoint with the id")
	return out
}
