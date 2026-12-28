package mcp

import (
	"context"
	"net/url"
	"strconv"
)

// decisionArgs are the decisions tool's arguments.
type decisionArgs struct {
	Record     string `json:"record,omitempty" jsonschema:"path of one record: answers what it states and everything it names"`
	Names      string `json:"names,omitempty" jsonschema:"only records that name this: a file path, node identity, 'METHOD /path' or a stored name"`
	Status     string `json:"status,omitempty" jsonschema:"proposed, accepted, rejected, deprecated, superseded, as_written (a status with no single agreed meaning) or not_read"`
	Folder     string `json:"folder,omitempty" jsonschema:"one record folder, as the summary lists it"`
	LeftOut    bool   `json:"left_out,omitempty" jsonschema:"list the files of record folders that are no records, each with its reason, in place of the records"`
	Repository string `json:"repository,omitempty" jsonschema:"project mode: the member (required when the project has several)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"records, or names of one record, per page (default 50, at most 500)"`
	Cursor     string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous page"`
}

// decisionsTool lists the decision records of a repository, or answers one
// (row MC-58, claim contract decision-records.md, ADR 0138). It passes on what
// /api/v0/decisions and /api/v0/decision state: the status as written, a
// meaning only where it has one, and which record replaces which.
func decisionsTool(ctx context.Context, s *Server, in decisionArgs, e *Envelope) error {
	tagRow("MC-58")
	if err := requireIndexed(s, e); err != nil {
		return err
	}
	offset, n, err := pageParams(in.Limit, in.Cursor)
	if err != nil {
		return err
	}
	e.Request["limit"], e.Request["cursor"] = n, in.Cursor
	q := url.Values{}
	if err := s.memberParam(e, q, in.Repository); err != nil {
		return err
	}
	if in.Record != "" {
		if in.Names != "" || in.Status != "" || in.Folder != "" || in.LeftOut {
			return badRequest("record names one record; leave names, status, folder and left_out out")
		}
		return decisionAnswer(ctx, s, in, e, q, offset, n)
	}
	for k, v := range map[string]string{"status": in.Status, "folder": in.Folder} {
		if v != "" {
			e.Request[k] = v
			q.Set(k, v)
		}
	}
	if in.LeftOut {
		e.Request["left_out"] = true
		q.Set("left_out", "true")
	}
	if in.Names != "" {
		e.Request["names"] = in.Names
		r, err := s.resolve(ctx, e, q.Get("repository"), in.Names, targetLookup{what: "stored node", routes: true})
		if err != nil {
			return err
		}
		q.Set("names", r.id)
	}
	q.Set("limit", strconv.Itoa(n))
	q.Set("offset", strconv.Itoa(offset))
	v, err := decisionView(ctx, s, "/api/v0/decisions", q)
	if err != nil {
		return err
	}
	e.Summary = map[string]any{"known": v["known"], "reason": v["reason"], "total": v["total"], "folders": v["folders"], "statuses": v["statuses"], "files_left_out": v["left_out_total"], "reasons": v["reasons"]}
	if v["known"] != true {
		e.unknown("MC-58", "records_not_read", "the last index run did not read decision records: index again with this version", nil)
	}
	rows := listOf(v["left_out"])
	if !in.LeftOut {
		if n := str(v["left_out_total"]); n != "0" && n != "" {
			e.omitHow("left_out", "the files of record folders that are no records: decisions with left_out")
		}
		rows = []any{}
		for _, raw := range listOf(v["records"]) {
			item, _ := raw.(map[string]any)
			rows = append(rows, decisionResult(e, item))
		}
	}
	total, _ := strconv.Atoi(str(v["total"]))
	e.Results = pageOf(e, rows, offset+len(rows), total)
	if total == 0 && v["known"] == true && !in.LeftOut {
		e.unknown("MC-58", "no_record_matches", "no decision record matches; records in wikis, issues and other folders are not read", nil)
	}
	return nil
}

func decisionView(ctx context.Context, s *Server, path string, q url.Values) (map[string]any, error) {
	raw, err := s.reader.Read(ctx, path, q)
	if err != nil {
		return nil, err
	}
	return decode(raw)
}

// decisionAnswer answers one record: the summary holds what it states, the
// results are what it names.
func decisionAnswer(ctx context.Context, s *Server, in decisionArgs, e *Envelope, q url.Values, offset, n int) error {
	_, repo, err := s.member(in.Repository, false)
	if err != nil {
		return err
	}
	e.Request["record"] = in.Record
	q.Set("path", cleanPath(s.rootOf(repo), in.Record))
	v, err := decisionView(ctx, s, "/api/v0/decision", q)
	if err != nil {
		return err
	}
	record, _ := v["record"].(map[string]any)
	e.Summary = map[string]any{"record": decisionResult(e, record), "relations": v["relations"], "named_by": v["named_by"], "reasons": v["reasons"], "assumptions": v["assumptions"]}
	rows := []any{}
	for _, raw := range listOf(v["mentions"]) {
		m, _ := raw.(map[string]any)
		row := map[string]any{}
		for _, k := range []string{"kind", "written", "line", "row", "provenance", "confidence", "assumption", "reason"} {
			if m[k] != nil {
				row[k] = m[k]
			}
		}
		if p := str(m["provenance"]); p != "" {
			e.label("provenance", p)
		}
		var targets []any
		for _, raw := range listOf(m["targets"]) {
			t, _ := raw.(map[string]any)
			targets = append(targets, map[string]any{"id": t["id"], "label": t["label"], "file": t["file"], "line": t["line"]})
		}
		if targets != nil {
			row["targets"] = targets
		}
		rows = append(rows, row)
	}
	e.Results = page(e, rows, offset, n)
	return nil
}

// decisionResult is one record without what only a page needs.
func decisionResult(e *Envelope, item map[string]any) map[string]any {
	row := map[string]any{}
	for _, k := range []string{"id", "path", "folder", "number", "status_group", "names", "names_reason", "replaced_by", "replaces", "amended_by", "amends"} {
		if item[k] != nil {
			row[k] = item[k]
		}
	}
	title, _ := item["title"].(map[string]any)
	row["title"] = title["text"]
	for _, k := range []string{"status", "date"} {
		field, _ := item[k].(map[string]any)
		short := map[string]any{}
		for _, f := range []string{"text", "more", "meaning", "declared", "label", "line", "reason"} {
			if field[f] != nil {
				short[f] = field[f]
			}
		}
		row[k] = short
	}
	e.label("decision_status", str(item["status_group"]))
	return row
}
