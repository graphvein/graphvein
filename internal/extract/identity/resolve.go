package identity

import (
	"math"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// Query is what a language pass knows of a server-side call's base: the
// caller's file and either a literal host (rows OB-A1, OB-A3, or a literal
// `authority_host` of OB-A5) or an environment variable that gives the
// whole base (OB-A4, `base_env`) or only the host (OB-A5,
// `authority_host_env`), with its literal default when one is written.
type Query struct {
	File string
	Host string
	Env  string
	// HostOnly marks Env as giving the host only (the scheme and port
	// written in the code around it).
	HostOnly   bool
	Default    string
	HasDefault bool
	// Port and Scheme are the URL's literal port and scheme when written.
	Port   string
	Scheme string
	// Answered marks a base a declaration of SI-D to SI-D4 answers: no
	// address of a service places it (row SI-D5).
	Answered bool `json:",omitempty"`
}

// Placement statuses.
const (
	StatusPlaced   = "placed"
	StatusExternal = outbound.StatusExternal
	StatusUnplaced = outbound.StatusUnplaced
)

// Deployments a placement rests on.
const (
	DeploymentCompose    = "compose"
	DeploymentKubernetes = "kubernetes"
)

// AssumptionRef is one assumption a placement names, with its filled text.
type AssumptionRef struct {
	ID   string
	Text string
}

// Source is where the value a placement used is written. Local marks a
// local file the repository does not commit (shown as "local, not
// committed"; its content is never stored).
type Source struct {
	File  string
	Line  int
	Local bool
}

// Placement is the answer of Resolve: the endpoint (a service folder) a
// call's base names, an external host, or the reason it is unplaced. It
// never holds a raw environment value: only hosts, ports and paths the
// secret classifier kept.
type Placement struct {
	Status string
	// Row is the SI row that decided.
	Row    string
	Reason string
	// Deployment, Service and ComposeFile name the service the base names
	// (for a gateway, the gateway service a gateway reader continues
	// from).
	Deployment  string
	Service     string
	ComposeFile string
	Gateway     string
	// Endpoint is the folder whose routes are the call's only candidates;
	// routes under Exclude (other services' folders inside it) are not.
	Endpoint string
	Exclude  []string
	// More are the further folders of a declared service.
	More []string `json:",omitempty"`
	// Address is the host:port the base names, on a call an address of a
	// service places or could place (row SI-D5); AddressPath the path a
	// gateway sends there.
	Address     string `json:",omitempty"`
	AddressPath string `json:",omitempty"`
	// AddressFrom is who sends the request to Address when a gateway does
	// (Requester.From), "" for the call's own file.
	AddressFrom string `json:",omitempty"`
	// Host, Port, Scheme and BasePath are the resolved base; BasePath is a
	// path the base URL carries, to be joined before the call's path.
	Host, Port, Scheme, BasePath string
	ExternalHost                 string
	Assumptions                  []AssumptionRef
	// Candidates are the service folders the Help kind offers as preset
	// choices for an unplaced local host (`local_port_not_unique`).
	Candidates []string `json:",omitempty"`
	Confidence float64
	Band       string
	Source     *Source
	// GatewayPath is the path the endpoint receives through a gateway hop
	// (rows SI-G1 to SI-G3), GatewayRoute the route that forwarded it;
	// GatewayForm names why a gateway call stays unplaced (SI-G4).
	GatewayPath  string `json:",omitempty"`
	GatewayRoute string `json:",omitempty"`
	GatewayForm  string `json:",omitempty"`
	// via is the placement of the base on the gateway service itself (its
	// identifying row's sets), which a hop carries on.
	via *Placement
}

// Covers reports whether a route file is one of the placement's
// candidates.
func (p Placement) Covers(file string) bool {
	if p.Status != StatusPlaced || p.Endpoint == "" {
		return false
	}
	return FromPlacement(p).Covers(file)
}

func unplaced(row, reason string) Placement {
	return Placement{Status: StatusUnplaced, Row: row, Reason: reason}
}

func notPlaced(reason string) Placement {
	tag("SI-6/" + reason)
	return unplaced(outbound.RowNotPlaced, reason)
}

// Resolve answers which service or host a call's base names, by the SI
// rows in table order. The caller handles the rows it owns before
// calling: SI-D and SI-4 (declarations), SI-7 (documentation examples).
func (m *Model) Resolve(q Query) Placement {
	switch {
	case q.Host != "":
		return m.orAddress(m.resolveHost(q), addressBase{by: Requester{File: q.File}, host: q.Host, port: q.Port, scheme: q.Scheme, answered: q.Answered})
	case q.Env != "":
		return m.resolveEnv(q)
	}
	return notPlaced(outbound.ReasonBaseNotRead)
}

// ResolveInService answers the same for a variable read in a Compose
// service, named by its group's first file and its name (a gateway's
// upstream variable, for the gateway readers).
func (m *Model) ResolveInService(composeFile, service string, q Query) Placement {
	c := m.named(composeFile, service)
	if c == nil || q.Env == "" {
		return notPlaced(outbound.ReasonCallerNotInOneService)
	}
	if p, ok := m.composeEnv(c, q); ok {
		return p
	}
	return notPlaced(outbound.ReasonEnvValueNotFound)
}

// decide keeps one answer when every Compose project that applies gives
// the same; otherwise the identity is ambiguous.
func decide(results []Placement) Placement {
	// A project where the host names no service gives no answer of its
	// own when another project places the base (the second project's
	// Compose network has no such host).
	var kept []Placement
	for _, r := range results {
		if r.Reason != outbound.ReasonHostNotAService {
			kept = append(kept, r)
		}
	}
	if len(kept) > 0 {
		results = kept
	}
	first := results[0]
	for _, r := range results[1:] {
		if r.Status != first.Status || r.Row != first.Row || r.Reason != first.Reason || r.Service != first.Service ||
			r.Endpoint != first.Endpoint || r.ExternalHost != first.ExternalHost {
			return notPlaced(outbound.ReasonIdentityAmbiguous)
		}
	}
	return first
}

func (m *Model) resolveHost(q Query) Placement {
	h := q.Host
	if outbound.PlaceholderHost(h) && !outbound.LoopbackHost(h) {
		return notPlaced(outbound.ReasonPlaceholderHost)
	}
	if LocalHost(h) {
		return m.local(q.File, h, q.Port, q.Scheme, nil)
	}
	var results []Placement
	groups := m.callerGroups(q.File)
	for _, holders := range groups {
		t := m.named(holders[0].group, h)
		if t == nil {
			continue
		}
		if len(holders) != 1 {
			results = append(results, notPlaced(outbound.ReasonCallerNotInOneService))
			continue
		}
		caller := holders[0]
		results = append(results, m.toService(caller, t, h, q.Port, q.Scheme, placeLink{row: outbound.RowComposeHost, caller: caller, x: ""}))
	}
	if len(results) > 0 {
		return decide(results)
	}
	if m.anyServiceNamed(h) {
		return notPlaced(outbound.ReasonCallerNotInOneService)
	}
	if p, ok := m.kubernetesHost(q); ok {
		return p
	}
	if p, ok := m.ingressHost(q); ok {
		return p
	}
	if m.unwrittenNamespace(h) {
		return notPlaced(outbound.ReasonIdentityAmbiguous)
	}
	if outbound.PublicHost(h) {
		tag("SI-E1")
		return Placement{Status: StatusExternal, Row: outbound.RowExternalLiteral, ExternalHost: h, Host: h, Port: q.Port, Scheme: q.Scheme, Confidence: 1}
	}
	return notService(h)
}

// notService refuses a host that names no service and is no public host:
// a placeholder or reserved documentation name (RFC 2606, RFC 6761) is
// placeholder_host, for the Help question "a stand-in for a project
// service, an external service or an example?"; any other host is
// host_not_a_service.
func notService(host string) Placement {
	if outbound.PlaceholderHost(host) {
		return notPlaced(outbound.ReasonPlaceholderHost)
	}
	return notPlaced(outbound.ReasonHostNotAService)
}

// link is what a placement to a Compose service rests on beside the
// target: the row, the caller service, the variable and the entry that
// gave the value (nil for a literal host or a default).
type placeLink struct {
	row      string
	caller   *composeView
	x        string
	entry    *envView
	def      string
	template string
	// file is the caller's file (the source of a default).
	file string
	// service and namespace are the Kubernetes Service a workload's value
	// names and the namespace its bare name is read in.
	service, namespace string
	// container marks a value a container gets: localhost in it is the
	// container.
	container bool
	// subject is SI-V1's <subject>: "this call", or "gateway <g>'s
	// request" for a gateway hop's upstream (developer decision
	// 2026-12-14).
	subject string
}

// defaultPort is the port an http or https URL without one uses.
func defaultPort(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return "443"
	}
	return "80"
}

// toService places a base on Compose service t, or refuses it: a gateway
// (SI-G4), a service without a folder, a port the service does not
// declare.
func (m *Model) toService(caller, t *composeView, host, port, scheme string, l placeLink) Placement {
	if t.gateway != "" {
		tag("SI-G4")
		// The base's placement on the gateway service itself: the sets of
		// the row that identified the gateway, which a hop carries on
		// (Hop). The gateway's routing table decides its listening ports.
		via := m.placeOn(caller, t, host, port, scheme, l, true)
		return Placement{Status: StatusUnplaced, Row: outbound.RowGatewayNotRead, Reason: outbound.ReasonGatewayNotRead, Deployment: DeploymentCompose,
			Service: t.service, ComposeFile: t.group, Gateway: t.gateway, Host: host, Port: port, Scheme: scheme, via: &via}
	}
	return m.placeOn(caller, t, host, port, scheme, l, false)
}

// placeOn is toService's placement on t; for a gateway (gw) the folder
// and port checks are left to the gateway's routing table, and SI-V1
// names the gateway's image when it has no build folder.
func (m *Model) placeOn(caller, t *composeView, host, port, scheme string, l placeLink, gw bool) Placement {
	folder := t.folder
	if gw && folder == "" {
		folder = "image " + t.imageName
		if t.imageTag != "" {
			folder += ":" + t.imageTag
		}
		if t.imageName == "" {
			folder = "its image"
		}
	}
	if folder == "" {
		return notPlaced(outbound.ReasonServiceFolderUnknown)
	}
	p := port
	if p == "" {
		p = defaultPort(scheme)
	}
	match, declared := declaresPort(t.ports, p)
	if gw {
		match, declared = true, true
	}
	if (declared && !match) || (!declared && t.portsUnread) {
		return notPlaced(outbound.ReasonPortMismatch)
	}
	out := Placement{Status: StatusPlaced, Row: l.row, Deployment: DeploymentCompose, Service: t.service, ComposeFile: t.group,
		Endpoint: t.folder, Exclude: m.excluded(t), Host: host, Port: port, Scheme: scheme}
	if l.entry != nil {
		out.Source = &Source{File: l.entry.file, Line: l.entry.line, Local: len(l.entry.local) > 0}
	}
	sets := map[string]map[string]string{}
	subject := l.subject
	if subject == "" {
		subject = "this call"
	}
	sets["SI-V1"] = map[string]string{"subject": subject, "compose file": caller.group, "h": host, "s": t.service, "folder": folder}
	if !declared {
		sets["SI-V2"] = map[string]string{"p": p, "s": t.service}
	}
	if t.folderRule == "dockerfile" {
		sets["SI-V7"] = map[string]string{"s": t.service, "path": t.dockerfile, "context": t.context}
	}
	callerName := caller.service
	e := l.entry
	switch l.row {
	case outbound.RowComposeEnv, outbound.RowComposeDotenv:
		sets["SI-V4"] = map[string]string{"X": l.x, "f": e.file, "caller": callerName, "value": host, "s": t.service}
	case outbound.RowEnvFile:
		sets["SI-V11"] = map[string]string{"X": l.x, "file": e.file, "service": callerName}
	case outbound.RowEnvLocal:
		file := e.file
		if len(e.local) > 0 {
			file = e.local[0]
		}
		sets["SI-V10"] = map[string]string{"X": l.x, "file": file, "service": callerName}
	case outbound.RowDockerfileEnv:
		sets["SI-V14"] = map[string]string{"X": l.x, "path": e.file, "caller": callerName, "value": host, "s": t.service}
	case outbound.RowEnvExample:
		sets["SI-V13"] = map[string]string{"X": l.x, "service": callerName, "template": l.template, "host": host}
	case outbound.RowEnvDefault:
		sets["SI-V3"] = map[string]string{"X": l.x, "caller service": callerName, "d": host, "s": t.service}
	}
	// SI-V8 names every variable taken from `.env`: the value's, the
	// matched port's and the Dockerfile path's of the target's folder.
	var vars []string
	dotenv := ""
	if e != nil && e.dotenv != "" {
		vars, dotenv = append(vars, e.dotenvVars...), e.dotenv
	}
	if pv := t.portDotenv[p]; match && len(pv) > 0 {
		vars, dotenv = appendUnique(vars, pv...), dotenvOf(t)
	}
	if t.folderRule == "dockerfile" && len(t.buildDotenvVars) > 0 {
		vars, dotenv = appendUnique(vars, t.buildDotenvVars...), dotenvOf(t)
	}
	if len(vars) > 0 {
		sets["SI-V8"] = map[string]string{"X": strings.Join(vars, ", "), ".env file": dotenv}
	}
	return withAssumptions(out, sets)
}

// dotenvOf is the `.env` of a service's Compose project.
func dotenvOf(c *composeView) string {
	if c.dotenvPath != "" {
		return c.dotenvPath
	}
	return ".env"
}

// withAssumptions fills the assumption texts of a placement, in the
// row's order, and takes the lowest confidence of the sets it names. A
// set the row does not name, or one without an evidence entry or text,
// gives no link.
func withAssumptions(p Placement, sets map[string]map[string]string) Placement {
	var row outbound.IdentityRow
	for _, r := range outbound.IdentityRows {
		if r.ID == p.Row {
			row = r
		}
	}
	allowed := map[string]bool{}
	var order []string
	for _, id := range append(append([]string{}, row.Assumes...), row.Conditional...) {
		allowed[id] = true
		order = append(order, id)
	}
	for _, id := range row.Assumes {
		if _, ok := sets[id]; !ok {
			return notPlaced(outbound.ReasonBaseNotRead)
		}
	}
	for id := range sets {
		if !allowed[id] {
			return notPlaced(outbound.ReasonBaseNotRead)
		}
	}
	p.Confidence, p.Band = math.Inf(1), ""
	for _, id := range order {
		values, ok := sets[id]
		if !ok {
			continue
		}
		text, ok := outbound.AssumptionText(id, values)
		if !ok {
			return notPlaced(outbound.ReasonBaseNotRead)
		}
		c, band, ok := evidenceBand(p.Row, id)
		if !ok {
			return notPlaced(outbound.ReasonBaseNotRead)
		}
		if c < p.Confidence {
			p.Confidence = c
		}
		if p.Band == "" || entry.EvidenceRank(band) > entry.EvidenceRank(p.Band) {
			p.Band = band
		}
		p.Assumptions = append(p.Assumptions, AssumptionRef{ID: id, Text: text})
	}
	tag(p.Row)
	return p
}

// evidenceBand is the confidence and band of an SI row and set by the
// evidence band rule, from outbound.Inferred.
func evidenceBand(row, set string) (float64, string, bool) {
	for _, e := range outbound.Inferred {
		if e.Row == row && e.Set == set {
			return entry.InferredFamily{Family: e.Row, Set: e.Set, Adjudicated: e.Adjudicated, Wrong: e.Wrong}.Band()
		}
	}
	return 0, "", false
}

func (m *Model) resolveEnv(q Query) Placement {
	groups := m.callerGroups(q.File)
	var results []Placement
	for _, holders := range groups {
		if len(holders) != 1 {
			results = append(results, notPlaced(outbound.ReasonCallerNotInOneService))
			continue
		}
		if p, ok := m.composeEnv(holders[0], q); ok {
			results = append(results, p)
		}
	}
	if len(results) > 0 {
		return decide(results)
	}
	if p, ok := m.kubernetesEnv(q); ok {
		return p
	}
	if m.chartSets(q.File, q.Env) {
		tag("SI-11")
		return unplaced(outbound.RowHelm, outbound.ReasonHelmNotEvaluable)
	}
	p := notPlaced(outbound.ReasonEnvValueNotFound)
	if len(groups) == 0 && len(m.compose) > 0 {
		p = notPlaced(outbound.ReasonCallerNotInOneService)
	}
	if q.HasDefault {
		return m.unjoinedDefault(q, p)
	}
	return p
}

// unjoinedDefault places a code default where no deployment of the
// repository decides: only when nothing that may run the caller sets the
// variable to another value (defaultSetting). open is the answer of a
// default that places nothing.
func (m *Model) unjoinedDefault(q Query, open Placement) Placement {
	host, port, scheme, path, reason := readBase(defaultValue(q), q)
	if reason != "" {
		return open
	}
	if outbound.PlaceholderHost(host) && !outbound.LoopbackHost(host) {
		return notPlaced(outbound.ReasonPlaceholderHost)
	}
	l, why, ok := m.defaultSetting(q, host, port, scheme, path)
	if !ok {
		if why != "" {
			return notPlaced(why)
		}
		return open
	}
	b := envBase(l, q, host, port, scheme, path)
	if LocalHost(host) {
		def := &localDefault{x: q.Env, file: q.File}
		if l.entry != nil {
			def.sets = b.sets
		}
		p := m.local(q.File, host, port, scheme, def)
		if l.entry != nil && p.Status == StatusPlaced {
			p.Source = b.source
		}
		return m.orAddress(p, b)
	}
	if p, ok := m.clusterHost(l, q, host, port, scheme, path); ok {
		return m.orAddress(p, b)
	}
	if outbound.PublicHost(host) {
		return m.orAddress(m.external(l, host, port, scheme, path), b)
	}
	return m.orAddress(open, b)
}

// readBase reads a stored value as the base the query needs: a URL for a
// whole base, a host (or host:port when the code writes no port) for a
// host-only variable.
func readBase(v *value, q Query) (host, port, scheme, basePath string, reason string) {
	if v == nil {
		return "", "", "", "", outbound.ReasonEnvValueNotFound
	}
	switch v.withheld {
	case "":
	case withheldUnnamed:
		return "", "", "", "", outbound.ReasonHostNotAService
	default:
		return "", "", "", "", outbound.ReasonValueWithheld
	}
	if q.HostOnly {
		switch {
		case v.kind == outbound.ShapeHost:
			return v.host, q.Port, q.Scheme, "", ""
		case v.kind == outbound.ShapeHostPort && q.Port == "":
			return v.host, v.port, q.Scheme, "", ""
		}
		return "", "", "", "", outbound.ReasonBaseNotRead
	}
	if v.kind != outbound.ShapeURL {
		if v.kind == outbound.ShapeEmpty {
			return "", "", "", "", outbound.ReasonEnvValueNotFound
		}
		return "", "", "", "", outbound.ReasonBaseNotRead
	}
	return v.host, v.port, v.scheme, v.path, ""
}

// composeEnv resolves a variable in a Compose service: its environment
// entry (SI-2, SI-8, SI-9, SI-10, SI-13), a template standing for an
// absent file (SI-12), the code default (SI-3). ok is false when nothing
// of the service decides (the variable unset everywhere, no default).
func (m *Model) composeEnv(caller *composeView, q Query) (Placement, bool) {
	x := q.Env
	ex := caller.examples[x]
	if e := caller.env[x]; e != nil {
		if !e.set || len(e.shell) > 0 || e.failed || e.uncertain {
			if ex != nil {
				return m.fromExample(caller, ex, q), true
			}
			if !e.set || len(e.shell) > 0 {
				return notPlaced(outbound.ReasonDotenvKeyUndefined), true
			}
			return notPlaced(outbound.ReasonEnvValueNotFound), true
		}
		row := outbound.RowComposeEnv
		switch {
		case len(e.local) > 0:
			row = outbound.RowEnvLocal
		case e.layer == layerImage:
			row = outbound.RowDockerfileEnv
		case e.layer == layerEnvFile:
			row = outbound.RowEnvFile
		case e.dotenv != "":
			row = outbound.RowComposeDotenv
		}
		return m.fromEntry(caller, e, q, row, nil), true
	}
	if ex != nil {
		return m.fromExample(caller, ex, q), true
	}
	if len(caller.blocked) > 0 {
		return notPlaced(outbound.ReasonEnvValueNotFound), true
	}
	if q.HasDefault {
		return m.fromDefault(caller, q), true
	}
	return Placement{}, false
}

// fromExample places a template's value (SI-12); a code default naming
// another service or host makes it ambiguous.
func (m *Model) fromExample(caller *composeView, ex *envView, q Query) Placement {
	p := m.fromEntry(caller, ex, q, outbound.RowEnvExample, ex.example)
	if q.HasDefault {
		d := m.fromDefault(caller, q)
		if d.Status != p.Status || d.Service != p.Service || d.ExternalHost != p.ExternalHost {
			return notPlaced(outbound.ReasonIdentityAmbiguous)
		}
	}
	return p
}

// fromEntry places the value of an environment entry.
func (m *Model) fromEntry(caller *composeView, e *envView, q Query, row string, templates []string) Placement {
	host, port, scheme, basePath, reason := readBase(e.value, q)
	if reason != "" {
		return notPlaced(reason)
	}
	if outbound.LoopbackHost(host) {
		return notPlaced(outbound.ReasonLoopbackHost)
	}
	if outbound.PlaceholderHost(host) {
		return notPlaced(outbound.ReasonPlaceholderHost)
	}
	l := placeLink{row: row, caller: caller, x: q.Env, entry: e}
	if len(templates) > 0 {
		l.template = templates[0]
	}
	b := envBase(l, q, host, port, scheme, basePath)
	if t := m.named(caller.group, host); t != nil {
		p := m.toService(caller, t, host, port, scheme, l)
		p.BasePath = basePath
		return m.orAddress(p, b)
	}
	if p, ok := m.clusterHost(l, q, host, port, scheme, basePath); ok {
		return m.orAddress(p, b)
	}
	if outbound.PublicHost(host) {
		return m.orAddress(m.external(l, host, port, scheme, basePath), b)
	}
	return m.orAddress(notService(host), b)
}

// fromDefault places the literal default of the variable (SI-3).
func (m *Model) fromDefault(caller *composeView, q Query) Placement {
	v := defaultValue(q)
	host, port, scheme, basePath, reason := readBase(v, q)
	if reason != "" {
		return notPlaced(reason)
	}
	if outbound.PlaceholderHost(host) && !outbound.LoopbackHost(host) {
		return notPlaced(outbound.ReasonPlaceholderHost)
	}
	// The env files beside the code go into the image with it.
	l, why, ok := m.agreed(m.envFileSettings(q.File, caller, q.Env), placeLink{row: outbound.RowEnvDefault, caller: caller, x: q.Env, def: host, file: q.File}, q, host, port, scheme, basePath)
	if !ok {
		return notPlaced(why)
	}
	b := envBase(l, q, host, port, scheme, basePath)
	if LocalHost(host) {
		def := &localDefault{x: q.Env, file: q.File}
		if l.entry != nil {
			def.sets = b.sets
		}
		return m.orAddress(m.local(q.File, host, port, scheme, def), b)
	}
	if t := m.named(caller.group, host); t != nil {
		p := m.toService(caller, t, host, port, scheme, l)
		p.BasePath = basePath
		return m.orAddress(p, b)
	}
	if p, ok := m.clusterHost(l, q, host, port, scheme, basePath); ok {
		return m.orAddress(p, b)
	}
	if outbound.PublicHost(host) {
		return m.orAddress(m.external(l, host, port, scheme, basePath), b)
	}
	return m.orAddress(notService(host), b)
}

// defaultValue classifies a literal default written in code as a value.
func defaultValue(q Query) *value {
	known := map[string]bool{}
	if !strings.Contains(q.Default, ".") {
		// A single-label default is a code literal, not a stored value: it
		// is kept as written so it can name a service.
		known[outbound.ValueShape(q.Default).Host] = true
	}
	var stored map[string]any
	var withheld any
	if shown, rule, w := outbound.Redact(q.Env, q.Default); w {
		stored, withheld = map[string]any{"kind": outbound.ShapeOther}, rule
	} else {
		stored, withheld = shapeValue(q.Env, shown, known)
	}
	v := &value{kind: attrString(stored, "kind"), scheme: attrString(stored, "scheme"), host: attrString(stored, "host"),
		port: attrString(stored, "port"), path: attrString(stored, "path")}
	if s, ok := withheld.(string); ok {
		v.withheld = s
	}
	return v
}

// external places a variable base whose value names a public host (SI-E2).
func (m *Model) external(l placeLink, host, port, scheme, basePath string) Placement {
	tag("SI-E2")
	p := Placement{Status: StatusExternal, Row: outbound.RowExternalResolved, ExternalHost: host, Host: host, Port: port, Scheme: scheme, BasePath: basePath}
	// The source is the file whose text gives the value: the env file,
	// Compose file, template or Dockerfile, or for a default the caller's
	// own file.
	source := l.file
	e := l.entry
	sets := map[string]map[string]string{}
	if e != nil {
		p.Source = &Source{File: e.file, Line: e.line, Local: len(e.local) > 0}
		source = e.file
		service := l.file
		if l.caller != nil {
			service = l.caller.service
		}
		switch {
		case l.row == outbound.RowEnvExample:
			sets["SI-V13"] = map[string]string{"X": l.x, "service": service, "template": l.template, "host": host}
		case len(e.local) > 0:
			source = e.local[0]
			sets["SI-V10"] = map[string]string{"X": l.x, "file": e.local[0], "service": service}
		case e.layer == layerEnvFile:
			sets["SI-V11"] = map[string]string{"X": l.x, "file": e.file, "service": service}
		}
		if e.dotenv != "" {
			sets["SI-V8"] = map[string]string{"X": strings.Join(e.dotenvVars, ", "), ".env file": e.dotenv}
		}
	}
	sets["SI-V12"] = map[string]string{"X": l.x, "source": source, "host": host}
	return withAssumptions(p, sets)
}
