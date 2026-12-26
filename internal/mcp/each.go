package mcp

import (
	"encoding/json"
	"fmt"
)

// This file answers for each of a few nodes a target names (row MC-55).

// maxAnswered is the most nodes one name may match for each to be answered;
// above it the candidates are listed and none is.
const maxAnswered = 5

// Page sizes of an answer for several nodes, unless the call asks for others.
const (
	eachLimit    = 10
	eachUnknowns = 5
)

// answersEach are the tools that answer for each node.
var answersEach = map[string]bool{"callers": true, "source": true, "table": true}

// eachTarget is a tool's arguments that can be aimed at one of several
// matches. ok is false when they cannot, for example with the cursor of one
// answer.
type eachTarget[In any] interface {
	at(c candidate) (in In, ok bool)
}

func (a walkArgs) at(c candidate) (walkArgs, bool) {
	ok := a.Cursor == "" && a.UnknownsCursor == ""
	a.Target, a.Repository = c.id, orDefault(c.repo, a.Repository)
	if a.Limit == 0 {
		a.Limit = eachLimit
	}
	if a.UnknownsLimit == 0 {
		a.UnknownsLimit = eachUnknowns
	}
	return a, ok
}

func (a sourceArgs) at(c candidate) (sourceArgs, bool) {
	a.Target, a.Repository = c.id, orDefault(c.repo, a.Repository)
	return a, true
}

func (a tableArgs) at(c candidate) (tableArgs, bool) {
	ok := a.Cursor == "" && a.UnknownsCursor == ""
	a.Target, a.Repository = c.id, orDefault(c.repo, a.Repository)
	if a.Limit == 0 {
		a.Limit = eachLimit
	}
	if a.UnknownsLimit == 0 {
		a.UnknownsLimit = eachUnknowns
	}
	return a, ok
}

// mergeEach puts the answers for several nodes into one: a result per node
// with its own results, page, bounds and unknowns. What every part says, and
// the labels, assumptions and omissions, is said once.
func (e *Envelope) mergeEach(te *toolError, parts []*Envelope, project bool) {
	tagRow("MC-55")
	key := func(u Unknown) string { raw, _ := json.Marshal(u); return string(raw) }
	said := map[string]int{}
	for _, p := range parts {
		once := map[string]bool{}
		for _, u := range p.Unknowns {
			if k := key(u); !once[k] {
				once[k] = true
				said[k]++
			}
		}
	}
	e.unknown("MC-55", "several_matches", fmt.Sprintf("%d nodes have this name: each is answered apart, under its own identity", len(parts)), nil)
	common := map[string]bool{}
	for i, p := range parts {
		c := te.matches[i]
		r := map[string]any{"target": c.id, "results": p.Results}
		if project {
			r["repository"] = c.repo
		}
		if p.Error != nil {
			r["error"] = p.Error
		}
		if p.Summary != nil {
			r["summary"] = p.Summary
		}
		if len(p.Bounds) > 0 {
			r["bounds"] = p.Bounds
		}
		if p.Page != nil {
			if p.Page.More > 0 {
				p.Page.Text = fmt.Sprintf("%d more not shown; call again with this identity as the target", p.Page.More)
				p.Page.NextCursor = ""
			}
			r["page"] = p.Page
		}
		own := []Unknown{}
		for _, u := range p.Unknowns {
			k := key(u)
			switch {
			case said[k] < len(parts):
				own = append(own, u)
			case !common[k]:
				common[k] = true
				e.Unknowns = append(e.Unknowns, u)
			}
		}
		r["unknowns"] = own
		e.Results = append(e.Results, r)
		for _, a := range p.Assumptions {
			e.addAssumption(a)
		}
		for k, v := range p.labelSet {
			e.labelSet[k] = v
		}
		for k, v := range p.omitSet {
			e.omitSet[k] = v
		}
		for k, v := range p.assumeSet {
			e.assumeSet[k] = v
		}
		for k, v := range p.changedNodes {
			e.changedNodes[k] = v
		}
	}
	delete(e.Request, "resolved")
	e.Request["match"] = "several"
}
