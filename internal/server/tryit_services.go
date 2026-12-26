package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds the addresses per service of a try-it environment (ADR
// 0116, rows TI-49..TI-54). The service of a request is always derived here
// from the stored route it names, never taken from the page, and the
// environment is resolved to that service's address and auth before
// anything is built. An address belongs to a service's identity, never to
// its name (row TI-55). An environment with one base_url in a repository of
// several services stays usable, but every request that can change data
// then asks each time: which service answers at that address is not known.

// tryServices are the services of one repository's production routes, read
// once per index run.
type tryServices struct {
	run string
	m   *routeservice.Map
	// several is row RS-9 over the production routes; owners are their
	// owners with route counts (nil unless several).
	several bool
	owners  []routeservice.Count
	// sources is Map.Sources for the production routes.
	sources string
	// folders is true when the production routes lie in two or more
	// application folders or services (row RS-17).
	folders bool
}

// owner finds the owner of key among the listed ones.
func (s tryServices) owner(key string) (routeservice.Owner, bool) {
	for _, c := range s.owners {
		if c.Key == key {
			return c.Owner, true
		}
	}
	return routeservice.Owner{}, false
}

// serviceCache keeps the services of each repository while its index run
// and the declarations are the same: finding out whether the routes are
// split reads every route. The zero value is empty.
type serviceCache struct {
	mu     sync.Mutex
	byRepo map[string]tryServices
}

// of reads the services as of runs. verify reads the runs again after the
// services and starts over when one committed meanwhile, for a caller that
// does not compare them itself (the API's reads do, apiHandler.consistent).
func (c *serviceCache) of(ctx context.Context, opt Options, runs []store.Run, verify bool) (tryServices, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for range 3 {
		// A declaration edited in graphvein.yaml applies at once.
		run := serviceRun(runs) + fmt.Sprintf("\x00%+v", opt.serviceFolders())
		if got, ok := c.byRepo[opt.Repository]; ok && got.run == run {
			return got, nil
		}
		got, err := readAllServices(ctx, opt, true)
		if err != nil {
			return got, err
		}
		if verify {
			// A run that committed meanwhile gives a map of neither run.
			after, err := (&reader{ctx: ctx, s: opt.Store, repo: opt.Repository}).runs()
			if err != nil {
				return tryServices{}, err
			}
			if serviceRun(after) != serviceRun(runs) {
				runs = after
				continue
			}
		}
		got.run = run
		if c.byRepo == nil {
			c.byRepo = map[string]tryServices{}
		}
		c.byRepo[opt.Repository] = got
		return got, nil
	}
	return tryServices{}, errIndexChanged
}

func serviceRun(runs []store.Run) string {
	if last := latestStoreRun(runs); last != nil {
		return last.ID + "\x00" + last.FinishedAt
	}
	return ""
}

// servicesOf reads the services of opt's repository, from memory while the
// index run and the declarations are the same.
func (t *tryItState) servicesOf(ctx context.Context, opt Options) (tryServices, error) {
	runs, err := (&reader{ctx: ctx, s: opt.Store, repo: opt.Repository}).runs()
	if err != nil {
		return tryServices{}, err
	}
	return t.services.of(ctx, opt, runs, true)
}

// readServices reads the service map of opt's repository and, when two
// services could own routes, the owners of its production routes.
func readServices(ctx context.Context, opt Options) (tryServices, error) {
	return readAllServices(ctx, opt, false)
}

// readAllServices is readServices that, with unsplit, reads the
// application folders and the sources of a repository with fewer services
// too (rows RS-17, TI-55).
func readAllServices(ctx context.Context, opt Options, unsplit bool) (tryServices, error) {
	var out tryServices
	m, err := routeservice.Read(ctx, opt.Store, opt.Repository, opt.serviceFolders())
	if err != nil {
		return out, err
	}
	out.m = m
	if !m.Possible() {
		if !unsplit {
			return out, nil
		}
		if err := m.ReadFiles(ctx, opt.Store, opt.Repository); err != nil {
			return out, err
		}
	}
	routes, err := (&reader{ctx: ctx, s: opt.Store, repo: opt.Repository}).nodes(httpTransport.EndpointKind)
	if err != nil {
		return out, err
	}
	files := openapi.ProductionFiles(routes)
	m.CoverRoutes(files)
	owners := m.Counts(files)
	out.sources, out.folders = digestOf(m.Sources(files)), len(owners) > 1
	if out.several = m.Several(files); out.several {
		out.owners = owners
	}
	return out, nil
}

// digestOf is a short stand-in for the text of every source, which each
// environment's key repeats per address.
func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// unknownService is the refusal of a service no listed route belongs to.
func (s tryServices) unknownService(key string) error {
	if !s.several {
		return &apiError{http.StatusBadRequest, "unknown_service", fmt.Sprintf("no service %q: fewer than two known services own routes of this repository, so its routes are not split by service", key)}
	}
	return &apiError{http.StatusBadRequest, "unknown_service", fmt.Sprintf("no route belongs to a service %q (services: %s)", key, strings.Join(s.keys(), ", "))}
}

func (s tryServices) keys() []string {
	var out []string
	for _, c := range s.owners {
		out = append(out, c.Key)
	}
	return out
}

// forService resolves e for the owner of a route: its address and auth
// when the environment has an address per service, or the one address
// marked as shared when the repository has several services. A service
// without an address leaves e without one: it is never sent anywhere.
func (e tryEnv) forService(o routeservice.Owner, several bool) tryEnv {
	switch {
	case len(e.addresses) > 0:
		e.Service, e.ServiceLabel, e.serviceID, e.Unknown = o.Key, o.Label, o.ID, !o.Known
		e.Base, e.Auth = config.BaseURL{}, nil
		for _, a := range e.addresses {
			if a.Service == o.ID {
				e.Base, e.Auth = a.BaseURL, a.Auth
			}
		}
	case several:
		e.Service, e.ServiceLabel, e.serviceID, e.Shared, e.Unknown = o.Key, o.Label, o.ID, true, !o.Known
	}
	return e
}

// hasAddress reports that e names a destination.
func (e tryEnv) hasAddress() bool { return e.Base.Text != "" }

// noAddress is the refusal of an environment without an address for the
// service of the request (row TI-50).
func (e tryEnv) noAddress() error {
	if e.Service == "" {
		return &apiError{http.StatusBadRequest, "no_service_address", fmt.Sprintf("environment %s has an address per service and none for the whole repository", e.ID)}
	}
	return &apiError{http.StatusBadRequest, "no_service_address", fmt.Sprintf("environment %s has no address for %s, so nothing can be sent to it; add one (base_urls)", e.ID, e.ServiceLabel)}
}

// sameRun refuses when another index run (or declaration) is current than
// the one s was read from (row TI-58).
func (t *tryItState) sameRun(ctx context.Context, s tryScope) error {
	again, err := t.servicesOf(ctx, s.opt)
	if err != nil {
		return err
	}
	if again.run != s.services.run {
		return &apiError{http.StatusConflict, "index_changed", "nothing was sent: an index run finished while the request was built; read the environments again and send from what they show"}
	}
	return nil
}

// forRoute resolves e for the service the stored route belongs to.
func (t *tryItState) forRoute(ctx context.Context, s tryScope, e tryEnv, route string) (tryEnv, error) {
	services := s.services
	if !services.several && len(e.addresses) == 0 {
		return e, nil
	}
	n, err := findRoute(ctx, s.opt, route)
	if err != nil {
		return e, err
	}
	// The route and the services must be of one index run: a run that
	// commits between the two reads may have moved the route.
	if err := t.sameRun(ctx, s); err != nil {
		return e, err
	}
	e = e.forService(services.m.Of(n.File), services.several)
	if !e.hasAddress() {
		return e, e.noAddress()
	}
	return e, nil
}

// grantedRoutes are the production routes of e's service now, by identity:
// what a grant given now is for (row TI-60).
func (t *tryItState) grantedRoutes(ctx context.Context, s tryScope, e tryEnv) (grant, error) {
	routes, err := (&reader{ctx: ctx, s: s.opt.Store, repo: s.opt.Repository}).nodes(httpTransport.EndpointKind)
	if err != nil {
		return nil, err
	}
	out := grant{}
	for _, n := range routes {
		if len(openapi.ProductionFiles([]contract.Node{n})) > 0 && (e.Service == "" || s.services.m.Of(n.File).Key == e.Service) {
			out[n.Identity] = true
		}
	}
	// A run that committed before the routes were read adds operations the
	// user has not seen: no grant is given, and nothing is sent.
	if err := t.sameRun(ctx, s); err != nil {
		return nil, err
	}
	return out, nil
}

// addressDoc is one address of an environment with an address per service.
type addressDoc struct {
	// Service is the key of the service the address is used for, "" when
	// its entry is no service's identity now: nothing is sent to it until
	// the user confirms it for a service (row TI-55). ID is the entry's
	// name in the file.
	Service string `json:"service"`
	ID      string `json:"id"`
	// Label is the service's name; for an unused entry the name it was
	// given for.
	Label   string `json:"label"`
	BaseURL string `json:"base_url"`
	Origin  string `json:"origin"`
	// Auth is the entry's auth header, never its value.
	Auth *addressAuthDoc `json:"auth"`
	// Listed is false when no route of the current index belongs to the
	// service: the address is then used by nothing.
	Listed bool `json:"listed"`
	// For are the keys of the services without an address here that an
	// unused entry may have been given for: the same name, or a folder in
	// common.
	For []string `json:"for,omitempty"`
}

type addressAuthDoc struct {
	Header string `json:"header"`
	Env    string `json:"env"`
}

func (t *tryItState) addressDocs(e tryEnv, services tryServices) []addressDoc {
	byID := map[string]routeservice.Owner{}
	for _, o := range services.known() {
		byID[o.ID] = o
	}
	has := map[string]bool{}
	for _, a := range e.addresses {
		has[a.Service] = true
	}
	var out []addressDoc
	for _, a := range e.addresses {
		d := addressDoc{ID: a.Service, Label: routeservice.IdentityName(a.Service), BaseURL: a.BaseURL.Text, Origin: a.BaseURL.Origin()}
		if a.Auth != nil {
			d.Auth = &addressAuthDoc{a.Auth.Header, a.Auth.Env}
		}
		if o, ok := byID[a.Service]; ok {
			d.Service, d.Label = o.Key, o.Label
			_, d.Listed = services.owner(o.Key)
		} else {
			for _, c := range services.owners {
				if !has[c.ID] && routeservice.Related(a.Service, c.Owner) {
					d.For = append(d.For, c.Key)
				}
			}
		}
		out = append(out, d)
	}
	return out
}

// known are every service and listed folder of the repository.
func (s tryServices) known() []routeservice.Owner {
	var out []routeservice.Owner
	if s.m != nil {
		out = s.m.Known()
	}
	for _, c := range s.owners {
		if !c.Known {
			out = append(out, c.Owner)
		}
	}
	return out
}
