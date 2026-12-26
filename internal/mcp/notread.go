package mcp

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// notReadNote states, on an answer that covers routes, calls or a folder,
// the declared frameworks Graphvein does not read there (row MC-48, the
// frameworks not-read rows FN-S6, T124): an empty or short list is then
// not presented as complete for them. folder narrows the note to the
// manifests at, above or below a repository-relative folder ("" is the
// whole repository). It reads /api/v0/frameworks-not-read in the
// answer's scope (production leaves out test manifests, row FN-S3);
// q carries the member in project mode. Nothing is said when the list is
// not known (the overview tool says why) or empty.
func (s *Server) notReadNote(ctx context.Context, e *Envelope, q url.Values, scope, folder string, areas []string, what string) error {
	return s.notReadNoteFor(ctx, e, q, scope, func(dir string) bool { return related(folder, dir) }, areas, what)
}

// notReadAt is the note of an answer about one target (row MC-48): the
// declared frameworks of the manifests at the target file's folder or
// above it, whose code the target may belong to.
func (s *Server) notReadAt(ctx context.Context, e *Envelope, repository, file string) error {
	if file == "" || file == "." {
		return nil
	}
	q := url.Values{}
	if repository != "" && s.opt.Project != nil {
		q.Set("repository", repository)
	}
	folder := path.Dir(file)
	above := func(dir string) bool { return dir == "." || dir == folder || strings.HasPrefix(folder, dir+"/") }
	return s.notReadNoteFor(ctx, e, q, "production", above, nil, "their routes, procedures, tables, commands and tools, and the calls their code makes")
}

// notReadNoteFor is notReadNote with the manifest folders keep accepts.
func (s *Server) notReadNoteFor(ctx context.Context, e *Envelope, q url.Values, scope string, keep func(dir string) bool, areas []string, what string) error {
	nq := url.Values{"scope": {"production"}}
	if scope == "all" {
		nq.Set("scope", "all")
	}
	if r := q.Get("repository"); r != "" {
		nq.Set("repository", r)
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
	var kept, found []any
	var names, words []string
	for _, f := range listOf(m["frameworks"]) {
		fm, _ := f.(map[string]any)
		if len(areas) > 0 && !contains(areas, str(fm["area"])) {
			continue
		}
		if str(fm["evidence"]) == "code" {
			for _, dir := range listOf(fm["folders"]) {
				if keep(str(dir)) {
					found, words = append(found, fm), append(words, codeWords(fm))
					break
				}
			}
			continue
		}
		var manifests []string
		for _, mf := range listOf(fm["manifests"]) {
			if keep(path.Dir(str(mf))) {
				manifests = append(manifests, str(mf))
			}
		}
		if len(manifests) == 0 {
			continue
		}
		kept = append(kept, map[string]any{"framework": fm["framework"], "area": fm["area"], "packages": fm["packages"], "manifests": manifests})
		names = append(names, fmt.Sprintf("%s (%s)", str(fm["framework"]), strings.Join(manifests, ", ")))
	}
	if len(kept) > 0 {
		tagRow("MC-48")
		text := fmt.Sprintf("declared and not read: %s; %s are not in this answer, so it is not complete for them (declared only; this does not say they are used)", strings.Join(names, "; "), what)
		e.unknown("MC-48", "frameworks_not_read", text, kept)
	}
	if len(found) > 0 {
		tagRow("MC-48")
		e.unknown("MC-48", "frameworks_not_read", foundNotRead(words, "Their routes and addresses"), found)
	}
	// Row FN-S8 (review finding F6): a build manifest read only in part
	// may declare frameworks the list does not name; an answer covering
	// its folder says so instead of reading as complete.
	var partial []any
	var partialNames []string
	for _, p := range listOf(m["read_in_part"]) {
		pm, _ := p.(map[string]any)
		manifest := str(pm["manifest"])
		if manifest == "" || !keep(path.Dir(manifest)) {
			continue
		}
		partial = append(partial, map[string]any{"manifest": manifest, "forms": pm["forms"], "declarations_not_read": pm["declarations_not_read"], "reason": pm["reason"]})
		partialNames = append(partialNames, manifest+" ("+str(pm["reason"])+")")
	}
	if len(partial) > 0 {
		tagRow("MC-48")
		text := fmt.Sprintf("manifests read in part: %s; the frameworks their unread declarations name are not known, so this answer is not complete for %s", strings.Join(partialNames, "; "), what)
		e.unknown("MC-48", "manifest_read_in_part", text, partial)
	}
	return nil
}

// codeWords names what the files themselves show (row FN-S9): "servlets (3
// files)".
func codeWords(f map[string]any) string {
	n, _ := asInt(f["file_count"])
	plural := "s"
	if n == 1 {
		plural = ""
	}
	name := str(f["framework"])
	if name == "Servlets" { // notread.Servlets, inside a sentence
		name = "servlets"
	}
	return fmt.Sprintf("%s (%d file%s)", name, n, plural)
}

func foundNotRead(words []string, what string) string {
	return fmt.Sprintf("Found in the code and not read: %s. %s are missing from this answer.", strings.Join(words, ", "), what)
}

// notReadAreas are the frameworks not-read areas an answer about a
// transport's endpoints or calls does not cover (row MC-48); nil for a
// transport no area covers.
func notReadAreas(transport string) []string {
	switch transport {
	case "http":
		return []string{"http_routes", "rpc"}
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
