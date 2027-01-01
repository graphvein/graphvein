package server

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/notread"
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

// registration is one stored notice of commands or tools not read, by the
// area of its transport.
type registration struct {
	entrypoint.Registrations
	area, file string
}

// registrationsIn reads the notices in scope.
func registrationsIn(rd *reader, scope string, rules testscope.Rules) ([]registration, error) {
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{entrypoint.CodeRegistrationsUnread, entrypoint.CodeToolsUnread}, nil)
	if err != nil {
		return nil, fmt.Errorf("reading registrations not read: %w", err)
	}
	var out []registration
	for _, d := range registrationNotices(diags) {
		if scope == scopeProduction && testscope.Classify(d.File, rules) == testscope.Test {
			continue
		}
		if r, ok := entrypoint.ReadRegistrations(d.Code, d.Message); ok {
			area := notread.AreaCLI
			if r.Transport == mcpTransport.Name {
				area = notread.AreaMCP
			}
			out = append(out, registration{r, area, d.File})
		}
	}
	return out, nil
}

// registrationWords says an area's registrations as the lines of libraries do
// ("click (59 commands in llm/cli.py)"), with the libraries, the files and how
// many registrations are counted.
func registrationWords(list []registration, area string) (words, names, files []string, count int) {
	type library struct {
		count int
		files []string
	}
	counted, uncounted, made := map[string]*library{}, map[string]*library{}, map[string]*library{}
	inFiles, named := map[string]bool{}, map[string]bool{}
	for _, r := range list {
		if r.area != area {
			continue
		}
		to := counted
		switch {
		case r.Made:
			to = made
		case r.Count == 0:
			to = uncounted
		}
		if to[r.Library] == nil {
			to[r.Library] = &library{}
		}
		l := to[r.Library]
		l.count += r.Count
		if !slices.Contains(l.files, r.file) {
			l.files = append(l.files, r.file)
		}
		inFiles[r.file] = true
		if r.Library != "" {
			named[r.Library] = true
		}
		count += r.Count
	}
	add := func(name, what string, l *library) {
		where := l.files[0]
		if len(l.files) > 1 {
			where = amount(len(l.files), "file", "files")
		}
		if name == "" {
			words = append(words, what+" in "+where)
			return
		}
		words = append(words, name+" ("+what+" in "+where+")")
	}
	one, many, of := "command", "commands", "commands of a program"
	if area == notread.AreaMCP {
		one, many, of = "tool", "tools", "tools of a server"
	}
	for _, name := range sortedLibraries(counted) {
		add(name, amount(counted[name].count, one, many), counted[name])
	}
	for _, name := range sortedLibraries(uncounted) {
		add(name, many, uncounted[name])
	}
	for _, name := range sortedLibraries(made) {
		add(name, of, made[name])
	}
	return words, sortedKeys(named), sortedKeys(inFiles), count
}

// registrationParts say per library what of it isn't read: "Effect: 6
// commands", or "Effect: commands" where the code doesn't fix the number.
func registrationParts(list []registration, area string) []string {
	one, many := "command", "commands"
	if area == notread.AreaMCP {
		one, many = "tool", "tools"
	}
	counts := map[string]int{}
	for _, r := range list {
		if r.area == area && r.Library != "" {
			counts[r.Library] += r.Count
		}
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		what := many
		if n := counts[name]; n > 0 {
			what = amount(n, one, many)
		}
		out = append(out, name+": "+what)
	}
	return out
}

// registrationsOf is what an area's transport leaves out, nil when nothing is.
func registrationsOf(list []registration, area string) *registrationsNotRead {
	words, _, files, count := registrationWords(list, area)
	if len(files) == 0 {
		return nil
	}
	return &registrationsNotRead{Text: notReadPrefix + strings.Join(words, ", "), Count: count, FileCount: len(files), Files: files[:min(len(files), maxNotReadFiles)]}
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
