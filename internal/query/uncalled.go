package query

import (
	"context"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// maxUncalledRoutes bounds UncalledRoutes; the target comes first, then
// the reached routes in result order.
const maxUncalledRoutes = 20

// UncalledRoutes are the routes a callers or impact walk reached, the
// target included, that no production call is linked to, each with what
// that means (ADR 0114): a walk that stops at a route is not proof that
// nothing calls it.
type UncalledRoutes struct {
	Count  int             `json:"count"`
	Routes []UncalledRoute `json:"routes"`
}

// UncalledRoute is one of them. Repository is set at project scope.
type UncalledRoute struct {
	Repository string `json:"repository,omitempty"`
	Route      string `json:"route"`
	uncalled.Result
}

type routeRef struct {
	repository string
	node       contract.Node
}

// uncalledRoutes evaluates the routes without a production caller. linked
// reports a caller outside the route's repository (project scope, else
// nil); facts are read only when such a route exists.
func uncalledRoutes(ctx context.Context, s store.Store, routes []routeRef, linked func(routeRef) bool, project bool, facts func() (uncalled.Facts, error)) (*UncalledRoutes, error) {
	byRepo := map[string][]string{}
	for _, r := range routes {
		byRepo[r.repository] = append(byRepo[r.repository], r.node.Identity)
	}
	type key struct{ repository, id string }
	called := map[key]bool{}
	for repo, ids := range byRepo {
		edges, err := s.Edges(ctx, repo, ids, []string{"calls_route"}, store.Incoming)
		if err != nil {
			return nil, err
		}
		var sources []string
		for _, e := range edges {
			sources = append(sources, e.Source)
		}
		nodes, err := s.NodesByIdentity(ctx, repo, sources)
		if err != nil {
			return nil, err
		}
		production := map[string]bool{}
		for _, n := range nodes {
			production[n.Identity] = uncalled.Production(n)
		}
		for _, e := range edges {
			if production[e.Source] {
				called[key{repo, e.Target}] = true
			}
		}
	}
	var open []routeRef
	for _, r := range routes {
		if !called[key{r.repository, r.node.Identity}] && (linked == nil || !linked(r)) {
			open = append(open, r)
		}
	}
	if len(open) == 0 {
		return nil, nil
	}
	f, err := facts()
	if err != nil {
		return nil, err
	}
	out := &UncalledRoutes{Count: len(open), Routes: []UncalledRoute{}}
	if len(open) > maxUncalledRoutes {
		open = open[:maxUncalledRoutes]
	}
	for _, r := range open {
		u := UncalledRoute{Route: r.node.Identity, Result: f.Route(uncalled.RouteOf(r.node))}
		if project {
			u.Repository = r.repository
		}
		out.Routes = append(out.Routes, u)
	}
	return out, nil
}
