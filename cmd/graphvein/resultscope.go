package main

import (
	"context"
	"fmt"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/testcode"
	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// resultScopes labels the text output of callers and impact with each
// reached node's scope (T124 review follow-up): the CLI keeps every
// result, so a test caller or a documentation example is named as one
// instead of reading as a production caller. It applies the answers' own
// rules: test scope first (the views' TestScoped), then documentation
// (the stored label, or a documentation folder with no production
// evidence, row DS-P).
type resultScopes struct {
	ctx      context.Context
	s        store.Store
	roots    map[string]string
	tests    map[string]testscope.Rules
	docs     map[string]testscope.Rules
	evidence map[string]*testscope.DocEvidence
}

// newResultScopes reads the rules of each repository from the
// graphvein.yaml under its root ("" for a project member without a
// checkout: the built-in rules).
func newResultScopes(ctx context.Context, s store.Store, roots map[string]string) *resultScopes {
	return &resultScopes{ctx: ctx, s: s, roots: roots, tests: map[string]testscope.Rules{}, docs: map[string]testscope.Rules{}, evidence: map[string]*testscope.DocEvidence{}}
}

func (r *resultScopes) rules(repository string) (testscope.Rules, testscope.Rules, error) {
	if t, ok := r.tests[repository]; ok {
		return t, r.docs[repository], nil
	}
	cfg := config.Defaults()
	if root := r.roots[repository]; root != "" {
		var err error
		if cfg, err = config.Load(root); err != nil {
			return testscope.Rules{}, testscope.Rules{}, fmt.Errorf("reading the scope rules of %s: %w", repository, err)
		}
	}
	var err error
	if cfg.Tests, err = testcode.WithStored(r.ctx, r.s, repository, cfg.Tests); err != nil {
		return testscope.Rules{}, testscope.Rules{}, fmt.Errorf("reading the test code of %s: %w", repository, err)
	}
	r.tests[repository], r.docs[repository] = cfg.Tests, cfg.Docs
	return cfg.Tests, cfg.Docs, nil
}

// label is " scope=test", " scope=documentation" or "" for production.
func (r *resultScopes) label(repository string, n contract.Node) (string, error) {
	tests, docs, err := r.rules(repository)
	if err != nil {
		return "", err
	}
	if server.TestScoped(n, tests) {
		return " scope=test", nil
	}
	if n.Attributes["scope"] == string(testscope.Documentation) {
		return " scope=documentation", nil
	}
	if n.File == "" || testscope.ClassifyDocs(n.File, docs) != testscope.Documentation {
		return "", nil
	}
	e := r.evidence[repository]
	if e == nil {
		var nodes []contract.Node
		for _, kind := range []string{"compose_identity", "service_listener", "route"} {
			got, err := r.s.Nodes(r.ctx, repository, store.Query{Kind: kind})
			if err != nil {
				return "", fmt.Errorf("reading the %s nodes of %s: %w", kind, repository, err)
			}
			nodes = append(nodes, got...)
		}
		ev := testscope.DocEvidenceOf(nodes, tests)
		e = &ev
		r.evidence[repository] = e
	}
	if e.Documentation(n.File, n.Attributes, docs) {
		return " scope=documentation", nil
	}
	return "", nil
}
