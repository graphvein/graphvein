package server

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Commands and tools found, not read (rows EF-129 and CR-47): a file that
// registers them with a library Graphvein reads while no stored record
// holds the registration (row EF-19). A transport with such files is never
// "none found".

// registrationsNotRead is what a CLI or MCP transport leaves out.
type registrationsNotRead struct {
	// Text says it in one sentence.
	Text      string   `json:"text"`
	Count     int      `json:"count"`
	FileCount int      `json:"file_count"`
	Files     []string `json:"files"`
}

// readRegistrations reads a transport's registrations in scope, nil when
// there are none.
func readRegistrations(rd *reader, transport, scope string, rules testscope.Rules) (*registrationsNotRead, error) {
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{entrypoint.CodeRegistrationsUnread, entrypoint.CodeToolsUnread}, nil)
	if err != nil {
		return nil, fmt.Errorf("reading registrations not read: %w", err)
	}
	type library struct {
		count int
		files []string
	}
	counted, uncounted, made := map[string]*library{}, map[string]*library{}, map[string]*library{}
	files := map[string]bool{}
	out := &registrationsNotRead{}
	for _, d := range registrationNotices(diags) {
		if scope == scopeProduction && testscope.Classify(d.File, rules) == testscope.Test {
			continue
		}
		r, ok := entrypoint.ReadRegistrations(d.Code, d.Message)
		if !ok || r.Transport != transport {
			continue
		}
		name, to := r.Library, counted
		switch {
		case r.Made:
			to = made
		case r.Count == 0:
			to = uncounted
		}
		if to[name] == nil {
			to[name] = &library{}
		}
		to[name].count += r.Count
		if !slices.Contains(to[name].files, d.File) {
			to[name].files = append(to[name].files, d.File)
		}
		files[d.File] = true
		out.Count += r.Count
	}
	if len(files) == 0 {
		return nil, nil
	}
	where := func(l *library) string {
		if len(l.files) == 1 {
			return l.files[0]
		}
		return fmt.Sprintf("%d files", len(l.files))
	}
	noun, of := "command", "a command program"
	if transport == mcpTransport.Name {
		noun, of = "tool", "an MCP server"
	}
	var parts []string
	for _, name := range sortedLibraries(counted) {
		l := counted[name]
		word := noun
		if l.count != 1 {
			word += "s"
		}
		parts = append(parts, fmt.Sprintf("%d %s registered with %s in %s", l.count, word, name, where(l)))
	}
	for _, name := range sortedLibraries(uncounted) {
		with := ""
		if name != "" {
			with = " registered with " + name
		}
		parts = append(parts, fmt.Sprintf("%ss%s in %s", noun, with, where(uncounted[name])))
	}
	for _, name := range sortedLibraries(made) {
		parts = append(parts, fmt.Sprintf("the %ss of %s made with %s in %s", noun, of, name, where(made[name])))
	}
	out.Text = "Found, but not read: " + strings.Join(parts, "; ")
	out.Files = sortedKeys(files)
	out.FileCount = len(out.Files)
	if len(out.Files) > maxNotReadFiles {
		out.Files = out.Files[:maxNotReadFiles]
	}
	return out, nil
}

// registrationNotices leaves out what says nothing new of a file whose list
// of tools is written by hand: a second notice of it, and the one that a
// server is made there.
func registrationNotices(diags []contract.Diagnostic) []contract.Diagnostic {
	byHand := map[string]bool{}
	for _, d := range diags {
		if d.Code == entrypoint.CodeToolsUnread {
			byHand[d.File] = true
		}
	}
	seen := map[[2]string]bool{}
	var out []contract.Diagnostic
	for _, d := range diags {
		if d.Code == entrypoint.CodeToolsUnread {
			key := [2]string{d.File, d.Message}
			if seen[key] {
				continue
			}
			seen[key] = true
		} else if r, ok := entrypoint.ReadRegistrations(d.Code, d.Message); ok && r.Made && r.Transport == mcpTransport.Name && byHand[d.File] {
			continue
		}
		out = append(out, d)
	}
	return out
}

func sortedLibraries[T any](m map[string]*T) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
