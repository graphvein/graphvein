package query

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// HandedOver is one place that hands the target over as a value: To is what
// takes it, as the code writes it ("" for a value without a name), In the
// record that holds the place.
type HandedOver struct {
	Repository string `json:"repository,omitempty"`
	To         string `json:"to"`
	In         string `json:"in"`
	File       string `json:"file"`
	Line       int    `json:"line"`
}

// Text is the place as one phrase: handed to m.Post in registerWebRoutes,
// routers/web/web.go:1649.
func (h HandedOver) Text() string {
	kind, _, name, err := contract.ParseIdentity(h.In)
	text := "handed over"
	if h.To != "" {
		text = "handed to " + h.To
	}
	if err == nil && kind != "file" {
		text += " in " + name
	}
	return text + ", " + h.File + ":" + strconv.Itoa(h.Line)
}

// CallsNotRead counts the calls in code that no row reads, and the files that
// hold them, among the files of the target's language; Tests are the calls in
// test files, which the other two leave out.
type CallsNotRead struct {
	Calls int `json:"calls"`
	Files int `json:"files"`
	Tests int `json:"calls_in_tests,omitempty"`
}

// Text says how many calls could not be read: 3 calls in 2 files could not be
// read, 5 more in tests.
func (n CallsNotRead) Text() string {
	calls := func(n int) string {
		if n == 1 {
			return "1 call"
		}
		return strconv.Itoa(n) + " calls"
	}
	if n.Calls == 0 {
		return calls(n.Tests) + " in tests could not be read"
	}
	files := strconv.Itoa(n.Files) + " files"
	if n.Files == 1 {
		files = "1 file"
	}
	text := calls(n.Calls) + " in " + files + " could not be read"
	if n.Tests > 0 {
		text += ", " + strconv.Itoa(n.Tests) + " more in tests"
	}
	return text
}

// handedOver lists the places that hand a function or method over as a value,
// in file and line order.
func handedOver(ctx context.Context, s store.Store, repository string, target contract.Node) ([]HandedOver, error) {
	if target.Kind != "function" && target.Kind != "method" {
		return nil, nil
	}
	edges, err := s.Edges(ctx, repository, []string{target.Identity}, []string{"passes_function"}, store.Incoming)
	if err != nil {
		return nil, fmt.Errorf("reading where %s is handed over: %w", target.Identity, err)
	}
	var files []string
	for _, e := range edges {
		for _, v := range e.Evidence {
			if id := fileIdentity(v.File); !slices.Contains(files, id) {
				files = append(files, id)
			}
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	nodes, err := s.NodesByIdentity(ctx, repository, files)
	if err != nil {
		return nil, fmt.Errorf("reading what %s is handed to: %w", target.Identity, err)
	}
	type place struct {
		file         string
		line, column int
	}
	takers := map[place]string{}
	for _, n := range nodes {
		var list []facts.HandedOver
		data, err := json.Marshal(n.Attributes[facts.HandedOverAttribute])
		if err != nil || json.Unmarshal(data, &list) != nil {
			continue
		}
		for _, h := range list {
			takers[place{n.File, h.Line, h.Column}] = h.To
		}
	}
	var out []HandedOver
	for _, e := range edges {
		for _, v := range e.Evidence {
			out = append(out, HandedOver{To: takers[place{v.File, v.Span.StartLine, v.Span.StartColumn}], In: e.Source, File: v.File, Line: v.Span.StartLine})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

// codeLanguage is the language that a file's functions are called in, by the
// ending of its name. TypeScript and JavaScript call each other.
func codeLanguage(file string) string {
	switch ext := strings.ToLower(path.Ext(file)); ext {
	case ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte":
		return ".ts"
	case ".pyi":
		return ".py"
	default:
		return ext
	}
}

// callsNotRead sums the calls that the file nodes of the target's language say
// are not read; nil when there is none.
func callsNotRead(files []contract.Node, target string, tests testscope.Rules) *CallsNotRead {
	out := &CallsNotRead{}
	for _, n := range files {
		if codeLanguage(n.File) != codeLanguage(target) {
			continue
		}
		if v, ok := n.Attributes[facts.CallsNotReadAttribute]; ok {
			if count, err := strconv.Atoi(fmt.Sprint(v)); err == nil && count > 0 {
				if testscope.Classify(n.File, tests) == testscope.Test {
					out.Tests += count
					continue
				}
				out.Calls += count
				out.Files++
			}
		}
	}
	if out.Calls+out.Tests == 0 {
		return nil
	}
	return out
}
