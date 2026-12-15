package gateway

import "testing"

// TestTraefikStaticForms checks the static configuration forms the
// oracle runs do not cover: a command flag Compose could not interpolate
// refuses every route, and a Label constraint selects the containers.
func TestTraefikStaticForms(t *testing.T) {
	st := ParseTraefikArgs([]string{"--providers.docker", "--providers.docker.constraints=" + UnreadValue}, func(string) []TraefikFile { return nil })
	tb := ReadTraefik(st, []TraefikContainer{{Service: "api", Labels: map[string]string{"traefik.http.routers.a.rule": "PathPrefix(`/`)",
		"traefik.http.services.a.loadbalancer.server.port": "80"}}}, "p")
	if r := tb.Route(Request{Host: "proxy", Path: "/x"}); r.Kind != NotRead {
		t.Errorf("an unread constraint is routed: %+v", r)
	}
	st = ParseTraefikArgs([]string{"--providers.docker", "--providers.docker.constraints=Label(`stack`, `a`)"}, func(string) []TraefikFile { return nil })
	cs := []TraefikContainer{
		{Service: "in", Labels: map[string]string{"stack": "a", "traefik.http.routers.r.rule": "PathPrefix(`/in`)", "traefik.http.services.r.loadbalancer.server.port": "80"}},
		{Service: "out", Labels: map[string]string{"stack": "b", "traefik.http.routers.r2.rule": "PathPrefix(`/`)", "traefik.http.services.r2.loadbalancer.server.port": "80"}},
	}
	tb = ReadTraefik(st, cs, "p")
	if r := tb.Route(Request{Host: "proxy", Path: "/in/x"}); r.Kind != Forward || r.Upstream.Service != "in" {
		t.Errorf("constraint: %+v", r)
	}
	if r := tb.Route(Request{Host: "proxy", Path: "/other"}); r.Kind != Answered {
		t.Errorf("a container outside the constraint is routed: %+v", r)
	}
}
