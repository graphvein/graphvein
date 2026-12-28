package mcp

import (
	"context"
	"net/url"
	"strings"

	"github.com/graphvein/graphvein/internal/scan"
)

// leftOutShown is how many left-out folders an answer names; the count is
// always exact and the view lists all of them.
const leftOutShown = 5

// leftOutNote says that folders with source code were left out because of
// their name (row MC-59, ADR 0144): calls and routes in them are in no
// answer. A file filter keeps the folders at, above or below it. It passes
// on the sentences of /api/v0/left-out-folders and says nothing when there
// is no such folder or the last run did not record them. Folders of copied
// repositories are an unknown of their own, repositories_left_out.
func (s *Server) leftOutNote(ctx context.Context, e *Envelope, q url.Values, scope, filter string) error {
	lq := url.Values{"scope": {"production"}}
	if scope == "all" || scope == "test" {
		lq.Set("scope", "all")
	}
	if r := q.Get("repository"); r != "" {
		lq.Set("repository", r)
	}
	raw, err := s.reader.Read(ctx, "/api/v0/left-out-folders", lq)
	if err != nil {
		return err
	}
	v, err := decode(raw)
	if err != nil {
		return err
	}
	m, _ := v["left_out_folders"].(map[string]any)
	list, _ := m["folders"].(map[string]any)
	var folders, copied []any
	for _, f := range listOf(list["items"]) {
		fm, _ := f.(map[string]any)
		if !related(filter, str(fm["path"])) {
			continue
		}
		item := map[string]any{"path": fm["path"], "source_files": fm["source_files"], "reason": fm["reason"], "include": fm["include"]}
		if counted, _ := fm["counted"].(bool); counted {
			folders = append(folders, item)
		} else if str(fm["reason"]) == scan.ReasonCopies {
			copied = append(copied, item)
		}
	}
	leftOutFolders(e, m, folders, filter)
	if len(copied) > 0 {
		var lines []string
		for _, l := range listOf(m["copies"]) {
			lines = append(lines, str(l))
		}
		e.unknown("MC-59", "repositories_left_out", strings.Join(lines, " "), map[string]any{"folders": copied[:min(len(copied), leftOutShown)]})
	}
	return nil
}

// leftOutFolders is the unknown about the folders that may hold the
// project's own code.
func leftOutFolders(e *Envelope, m map[string]any, folders []any, filter string) {
	text := str(m["text"])
	if text == "" {
		return
	}
	if names := listOf(m["not_checked"]); len(names) > 0 {
		e.unknown("MC-59", "folders_not_checked", text, map[string]any{"names": names})
		return
	}
	if len(folders) == 0 {
		return
	}
	data := map[string]any{"count": m["count"], "folders": folders[:min(len(folders), leftOutShown)], "how_to_include": m["how_to_include"]}
	if filter != "" {
		data["in_filter"] = len(folders)
	}
	e.unknown("MC-59", "folders_left_out", text, data)
}
