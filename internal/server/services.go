package server

import (
	"context"
	"net/http"
	"net/url"
	"slices"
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
		return nameTwins(rd, out)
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

// nameTwins states the place of the routes that nothing else tells apart
// (row RS-21). The stored files are read only when there are some.
func nameTwins(rd *reader, out *endpointsResponse) error {
	for _, t := range out.Transports {
		rows, ok := t.Endpoints.([]routeRow)
		if !ok {
			continue
		}
		groups := twins(rows)
		if len(groups) == 0 {
			continue
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return err
		}
		stored := make(map[string]bool, len(hashes))
		for f := range hashes {
			stored[f] = true
		}
		placeTwins(rows, groups, func(file string) string {
			root, _ := routeservice.SourceRoot(file, stored)
			return root
		})
	}
	return nil
}

// twins are the rows that share a method and a path, in several files.
func twins(rows []routeRow) [][]int {
	byRoute := map[[2]string][]int{}
	for i, r := range rows {
		k := [2]string{textOf(r.Method), listedPath(r.Path, r.PrefixUnknown, r.Pattern, textOf(r.Method))}
		byRoute[k] = append(byRoute[k], i)
	}
	var out [][]int
	for _, group := range byRoute {
		if slices.ContainsFunc(group, func(i int) bool { return rows[i].File != rows[group[0]].File }) {
			out = append(out, group)
		}
	}
	return out
}

// placeTwins writes the application folder of each, and the file's name where
// two of them stand in one folder.
func placeTwins(rows []routeRow, groups [][]int, folder func(file string) string) {
	for _, group := range groups {
		files := map[string]map[string]bool{}
		for _, i := range group {
			dir := folder(rows[i].File)
			if files[dir] == nil {
				files[dir] = map[string]bool{}
			}
			files[dir][rows[i].File] = true
		}
		for _, i := range group {
			if dir := folder(rows[i].File); len(files[dir]) == 1 {
				rows[i].Place = dir
			} else {
				rows[i].Place = tail(rows[i].File, group, rows)
			}
		}
	}
}

// tail is the end of a file's path that no other file of the group has.
func tail(file string, group []int, rows []routeRow) string {
	parts := strings.Split(file, "/")
	for n := 1; n < len(parts); n++ {
		end := strings.Join(parts[len(parts)-n:], "/")
		if !slices.ContainsFunc(group, func(i int) bool { return rows[i].File != file && strings.HasSuffix("/"+rows[i].File, "/"+end) }) {
			return end
		}
	}
	return file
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
