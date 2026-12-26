package mcp

import (
	"strings"

	"github.com/graphvein/graphvein/internal/routeservice"
)

// This file holds row MC-52: the service a route belongs to, as the API
// view states it (ADR 0116, docs/contract/claims/route-services.md).

// serviceSummary is the endpoints summary's services: every owner of the
// listed routes with its evidence and route count, labelled. nil when the
// view does not split the routes by service; a filter is then refused, as
// is a key no owner has.
func serviceSummary(e *Envelope, services any, filter string) ([]any, error) {
	list := listOf(services)
	if filter != "" {
		e.Request["service"] = filter
	}
	if len(list) == 0 {
		if filter != "" {
			return nil, badRequest("service %q: the listed routes are not split by service (fewer than two known services own one)", filter)
		}
		return nil, nil
	}
	tagRow("MC-52")
	found := filter == ""
	var keys []string
	for _, s := range list {
		m, _ := s.(map[string]any)
		labelService(e, m)
		keys = append(keys, str(m["key"]))
		found = found || selectsService(filter, str(m["key"]))
	}
	if !found {
		return nil, badRequest("no listed route belongs to a service %q (services: %s)", filter, strings.Join(keys, ", "))
	}
	return list, nil
}

func labelService(e *Envelope, v any) {
	m, _ := v.(map[string]any)
	switch {
	case m["known"] != true:
		e.label("service", "not_known")
	case m["rule"] == routeservice.RuleDeclared:
		e.label("service", "declared")
	case m["assumption"] != nil:
		e.label("service", "assumed")
	default:
		e.label("service", "known")
	}
}

func selectsService(filter, key string) bool {
	return routeservice.Selects(filter, routeservice.Owner{Key: key, Known: !strings.HasPrefix(key, routeservice.FolderPrefix)})
}
