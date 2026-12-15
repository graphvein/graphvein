package gateway

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// EnvoyConfig is a read static Envoy configuration (rows EV-1 to EV-17):
// the HTTP listeners with their static route configuration, and the
// clusters with their endpoint addresses.
type EnvoyConfig struct {
	Listeners []EnvoyListener         `json:"listeners"`
	Clusters  map[string]EnvoyCluster `json:"clusters"`
}

// EnvoyListener is one listener's HTTP connection manager.
type EnvoyListener struct {
	Port      string      `json:"port"`
	Config    string      `json:"config"`
	Routes    EnvoyRoutes `json:"routes"`
	Unread    string      `json:"unread,omitempty"`
	UnreadRow string      `json:"unread_row,omitempty"`
}

// EnvoyRoutes is one route_config: its virtual hosts in order.
type EnvoyRoutes struct {
	VirtualHosts []EnvoyVirtualHost `json:"virtual_hosts"`
}

// EnvoyVirtualHost is one virtual host.
type EnvoyVirtualHost struct {
	Name    string       `json:"name"`
	Domains []string     `json:"domains"`
	Routes  []EnvoyRoute `json:"routes"`
}

// EnvoyRoute is one route: its match and its action.
type EnvoyRoute struct {
	Config string `json:"config"`
	// Match is prefix, path, path_separated_prefix, or "" for a match the
	// audit does not read (MatchUnread names it).
	Match       string `json:"match"`
	Value       string `json:"value"`
	Fold        bool   `json:"fold,omitempty"`
	MatchUnread string `json:"match_unread,omitempty"`
	MatchRow    string `json:"match_row,omitempty"`
	// Action is route, redirect or direct_response; ActionUnread names a
	// route action the audit does not read.
	Action        string  `json:"action"`
	Cluster       string  `json:"cluster,omitempty"`
	PrefixRewrite *string `json:"prefix_rewrite,omitempty"`
	ActionUnread  string  `json:"action_unread,omitempty"`
	ActionRow     string  `json:"action_row,omitempty"`
}

// EnvoyCluster is one static cluster: its endpoint addresses.
type EnvoyCluster struct {
	Endpoints []string `json:"endpoints"`
	Config    string   `json:"config"`
	Unread    string   `json:"unread,omitempty"`
	Vars      []string `json:"vars,omitempty"`
}

// envoyHTTPFilters are the HTTP filters that never choose another route
// or upstream; any other filter (Lua, ext_proc, ...) can (EV-17).
var envoyHTTPFilters = map[string]bool{
	"envoy.filters.http.router": true, "envoy.filters.http.fault": true, "envoy.filters.http.cors": true,
	"envoy.filters.http.grpc_web": true, "envoy.filters.http.compressor": true, "envoy.filters.http.decompressor": true,
	"envoy.filters.http.buffer": true,
}

type yn = yaml.Node

func ymap(n *yn) map[string]*yn {
	out := map[string]*yn{}
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n == nil || n.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		v := n.Content[i+1]
		if k == "<<" {
			for mk, mv := range ymap(v) {
				if _, ok := out[mk]; !ok {
					out[mk] = mv
				}
			}
			continue
		}
		out[k] = v
	}
	return out
}

func yseq(n *yn) []*yn {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

func ystr(n *yn) (string, bool) {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Value, true
}

func ybool(n *yn) (bool, bool) {
	s, ok := ystr(n)
	if !ok {
		return false, false
	}
	b, err := strconv.ParseBool(s)
	return b, err == nil
}

// ReadEnvoy reads a static Envoy configuration (the bootstrap file) from
// file. vars are the template variables substituted on each line (EV-16).
func ReadEnvoy(file string, src []byte, vars map[int][]string) *Table {
	t := &Table{Family: Envoy}
	var doc yn
	if err := yaml.NewDecoder(bytes.NewReader(src)).Decode(&doc); err != nil {
		t.Unread, t.UnreadRow = "configuration "+file+" not parsed", "EV-U"
		return t
	}
	root := &doc
	if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
		root = root.Content[0]
	}
	top := ymap(root)
	if _, ok := top["dynamic_resources"]; ok {
		t.Unread, t.UnreadRow = "dynamic configuration (xDS) in "+file, "EV-17"
		return t
	}
	static := ymap(top["static_resources"])
	cfg := &EnvoyConfig{Clusters: map[string]EnvoyCluster{}}
	cite := func(n *yn) string { return file + ":" + strconv.Itoa(n.Line) }
	for _, c := range yseq(static["clusters"]) {
		cm := ymap(c)
		name, _ := ystr(cm["name"])
		cl := EnvoyCluster{Config: cite(c)}
		if typ, _ := ystr(cm["type"]); typ == "EDS" || cm["eds_cluster_config"] != nil {
			cl.Unread = "EDS cluster " + name
		}
		if cm["hosts"] != nil || cm["cluster_type"] != nil {
			cl.Unread = "cluster " + name + " form not read"
		}
		for _, e := range yseq(ymap(cm["load_assignment"])["endpoints"]) {
			for _, lb := range yseq(ymap(e)["lb_endpoints"]) {
				sa := ymap(ymap(ymap(ymap(lb)["endpoint"])["address"])["socket_address"])
				addr, ok1 := ystr(sa["address"])
				port, ok2 := ystr(sa["port_value"])
				if !ok1 || !ok2 || addr == "" || strings.Contains(addr+port, UnreadValue) {
					cl.Unread = "cluster " + name + " endpoint not read"
					continue
				}
				cl.Endpoints = append(cl.Endpoints, strings.ToLower(addr)+":"+port)
				cl.Vars = append(cl.Vars, vars[sa["address"].Line]...)
				if sa["port_value"].Line != sa["address"].Line {
					cl.Vars = append(cl.Vars, vars[sa["port_value"].Line]...)
				}
			}
		}
		if len(cl.Endpoints) == 0 && cl.Unread == "" {
			cl.Unread = "cluster " + name + " without endpoints"
		}
		cfg.Clusters[name] = cl
	}
	for _, l := range yseq(static["listeners"]) {
		lm := ymap(l)
		port, _ := ystr(ymap(ymap(lm["address"])["socket_address"])["port_value"])
		el := EnvoyListener{Port: port, Config: cite(l)}
		chains := yseq(lm["filter_chains"])
		if len(chains) != 1 {
			el.Unread, el.UnreadRow = "listener with several filter chains at "+el.Config, "EV-U"
			cfg.Listeners = append(cfg.Listeners, el)
			continue
		}
		var hcm *yn
		for _, f := range yseq(ymap(chains[0])["filters"]) {
			fm := ymap(f)
			if name, _ := ystr(fm["name"]); strings.HasSuffix(name, "http_connection_manager") {
				hcm = fm["typed_config"]
			}
		}
		if hcm == nil {
			el.Unread, el.UnreadRow = "listener without an HTTP connection manager at "+el.Config, "EV-U"
			cfg.Listeners = append(cfg.Listeners, el)
			continue
		}
		hm := ymap(hcm)
		if hm["rds"] != nil || hm["scoped_routes"] != nil {
			el.Unread, el.UnreadRow = "route discovery (RDS) at "+cite(hcm), "EV-17"
		}
		for _, f := range yseq(hm["http_filters"]) {
			name, _ := ystr(ymap(f)["name"])
			if !envoyHTTPFilters[name] && el.Unread == "" {
				el.Unread, el.UnreadRow = "HTTP filter "+name+" at "+cite(f), "EV-17"
			}
		}
		if el.Unread == "" {
			el.Routes = readEnvoyRoutes(hm["route_config"], cite)
		}
		cfg.Listeners = append(cfg.Listeners, el)
	}
	t.Envoy = cfg
	return t
}

// ReadEnvoyRouteConfig reads one route_config document (the form Envoy's
// router check tool reads).
func ReadEnvoyRouteConfig(file string, src []byte) (EnvoyRoutes, error) {
	var doc yn
	if err := yaml.NewDecoder(bytes.NewReader(src)).Decode(&doc); err != nil {
		return EnvoyRoutes{}, fmt.Errorf("parsing %s: %w", file, err)
	}
	root := &doc
	if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
		root = root.Content[0]
	}
	return readEnvoyRoutes(root, func(n *yn) string { return file + ":" + strconv.Itoa(n.Line) }), nil
}

func readEnvoyRoutes(rc *yn, cite func(*yn) string) EnvoyRoutes {
	var out EnvoyRoutes
	for _, vh := range yseq(ymap(rc)["virtual_hosts"]) {
		vm := ymap(vh)
		v := EnvoyVirtualHost{}
		v.Name, _ = ystr(vm["name"])
		for _, d := range yseq(vm["domains"]) {
			if s, ok := ystr(d); ok {
				v.Domains = append(v.Domains, strings.ToLower(s))
			}
		}
		for _, r := range yseq(vm["routes"]) {
			v.Routes = append(v.Routes, readEnvoyRoute(r, cite))
		}
		out.VirtualHosts = append(out.VirtualHosts, v)
	}
	return out
}

func readEnvoyRoute(r *yn, cite func(*yn) string) EnvoyRoute {
	rm := ymap(r)
	out := EnvoyRoute{Config: cite(r)}
	mm := ymap(rm["match"])
	for _, k := range []string{"prefix", "path", "path_separated_prefix"} {
		if v, ok := ystr(mm[k]); ok {
			out.Match, out.Value = k, v
		}
	}
	if mm["safe_regex"] != nil {
		out.Match, out.MatchUnread, out.MatchRow = "", "safe_regex match", "EV-7"
	}
	if out.Match == "" && out.MatchUnread == "" {
		out.MatchUnread, out.MatchRow = "match form not read", "EV-U"
	}
	if cs, ok := ybool(mm["case_sensitive"]); ok && !cs {
		out.Fold = true
	}
	var extras []string
	for k := range mm {
		switch k {
		case "prefix", "path", "path_separated_prefix", "safe_regex", "case_sensitive":
		default:
			extras = append(extras, k)
		}
	}
	if len(extras) > 0 && out.MatchUnread == "" {
		sort.Strings(extras)
		out.MatchUnread, out.MatchRow = "match on "+strings.Join(extras, ", "), "EV-8"
	}
	switch {
	case rm["redirect"] != nil:
		out.Action = "redirect"
	case rm["direct_response"] != nil:
		out.Action = "direct_response"
	case rm["route"] != nil:
		out.Action = "route"
		ra := ymap(rm["route"])
		if c, ok := ystr(ra["cluster"]); ok {
			out.Cluster = c
		}
		switch {
		case ra["cluster_header"] != nil:
			out.ActionUnread, out.ActionRow = "cluster_header (the cluster is request data)", "EV-10"
		case ra["weighted_clusters"] != nil:
			out.ActionUnread, out.ActionRow = "weighted_clusters", "EV-10"
		case ra["cluster_specifier_plugin"] != nil:
			out.ActionUnread, out.ActionRow = "cluster_specifier_plugin", "EV-10"
		case out.Cluster == "":
			out.ActionUnread, out.ActionRow = "route without a cluster", "EV-U"
		}
		if pr, ok := ystr(ra["prefix_rewrite"]); ok {
			out.PrefixRewrite = &pr
		}
		for _, k := range []string{"regex_rewrite", "path_rewrite_policy", "path_rewrite"} {
			if ra[k] != nil && out.ActionUnread == "" {
				out.ActionUnread, out.ActionRow = k, "EV-12"
			}
		}
	default:
		out.Action, out.ActionUnread, out.ActionRow = "", "route action not read", "EV-U"
	}
	return out
}

// domainMatch is EV-1's order: exact names, then suffix wildcards
// (longest first), then prefix wildcards (longest first), then `*`. The
// wildcard part must match at least one character.
func (rs EnvoyRoutes) virtualHost(host string) (int, bool) {
	host = strings.ToLower(host)
	for i, v := range rs.VirtualHosts {
		for _, d := range v.Domains {
			if d == host {
				return i, true
			}
		}
	}
	best, bestLen := -1, 0
	for i, v := range rs.VirtualHosts {
		for _, d := range v.Domains {
			if len(d) > 1 && strings.HasPrefix(d, "*") && strings.HasSuffix(host, d[1:]) && len(host) > len(d)-1 && len(d) > bestLen {
				best, bestLen = i, len(d)
			}
		}
	}
	if best >= 0 {
		return best, true
	}
	for i, v := range rs.VirtualHosts {
		for _, d := range v.Domains {
			if len(d) > 1 && strings.HasSuffix(d, "*") && strings.HasPrefix(host, d[:len(d)-1]) && len(host) > len(d)-1 && len(d) > bestLen {
				best, bestLen = i, len(d)
			}
		}
	}
	if best >= 0 {
		return best, true
	}
	for i, v := range rs.VirtualHosts {
		for _, d := range v.Domains {
			if d == "*" {
				return i, true
			}
		}
	}
	return 0, false
}

// Match is the route a request with Host header host takes (EV-1 to
// EV-15): the cluster and the rewritten path for a forward.
func (rs EnvoyRoutes) Match(host, p string) Result {
	vi, ok := rs.virtualHost(host)
	if !ok {
		return answered([]string{"EV-1"}, "no virtual host matches (404)", "", "")
	}
	v := rs.VirtualHosts[vi]
	for _, r := range v.Routes {
		var m tri
		switch r.Match {
		case "prefix":
			m = hasPrefix(p, r.Value, r.Fold)
		case "path":
			m = equals(p, r.Value, r.Fold)
		case "path_separated_prefix":
			a, b := equals(p, r.Value, r.Fold), hasPrefix(p, r.Value+"/", r.Fold)
			switch {
			case a == yes || b == yes:
				m = yes
			case a == maybe || b == maybe:
				m = maybe
			}
		default:
			return notRead(r.MatchRow, r.MatchUnread+" at "+r.Config)
		}
		if m == no {
			continue
		}
		route := "route " + r.Match + " " + r.Value
		if m == maybe {
			return notRead("EV-2", route+" depends on a path parameter")
		}
		if r.MatchUnread != "" {
			return notRead(r.MatchRow, r.MatchUnread+" at "+r.Config)
		}
		rows := []string{"EV-1", "EV-2", matchRow(r.Match)}
		switch r.Action {
		case "redirect":
			return answered(append(rows, "EV-13"), "redirect", route, r.Config)
		case "direct_response":
			return answered(append(rows, "EV-14"), "direct response", route, r.Config)
		}
		if r.ActionUnread != "" {
			return notRead(r.ActionRow, r.ActionUnread+" at "+r.Config)
		}
		out := Result{Kind: Forward, Rows: append(rows, "EV-9"), Route: route, Config: r.Config, Path: p, Upstream: Upstream{Service: r.Cluster}}
		if r.PrefixRewrite != nil {
			matched := len(r.Value)
			out.Path = *r.PrefixRewrite + p[matched:]
			out.Rows = append(out.Rows, "EV-11")
			if strings.Contains(out.Path, "//") {
				return notRead("EV-11a", route+" rewrites to "+out.Path+" (// is a listener setting)")
			}
		}
		return out
	}
	return answered([]string{"EV-2"}, "no route matches (404)", "", "")
}

func matchRow(m string) string {
	switch m {
	case "path":
		return "EV-4"
	case "path_separated_prefix":
		return "EV-5"
	}
	return "EV-3"
}

// Route answers where Envoy sends r: the listener on r's port, its route
// table (Match), and the cluster's one endpoint (EV-9).
func (c *EnvoyConfig) Route(r Request) Result {
	port := r.Port
	if port == "" {
		port = defaultPortOf(r.Scheme)
	}
	var l *EnvoyListener
	for i := range c.Listeners {
		if c.Listeners[i].Port == port {
			l = &c.Listeners[i]
		}
	}
	if l == nil {
		return answered([]string{"EV-U"}, "no listener on port "+port, "", "")
	}
	if l.Unread != "" {
		return notRead(l.UnreadRow, l.Unread)
	}
	host := r.Host
	if r.Port != "" && r.Port != defaultPortOf(r.Scheme) {
		// A client sends the port in Host when it is not the scheme's;
		// Envoy matches domains with it (EV-1, oracle case EV-D9).
		host += ":" + r.Port
	}
	res := l.Routes.Match(host, r.Path)
	if res.Kind != Forward {
		return res
	}
	name := res.Upstream.Service
	cl, ok := c.Clusters[name]
	if !ok {
		return notRead("EV-9", "cluster "+res.Upstream.Service+" not defined")
	}
	if cl.Unread != "" {
		return notRead("EV-9", cl.Unread)
	}
	res.Vars = append(res.Vars, cl.Vars...)
	if len(cl.Endpoints) == 1 {
		h, p := splitHostPort(cl.Endpoints[0])
		res.Upstream = Upstream{Host: h, Port: p, Scheme: "http"}
	} else {
		res.Upstream = Upstream{Hosts: append([]string(nil), cl.Endpoints...), Scheme: "http"}
	}
	res.Route += " to cluster " + name
	return res
}

func splitHostPort(hp string) (string, string) {
	if i := strings.LastIndex(hp, ":"); i >= 0 && !strings.HasSuffix(hp, "]") {
		return hp[:i], hp[i+1:]
	}
	return hp, ""
}
