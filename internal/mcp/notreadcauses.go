package mcp

import (
	"context"
	"net/url"
	"strings"
)

// causesPath and causesLimit read the page "What Graphvein couldn't read" by
// cause (ADR 0145): its words are passed on as they are.
const (
	causesPath  = "/api/v0/unread/causes"
	causesLimit = "2000"
)

// causeText is a cause's row as one text: what is missing, what that means
// and how many answers of the user help.
func causeText(cause, help map[string]any) string {
	parts := []string{str(cause["title"]) + "."}
	if m := str(cause["meaning"]); m != "" {
		parts = append(parts, m)
	}
	if h := str(help["help"]); h != "" {
		parts = append(parts, h+" (tool unknowns).")
	}
	return strings.Join(parts, " ")
}

func (s *Server) readCauses(ctx context.Context, q url.Values, scope, limit string) (causes map[string]any, help map[string]map[string]any, err error) {
	cq := url.Values{"scope": {scope}, "limit": {limit}}
	aq := url.Values{}
	if r := q.Get("repository"); r != "" {
		cq.Set("repository", r)
		aq.Set("repository", r)
	}
	raw, err := s.reader.Read(ctx, causesPath, cq)
	if err != nil {
		return nil, nil, err
	}
	if causes, err = decode(raw); err != nil {
		return nil, nil, err
	}
	raw, err = s.reader.Read(ctx, "/api/v0/questions", aq)
	if err != nil {
		return nil, nil, err
	}
	asked, err := decode(raw)
	if err != nil {
		return nil, nil, err
	}
	help = map[string]map[string]any{}
	for _, c := range listOf(asked["causes"]) {
		m, _ := c.(map[string]any)
		help[str(m["id"])] = m
	}
	return causes, help, nil
}

// causesSummary is the short list of row MC-61 on the first page of an
// unfiltered unresolved answer: one line per cause.
func (s *Server) causesSummary(ctx context.Context, q url.Values, scope string) (map[string]any, error) {
	tagRow("MC-61")
	v, help, err := s.readCauses(ctx, q, scope, "1")
	if err != nil {
		return nil, err
	}
	list := []any{}
	for _, c := range listOf(v["causes"]) {
		m, _ := c.(map[string]any)
		list = append(list, map[string]any{"cause": m["id"], "text": causeText(m, help[str(m["id"])])})
	}
	return map[string]any{"text": v["lead"], "causes": list, "how": "call unresolved with cause for the whole list behind one"}, nil
}

// causeEntries answers unresolved with a cause (row MC-61): its words and
// groups in the summary, every item behind it as a paged list.
func (s *Server) causeEntries(ctx context.Context, e *Envelope, q url.Values, scope string, in unresolvedArgs, offset, n int) error {
	tagRow("MC-61")
	v, help, err := s.readCauses(ctx, q, scope, causesLimit)
	if err != nil {
		return err
	}
	var cause map[string]any
	var ids []string
	for _, c := range listOf(v["causes"]) {
		m, _ := c.(map[string]any)
		ids = append(ids, str(m["id"]))
		if str(m["id"]) == in.Cause {
			cause = m
		}
	}
	if cause == nil {
		if len(ids) == 0 {
			return badRequest("nothing is missing in this scope, so there is no cause %q", in.Cause)
		}
		return badRequest("cause must be one of %s, not %q", strings.Join(ids, ", "), in.Cause)
	}
	view, _ := cause["all"].(map[string]any)
	if view == nil {
		view, _ = cause["first"].(map[string]any)
	}
	groups, entries := []any{}, []any{}
	truncated := false
	for _, g := range listOf(view["groups"]) {
		gm, _ := g.(map[string]any)
		number := len(groups) + 1
		group := map[string]any{"group": number, "total": gm["total"]}
		for _, k := range []string{"title", "note", "code"} {
			if t := str(gm[k]); t != "" {
				group[k] = t
			}
		}
		groups = append(groups, group)
		cut, _ := gm["truncated"].(bool)
		truncated = truncated || cut
		for _, i := range listOf(gm["items"]) {
			im, _ := i.(map[string]any)
			if in.File != "" && !fileMatches(in.File, str(im["file"])) {
				continue
			}
			entry := map[string]any{"group": number}
			for k, val := range im {
				if k != "ide" && k != "source" && k != "full" && k != "mount" {
					entry[k] = val
				}
			}
			entries = append(entries, entry)
		}
	}
	summary := map[string]any{"cause": cause["id"], "count": cause["count"], "text": causeText(cause, help[in.Cause]), "about": cause["about"], "groups": groups}
	if h := help[in.Cause]; h != nil {
		summary["questions"] = h["groups"]
	}
	e.Summary = summary
	if in.Limit == 0 {
		n = fitting(entries, offset, n, shortRows)
		e.Request["limit"] = n
	}
	e.Results = page(e, entries, offset, n)
	if truncated {
		e.unknown("MC-61", "cause_list_cut", "a list holds more than "+causesLimit+" items: the first "+causesLimit+" are listed, the counts are complete", nil)
	}
	return nil
}
