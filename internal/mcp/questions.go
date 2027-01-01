package mcp

import (
	"context"
	"net/url"
	"strconv"
)

// questionArgs are the unknowns tool's arguments.
type questionArgs struct {
	Kind       string `json:"kind,omitempty" jsonschema:"one kind: route_prefix, client_wrapper, env_base, unplaced_outbound, ignore_folder, decision_folder or include_folder (default: every kind)"`
	Repository string `json:"repository,omitempty" jsonschema:"project mode: the member (required when the project has several)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"questions per page (default 50, at most 500)"`
	Cursor     string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous page"`
}

// questionsTool lists the questions of "Help Graphvein read more" (row
// MC-45, claim row HR-31): the unknowns a user can answer, each with its
// evidence, the answer presets found while indexing, the gain in its unit
// and the declaration already written. It never previews or writes: the
// MCP server stays read-only, and an agent tells the user what to answer
// in the couldn't-read page, where the answer is previewed and confirmed.
func questionsTool(ctx context.Context, s *Server, in questionArgs, e *Envelope) error {
	tagRow("MC-45")
	if err := requireIndexed(s, e); err != nil {
		return err
	}
	offset, n, err := pageParams(in.Limit, in.Cursor)
	if err != nil {
		return err
	}
	e.Request["kind"], e.Request["limit"], e.Request["cursor"] = in.Kind, n, in.Cursor
	q := url.Values{"limit": {strconv.Itoa(500)}}
	if in.Kind != "" {
		q.Set("kind", in.Kind)
	}
	if err := s.memberParam(e, q, in.Repository); err != nil {
		return err
	}
	raw, err := s.reader.Read(ctx, "/api/v0/questions", q)
	if err != nil {
		return err
	}
	v, err := decode(raw)
	if err != nil {
		return err
	}
	e.Summary = map[string]any{"available": v["available"], "reason": v["reason"], "kinds": v["kinds"], "gain": v["gain"], "settings": v["settings"]}
	list, _ := v["questions"].(map[string]any)
	var entries []any
	for _, raw := range listOf(list["items"]) {
		item, _ := raw.(map[string]any)
		row := map[string]any{}
		for _, k := range []string{"kind", "key", "question", "evidence", "records", "answer", "presets", "hidden", "gain", "declared", "depends_on", "notes"} {
			row[k] = item[k]
		}
		if kind, ok := item["kind"].(string); ok {
			row["assumption"] = assumptionOfKind(v["kinds"], kind)
		}
		entries = append(entries, row)
	}
	if truncated, _ := list["truncated"].(bool); truncated {
		e.unknown("MC-45", "questions_truncated", "more than 500 questions: the first 500 by rank are listed", nil)
	}
	if entries == nil {
		entries = []any{}
	}
	e.Results = page(e, entries, offset, n)
	if in.Kind == "" {
		// MC-48: what no answer can bring in, because nothing reads it.
		if err := s.notReadNote(ctx, e, q, "production", "", nil); err != nil {
			return err
		}
	}
	e.unknown("MC-45", "answers_in_the_ui", "a question is answered in the couldn't-read page of graphvein serve (preview, then confirm); this server never writes a declaration", nil)
	return nil
}

// assumptionOfKind is the assumption id every record resting on a kind's
// declaration carries, from the view's kind table.
func assumptionOfKind(kinds any, id string) any {
	for _, raw := range listOf(kinds) {
		k, _ := raw.(map[string]any)
		if k["id"] == id {
			return k["assumption"]
		}
	}
	return nil
}
