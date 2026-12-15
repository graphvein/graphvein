package gateway

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// TraefikConfig is a read Traefik routing: the entry points, and the
// routers, middlewares and services of every provider read (Compose
// labels through the Docker or Swarm provider, file provider YAML).
type TraefikConfig struct {
	EntryPoints map[string]string            `json:"entry_points"`
	Routers     []TraefikRouter              `json:"routers"`
	Middlewares map[string]TraefikMiddleware `json:"middlewares"`
	Services    map[string]TraefikService    `json:"services"`
	// Unread names a form that can add routers no reader sees (another
	// provider, a TCP router, an overridden default rule).
	Unread    string `json:"unread,omitempty"`
	UnreadRow string `json:"unread_row,omitempty"`
}

// TraefikRouter is one HTTP router. Names carry their provider
// (`api@docker`).
type TraefikRouter struct {
	Name        string   `json:"name"`
	Rule        string   `json:"rule"`
	Priority    int      `json:"priority"`
	EntryPoints []string `json:"entry_points,omitempty"`
	Middlewares []string `json:"middlewares,omitempty"`
	Service     string   `json:"service"`
	Config      string   `json:"config"`
	Unread      string   `json:"unread,omitempty"`
	UnreadRow   string   `json:"unread_row,omitempty"`
	// DefaultFor marks the default router of a container whose Compose
	// project name is not known: its rule is Host(`<service>-<project>`).
	DefaultFor string `json:"default_for,omitempty"`
}

// TraefikMiddleware is one middleware: a path rewrite (stripPrefix,
// addPrefix, replacePath), one that may answer the request itself (a
// redirect), one that leaves the path alone, or one not read.
type TraefikMiddleware struct {
	Type      string   `json:"type"`
	Prefixes  []string `json:"prefixes,omitempty"`
	Value     string   `json:"value,omitempty"`
	Unread    string   `json:"unread,omitempty"`
	UnreadRow string   `json:"unread_row,omitempty"`
}

// TraefikService is one load-balancer service: a Compose service and
// port (Docker provider) or server URLs (file provider).
type TraefikService struct {
	Compose string   `json:"compose,omitempty"`
	Port    string   `json:"port,omitempty"`
	URLs    []string `json:"urls,omitempty"`
	Unread  string   `json:"unread,omitempty"`
}

// traefikPassMiddlewares leave the path and the target alone; they may
// refuse a request (auth, limits) but never send it elsewhere (TR-17).
var traefikPassMiddlewares = map[string]bool{
	"headers": true, "compress": true, "basicauth": true, "digestauth": true, "forwardauth": true, "ipallowlist": true,
	"ipwhitelist": true, "ratelimit": true, "inflightreq": true, "buffering": true, "retry": true, "circuitbreaker": true,
	"contenttype": true, "passtlsclientcert": true, "grpcweb": true, "errors": true,
}

// ruleLength is a router's default priority: the rule's length, the
// stars of `**` not counted (T1, oracle cases TR-H3 and TR-H4).
func ruleLength(rule string) int {
	return len(rule) - 2*strings.Count(rule, "**")
}

// TraefikContainer is one Compose service as the Docker provider sees it.
type TraefikContainer struct {
	Service string
	Config  string
	// Labels are the container labels (the Docker provider's input);
	// DeployLabels the Swarm service labels (`deploy.labels`).
	Labels       map[string]string
	DeployLabels map[string]string
}

// TraefikStatic is the install configuration read from the gateway's
// command or static file.
type TraefikStatic struct {
	EntryPoints      map[string]string
	Docker, Swarm    bool
	ExposedByDefault bool
	DefaultRule      bool
	// Constraint is a `Label(key, value)` constraint of the Docker
	// provider: only containers with that label are watched.
	ConstraintKey, ConstraintValue string
	Files                          []TraefikFile
	// Unread names a provider or static form not read (TR-U).
	Unread string
}

// TraefikFile is one file provider document.
type TraefikFile struct {
	File    string
	Content []byte
}

// ParseTraefikArgs reads Traefik's command-line flags.
func ParseTraefikArgs(args []string, files func(string) []TraefikFile) TraefikStatic {
	st := TraefikStatic{EntryPoints: map[string]string{}, ExposedByDefault: true}
	for _, a := range args {
		if strings.Contains(a, UnreadValue) {
			st.Unread = "a command flag set by the shell or withheld"
			continue
		}
		if !strings.HasPrefix(a, "--") {
			continue
		}
		k, v, has := strings.Cut(a[2:], "=")
		k = strings.ToLower(k)
		on := !has || strings.EqualFold(v, "true")
		switch {
		case strings.HasPrefix(k, "entrypoints.") && strings.HasSuffix(k, ".address"):
			name := strings.TrimSuffix(strings.TrimPrefix(k, "entrypoints."), ".address")
			st.EntryPoints[name] = addressPort(v)
		case k == "providers.docker":
			st.Docker = on
		case k == "providers.docker.exposedbydefault" || k == "providers.swarm.exposedbydefault":
			st.ExposedByDefault = on
		case k == "providers.docker.defaultrule" || k == "providers.swarm.defaultrule":
			st.DefaultRule = true
		case k == "providers.docker.constraints" || k == "providers.swarm.constraints":
			m := labelConstraint.FindStringSubmatch(v)
			if m == nil {
				st.Unread = "provider constraint " + v + " not read"
				continue
			}
			st.ConstraintKey, st.ConstraintValue = m[1], m[2]
		case k == "providers.swarm" || k == "providers.docker.swarmmode":
			st.Swarm = on
		case k == "providers.file.filename" || k == "providers.file.directory":
			fs := files(v)
			if len(fs) == 0 {
				st.Unread = "file provider " + v + " not read"
			}
			st.Files = append(st.Files, fs...)
		case k == "configfile":
			st.Unread = "static configuration file " + v + " not read"
		case strings.HasPrefix(k, "providers.") && !strings.HasPrefix(k, "providers.docker.") && !strings.HasPrefix(k, "providers.swarm.") &&
			!strings.HasPrefix(k, "providers.file.") && k != "providers.providersthrottleduration":
			st.Unread = "provider " + strings.SplitN(strings.TrimPrefix(k, "providers."), ".", 2)[0] + " not read"
		}
	}
	return st
}

var labelConstraint = regexp.MustCompile("^Label\\(`([^`]+)`,\\s*`([^`]*)`\\)$")

func addressPort(a string) string {
	a = strings.SplitN(a, "/", 2)[0]
	if i := strings.LastIndex(a, ":"); i >= 0 {
		return a[i+1:]
	}
	return a
}

// ReadTraefik builds the routing of a Traefik gateway from its static
// configuration, the Compose services it watches and its file provider
// documents. project is the Compose project name (the default rule's
// host is `<service>-<project>`).
func ReadTraefik(st TraefikStatic, containers []TraefikContainer, project string) *Table {
	t := &Table{Family: Traefik}
	c := &TraefikConfig{EntryPoints: st.EntryPoints, Middlewares: map[string]TraefikMiddleware{}, Services: map[string]TraefikService{}}
	if len(c.EntryPoints) == 0 {
		c.EntryPoints = map[string]string{"http": "80"}
	}
	if st.Unread != "" {
		c.Unread, c.UnreadRow = st.Unread, "TR-U"
	}
	for _, f := range st.Files {
		if err := c.readFile(f); err != "" && c.Unread == "" {
			c.Unread, c.UnreadRow = err, "TR-U"
		}
	}
	if st.Docker || st.Swarm {
		provider := "docker"
		if st.Swarm {
			provider = "swarm"
		}
		for _, ct := range containers {
			labels := ct.Labels
			if st.Swarm {
				labels = ct.DeployLabels
			}
			if st.ConstraintKey != "" && labels[st.ConstraintKey] != st.ConstraintValue {
				continue
			}
			if msg := c.readLabels(ct, labels, provider, st, project); msg != "" && c.Unread == "" {
				c.Unread, c.UnreadRow = msg, "TR-U"
			}
		}
	}
	t.Traefik = c
	return t
}

func (c *TraefikConfig) readFile(f TraefikFile) string {
	if !strings.HasSuffix(f.File, ".yml") && !strings.HasSuffix(f.File, ".yaml") {
		return "file provider " + f.File + " (not YAML) not read"
	}
	var doc yn
	if err := yaml.NewDecoder(bytes.NewReader(f.Content)).Decode(&doc); err != nil {
		return "file provider " + f.File + " not parsed"
	}
	root := &doc
	if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
		root = root.Content[0]
	}
	top := ymap(root)
	if top["tcp"] != nil {
		return "TCP routers in " + f.File
	}
	h := ymap(top["http"])
	for name, n := range ymap(h["middlewares"]) {
		c.Middlewares[name+"@file"] = fileMiddleware(n)
	}
	for name, n := range ymap(h["services"]) {
		s := TraefikService{}
		lb := ymap(n)["loadBalancer"]
		if lb == nil {
			s.Unread = "service " + name + " is not a load balancer"
		}
		for _, sv := range yseq(ymap(lb)["servers"]) {
			if u, ok := ystr(ymap(sv)["url"]); ok {
				s.URLs = append(s.URLs, u)
			}
		}
		if len(s.URLs) == 0 && s.Unread == "" {
			s.Unread = "service " + name + " without server URLs"
		}
		c.Services[name+"@file"] = s
	}
	routers := ymap(h["routers"])
	var names []string
	for n := range routers {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		n := routers[name]
		m := ymap(n)
		r := TraefikRouter{Name: name + "@file", Config: f.File + ":" + strconv.Itoa(n.Line)}
		r.Rule, _ = ystr(m["rule"])
		r.Priority = ruleLength(r.Rule)
		if p, ok := ystr(m["priority"]); ok {
			if v, err := strconv.Atoi(p); err == nil && v != 0 {
				r.Priority = v
			}
		}
		for _, e := range yseq(m["entryPoints"]) {
			s, _ := ystr(e)
			r.EntryPoints = append(r.EntryPoints, s)
		}
		for _, e := range yseq(m["middlewares"]) {
			s, _ := ystr(e)
			r.Middlewares = append(r.Middlewares, qualify(s, "file"))
		}
		if s, ok := ystr(m["service"]); ok {
			r.Service = qualify(s, "file")
		}
		if m["ruleSyntax"] != nil {
			r.Unread, r.UnreadRow = "ruleSyntax option (v2 rules)", "TR-19"
		}
		c.Routers = append(c.Routers, r)
	}
	return ""
}

func qualify(name, provider string) string {
	if strings.Contains(name, "@") {
		return name
	}
	return name + "@" + provider
}

func fileMiddleware(n *yn) TraefikMiddleware {
	m := ymap(n)
	var types []string
	for k := range m {
		types = append(types, k)
	}
	if len(types) != 1 {
		return TraefikMiddleware{Unread: "middleware form not read", UnreadRow: "TR-U"}
	}
	typ := strings.ToLower(types[0])
	opts := ymap(m[types[0]])
	out := TraefikMiddleware{Type: typ}
	switch typ {
	case "stripprefix":
		for _, p := range yseq(opts["prefixes"]) {
			s, _ := ystr(p)
			out.Prefixes = append(out.Prefixes, s)
		}
	case "addprefix":
		out.Value, _ = ystr(opts["prefix"])
	case "replacepath":
		out.Value, _ = ystr(opts["path"])
	}
	return classifyMiddleware(out)
}

func classifyMiddleware(m TraefikMiddleware) TraefikMiddleware {
	switch m.Type {
	case "stripprefix", "addprefix", "replacepath":
	case "redirectregex", "redirectscheme":
	case "stripprefixregex", "replacepathregex":
		m.Unread, m.UnreadRow = m.Type+" (a regular expression)", "TR-16"
	case "chain", "plugin":
		m.Unread, m.UnreadRow = m.Type+" middleware", "TR-U"
	default:
		if !traefikPassMiddlewares[m.Type] {
			m.Unread, m.UnreadRow = m.Type+" middleware", "TR-U"
		}
	}
	return m
}

// readLabels reads the routing labels of one container.
func (c *TraefikConfig) readLabels(ct TraefikContainer, labels map[string]string, provider string, st TraefikStatic, project string) string {
	enabled := st.ExposedByDefault
	if v, ok := labels["traefik.enable"]; ok {
		enabled = strings.EqualFold(v, "true")
	}
	if !enabled {
		return ""
	}
	routers := map[string]*TraefikRouter{}
	services := map[string]*TraefikService{}
	type mw struct {
		typ  string
		opts map[string]string
	}
	middlewares := map[string]*mw{}
	var keys []string
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := labels[k]
		lk := strings.ToLower(k)
		parts := strings.Split(k, ".")
		switch {
		case strings.HasPrefix(lk, "traefik.tcp.") || strings.HasPrefix(lk, "traefik.udp."):
			return "TCP or UDP routing labels on " + ct.Service
		case strings.HasPrefix(lk, "traefik.http.routers.") && len(parts) >= 5:
			name := parts[3]
			r := routers[name]
			if r == nil {
				r = &TraefikRouter{Name: name + "@" + provider, Config: ct.Config}
				routers[name] = r
			}
			switch strings.ToLower(strings.Join(parts[4:], ".")) {
			case "rule":
				r.Rule = v
			case "priority":
				if n, err := strconv.Atoi(v); err == nil {
					r.Priority = n
				} else {
					r.Unread, r.UnreadRow = "priority "+v, "TR-9"
				}
			case "entrypoints":
				for _, e := range strings.Split(v, ",") {
					r.EntryPoints = append(r.EntryPoints, strings.TrimSpace(e))
				}
			case "middlewares":
				for _, e := range strings.Split(v, ",") {
					r.Middlewares = append(r.Middlewares, qualify(strings.TrimSpace(e), provider))
				}
			case "service":
				r.Service = qualify(v, provider)
			case "rulesyntax":
				r.Unread, r.UnreadRow = "ruleSyntax option (v2 rules)", "TR-19"
			}
		case strings.HasPrefix(lk, "traefik.http.services.") && len(parts) >= 5:
			name := parts[3]
			s := services[name]
			if s == nil {
				s = &TraefikService{Compose: ct.Service}
				services[name] = s
			}
			switch strings.ToLower(strings.Join(parts[4:], ".")) {
			case "loadbalancer.server.port":
				s.Port = v
			case "loadbalancer.server.scheme", "loadbalancer.passhostheader":
			default:
				s.Unread = "service option " + strings.Join(parts[4:], ".")
			}
		case strings.HasPrefix(lk, "traefik.http.middlewares.") && len(parts) >= 6:
			name := parts[3]
			m := middlewares[name]
			if m == nil {
				m = &mw{typ: strings.ToLower(parts[4]), opts: map[string]string{}}
				middlewares[name] = m
			}
			if !strings.EqualFold(parts[4], m.typ) {
				m.typ = "several"
			}
			m.opts[strings.ToLower(strings.Join(parts[5:], "."))] = v
		}
	}
	for name, m := range middlewares {
		out := TraefikMiddleware{Type: m.typ}
		switch m.typ {
		case "stripprefix":
			for _, p := range strings.Split(m.opts["prefixes"], ",") {
				out.Prefixes = append(out.Prefixes, strings.TrimSpace(p))
			}
		case "addprefix":
			out.Value = m.opts["prefix"]
		case "replacepath":
			out.Value = m.opts["path"]
		}
		c.Middlewares[name+"@"+provider] = classifyMiddleware(out)
	}
	for name, s := range services {
		if s.Port == "" && s.Unread == "" {
			s.Unread = "service " + name + " without a loadbalancer.server.port label (the image's first exposed port is not read)"
		}
		c.Services[name+"@"+provider] = *s
	}
	// The default router of a container without router labels (TR-11).
	if len(routers) == 0 {
		host := strings.ToLower(ct.Service + "-" + project)
		r := &TraefikRouter{Name: ct.Service + "@" + provider, Rule: "Host(`" + host + "`)", Config: ct.Config}
		if project == "" {
			r.Rule, r.DefaultFor = "", strings.ToLower(ct.Service)
		}
		if st.DefaultRule {
			r.Unread, r.UnreadRow = "an overridden default rule", "TR-11"
		}
		routers[ct.Service] = r
	}
	var names []string
	for n := range routers {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := routers[n]
		if r.Priority == 0 {
			r.Priority = ruleLength(r.Rule)
			if r.DefaultFor != "" {
				r.Priority = len("Host(``)") + len(r.DefaultFor) + 1
			}
		}
		if r.Service == "" {
			switch len(services) {
			case 0:
				auto := ct.Service + "@" + provider
				r.Service = auto
				if _, ok := c.Services[auto]; !ok {
					c.Services[auto] = TraefikService{Compose: ct.Service, Unread: "service " + ct.Service + " without a loadbalancer.server.port label (the image's first exposed port is not read)"}
				}
			case 1:
				for sn := range services {
					r.Service = sn + "@" + provider
				}
			default:
				r.Unread, r.UnreadRow = "router "+n+" names no service of several", "TR-14"
			}
		}
		c.Routers = append(c.Routers, *r)
	}
	return ""
}

// Route answers where Traefik sends r: the routers of r's entry point by
// priority (TR-8, TR-9), the first whose rule matches (TR-1 to TR-7),
// its middlewares in order (TR-15 to TR-17) and its service (TR-13,
// TR-14).
func (c *TraefikConfig) Route(r Request) Result {
	if c.Unread != "" {
		return notRead(c.UnreadRow, c.Unread)
	}
	port := r.Port
	if port == "" {
		port = defaultPortOf(r.Scheme)
	}
	var eps []string
	for name, p := range c.EntryPoints {
		if p == port {
			eps = append(eps, strings.ToLower(name))
		}
	}
	if len(eps) == 0 {
		return answered([]string{"TR-U"}, "no entry point on port "+port, "", "")
	}
	type cand struct {
		r TraefikRouter
		m tri
	}
	var cands []cand
	for _, rt := range c.Routers {
		if !onEntryPoint(rt, eps) {
			continue
		}
		m := maybe
		switch {
		case rt.DefaultFor != "":
			// Host(`<service>-<project>`) with the project unknown.
			m = no
			if strings.HasPrefix(strings.ToLower(r.Host), rt.DefaultFor+"-") {
				m = maybe
			}
		case rt.Unread == "":
			m = evalRule(rt.Rule, r)
		}
		if m != no {
			cands = append(cands, cand{rt, m})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].r.Priority > cands[j].r.Priority })
	if len(cands) == 0 {
		return answered([]string{"TR-8"}, "no router matches (404)", "", "")
	}
	first := cands[0]
	if first.m == maybe {
		form := "router " + first.r.Name + " rule not read"
		row := "TR-7"
		if first.r.Unread != "" {
			form, row = first.r.Unread+" on router "+first.r.Name, first.r.UnreadRow
		}
		return notRead(row, form)
	}
	if len(cands) > 1 && cands[1].r.Priority == first.r.Priority {
		return notRead("TR-10", "routers "+first.r.Name+" and "+cands[1].r.Name+" have the same priority")
	}
	rt := first.r
	route := "router " + rt.Name
	rows := []string{"TR-6", "TR-8"}
	p := r.Path
	for _, name := range rt.Middlewares {
		m, ok := c.Middlewares[name]
		if !ok {
			return notRead("TR-17", "middleware "+name+" not defined in a read provider")
		}
		if m.Unread != "" {
			return notRead(m.UnreadRow, m.Unread+" on "+route)
		}
		switch m.Type {
		case "stripprefix":
		strip:
			for _, pre := range m.Prefixes {
				switch hasPrefix(p, pre, false) {
				case maybe:
					return notRead("TR-15", "stripPrefix "+pre+" depends on a path parameter")
				case yes:
					p = p[len(pre):]
					if !strings.HasPrefix(p, "/") {
						p = "/" + p
					}
					break strip
				}
			}
			rows = append(rows, "TR-15")
		case "addprefix":
			p = m.Value + p
			rows = append(rows, "TR-16")
		case "replacepath":
			p = m.Value
			rows = append(rows, "TR-16")
		case "redirectregex", "redirectscheme":
			return answered(append(rows, "TR-17"), m.Type+" on "+route, route, rt.Config)
		}
	}
	s, ok := c.Services[rt.Service]
	if !ok {
		return notRead("TR-14", "service "+rt.Service+" not defined in a read provider")
	}
	if s.Unread != "" {
		return notRead("TR-13", s.Unread)
	}
	out := Result{Kind: Forward, Rows: append(rows, "TR-14"), Route: route, Config: rt.Config, Path: p}
	switch {
	case s.Compose != "":
		out.Upstream = Upstream{Service: s.Compose, Port: s.Port, Scheme: "http"}
		out.Rows = append(out.Rows, "TR-13")
	case len(s.URLs) == 1:
		up, ok := urlUpstream(s.URLs[0])
		if !ok {
			return notRead("TR-14", "service URL not read")
		}
		out.Upstream = up
	default:
		var hosts []string
		for _, u := range s.URLs {
			up, ok := urlUpstream(u)
			if !ok {
				return notRead("TR-14", "service URL not read")
			}
			hosts = append(hosts, up.Host+":"+up.Port)
		}
		out.Upstream = Upstream{Hosts: hosts, Scheme: "http"}
	}
	return out
}

func urlUpstream(u string) (Upstream, bool) {
	scheme, rest, ok := strings.Cut(u, "://")
	if !ok {
		return Upstream{}, false
	}
	hostport := strings.SplitN(rest, "/", 2)[0]
	if len(strings.SplitN(rest, "/", 2)) == 2 && strings.SplitN(rest, "/", 2)[1] != "" {
		// A server URL with a path prefixes the request path.
		return Upstream{}, false
	}
	h, p := splitHostPort(hostport)
	if p == "" {
		p = defaultPortOf(scheme)
	}
	return Upstream{Host: strings.ToLower(h), Port: p, Scheme: scheme}, true
}

func onEntryPoint(r TraefikRouter, eps []string) bool {
	if len(r.EntryPoints) == 0 {
		return true
	}
	for _, e := range r.EntryPoints {
		for _, x := range eps {
			if strings.EqualFold(e, x) {
				return true
			}
		}
	}
	return false
}

// evalRule evaluates a v3 rule on a request: Host, Path and PathPrefix
// read (TR-1, TR-2, TR-4 to TR-6); every other matcher and `!` give maybe
// (TR-3, TR-7).
func evalRule(rule string, r Request) tri {
	p := &ruleParser{s: rule, req: r}
	v, ok := p.or()
	p.skip()
	if !ok || p.i != len(p.s) {
		return maybe
	}
	return v
}

type ruleParser struct {
	s   string
	i   int
	req Request
}

func (p *ruleParser) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n') {
		p.i++
	}
}

func (p *ruleParser) eat(tok string) bool {
	p.skip()
	if strings.HasPrefix(p.s[p.i:], tok) {
		p.i += len(tok)
		return true
	}
	return false
}

func (p *ruleParser) or() (tri, bool) {
	v, ok := p.and()
	if !ok {
		return maybe, false
	}
	for p.eat("||") {
		w, ok := p.and()
		if !ok {
			return maybe, false
		}
		switch {
		case v == yes || w == yes:
			v = yes
		case v == maybe || w == maybe:
			v = maybe
		default:
			v = no
		}
	}
	return v, true
}

func (p *ruleParser) and() (tri, bool) {
	v, ok := p.unary()
	if !ok {
		return maybe, false
	}
	for p.eat("&&") {
		w, ok := p.unary()
		if !ok {
			return maybe, false
		}
		switch {
		case v == no || w == no:
			v = no
		case v == maybe || w == maybe:
			v = maybe
		default:
			v = yes
		}
	}
	return v, true
}

func (p *ruleParser) unary() (tri, bool) {
	if p.eat("!") {
		v, ok := p.unary()
		if !ok {
			return maybe, false
		}
		if v == maybe {
			return maybe, true
		}
		// Negation is refused in v1 (TR-7).
		return maybe, true
	}
	if p.eat("(") {
		v, ok := p.or()
		if !ok || !p.eat(")") {
			return maybe, false
		}
		return v, true
	}
	p.skip()
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] >= 'A' && p.s[p.i] <= 'Z' || p.s[p.i] >= 'a' && p.s[p.i] <= 'z') {
		p.i++
	}
	name := p.s[start:p.i]
	if name == "" || !p.eat("(") {
		return maybe, false
	}
	var args []string
	for {
		p.skip()
		if p.i >= len(p.s) {
			return maybe, false
		}
		q := p.s[p.i]
		if q != '`' && q != '"' {
			return maybe, false
		}
		end := strings.IndexByte(p.s[p.i+1:], q)
		if end < 0 {
			return maybe, false
		}
		args = append(args, p.s[p.i+1:p.i+1+end])
		p.i += end + 2
		if p.eat(",") {
			continue
		}
		if !p.eat(")") {
			return maybe, false
		}
		break
	}
	switch name {
	case "Host":
		if len(args) != 1 {
			return maybe, true
		}
		return hostMatch(strings.ToLower(args[0]), strings.ToLower(p.req.Host)), true
	case "Path":
		if len(args) != 1 {
			return maybe, true
		}
		return equals(p.req.Path, args[0], false), true
	case "PathPrefix":
		if len(args) != 1 {
			return maybe, true
		}
		return hasPrefix(p.req.Path, args[0], false), true
	}
	return maybe, true
}

// hostMatch is TR-4 and TR-5: an exact host, `*.d` (one label), `**.d`
// (one or more labels), or `*` (every host).
func hostMatch(pattern, host string) tri {
	switch {
	case pattern == "*":
		return yes
	case strings.HasPrefix(pattern, "**."):
		d := pattern[2:]
		if strings.HasSuffix(host, d) && len(host) > len(d) {
			return yes
		}
	case strings.HasPrefix(pattern, "*."):
		d := pattern[1:]
		if strings.HasSuffix(host, d) && len(host) > len(d) && !strings.Contains(host[:len(host)-len(d)], ".") {
			return yes
		}
	case pattern == host:
		return yes
	}
	return no
}
