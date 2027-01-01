package access

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/frameworkname"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

// This file settles the login checks that ask another service (rows LC-29 to
// LC-38): the stored link of the call leads to the route that is asked, whose
// own login check picks the answer. Nothing is stored, so an answer is never
// older than the index of the service that gives it.

// askDepth bounds the services that ask each other in a row (LC-38).
const askDepth = 4

// Across is the project a repository is read in: the links between its
// members. The zero value reads the repository alone.
type Across struct {
	Project string
	Links   []store.ProjectLink
}

// AcrossOf are the links of a project as its last link pass stored them; none
// when the project's file has changed since.
func AcrossOf(project string, v projectlink.View) Across {
	out := Across{Project: project}
	if !v.ManifestChanged {
		out.Links = v.Set.Links
	}
	return out
}

type routeKey struct{ repository, id string }

// answered is a route's settled result.
type answered struct {
	result logincheck.Result
	asked  []logincheck.Asked
	// loops are the routes being read that its questions lead back to.
	loops map[routeKey]bool
	// height counts the services asked in a row.
	height int
}

type settler struct {
	ctx     context.Context
	s       Reader
	links   map[routeKey][]store.ProjectLink
	kinds   map[routeKey][]contract.Node
	nodes   map[routeKey]*contract.Node
	found   map[routeKey]*place
	done    map[routeKey]*answered
	active  map[routeKey]bool
	compose map[string][]composeService
	err     error
}

// place is what the stored links of one call lead to.
type place struct {
	whole    bool
	external string
	service  string
	stale    bool
	targets  []target
}

type target struct {
	routeKey
	confidence float64
	member     bool
}

func newSettler(ctx context.Context, s Reader, a Across) *settler {
	t := &settler{ctx: ctx, s: s, links: map[routeKey][]store.ProjectLink{}, kinds: map[routeKey][]contract.Node{}, nodes: map[routeKey]*contract.Node{}, found: map[routeKey]*place{}, done: map[routeKey]*answered{}, active: map[routeKey]bool{}, compose: map[string][]composeService{}}
	for _, l := range a.Links {
		if l.Kind == "calls_route" {
			k := routeKey{l.Source.Repository, l.Source.Identity}
			t.links[k] = append(t.links[k], l)
		}
	}
	return t
}

// route settles one route node of a repository.
func (t *settler) route(repository string, n *contract.Node) (*answered, error) {
	a := t.settle(repository, n)
	if t.err != nil {
		return nil, t.err
	}
	return a, nil
}

func (t *settler) settle(repository string, n *contract.Node) *answered {
	return t.settleAs(routeKey{repository, n.Identity}, repository, n)
}

// settleAs settles the login check of n under a key of its own.
func (t *settler) settleAs(k routeKey, repository string, n *contract.Node) *answered {
	if a := t.done[k]; a != nil {
		return a
	}
	a := &answered{loops: map[routeKey]bool{}}
	r, err := logincheck.Read(n.Attributes, frameworkname.Of(text(n.Attributes, "framework")))
	if err != nil {
		t.fail(fmt.Errorf("route %s: %w", n.Identity, err))
		return a
	}
	t.active[k] = true
	a.result, a.asked = logincheck.Settle(r, func(c logincheck.AskedCall) logincheck.Found { return t.look(repository, c, a) })
	delete(t.active, k)
	delete(a.loops, k)
	t.done[k] = a
	return a
}

func (t *settler) fail(err error) {
	if t.err == nil {
		t.err = err
	}
}

// look is what is known of the place a call reaches.
func (t *settler) look(repository string, c logincheck.AskedCall, from *answered) logincheck.Found {
	call := t.call(repository, c)
	if call == nil || t.err != nil {
		return logincheck.Found{}
	}
	p := t.place(repository, call)
	out := logincheck.Found{Call: true, Whole: p.whole, External: p.external}
	for _, to := range p.targets {
		n := t.node(to.routeKey)
		if n == nil {
			out.Whole = false
			continue
		}
		row := routeOf(n)
		r := logincheck.AskedRoute{ID: to.id, Method: row.Method, Path: row.Path, File: row.File, Line: row.Line, Service: p.service, Confidence: to.confidence}
		if r.Service == "" {
			r.Service, _ = t.serviceOf(to.repository, n.File)
		}
		if to.member {
			r.Repository = to.repository
			if r.Service == "" {
				r.Service = to.repository
			}
		}
		if t.active[to.routeKey] {
			from.loops[to.routeKey] = true
			r.Serves(logincheck.Result{State: logincheck.NotKnown}, true)
			out.Routes = append(out.Routes, r)
			continue
		}
		sub := t.settle(to.repository, n)
		for l := range sub.loops {
			from.loops[l] = true
		}
		if from.height <= sub.height {
			from.height = sub.height + 1
		}
		if sub.height+1 > askDepth {
			r.Serves(logincheck.Result{State: logincheck.NotKnown}, false)
		} else {
			r.Serves(sub.result, len(sub.loops) > 0)
		}
		out.Routes = append(out.Routes, r)
	}
	return out
}

func (t *settler) clientCalls(repository string) []contract.Node {
	return t.kind(repository, "client_call")
}

// call is the one stored call at the place of a question.
func (t *settler) call(repository string, c logincheck.AskedCall) *contract.Node {
	list := t.clientCalls(repository)
	var out *contract.Node
	for i := range list {
		n := &list[i]
		if n.File != c.File || n.Span == nil || c.Line < n.Span.StartLine || c.Line > n.Span.EndLine {
			continue
		}
		if m := text(n.Attributes, "method"); c.Method == "" || m != c.Method || out != nil {
			return nil
		}
		out = n
	}
	return out
}

func (t *settler) node(k routeKey) *contract.Node {
	if n, ok := t.nodes[k]; ok {
		return n
	}
	list, err := t.s.NodesByIdentity(t.ctx, k.repository, []string{k.id})
	if err != nil {
		t.fail(fmt.Errorf("reading the asked route: %w", err))
	}
	t.nodes[k] = nil
	if len(list) == 1 {
		t.nodes[k] = &list[0]
	}
	return t.nodes[k]
}

// callPaths are the parts of a call node that this package reads.
type callPaths struct {
	Status   string `json:"status"`
	Identity struct {
		Endpoint string `json:"endpoint"`
	} `json:"service_identity"`
}

func pathsOf(n *contract.Node) (list []callPaths, service string) {
	data, _ := json.Marshal(n.Attributes["paths"])
	if json.Unmarshal(data, &list) != nil {
		return nil, ""
	}
	for i, p := range list {
		if i > 0 && p.Identity.Endpoint != service {
			return list, ""
		}
		service = p.Identity.Endpoint
	}
	return list, service
}

// place follows the links of a call. A link inside the repository wins over
// one between the members of a project.
func (t *settler) place(repository string, call *contract.Node) *place {
	k := routeKey{repository, call.Identity}
	if p := t.found[k]; p != nil {
		return p
	}
	p := &place{}
	t.found[k] = p
	paths, service := pathsOf(call)
	edges, err := t.s.Edges(t.ctx, repository, []string{call.Identity}, []string{"calls_route", "calls_external"}, store.Outgoing)
	if err != nil {
		t.fail(fmt.Errorf("reading the links of a call: %w", err))
		return p
	}
	for _, e := range edges {
		if e.Kind == "calls_external" {
			if n := t.node(routeKey{repository, e.Target}); n != nil {
				p.external = n.Name
			}
			continue
		}
		p.targets = append(p.targets, target{routeKey{repository, e.Target}, e.Confidence, false})
	}
	p.service = service
	linked := 0
	for _, x := range paths {
		if x.Status == "linked" {
			linked++
		}
	}
	p.whole = len(paths) > 0 && linked == len(paths) && len(p.targets) > 0
	if len(p.targets) > 0 || p.external != "" {
		return p
	}
	for _, l := range t.links[k] {
		if n := t.node(routeKey{l.Target.Repository, l.Target.Identity}); l.Source.ContentHash != call.ContentHash || n == nil || l.Target.ContentHash != n.ContentHash {
			// The code changed since the members were linked.
			p.targets, p.stale = nil, true
			break
		}
		p.targets = append(p.targets, target{routeKey{l.Target.Repository, l.Target.Identity}, l.Confidence, true})
	}
	// Each address of the call needs a link of its own; which link belongs to
	// which of several addresses is not read.
	p.whole = len(paths) == 1 && len(p.targets) > 0
	return p
}
