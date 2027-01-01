package server

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// This file says which calls of a chain's functions are missing (row CH17 of
// docs/contract/claims/architecture-graph.md, ADR 0147): the index keeps each
// call it could not resolve with the function that makes it, so every function
// names its own, whether other calls of it are followed or not.

// missingCall is one stored unresolved call.
type missingCall struct {
	Name   *string       `json:"name"`
	Span   contract.Span `json:"span"`
	Caller *string       `json:"caller"`
}

const (
	unknownSitesAttribute = "unresolved_unknown_call_sites"
	// missingShown bounds the calls a sentence names, missingLookups the
	// names compared with the project's functions; the rest is taken for one.
	missingShown   = 5
	missingLookups = 400
)

// readMissing writes the sentence of every function of the downstream side
// that makes calls the index could not resolve.
func (w *chainWalk) readMissing() error {
	if w.dir != chainDirDown {
		return nil
	}
	w.missing = map[string]string{}
	files := map[string]string{} // file node: path
	var ids []string
	for _, id := range w.order {
		if m := w.member[id]; m.Kind != "function" && m.Kind != "method" || m.Repository != nil {
			continue
		}
		file, ok := identityFile(id)
		if !ok {
			continue
		}
		node, err := contract.Identity("file", file, file)
		if err == nil && files[node] == "" {
			files[node] = file
			ids = append(ids, node)
		}
	}
	nodes, err := w.rd.byIdentity(ids)
	if err != nil {
		return err
	}
	byCaller := map[string][]missingCall{}
	for node, file := range files {
		value, ok := nodes[node].Attributes[unknownSitesAttribute]
		if !ok {
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("reading the unresolved calls of %s: %w", file, err)
		}
		var sites []missingCall
		if err := json.Unmarshal(raw, &sites); err != nil {
			return fmt.Errorf("reading the unresolved calls of %s: %w", file, err)
		}
		for _, s := range sites {
			caller := ""
			if s.Caller != nil {
				caller = *s.Caller
			} else {
				// A call in a function without a name of its own belongs to
				// the member around it.
				caller = w.around(file, s.Span)
			}
			if s.Name != nil && w.member[caller] != nil {
				byCaller[caller] = append(byCaller[caller], s)
			}
		}
		// The function's own calls are known now: the count of its whole
		// file (row CH11) says less.
		for id := range w.leaves {
			if at, ok := identityFile(id); ok && at == file {
				delete(w.unresolved, id)
			}
		}
	}
	followed := map[string]bool{}
	for key := range w.edges {
		followed[key[0]] = true
	}
	declared := map[string]bool{}
	for _, id := range w.order {
		calls := byCaller[id]
		if len(calls) == 0 {
			continue
		}
		var named []missingCall
		others := 0
		for _, c := range calls {
			known, seen := declared[*c.Name]
			if !seen {
				known = true
				if len(declared) < missingLookups {
					if known, err = w.declares(*c.Name); err != nil {
						return err
					}
				}
				declared[*c.Name] = known
			}
			if known {
				named = append(named, c)
			} else {
				others++
			}
		}
		file, _ := identityFile(id)
		w.missing[id] = w.missingText(file, named, others, followed[id])
	}
	return nil
}

// around is the smallest function of the chain whose code holds a place, ""
// for none.
func (w *chainWalk) around(file string, at contract.Span) string {
	best, size := "", 0
	for _, id := range w.order {
		n := w.nodes[id]
		if n.File != file || n.Span == nil || n.Kind != "function" && n.Kind != "method" || at.StartLine < n.Span.StartLine || at.EndLine > n.Span.EndLine {
			continue
		}
		if lines := n.Span.EndLine - n.Span.StartLine; best == "" || lines < size {
			best, size = id, lines
		}
	}
	return best
}

// declares reports a function or method of the project with this name.
func (w *chainWalk) declares(name string) (bool, error) {
	for _, kind := range []string{"function", "method"} {
		found, err := w.rd.s.Nodes(w.rd.ctx, w.rd.repo, store.Query{Kind: kind, Term: name, Limit: 1})
		if err != nil {
			return false, fmt.Errorf("looking for a function %s: %w", name, err)
		}
		if len(found) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// missingText is "2 more calls in this function could not be followed:
// notifier.PushCommits (line 434), send (line 440)." A call whose name no
// function of the project has is only counted.
func (w *chainWalk) missingText(file string, named []missingCall, others int, followed bool) string {
	if len(named) == 0 {
		if followed {
			return ""
		}
		return amount(others, "call in this function matches", "calls in this function match") + " no function in the project."
	}
	slices.SortStableFunc(named, func(a, b missingCall) int { return a.Span.StartLine - b.Span.StartLine })
	more := ""
	if followed {
		more = "more "
	}
	// One entry per function called, with its first line.
	at := map[string]int{}
	var callees []string
	var lines, times []int
	for _, c := range named {
		callee := w.calleeText(file, c)
		i, seen := at[callee]
		if !seen {
			i = len(callees)
			at[callee] = i
			callees, lines, times = append(callees, callee), append(lines, c.Span.StartLine), append(times, 0)
		}
		times[i]++
	}
	var words []string
	rest := 0
	for i, callee := range callees {
		switch {
		case i >= missingShown:
			rest += times[i]
		case times[i] == 1:
			words = append(words, fmt.Sprintf("%s (line %d)", callee, lines[i]))
		default:
			words = append(words, fmt.Sprintf("%s (line %d and %s more)", callee, lines[i], thousands(times[i]-1)))
		}
	}
	if rest > 0 {
		words = append(words, thousands(rest)+" more")
	}
	text := amount(len(named), more+"call", more+"calls") + " in this function could not be followed: " + strings.Join(words, ", ") + "."
	if others > 0 {
		text += " " + amount(others, "other call matches", "other calls match") + " no function in the project."
	}
	return text
}

var calleeForm = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:(?:\.|\?\.|::)[\w$]+)*`)

// calleeText is the call as the code writes it, "notifier.PushCommits"; the
// stored name alone when the file changed or writes it in another form.
func (w *chainWalk) calleeText(file string, c missingCall) string {
	if w.source == nil {
		return *c.Name
	}
	lines := w.lines[file]
	if lines == nil {
		if w.lines == nil {
			w.lines = map[string][]string{}
		}
		lines = []string{}
		if data, ok := w.source(file); ok {
			lines = strings.Split(string(data), "\n")
		}
		w.lines[file] = lines
	}
	if n := c.Span.StartLine; n < 1 || n > len(lines) || c.Span.StartColumn > len(lines[n-1]) {
		return *c.Name
	}
	text := calleeForm.FindString(lines[c.Span.StartLine-1][c.Span.StartColumn:])
	if len(text) > 80 || text != *c.Name && !strings.HasSuffix(text, "."+*c.Name) && !strings.HasSuffix(text, "::"+*c.Name) {
		return *c.Name
	}
	return text
}

// storedSource reads files of the index as they were indexed.
func storedSource(files *confinedReader) func(file string) ([]byte, bool) {
	return func(file string) ([]byte, bool) {
		r := files.read(file)
		return r.data, r.state == "" && contract.ContentHash(r.data) == files.hashes[file]
	}
}
