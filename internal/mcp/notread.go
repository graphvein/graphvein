package mcp

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// notReadNote states, on an answer that covers routes, calls or a folder,
// what the repository uses there and Graphvein does not read (row MC-48, the
// frameworks not-read rows FN-S6 and FN-S10): an empty or short list is then
// not presented as complete. folder narrows the note to what lies at, above or
// below a repository-relative folder ("" is the whole repository), areas to
// kinds of libraries (nil for all). It passes on the lines of
// /api/v0/frameworks-not-read in the answer's scope; q carries the member in
// project mode. Nothing is said when the list is not known (the overview tool
// says why) or empty.
func (s *Server) notReadNote(ctx context.Context, e *Envelope, q url.Values, scope, folder string, areas []string) error {
	nq := url.Values{}
	if folder != "" && folder != "." {
		nq.Set("folder", folder)
	}
	return s.notReadLines(ctx, e, q, nq, scope, areas)
}

// notReadAt is the note of an answer about one target (row MC-48): what the
// package of the target's file declares and imports.
func (s *Server) notReadAt(ctx context.Context, e *Envelope, repository, file string, areas []string) error {
	if file == "" || file == "." {
		return nil
	}
	q := url.Values{}
	if repository != "" && s.opt.Project != nil {
		q.Set("repository", repository)
	}
	return s.notReadLines(ctx, e, q, url.Values{"file": {file}}, "production", areas)
}

func (s *Server) notReadLines(ctx context.Context, e *Envelope, q, nq url.Values, scope string, areas []string) error {
	nq.Set("scope", "production")
	if scope == "all" {
		nq.Set("scope", "all")
	}
	if r := q.Get("repository"); r != "" {
		nq.Set("repository", r)
	}
	if len(areas) > 0 {
		nq.Set("areas", strings.Join(areas, ","))
	}
	raw, err := s.reader.Read(ctx, "/api/v0/frameworks-not-read", nq)
	if err != nil {
		return err
	}
	v, err := decode(raw)
	if err != nil {
		return err
	}
	m, _ := v["frameworks_not_read"].(map[string]any)
	if known, _ := m["known"].(bool); !known {
		return nil
	}
	notReadUnknown(e, "MC-48", m)
	// Row FN-S8 (review finding F6): a build manifest read only in part
	// may declare frameworks the list does not name; an answer covering
	// its folder says so instead of reading as complete.
	var partial []any
	var partialNames []string
	for _, p := range listOf(m["read_in_part"]) {
		pm, _ := p.(map[string]any)
		manifest := str(pm["manifest"])
		if manifest == "" {
			continue
		}
		partial = append(partial, map[string]any{"manifest": manifest, "forms": pm["forms"], "declarations_not_read": pm["declarations_not_read"], "reason": pm["reason"]})
		partialNames = append(partialNames, manifest+" ("+str(pm["reason"])+")")
	}
	if len(partial) > 0 {
		tagRow("MC-48")
		text := fmt.Sprintf("manifests read in part: %s; the frameworks their unread declarations name are not known, so this answer is not complete for them", strings.Join(partialNames, "; "))
		e.unknown("MC-48", "manifest_read_in_part", text, partial)
	}
	return nil
}

// notReadUnknown passes on the lines of a frameworks_not_read value as one
// unknown, with the libraries and the number of files behind them.
func notReadUnknown(e *Envelope, row string, m map[string]any) {
	var lines []string
	for _, l := range listOf(m["lines"]) {
		lm, _ := l.(map[string]any)
		lines = append(lines, str(lm["text"])+" "+str(lm["means"]))
	}
	if len(lines) == 0 {
		return
	}
	tagRow(row)
	var found []any
	for _, f := range listOf(m["frameworks"]) {
		fm, _ := f.(map[string]any)
		item := map[string]any{"framework": fm["framework"], "area": fm["area"], "packages": fm["packages"]}
		if n, ok := asInt(fm["file_count"]); ok && n > 0 {
			item["files"] = n
		}
		if list := listOf(fm["manifests"]); len(list) > 0 {
			item["manifests"] = list
		}
		found = append(found, item)
	}
	e.unknown(row, "frameworks_not_read", strings.Join(lines, " "), found)
}

// registrationsUnknown says which commands or tools were found and not read
// (API row EF-129) when the note of the libraries, which has them in its
// lines, does not: for an index of an earlier version.
func registrationsUnknown(e *Envelope, row string, summary map[string]any) {
	if m, ok := summary["registrations_not_read"].(map[string]any); ok && !e.says("frameworks_not_read") {
		e.unknown(row, "registrations_not_read", str(m["text"]), nil)
	}
}

// Areas of libraries that hide what an answer lists: callers come in through
// entryAreas, and tables are used through tableAreas.
var (
	entryAreas = []string{"http_routes", "rpc", "cli", "mcp", "jobs", "messages"}
	tableAreas = []string{"orm", "migrations", "queries"}
	// definingAreas are those of them that define tables.
	definingAreas = []string{"orm", "migrations"}
)

// notReadAreas are the frameworks not-read areas an answer about a
// transport's endpoints or calls does not cover (row MC-48); nil for a
// transport no area covers.
func notReadAreas(transport string) []string {
	switch transport {
	case "http":
		return []string{"http_routes", "rpc", "messages"}
	case "cli", "mcp":
		return []string{transport}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// related reports whether a manifest's folder is the folder, above it or
// below it ("" or "." is the whole repository).
func related(folder, dir string) bool {
	folder = strings.TrimSuffix(folder, "/")
	if folder == "" || folder == "." || dir == "." {
		return true
	}
	return folder == dir || strings.HasPrefix(folder, dir+"/") || strings.HasPrefix(dir, folder+"/")
}
