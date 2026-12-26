package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds the services of a repository's routes as the views read
// them (ADR 0116, docs/contract/claims/route-services.md): the list with
// counts, the service key of each API row and the service filter of the
// file based views.

const servicesPath = "/api/v0/services"

// servicesResponse answers GET /api/v0/services.
type servicesResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	// Several is row RS-9 over the production routes: false means no view
	// names or filters services, and both lists are empty.
	Several bool `json:"several"`
	// Services are the owners of the production routes: known services,
	// then the application folders whose service is not known.
	Services []serviceDoc `json:"services"`
	// WithoutRoutes are the other known services: the file based views
	// can be filtered by them.
	WithoutRoutes []routeservice.Owner `json:"without_routes"`
}

type serviceDoc struct {
	routeservice.Count
	// Operations is the number of operations of the service's own
	// document, only with operations=true.
	Operations *int `json:"operations,omitempty"`
}

func computeServices(h *apiHandler, q url.Values) (readFunc, error) {
	operations, err := boolParam(q, "operations")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		out := servicesResponse{Repository: h.opt.Repository, Index: indexOf(runs), Services: []serviceDoc{}, WithoutRoutes: []routeservice.Owner{}}
		s, err := readServices(ctx, h.opt)
		if err != nil || !s.several {
			return out, err
		}
		out.Several = true
		counts := map[string]int{}
		if operations {
			err := readDocumentInput(ctx, h.opt, true, func(in openapi.Input, _ config.Config, _ []config.ProjectEnvironment) error {
				for _, p := range openapi.Parts(in) {
					counts[p.Key] = openapi.GeneratePart(in, p.Owner).X.Counts.Operations
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		listed := map[string]bool{}
		for _, c := range s.owners {
			d := serviceDoc{Count: c}
			if operations {
				d.Operations = newPtr(counts[c.Key])
			}
			listed[c.Key] = true
			out.Services = append(out.Services, d)
		}
		for _, o := range s.m.Known() {
			if !listed[o.Key] {
				out.WithoutRoutes = append(out.WithoutRoutes, o)
			}
		}
		return out, nil
	}, nil
}

// serviceFolders are the services the user named in graphvein.yaml, read
// on every request. A file that does not load names none here: the
// endpoints that need the configuration refuse with its error.
func (o Options) serviceFolders() []config.ServiceFolder {
	cfg, err := o.loadConfig()
	if err != nil {
		return nil
	}
	return cfg.ServiceFolders
}

// addServices names the service of every listed row when two known
// services own listed HTTP routes (row RS-9); otherwise it changes
// nothing.
func addServices(rd *reader, out *endpointsResponse, declared []config.ServiceFolder) error {
	var files []string
	for _, t := range out.Transports {
		if rows, ok := t.Endpoints.([]routeRow); ok {
			for _, r := range rows {
				files = append(files, r.File)
			}
		}
	}
	if len(files) == 0 {
		return nil
	}
	m, err := routeservice.Read(rd.ctx, rd.s, rd.repo, declared)
	if err != nil {
		return err
	}
	if !m.Several(files) {
		return nil
	}
	out.Services = m.Counts(files)
	for _, t := range out.Transports {
		switch rows := t.Endpoints.(type) {
		case []routeRow:
			for i := range rows {
				rows[i].Service = m.Of(rows[i].File).Key
			}
		case []actionRow:
			for i := range rows {
				rows[i].Service = m.Of(rows[i].File).Key
			}
		case []commandRow:
			for i := range rows {
				rows[i].Service = m.Of(rows[i].File).Key
			}
		case []cliRow:
			for i := range rows {
				rows[i].Service = m.Of(rows[i].File).Key
			}
		case []mcpRow:
			for i := range rows {
				rows[i].Service = m.Of(rows[i].File).Key
			}
		}
	}
	return nil
}

// serviceParam reads the service= parameter; an empty value is refused: an
// unset variable of a script never means "every service".
func serviceParam(q url.Values) (string, bool, error) {
	service, named, err := param(q, "service")
	if err == nil && named && service == "" {
		err = badRequest("service is empty; name a service, or leave the parameter out for the whole repository")
	}
	return service, named, err
}

// fileFilter reads the service= filter of a file based view: a predicate
// over stored files, nil without the parameter. A file without a path (a
// run-level record) belongs to no service and is always kept.
func fileFilter(ctx context.Context, opt Options, service string) (func(file string) bool, error) {
	if service == "" {
		return nil, nil
	}
	m, err := routeservice.Read(ctx, opt.Store, opt.Repository, opt.serviceFolders())
	if err != nil {
		return nil, err
	}
	if service != routeservice.NotKnown && !m.Has(service) {
		var keys []string
		for _, o := range m.Known() {
			keys = append(keys, o.Key)
		}
		return nil, &apiError{http.StatusBadRequest, "unknown_service", "no service or folder " + service + " holds a stored file (services: " + strings.Join(keys, ", ") + ")"}
	}
	return func(file string) bool {
		return file == "" || file == "." || routeservice.Selects(service, m.Of(file))
	}, nil
}
