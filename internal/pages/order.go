package pages

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// callShape is what the order of the code block needs to know of a function:
// the functions of other files it calls, and the other folders it is called
// from. Only calls read as facts count.
type callShape struct{ calls, folders map[string]bool }

const (
	maxWriting  = 4 // handlers of routes that change something
	maxTogether = 5 // functions that bring other code together
	maxHelpers  = 3
	maxAlike    = 2 // functions of one file, or with one name
	helperFrom  = 5 // called from more other files than this: a helper
)

// codeOrder puts what does the work before what helps everywhere. "Work" of a
// function is the number of other files whose functions it calls, helpers left
// out: a page that only calls helpers of the pages has none. Calls that only put
// parts together (wiring) do not count either.
//  1. handlers of routes with another method than GET, HEAD or OPTIONS, one
//     per area of the API, most work first;
//  2. other functions with work in at least two files, at most one per file;
//  3. at most three functions called from the most other folders;
//  4. the other handlers of the routes shown, then the order by callers.
//
// Of one file, and of functions with one name, at most two are taken before
// the last step.
func (f *facts) codeOrder(ctx context.Context, shown []*Place) (block []*Place, total int, err error) {
	var edges []contract.Edge
	for _, kind := range []string{"exposes_route", "exposes_action"} {
		list, err := f.src.Store.EdgesOfKind(ctx, f.src.Repository, kind)
		if err != nil {
			return nil, 0, fmt.Errorf("reading %s edges: %w", kind, err)
		}
		edges = append(edges, list...)
	}
	handlers, areas := map[string]bool{}, map[string]string{}
	for _, e := range edges {
		route := f.places[KindRoute+":"+e.Target]
		if e.Provenance != "fact" || route == nil {
			continue
		}
		handlers["code:"+e.Source] = true
		if route.Word != "" { // a server action is an area of its own
			areas["code:"+e.Source] = route.Name
			continue
		}
		method, _, _ := strings.Cut(route.Name, " ")
		if !slices.Contains([]string{"GET", "HEAD", "OPTIONS", "ANY"}, method) {
			areas["code:"+e.Source] = pathStart(route.Name)
		}
	}
	work, folders := map[string]int{}, map[string]int{}
	list := slices.Clone(f.code)
	for k := range handlers {
		if f.places[k] != nil && !slices.Contains(list, k) {
			list = append(list, k)
		}
	}
	slices.Sort(list[len(f.code):])
	for _, k := range list {
		files := map[string]bool{}
		for id := range f.shape[k].calls {
			if f.calledFrom[id] <= helperFrom && !wiring(lastName(f.places[k].Name), id) {
				files[identityFile(id)] = true
			}
		}
		work[k], folders[k] = len(files), len(f.shape[k].folders)
	}
	by := func(size map[string]int) []string {
		out := slices.Clone(list)
		slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(size[b], size[a]) })
		return out
	}

	var out []*Place
	taken, files, names, seen := map[string]bool{}, map[string]int{}, map[string]int{}, map[string]bool{}
	last := func(p *Place) string { return lastName(p.Name) }
	take := func(list []string, limit, perFile int, fits func(string) bool) {
		for _, k := range list {
			p := f.places[k]
			if limit == 0 || len(out) == maxCode {
				return
			}
			if p == nil || taken[k] || files[p.File] >= perFile || perFile <= maxAlike && names[last(p)] >= maxAlike || !fits(k) {
				continue
			}
			taken[k] = true
			files[p.File]++
			names[last(p)]++
			out = append(out, p)
			limit--
		}
	}
	take(by(work), maxWriting, maxAlike, func(k string) bool {
		area, ok := areas[k]
		if !ok || seen[area] {
			return false
		}
		seen[area] = true
		return true
	})
	take(by(work), maxTogether, 1, func(k string) bool { return !handlers[k] && work[k] >= 2 })
	take(by(folders), maxHelpers, maxAlike, func(k string) bool { return folders[k] > 0 })
	var rest []string
	for _, r := range shown {
		rest = append(rest, "code:"+r.handler)
	}
	take(rest, maxCode, maxAlike, func(string) bool { return true })
	take(f.code, maxCode, maxCode, func(string) bool { return true })
	return out, len(list), nil
}

func lastName(name string) string { return name[strings.LastIndexAny(name, ".:#")+1:] }

// wiring says whether a call only puts parts together: it calls a constructor,
// or the function with its own name in the next folder.
func wiring(caller, callee string) bool {
	name := lastName(callee)
	return name == caller || strings.HasPrefix(strings.ToLower(name), "new")
}

func folderOf(file string) string { return path.Dir(file) }
