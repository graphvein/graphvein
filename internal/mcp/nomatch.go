package mcp

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file answers a question whose target names nothing (row MC-54): the
// nearest stored names, and the lines that hold the text, so that the
// caller need not ask again to get on.

const (
	// nearestNames is how many near names an answer lists.
	nearestNames = 5
	// missTexts is how many matching lines it lists.
	missTexts = 5
	// missBudget is the time the text search of such an answer may take.
	missBudget = 3 * time.Second
)

// lookupMiss is a target that names no stored node: what was looked for,
// and the names that end with it inside a name.
type lookupMiss struct {
	repo, target string
	lookup       targetLookup
	partial      []candidate
}

// answerMiss turns a miss into an answer: no results, the unknown that
// says so, and in the summary the nearest names apart from the text
// matches. It reports false when the repository holds no file at all.
func (s *Server) answerMiss(ctx context.Context, e *Envelope, message string, miss *lookupMiss) (bool, error) {
	repos := s.lookupRepos(e, miss.repo)
	indexed := false
	folder := strings.TrimSuffix(cleanPath(s.rootOf(miss.repo), miss.target), "/")
	inFolder := 0
	for _, r := range repos {
		hashes, err := s.opt.Store.FileHashes(ctx, s.storeRepo(r))
		if err != nil {
			return false, fmt.Errorf("reading the files of %s: %w", s.storeRepo(r), err)
		}
		indexed = indexed || len(hashes) > 0
		for f := range hashes {
			if folder != "" && strings.HasPrefix(f, folder+"/") {
				inFolder++
			}
		}
	}
	if !indexed {
		return false, nil
	}
	tagRow("MC-54")
	near, err := s.nearest(ctx, repos, miss)
	if err != nil {
		return false, err
	}
	summary := map[string]any{"nearest_names": near}
	text := message + ". It may still exist: the summary lists the nearest names in the index and the lines that hold the text. Neither answers the question"
	if inFolder > 0 {
		text = fmt.Sprintf("%s is a folder with %s in the index: name a function or a file in it", folder, filesText(inFolder))
	}
	var roots []textRoot
	for _, r := range repos {
		if root := s.rootOf(r); root != "" {
			roots = append(roots, textRoot{s.storeRepo(r), root})
		}
	}
	if len(roots) > 0 && inFolder == 0 {
		var found textFound
		term := ""
		for _, term = range textTerms(miss.target) {
			found, err = s.searchTexts(ctx, e, roots, server.TextQuery{Pattern: term, Limit: missTexts, Budget: missBudget})
			if err != nil {
				return false, err
			}
			if found.total.Lines > 0 {
				break
			}
		}
		if term != "" {
			texts := map[string]any{"label": textLabel, "text": term, "matching_lines": found.total.Lines, "files": found.total.Files, "files_searched": found.searched, "results": found.groups}
			if found.notReached > 0 {
				texts["files_not_reached"] = found.notReached
			}
			other := 0
			for c, n := range found.byCategory {
				if c != server.TextProduction {
					other += n.Lines
				}
			}
			if other > 0 {
				texts["other_lines"] = other
				e.omitHow("summary.text_matches.other_lines", "lines in test, documentation and generated files: call search_text with scope all")
			}
			if found.total.Lines > missTexts {
				e.omitHow("summary.text_matches past the first "+fmt.Sprint(missTexts), "call search_text with this text")
			}
			summary["text_matches"] = texts
		}
	}
	e.Summary, e.Results, e.Page = summary, []any{}, nil
	e.unknown("MC-54", "no_match", text, nil)
	return true, nil
}

// storeRepo is the store's name of a repository of lookupRepos.
func (s *Server) storeRepo(repo string) string { return orDefault(repo, s.opt.Repository) }

// rootOf is a repository's checkout, "" without one.
func (s *Server) rootOf(repo string) string {
	if s.opt.Project == nil {
		return s.opt.Root
	}
	for _, m := range s.opt.Project.Members {
		if m.Repository == repo && m.Checkout {
			return m.Path
		}
	}
	return ""
}

// cleanPath is a target written as a path in the form the index uses:
// without file:, ./ and the checkout's own folder.
func cleanPath(root, target string) string {
	target = strings.TrimPrefix(strings.TrimSpace(target), "file:")
	if root != "" {
		if rest, ok := strings.CutPrefix(strings.ReplaceAll(target, "\\", "/"), filepath.ToSlash(root)+"/"); ok {
			target = rest
		}
	}
	return strings.TrimPrefix(target, "./")
}

// textTerms are the texts to look for in the place of a target, best
// first: the target itself, then its last name. An identity's name and the
// path of a "METHOD /path" stand for them; a route's path is cut at its
// first parameter, which the callers' code does not hold.
func textTerms(target string) []string {
	target = strings.TrimSpace(target)
	if _, _, qualified, err := contract.ParseIdentity(target); err == nil {
		target = qualified
	}
	if routeForm(target) {
		_, target, _ = strings.Cut(target, " ")
		if k := strings.IndexAny(target, "{:<*[$"); k > 3 {
			target = target[:k]
		}
		return []string{target}
	}
	var out []string
	add := func(t string) {
		if len(t) >= 3 && len(t) <= server.MaxTextPattern && !strings.ContainsAny(t, "\r\n") && !contains(out, t) {
			out = append(out, t)
		}
	}
	add(target)
	add(lastName(target))
	return out
}

// lastName is the last name of a qualified name or path: save of User.save.
func lastName(name string) string {
	name = strings.TrimRight(name, "/.:#()")
	return name[strings.LastIndexAny(name, "/.:# ")+1:]
}

// nearest lists the stored names closest to a miss: the names that end with
// the target inside a name first, then for a route the routes with a similar
// path, else the names that hold it or share most of its words.
func (s *Server) nearest(ctx context.Context, repos []string, miss *lookupMiss) ([]any, error) {
	type scored struct {
		candidate
		score float64
	}
	var list []scored
	seen := map[candidate]bool{}
	for _, c := range miss.partial {
		if !seen[c] {
			seen[c] = true
			score := 0.0
			if _, file, _, err := contract.ParseIdentity(c.id); err == nil && testscope.Classify(file, testscope.Rules{}) == testscope.Test {
				score = 0.2
			}
			list = append(list, scored{c, score})
		}
	}
	add := func(repo, id string, score float64) {
		if c := (candidate{repo, id}); !seen[c] && score <= 0.5 {
			seen[c] = true
			list = append(list, scored{c, score})
		}
	}
	name := miss.target
	if _, _, qualified, err := contract.ParseIdentity(name); err == nil {
		name = qualified
	}
	for _, repo := range repos {
		if routeForm(miss.target) && (miss.lookup.kind == "" || miss.lookup.kind == "route") {
			method, wanted, _ := strings.Cut(miss.target, " ")
			rows, err := s.endpointRows(ctx, repo, "http", "all")
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				d := pathDistance(wanted, orDefault(str(row["path"]), str(row["pattern"])))
				if str(row["method"]) != method {
					d += 0.05
				}
				if testscope.Classify(str(row["file"]), testscope.Rules{}) == testscope.Test {
					d += 0.2
				}
				add(repo, str(row["id"]), d)
			}
			continue
		}
		last := lastName(name)
		if len(last) < 2 {
			continue
		}
		queries := []store.Query{{Kind: "table"}}
		if miss.lookup.kind != "table" {
			queries = nil
			for _, part := range nameParts(last) {
				queries = append(queries, store.Query{Contains: part})
			}
		}
		for i, q := range queries {
			if i > 0 && len(list) >= nearestNames {
				break
			}
			nodes, err := s.opt.Store.Nodes(ctx, s.storeRepo(repo), q)
			if err != nil {
				return nil, fmt.Errorf("looking for names near %q: %w", miss.target, err)
			}
			for _, n := range nodes {
				if server.TextPlace(n.Kind) && (miss.lookup.kind == "" || n.Kind == miss.lookup.kind) {
					d := nameDistance(last, lastName(orDefault(n.Name, n.QualifiedName)))
					if testscope.Classify(n.File, testscope.Rules{}) == testscope.Test {
						d += 0.2 // code that runs in production comes first
					}
					add(repo, n.Identity, d)
				}
			}
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score < list[j].score
		}
		if len(list[i].id) != len(list[j].id) {
			return len(list[i].id) < len(list[j].id)
		}
		return list[i].id < list[j].id
	})
	var out []candidate
	for _, c := range list[:min(len(list), nearestNames)] {
		out = append(out, c.candidate)
	}
	return s.candidateList(out), nil
}

// nameParts are the texts whose holders may be near name: the name, its
// longest word, and the halves of that word, one of which a single wrong
// letter leaves whole.
func nameParts(name string) []string {
	out := []string{name}
	longest := ""
	for _, w := range nameWords(name) {
		if len(w) > len(longest) {
			longest = w
		}
	}
	add := func(p string) {
		if len(p) >= 3 && !contains(out, p) {
			out = append(out, p)
		}
	}
	add(longest)
	if len(longest) >= 6 {
		add(longest[:len(longest)/2])
		add(longest[len(longest)/2:])
	}
	return out
}

// nameWords are the words of a name in lower case: getUserID and
// get_user_id are get, user, id.
func nameWords(name string) []string {
	var out []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, strings.ToLower(string(word)))
			word = nil
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
			flush()
		}
		word = append(word, r)
	}
	flush()
	return out
}

// nameDistance is how far a stored name is from the one asked for, 0 (the
// same but for case and separators) to 1: the smaller of the share of
// letters to change and the share of words not in both.
func nameDistance(asked, stored string) float64 {
	a, b := nameWords(asked), nameWords(stored)
	ja, jb := strings.Join(a, ""), strings.Join(b, "")
	if ja == jb {
		return 0
	}
	if len(ja) > 200 || len(jb) > 200 {
		return 1
	}
	letters := float64(editDistance(ja, jb)) / float64(max(len(ja), len(jb), 1))
	both := map[string]int{}
	for _, w := range a {
		both[w] |= 1
	}
	for _, w := range b {
		both[w] |= 2
	}
	shared := 0
	for _, in := range both {
		if in == 3 {
			shared++
		}
	}
	return min(letters, 1-float64(shared)/float64(max(len(both), 1)))
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		before := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := before
			if a[i-1] != b[j-1] {
				cost++
			}
			before = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(b)]
}

// apiVersion is a segment that says nothing about what a route is for.
var apiVersion = regexp.MustCompile(`^v[0-9]+$`)

// pathDistance is the share of the segments two route paths do not have in
// common, a parameter counting as any other parameter; api and a version
// count for nothing.
func pathDistance(a, b string) float64 {
	segments := func(p string) map[string]bool {
		out := map[string]bool{}
		for _, s := range strings.Split(p, "/") {
			if s == "" || s == "…" || s == "api" || apiVersion.MatchString(s) {
				continue
			}
			if strings.ContainsAny(s, "{:<*[$") {
				s = "{}"
			}
			// /flow and /flows are one name to whoever asks.
			out[strings.TrimSuffix(strings.ToLower(s), "s")] = true
		}
		return out
	}
	x, y := segments(a), segments(b)
	shared, literal := 0, false
	for s := range x {
		if y[s] {
			shared++
			literal = literal || s != "{}"
		}
	}
	all := len(x) + len(y) - shared
	if all == 0 || !literal {
		return 1
	}
	return 1 - float64(shared)/float64(all)
}

// pathTarget resolves a target written as a place in the code (row MC-56):
// a file (file:web/app.ts, web/app.ts, ./web/app.ts, its full path, or the
// end of one file's path), a line of it (web/app.ts:120) or a name in it
// (web/app.ts:save, web/app.ts#save, web/app.py::User::save). found is empty
// when the target is no such place.
func (s *Server) pathTarget(ctx context.Context, repos []string, target string, accept func(repo string, n contract.Node) bool) (found []candidate, match string, err error) {
	for _, repo := range repos {
		text := cleanPath(s.rootOf(repo), target)
		file, rest := text, ""
		if k := strings.IndexAny(text, ":#"); k >= 0 {
			file, rest = text[:k], strings.TrimLeft(text[k:], ":#")
		}
		if file == "" || !strings.ContainsAny(file, "./") || strings.ContainsAny(file, " ") {
			continue
		}
		hashes, err := s.opt.Store.FileHashes(ctx, s.storeRepo(repo))
		if err != nil {
			return nil, "", fmt.Errorf("reading the files of %s: %w", s.storeRepo(repo), err)
		}
		files := []string{file}
		if _, ok := hashes[file]; !ok {
			files = nil
			for f := range hashes {
				if strings.HasSuffix(f, "/"+file) {
					files = append(files, f)
				}
			}
			sort.Strings(files)
		}
		for _, f := range files {
			nodes, err := s.opt.Store.Nodes(ctx, s.storeRepo(repo), store.Query{File: f})
			if err != nil {
				return nil, "", fmt.Errorf("reading the nodes of %s: %w", f, err)
			}
			kept := nodes[:0]
			for _, n := range nodes {
				if accept(repo, n) {
					kept = append(kept, n)
				}
			}
			switch line := lineNumber(rest); {
			case rest == "":
				match = matchFile
				for _, n := range kept {
					if n.Kind == "file" {
						found = append(found, candidate{repo, n.Identity})
					}
				}
			case line > 0:
				match = matchLine
				if n := server.NodeAtLine(s.rootOf(repo), f, hashes[f], kept, line); n != nil && n.Kind != "file" {
					found = append(found, candidate{repo, n.Identity})
				}
			default:
				match = matchInFile
				for _, n := range resolveIn(strings.ReplaceAll(rest, "::", "."), kept) {
					found = append(found, candidate{repo, n.Identity})
				}
			}
		}
	}
	return found, match, nil
}

// lineNumber reads 120 of 120, 120-130, L120 and 120:8.
func lineNumber(s string) int {
	s = strings.TrimPrefix(s, "L")
	n := 0
	for i, r := range s {
		if r < '0' || r > '9' {
			if i == 0 || r != '-' && r != ':' {
				return 0
			}
			break
		}
		n = min(n*10+int(r-'0'), 1<<30)
	}
	return n
}

// componentNamed is the one component whose folder ends with name or whose
// own name it is ("" for none or several): the folder of a service is
// often called by its last part.
func (s *Server) componentNamed(ctx context.Context, repo, name string) string {
	found := ""
	for _, c := range s.components(ctx, repo) {
		id := str(c["id"])
		if id != "" && id != "." && (path.Base(id) == name || str(c["name"]) == name) {
			if found != "" {
				return ""
			}
			found = id
		}
	}
	return found
}
