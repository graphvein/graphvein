package identity

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/gateway"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file holds row SI-D5 of the outbound HTTP claim contract: a call is
// placed on the service whose address, a host and a port the user listed in
// services.folders, it goes to. It applies only where no other row places
// the call and no answer of "Help Graphvein read more" is about its base,
// and it says which addresses may stand for a service at all
// (AddressProblem), for the index run and for the preview alike.

// Declare tells the model the services the user named (services.folders). A
// model without them places nothing by an address.
func (m *Model) Declare(d outbound.Declarations) *Model {
	m.declared, m.tests, m.addresses = d.Named, d.Tests, map[string]*outbound.NamedService{}
	for i := range m.declared {
		for _, a := range m.declared[i].Addresses {
			if m.addresses[a] == nil && m.AddressProblem(a, m.declared[i]) == nil {
				m.addresses[a] = &m.declared[i]
			}
		}
	}
	return m
}

// AddressProblem is why an address can't stand for a service.
type AddressProblem struct {
	Kind    string
	Address string
	// Owner is the service or gateway that has the address already, or whose
	// ports leave it out, with the file and line that says so.
	Owner, File string
	Line        int
	// Ports are the ports Owner has instead.
	Ports []string
}

// Kinds of an AddressProblem.
const (
	AddressPlaceholder = "placeholder"
	AddressTaken       = "taken"
	AddressGateway     = "gateway"
	AddressOutside     = "outside"
	// AddressPort is a port the deployment file of the host's service does
	// not state; AddressPublished one on this machine other than those the
	// service publishes.
	AddressPort      = "port"
	AddressPublished = "published"
)

// AddressProblem says why address can't stand for service s, or nil.
func (m *Model) AddressProblem(address string, s outbound.NamedService) *AddressProblem {
	host, port := config.SplitServiceAddress(address)
	p := &AddressProblem{Address: address}
	if config.OwnMachine(host) {
		return m.localProblem(p, port, s)
	}
	if outbound.PlaceholderHost(host) {
		p.Kind = AddressPlaceholder
		return p
	}
	// stated is the first service of this host whose file states ports
	// without this one; possible is set when another one may have it.
	stated, possible := (*AddressProblem)(nil), false
	for _, c := range m.compose {
		if !strings.EqualFold(c.service, host) {
			continue
		}
		p.Owner, p.File, p.Line = c.service, c.file, c.line
		if c.gateway != "" {
			p.Kind = AddressGateway
			return p
		}
		// A service built from the repository root owns no file (RS-5):
		// its build context does not say which code it runs.
		if c.otherCode(s) && s.Reference != config.ServiceCompose+c.service {
			p.Kind = AddressTaken
			return p
		}
		if c.lacksPort(port) {
			if stated == nil {
				stated = &AddressProblem{Kind: AddressPort, Address: address, Owner: c.service, File: c.file, Line: c.line, Ports: c.ports}
			}
		} else {
			possible = true
		}
	}
	named := false
	for _, k := range m.kubernetesNamed(host) {
		named = true
		for _, folder := range m.kubernetesFolders(k) {
			if s.Reference != kubernetesReference(k) && !slices.Contains(s.Folders, folder) {
				p.Kind, p.Owner, p.File, p.Line = AddressTaken, k.name, k.file, k.line
				return p
			}
		}
		if k.lacksPort(port) {
			if stated == nil {
				stated = &AddressProblem{Kind: AddressPort, Address: address, Owner: k.name, File: k.file, Line: k.line, Ports: k.ports}
			}
		} else {
			possible = true
		}
	}
	for _, o := range m.declared {
		if sameEntry(o, s) {
			continue
		}
		// The name of another entry, as its reference or as calls write it.
		taken := strings.EqualFold(o.Name, host)
		if name, ok := strings.CutPrefix(o.Reference, config.ServiceKubernetes); ok {
			ns, svc, _ := strings.Cut(name, "/")
			taken = taken || strings.EqualFold(host, svc+"."+ns) || strings.HasPrefix(strings.ToLower(host), strings.ToLower(svc+"."+ns+".svc"))
		}
		if taken {
			p.Kind, p.Owner, p.File, p.Line = AddressTaken, o.Name, config.File, 0
			return p
		}
	}
	if stated != nil && !possible {
		return stated
	}
	if !named && outbound.PublicHost(host) && !m.routesHost(host) && m.hostSetting(host) == nil {
		return &AddressProblem{Kind: AddressOutside, Address: address}
	}
	return nil
}

// otherCode reports a Compose service built from a folder that s does not
// name.
func (c *composeView) otherCode(s outbound.NamedService) bool {
	return c.folder != "" && c.folder != "." && !slices.Contains(s.Folders, c.folder)
}

// lacksPort reports a service whose file states ports, all read, without p.
func (c *composeView) lacksPort(p string) bool {
	match, any := declaresPort(c.ports, p)
	return any && !match && !c.portsUnread
}

func (s *k8sServiceView) lacksPort(p string) bool {
	return len(s.ports) > 0 && !slices.Contains(s.ports, "") && !slices.Contains(s.ports, p)
}

// localProblem is AddressProblem for a port of the caller's own machine
// (localhost, or a container engine's name for it): the port may have an
// owner by the files (the sources of SI-V18, and the published ports of
// services without a build folder) or by another entry.
func (m *Model) localProblem(p *AddressProblem, port string, s outbound.NamedService) *AddressProblem {
	mine := func(c *composeView) bool {
		return s.Reference == config.ServiceCompose+c.service || c.folder != "" && slices.Contains(s.Folders, c.folder)
	}
	found := false
	var other, published *AddressProblem
	for _, c := range m.compose {
		var ports []string
		for _, pub := range c.published {
			h, _, _ := strings.Cut(pub, ":")
			ports = append(ports, h)
		}
		has := slices.ContainsFunc(ports, func(h string) bool { return portIn(h, port) })
		if c.networkMode == "host" {
			match, _ := declaresPort(c.ports, port)
			has = has || match
		}
		if mine(c) {
			found = found || has
			if !has && c.networkMode != "host" && len(ports) > 0 && !c.publishedUnread && published == nil {
				published = &AddressProblem{Kind: AddressPublished, Address: p.Address, Owner: c.service, File: c.file, Line: c.line, Ports: ports}
			}
			continue
		}
		// The build context of a service built from the root, or shared
		// with others, does not say whose code it runs.
		if has && other == nil && (c.folder == "" && c.context == "" || c.folder != "" && c.folder != ".") {
			other = &AddressProblem{Kind: AddressTaken, Address: p.Address, Owner: c.service, File: c.file, Line: c.line}
		}
	}
	for _, l := range m.listeners {
		if l.port != port || l.folder == "" || m.containerFolder(l.folder) {
			continue
		}
		if holdsFile(s, l.folder) {
			found = true
		} else if other == nil {
			other = &AddressProblem{Kind: AddressTaken, Address: p.Address, Owner: folderText(l.folder), File: l.file, Line: l.line}
		}
	}
	for _, o := range m.declared {
		if sameEntry(o, s) {
			continue
		}
		for _, a := range o.Addresses {
			if a == p.Address || config.SameMachineAddress(a, p.Address) {
				return &AddressProblem{Kind: AddressTaken, Address: p.Address, Owner: o.Name, File: config.File}
			}
		}
	}
	switch {
	case found:
		return nil
	case other != nil:
		return other
	}
	return published
}

// sameEntry reports a declared service that s replaces or repeats: the same
// service, or the same folders under a new name.
func sameEntry(o, s outbound.NamedService) bool {
	return o.Reference == s.Reference || slices.Equal(o.Folders, s.Folders)
}

func folderText(folder string) string { return folder + "/" }

// holdsFile reports a file or folder of a named service.
func holdsFile(s outbound.NamedService, file string) bool {
	in := func(folders []string) bool {
		return slices.ContainsFunc(folders, func(f string) bool { return within(file, f) })
	}
	return in(s.Folders) && !in(s.Exclude)
}

// Requester is who sends a request to an address: the code of File, or for
// a gateway From, the Compose file of the gateway or kubernetes:<namespace>
// of an Ingress.
type Requester struct {
	File, From string
	// Env is the variable whose code default names the address, "" for an
	// address that does not come from a default.
	Env string
}

// Why calls to an address on localhost are left out.
const (
	// LeftOutContainer: the calling code runs in a container, where
	// localhost is the container itself.
	LeftOutContainer = "container"
	// LeftOutOwnPort: the calling code's own service listens on the port.
	LeftOutOwnPort = "own_port"
	// LeftOutTest: a test starts its own server.
	LeftOutTest = "test"
	// leftOutElsewhere: the files say that the host is another service, or
	// lacks the port, where the caller runs.
	leftOutElsewhere = "elsewhere"
)

// leftOut says why a call to an address of s does not go to s, by who
// sends it; "" when nothing says so.
func (m *Model) leftOut(s *outbound.NamedService, address string, by Requester) string {
	host, port := config.SplitServiceAddress(address)
	if by.Env != "" && by.From == "" && len(m.callerGroups(by.File)) == 0 && m.declaredUnread(by.File, by.Env) {
		// The user named the deployment of the caller's folder, and its
		// environment is not fully read: the default may not be used.
		return leftOutElsewhere
	}
	switch {
	case outbound.LoopbackHost(host):
		return m.localhostLeftOut(s, port, by)
	case config.OwnMachine(host):
		return ""
	}
	ns, inCluster := strings.CutPrefix(by.From, config.ServiceKubernetes)
	// Compose: the host in the networks of the caller's projects. For a
	// caller no project is known to run, a project whose service of this
	// name has other code may be the one.
	var here []*composeView
	switch {
	case inCluster:
	case by.From != "":
		here = append(here, m.named(by.From, host))
	default:
		for _, holders := range m.callerGroups(by.File) {
			here = append(here, m.named(holders[0].group, host))
		}
	}
	here = slices.DeleteFunc(here, func(c *composeView) bool { return c == nil })
	for _, c := range here {
		if c.otherCode(*s) || c.lacksPort(port) {
			return leftOutElsewhere
		}
	}
	if len(here) == 0 && !inCluster {
		for _, c := range m.compose {
			if strings.EqualFold(c.service, host) && c.otherCode(*s) {
				return leftOutElsewhere
			}
		}
	}
	// Kubernetes: a bare name is a Service of the caller's own namespace.
	if strings.Contains(host, ".") {
		return ""
	}
	if ref, ok := strings.CutPrefix(s.Reference, config.ServiceKubernetes); ok && !inCluster {
		if callers, _ := m.kubernetesCallers(by.File); len(callers) == 0 && m.otherImage(ref) {
			return leftOutElsewhere
		}
	}
	namespaces := []string{ns}
	if !inCluster {
		callers, _ := m.kubernetesCallers(by.File)
		namespaces = nil
		for _, k := range callers {
			namespaces = append(namespaces, k.w.namespace)
		}
	}
	for _, ns := range namespaces {
		if ref, ok := strings.CutPrefix(s.Reference, config.ServiceKubernetes); ok && !strings.HasPrefix(ref, namespaceName(ns)+"/") {
			return leftOutElsewhere
		}
		for _, k := range m.kubernetesNamed(host) {
			if namespaceName(k.namespace) == namespaceName(ns) && k.lacksPort(port) {
				return leftOutElsewhere
			}
		}
	}
	return ""
}

// otherImage reports that a Service of the same name in another namespace
// runs another image than <ns>/<name>, or one that is not known: a caller
// whose namespace is not known may reach either.
func (m *Model) otherImage(ref string) bool {
	_, name, _ := strings.Cut(ref, "/")
	images := func(s *k8sServiceView) string {
		var out []string
		for _, w := range m.workloads {
			if s.selectorGiven && w.namespace == s.namespace && selects(s.selector, w.labels) {
				for _, c := range w.containers {
					out = appendUnique(out, c.image)
				}
			}
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	mine, others := "", []string{}
	for _, s := range m.services {
		if s.name != name {
			continue
		}
		if namespaceName(s.namespace)+"/"+name == ref {
			mine = images(s)
		} else {
			others = append(others, images(s))
		}
	}
	return slices.ContainsFunc(others, func(o string) bool { return o == "" || o != mine })
}

// localhostLeftOut is leftOut for a port of localhost: it reaches the
// service only from code that runs on the same machine outside a container.
func (m *Model) localhostLeftOut(s *outbound.NamedService, port string, by Requester) string {
	if by.From != "" || m.containerFolder(by.File) {
		return LeftOutContainer
	}
	for _, o := range m.declared {
		if !strings.Contains(o.Reference, ":") || !holdsFile(o, by.File) {
			continue
		}
		onHost := false
		for _, c := range m.compose {
			if o.Reference == config.ServiceCompose+c.service {
				if onHost = c.networkMode == "host"; !onHost {
					break
				}
			}
		}
		if !onHost {
			return LeftOutContainer
		}
	}
	if m.runsInContainer(by.File, s.Folders) {
		return LeftOutContainer
	}
	if testscope.Classify(by.File, m.tests) == testscope.Test {
		return LeftOutTest
	}
	if holdsFile(*s, by.File) {
		return ""
	}
	for _, l := range m.listeners {
		if l.port == port && l.folder != "" && within(by.File, l.folder) && !slices.ContainsFunc(m.nestedFolders(l.folder), func(f string) bool { return within(by.File, f) }) {
			return LeftOutOwnPort
		}
	}
	return ""
}

// runsInContainer reports code that a workload of the manifests runs, or a
// Compose container that mounts it without being one machine with the
// service in folders: localhost is that container there.
func (m *Model) runsInContainer(file string, folders []string) bool {
	if callers, _ := m.kubernetesCallers(file); len(callers) > 0 {
		return true
	}
	return slices.ContainsFunc(m.compose, func(c *composeView) bool {
		return c.networkMode != "host" && slices.ContainsFunc(c.mounts, func(mt string) bool { return within(file, mt) && !m.oneMachine(c, mt, folders) })
	})
}

// oneMachine reports a development container: a service that mounts the
// caller's program and the service in one folder, alone in its project, and does not
// work inside one application of it. localhost is the same for both there.
func (m *Model) oneMachine(c *composeView, mount string, folders []string) bool {
	both := func(dir string) bool {
		return !slices.ContainsFunc(folders, func(f string) bool { return !within(f, dir) })
	}
	if !both(mount) {
		return false
	}
	for _, o := range m.groups[c.group] {
		if o != c && slices.ContainsFunc(o.mounts, both) {
			return false
		}
	}
	if c.worksIn == "" {
		return true
	}
	app := m.appFolder(c.worksIn)
	return app == "" || app == mount || within(mount, app)
}

func namespaceName(ns string) string {
	if ns == "" {
		return "default"
	}
	return ns
}

// kubernetesNamed are the Kubernetes Services a host names: `S` in any
// namespace, or `S.ns`, `S.ns.svc` and `S.ns.svc.<cluster domain>`.
func (m *Model) kubernetesNamed(host string) []*k8sServiceView {
	parts := strings.Split(host, ".")
	if len(parts) > 2 && parts[2] != "svc" {
		return nil
	}
	var out []*k8sServiceView
	for _, s := range m.services {
		if strings.EqualFold(s.name, parts[0]) && (len(parts) == 1 || s.namespace == parts[1] || s.namespace == "" && parts[1] == "default") {
			out = append(out, s)
		}
	}
	return out
}

// kubernetesFolders are the folders whose code answers for a Service (row
// SI-16's join), of every workload its selector matches; none when no image
// is built here.
func (m *Model) kubernetesFolders(s *k8sServiceView) []string {
	var out []string
	for _, w := range m.workloads {
		if !s.selectorGiven || w.namespace != s.namespace || !selects(s.selector, w.labels) {
			continue
		}
		for _, c := range w.containers {
			if cs, _, ok := m.imageFolder(c); ok {
				out = appendUnique(out, cs.folder)
			}
		}
	}
	return out
}

// kubernetesReference is the services.folders reference of a Service.
func kubernetesReference(s *k8sServiceView) string {
	return config.ServiceKubernetes + namespaceName(s.namespace) + "/" + s.name
}

// routesHost reports that the repository's own entry points answer for a
// host: an Ingress rule or a gateway's configuration names it.
func (m *Model) routesHost(host string) bool {
	for _, in := range m.ingresses {
		for _, r := range in.rules {
			if r.host != "" && gateway.IngressHostMatch(r.host, host) {
				return true
			}
		}
	}
	name := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_.-])` + regexp.QuoteMeta(host) + `($|[^A-Za-z0-9_.-])`)
	for _, g := range m.gateways {
		if data, err := json.Marshal(g.table); err == nil && name.Match(data) {
			return true
		}
	}
	return false
}

// hostSetting is the first deployment value that names a host, nil for
// none. It is how a repository configures an outside system too.
func (m *Model) hostSetting(host string) *envView {
	var out *envView
	look := func(envs ...map[string]*envView) {
		for _, env := range envs {
			for _, e := range env {
				if e.value != nil && strings.EqualFold(e.value.host, host) &&
					(out == nil || e.file < out.file || e.file == out.file && (e.line < out.line || e.line == out.line && e.name < out.name)) {
					out = e
				}
			}
		}
	}
	for _, c := range m.compose {
		look(c.env, c.examples)
	}
	for _, w := range m.workloads {
		for _, c := range w.containers {
			look(c.env)
		}
	}
	return out
}

// AddressNote is what a user should know before listing an address that can
// stand for a service, "" for nothing: a public host that only a variable's
// value names may be an outside system's.
func (m *Model) AddressNote(address, service string) string {
	host, _ := config.SplitServiceAddress(address)
	if !outbound.PublicHost(host) || len(m.kubernetesNamed(host)) > 0 || m.routesHost(host) {
		return ""
	}
	e := m.hostSetting(host)
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s appears only as the value of %s (%s:%d). Keep this address only if %s answers there, not an outside system.", host, e.name, e.file, e.line, service)
}

// addressReasons are the refusals an address of a service may answer: the
// host is read, and nothing says which code it reaches (a Service of several
// workloads, or of several namespaces, included).
var addressReasons = map[string]bool{
	outbound.ReasonIdentityAmbiguous:     true,
	outbound.ReasonHostNotAService:       true,
	outbound.ReasonServiceFolderUnknown:  true,
	outbound.ReasonPortMismatch:          true,
	outbound.ReasonCallerNotInOneService: true,
	outbound.ReasonLocalPortNotUnique:    true,
	outbound.ReasonEnvValueNotFound:      true,
	outbound.ReasonLocalhostInContainer:  true,
}

// addressBase is a base whose host is read: what an address is compared with.
type addressBase struct {
	host, port, scheme, path string
	// by is who sends the request.
	by Requester
	// answered marks a base another declaration answers (Query.Answered).
	answered bool
	// sets are the assumptions the reading of the host rests on, with
	// their values; the service's name is filled in.
	sets   map[string]map[string]string
	source *Source
}

// orAddress is row SI-D5: p as it is when a row placed the call, else the
// service the base's host and port are an address of, else p naming the
// address it did not place.
func (m *Model) orAddress(p Placement, b addressBase) Placement {
	open := p.Status == StatusUnplaced && p.Row == outbound.RowNotPlaced && addressReasons[p.Reason]
	if !open && p.Status != StatusExternal || outbound.PlaceholderHost(b.host) && !outbound.LoopbackHost(b.host) {
		return p
	}
	address := config.URLAddress(b.host, b.port, b.scheme)
	if open {
		p.Address, p.BasePath, p.AddressFrom = address, b.path, b.by.From
	}
	s := m.addresses[address]
	if s == nil || b.answered || m.leftOut(s, address, b.by) != "" {
		return p
	}
	sets := map[string]map[string]string{outbound.AssumeDeclaredAddress: {"address": address, "s": s.Name}}
	for id, values := range b.sets {
		sets[id] = withService(values, s.Name, s.Folders[0])
	}
	out := withAssumptions(Placement{Status: StatusPlaced, Row: outbound.RowDeclaredAddress, Service: s.Name, Endpoint: s.Folders[0], More: s.Folders[1:],
		Exclude: s.Exclude, Host: b.host, Port: b.port, Scheme: b.scheme, BasePath: b.path, Address: address, AddressFrom: b.by.From, Source: b.source}, sets)
	if out.Status != StatusPlaced {
		return p
	}
	return out
}

// envSets are the assumptions behind a value read in a service's
// environment (rows SI-2, SI-3, SI-8 to SI-10, SI-12, SI-13), without the
// Compose project's own (SI-V1): the address says what the host reaches.
func envSets(l placeLink, host string) map[string]map[string]string {
	sets := map[string]map[string]string{}
	caller := l.file
	if l.caller != nil {
		caller = l.caller.service
	}
	e := l.entry
	switch l.row {
	case outbound.RowComposeEnv, outbound.RowComposeDotenv:
		sets["SI-V4"] = map[string]string{"X": l.x, "f": e.file, "caller": caller, "value": host}
	case outbound.RowEnvFile:
		sets["SI-V11"] = map[string]string{"X": l.x, "file": e.file, "service": caller}
	case outbound.RowEnvLocal:
		file := e.file
		if len(e.local) > 0 {
			file = e.local[0]
		}
		sets["SI-V10"] = map[string]string{"X": l.x, "file": file, "service": caller}
	case outbound.RowDockerfileEnv:
		sets["SI-V14"] = map[string]string{"X": l.x, "path": e.file, "caller": caller, "value": host}
	case outbound.RowEnvExample:
		sets["SI-V13"] = map[string]string{"X": l.x, "service": caller, "template": l.template, "host": host}
	case outbound.RowKubernetes:
		sets["SI-V5"] = map[string]string{"X": l.x, "s": l.service, "manifest": e.file}
		if !strings.Contains(host, ".") {
			sets["SI-V15"] = map[string]string{"s": l.service, "namespace": l.namespace}
		}
	case outbound.RowEnvDefault:
		sets["SI-V3"] = map[string]string{"X": l.x, "caller service": caller, "d": host}
	}
	if e != nil && e.dotenv != "" {
		sets["SI-V8"] = map[string]string{"X": strings.Join(e.dotenvVars, ", "), ".env file": e.dotenv}
	}
	return sets
}

// envBase is the base of a value read in a service's environment.
func envBase(l placeLink, q Query, host, port, scheme, path string) addressBase {
	b := addressBase{by: Requester{File: q.File}, host: host, port: port, scheme: scheme, path: path, answered: q.Answered, sets: envSets(l, host)}
	if l.row == outbound.RowEnvDefault {
		b.by.Env = q.Env
	}
	if e := l.entry; e != nil {
		b.source = &Source{File: e.file, Line: e.line, Local: len(e.local) > 0}
	}
	return b
}

// namedService is the declared service of a reference whose folder no
// deployment file gives: compose:<service>, kubernetes:<namespace>/<name>,
// or named:<name> for a free name. ok is false when none, or several, have
// it.
func (m *Model) namedService(value string) (*outbound.NamedService, bool) {
	ref := strings.TrimPrefix(value, config.ServiceNamed)
	var found *outbound.NamedService
	for i := range m.declared {
		if m.declared[i].Reference == ref {
			if found != nil {
				return nil, false
			}
			found = &m.declared[i]
		}
	}
	return found, found != nil
}

// inNamedFolder places a declared service (row SI-D3) on the folder
// services.folders gives it; otherwise p.
func (m *Model) inNamedFolder(p Placement, value string, declared AssumptionRef) Placement {
	s, ok := m.namedService(value)
	if !ok {
		return p
	}
	text, ok := outbound.AssumptionText(outbound.AssumeDeclaredFolder, map[string]string{"folder": strings.Join(s.Folders, "/, "), "s": s.Name})
	confidence, band, known := evidenceBand(outbound.RowDeclaredService, outbound.AssumeDeclaredFolder)
	if !ok || !known {
		return p
	}
	tag(outbound.RowDeclaredService)
	return Placement{Status: StatusPlaced, Row: outbound.RowDeclaredService, Service: s.Name, Endpoint: s.Folders[0], More: s.Folders[1:], Exclude: s.Exclude,
		Host: s.Name, Confidence: min(confidence, outbound.DeclaredConfidence), Band: band,
		Assumptions: []AssumptionRef{declared, {ID: outbound.AssumeDeclaredFolder, Text: text}}}
}

// ServiceAddresses are the addresses the deployment files state for a
// service, for a services.folders reference: the name and each port its
// file declares, for a Kubernetes Service also its longer names. complete
// is false when the file states no port.
func (m *Model) ServiceAddresses(reference string) (hosts []string, ports []string) {
	add := func(list []string, v string) []string {
		if v != "" && !slices.Contains(list, v) {
			return append(list, v)
		}
		return list
	}
	if name, ok := strings.CutPrefix(reference, config.ServiceCompose); ok {
		for _, c := range m.compose {
			if c.service != name {
				continue
			}
			hosts = add(hosts, strings.ToLower(name))
			for _, p := range c.ports {
				if !strings.Contains(p, "-") {
					ports = add(ports, p)
				}
			}
		}
	}
	if strings.HasPrefix(reference, config.ServiceKubernetes) {
		for _, s := range m.services {
			if kubernetesReference(s) != reference {
				continue
			}
			hosts = add(hosts, s.name)
			if s.namespace != "" {
				hosts = add(add(add(hosts, s.name+"."+s.namespace), s.name+"."+s.namespace+".svc"), s.name+"."+s.namespace+".svc.cluster.local")
			}
			for _, p := range s.ports {
				ports = add(ports, p)
			}
		}
	}
	return hosts, ports
}

// ExternalAddress is the host:port of a stored alternative that calls a
// public host (rows SI-E1, SI-E2): the address its links would be made by
// when the host is a service of this repository. "" when the port is not
// read.
func (m *Model) ExternalAddress(file string, attrs, entry map[string]any) string {
	if origin := attrString(entry, "origin"); origin != "" {
		scheme, hostport, ok := strings.Cut(origin, "://")
		if !ok {
			return ""
		}
		host, port := splitHostPortLower(hostport)
		return config.URLAddress(host, port, scheme)
	}
	q := Query{File: file, Env: attrString(attrs, "base_env")}
	if q.Env == "" {
		q.Env, q.HostOnly, q.Port = attrString(attrs, "authority_host_env"), true, attrString(attrs, "authority_port")
	}
	q.Default = attrString(attrs, "base_env_default")
	q.HasDefault = q.Default != ""
	if q.Env == "" {
		return ""
	}
	p := m.Resolve(q)
	if p.Status != StatusExternal {
		return ""
	}
	return config.URLAddress(p.Host, p.Port, p.Scheme)
}

// folderNames are the names of the repository's folders that hold an
// application (a Dockerfile or a package manifest). Such a name is in the
// repository already, so a deployment value that is one is no secret.
func folderNames(sources map[string][]byte) []string {
	var out []string
	for p := range sources {
		dir, file := pathSplit(p)
		if dir == "" || !deploy.DockerfileName(p) && !manifestNames[file] {
			continue
		}
		_, name := pathSplit(dir)
		out = append(out, strings.ToLower(name))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var manifestNames = map[string]bool{"Cargo.toml": true, "deno.json": true, "deno.jsonc": true, "go.mod": true, "package.json": true, "pyproject.toml": true, "setup.cfg": true, "setup.py": true}

func pathSplit(p string) (dir, file string) {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

// Text is the problem as one short sentence.
func (p *AddressProblem) Text() string {
	at := ""
	if p.File != "" {
		at = " (" + p.File + ")"
		if p.Line > 0 {
			at = fmt.Sprintf(" (%s:%d)", p.File, p.Line)
		}
	}
	host, port := config.SplitServiceAddress(p.Address)
	place := fmt.Sprintf("%s:%d", p.File, p.Line)
	ports := "port " + strings.Join(p.Ports, "")
	if n := len(p.Ports); n > 1 {
		ports = "ports " + strings.Join(p.Ports[:n-1], ", ") + " and " + p.Ports[n-1]
	}
	switch p.Kind {
	case AddressPort:
		return fmt.Sprintf("The service %s listens on %s (%s), not %s.", p.Owner, ports, place, port)
	case AddressPublished:
		return fmt.Sprintf("%s publishes %s on %s, not %s.", place, p.Owner, ports, port)
	case AddressPlaceholder:
		return p.Address + " is an example address that no service has."
	case AddressGateway:
		return fmt.Sprintf("%s is the gateway %s%s, which sends calls on to other services.", p.Address, p.Owner, at)
	case AddressOutside:
		return fmt.Sprintf("%s belongs to an outside system: no deployment file of this repository names %s.", p.Address, host)
	}
	return fmt.Sprintf("%s already belongs to %s%s.", p.Address, p.Owner, at)
}

// AddressNotUsedCode is the diagnostic of an address in services.folders
// that places no call because it can't stand for its service.
const AddressNotUsedCode = "declared_address_not_used"

// AddressDiagnostics reports the listed addresses that link no call, on
// their entries' lines of graphvein.yaml, with the reason: row SI-D5 refuses
// them, no call goes to them, or none of the calls reaches the service or a
// route of it. indexed reports a folder that holds an indexed file; calls
// are the linked nodes.
func (m *Model) AddressDiagnostics(entries []config.ServiceFolder, indexed func(folder string) bool, calls []contract.Node) []contract.Diagnostic {
	type use struct {
		calls, placed, linked int
		left                  map[string]bool
	}
	uses := map[string]*use{}
	for _, e := range entries {
		for _, a := range e.Addresses {
			uses[a] = &use{left: map[string]bool{}}
		}
	}
	if len(uses) == 0 {
		return nil
	}
	for _, n := range calls {
		if n.Kind != "client_call" {
			continue
		}
		seen := map[string]bool{}
		for _, e := range append(attrMaps(n.Attributes, "paths"), n.Attributes) {
			si := attrMap(e, "service_identity")
			u := uses[attrString(si, "address")]
			if u == nil || seen[attrString(si, "address")] {
				continue
			}
			seen[attrString(si, "address")] = true
			u.calls++
			switch {
			case slices.Contains(attrStrings(si, "assumes"), outbound.AssumeDeclaredAddress):
				u.placed++
				if attrString(e, "status") == "linked" || attrString(n.Attributes, "status") == "linked" {
					u.linked++
				}
			default:
				by := Requester{File: n.File, From: attrString(si, "address_from")}
				for _, at := range []map[string]any{n.Attributes, e} {
					for _, key := range []string{"base_env", "authority_host_env"} {
						if v := attrString(at, key); v != "" {
							by.Env = v
						}
					}
				}
				if s := m.addresses[attrString(si, "address")]; s != nil {
					u.left[m.leftOut(s, attrString(si, "address"), by)] = true
				}
			}
		}
	}
	var out []contract.Diagnostic
	for _, e := range entries {
		var s *outbound.NamedService
		for i := range m.declared {
			if slices.Contains(m.declared[i].Folders, e.Folder) {
				s = &m.declared[i]
			}
		}
		for _, a := range e.Addresses {
			reason, u := "", uses[a]
			host, port := config.SplitServiceAddress(a)
			if !indexed(e.Folder) {
				reason = fmt.Sprintf("no indexed file is in %s.", e.Folder)
			} else if s == nil {
				reason = fmt.Sprintf("the service of %s is not known: Compose gives this folder another name than %s.", e.Folder, e.Name())
			} else if p := m.AddressProblem(a, *s); p != nil {
				reason = p.Text()
			} else if u.linked > 0 {
				continue
			} else if u.calls == 0 {
				reason = "no call goes to it."
			} else if u.placed > 0 {
				reason = fmt.Sprintf("no route of %s matches the calls to it.", e.Name())
			} else if u.left[LeftOutContainer] {
				reason = "the calls to it run in a container, where localhost is the container itself."
			} else if u.left[LeftOutOwnPort] {
				reason = fmt.Sprintf("the calls to it come from a service that listens on port %s itself.", port)
			} else if u.left[LeftOutTest] {
				reason = "only tests call it, and a test starts its own server."
			} else if u.left[leftOutElsewhere] {
				reason = fmt.Sprintf("where the calls to it run, %s is another service or has other ports.", host)
			} else {
				reason = "you already said in Help Graphvein read more where the calls to it go, and that answer is used."
			}
			out = append(out, contract.Diagnostic{Type: "diagnostic", File: config.File, Severity: "warning", Code: AddressNotUsedCode,
				Message: fmt.Sprintf("line %d: the address %s of %s links no call: %s", e.Line, a, e.Name(), reason)})
		}
	}
	return out
}

// LeftOut reports a request to an address of s that does not go to s, by who
// sends it.
func (m *Model) LeftOut(s outbound.NamedService, address string, by Requester) bool {
	return m.leftOut(&s, address, by) != ""
}

// AddressService is the service a request to an address goes to, nil for
// none; left says why the service listed for the address does not get it
// (LeftOutContainer, LeftOutOwnPort, LeftOutTest), "" otherwise.
func (m *Model) AddressService(address string, by Requester) (s *outbound.NamedService, left string) {
	s = m.addresses[address]
	if s == nil {
		return nil, ""
	}
	switch left = m.leftOut(s, address, by); left {
	case "":
		return s, ""
	case leftOutElsewhere:
		return nil, ""
	}
	return nil, left
}
