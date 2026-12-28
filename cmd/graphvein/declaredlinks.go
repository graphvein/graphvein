package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/query"
)

// declaredLinks finds the results that rest on an entry of graphvein.yaml the
// user wrote: a call that is read through one, or whatever reaches the target
// through such a call. Each entry is said once above the results, with the
// number of results it covers; a result only says "declared by you".
type declaredLinks struct {
	// texts are the sentences in the order they are found, of the calls that
	// rest on each.
	texts []string
	rests map[string][]string
	count map[string]int
}

func newDeclaredLinks(results []query.Result) *declaredLinks {
	d := &declaredLinks{rests: map[string][]string{}, count: map[string]int{}}
	calls := map[string][]string{}
	for _, r := range results {
		if r.Node.Kind != "client_call" {
			continue
		}
		for _, a := range clients.LinkAssumptions(r.Node.Attributes, "") {
			if strings.HasPrefix(a.ID, "user_declared_") {
				calls[r.Node.Identity] = append(calls[r.Node.Identity], a.Text)
			}
		}
	}
	for _, r := range results {
		seen := map[string]bool{}
		add := func(identity string) {
			for _, text := range calls[identity] {
				if seen[text] {
					continue
				}
				seen[text] = true
				if d.count[text] == 0 {
					d.texts = append(d.texts, text)
				}
				d.count[text]++
				d.rests[r.Node.Identity] = append(d.rests[r.Node.Identity], text)
			}
		}
		add(r.Node.Identity)
		for _, e := range r.Path {
			add(e.Source)
			add(e.Target)
		}
	}
	return d
}

// header prints each entry once.
func (d *declaredLinks) header(w io.Writer, total int) {
	for _, text := range d.texts {
		verb := "rest"
		if d.count[text] == 1 {
			verb = "rests"
		}
		fmt.Fprintf(w, "%d of %d %s on graphvein.yaml, declared by you: %s\n", d.count[text], total, verb, plainText(text))
	}
}

// label marks one result.
func (d *declaredLinks) label(identity string) string {
	if len(d.rests[identity]) == 0 {
		return ""
	}
	return " declared by you"
}
