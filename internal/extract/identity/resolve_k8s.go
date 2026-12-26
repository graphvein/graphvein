package identity

import (
	"maps"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// k8sCaller is one workload variant that runs the caller's file: a
// container whose image the repository builds from a folder holding it.
type k8sCaller struct {
	w      *workloadView
	c      containerView
	folder *composeView
	// source is the join's source (SI-V17's <source>).
	source string
}

// kubernetesCallers finds the workloads whose container image is built
// from a folder holding the file (row KS-6: the image's build folder is
// the folder of the one Compose service that builds and names that
// image). ok is false when no workload runs the file; several distinct
// workloads (by kind, namespace and name) give ambiguous.
func (m *Model) kubernetesCallers(file string) (callers []k8sCaller, ambiguous bool) {
	distinct := map[string]bool{}
	for _, w := range m.workloads {
		for _, c := range w.containers {
			if c.imageName == "" {
				continue
			}
			cs, source, ok := m.imageFolder(c)
			if !ok || !within(file, cs.folder) {
				continue
			}
			tag("KS-6")
			callers = append(callers, k8sCaller{w: w, c: c, folder: cs, source: source})
			distinct[w.kind+"/"+w.namespace+"/"+w.name+"/"+c.name] = true
		}
	}
	return callers, len(distinct) > 1
}

// kubernetesEnv resolves a variable in the workloads that run the caller
// (row SI-5): every variant of the workload (KS-15) must give the same
// answer. ok is false when no workload runs the caller or none of them
// sets the variable and nothing else decides.
func (m *Model) kubernetesEnv(q Query) (Placement, bool) {
	callers, ambiguous := m.kubernetesCallers(q.File)
	if len(callers) == 0 {
		return Placement{}, false
	}
	if ambiguous {
		return notPlaced(outbound.ReasonCallerNotInOneService), true
	}
	var results []Placement
	for _, k := range callers {
		p, decided := m.containerEnv(k, q)
		if !decided {
			continue
		}
		results = append(results, p)
	}
	if len(results) == 0 {
		return Placement{}, false
	}
	// Every variant that sets the variable must agree (KS-15); a variant
	// that does not set it adds nothing.
	if len(results) > 1 {
		tag("KS-15")
	}
	return decide(results), true
}

func (m *Model) containerEnv(k k8sCaller, q Query) (Placement, bool) {
	e := k.c.env[q.Env]
	if e == nil {
		if strings.HasSuffix(q.Env, "_SERVICE_HOST") && q.HostOnly {
			return m.serviceHostVar(k, q), true
		}
		if len(k.c.blocked) > 0 {
			return notPlaced(outbound.ReasonEnvValueNotFound), true
		}
		return Placement{}, false
	}
	if !e.set {
		if e.layer == "secret" {
			return notPlaced(outbound.ReasonValueWithheld), true
		}
		return notPlaced(outbound.ReasonEnvValueNotFound), true
	}
	host, port, scheme, basePath, reason := readBase(e.value, q)
	if reason != "" {
		return notPlaced(reason), true
	}
	if outbound.LoopbackHost(host) {
		return notPlaced(outbound.ReasonLoopbackHost), true
	}
	p, found := m.toKubernetesService(k.w.namespace, host, port, scheme, q.Env, e, k.folder)
	if found {
		p.BasePath = basePath
		if b, ok := m.kubernetesBase(k, q, e, host, port, scheme, basePath); ok {
			p = m.orAddress(p, b)
		}
		return p, true
	}
	if m.unwrittenNamespace(host) {
		return notPlaced(outbound.ReasonIdentityAmbiguous), true
	}
	if outbound.PublicHost(host) {
		tag("SI-E2")
		out := Placement{Status: StatusExternal, Row: outbound.RowExternalResolved, ExternalHost: host, Host: host, Port: port, Scheme: scheme,
			BasePath: basePath, Source: &Source{File: e.file, Line: e.line}}
		return withAssumptions(out, map[string]map[string]string{"SI-V12": {"X": q.Env, "source": e.file, "host": host}}), true
	}
	return notService(host), true
}

// unwrittenNamespace reports a host S.ns that may be a Kubernetes Service S
// whose manifest writes no namespace: it runs where the manifest is applied,
// so the host is no external system and its namespace is not known.
func (m *Model) unwrittenNamespace(host string) bool {
	parts := strings.Split(host, ".")
	if len(parts) < 2 || len(parts) > 2 && parts[2] != "svc" {
		return false
	}
	for _, s := range m.services {
		if s.name == parts[0] && s.namespace == "" {
			return true
		}
	}
	return false
}

// clusterHost places a host S.ns (S.ns.svc and its longer forms) that a
// Compose value or a code default names, when the manifests hold Service S in
// namespace ns. found is false when they do not.
func (m *Model) clusterHost(l placeLink, q Query, host, port, scheme, path string) (Placement, bool) {
	if !strings.Contains(host, ".") {
		return Placement{}, false
	}
	p, found := m.kubernetesTarget("", host, port, scheme, "", nil, nil, true)
	switch {
	case found:
	case m.unwrittenNamespace(host):
		return notPlaced(outbound.ReasonIdentityAmbiguous), true
	default:
		return Placement{}, false
	}
	p.BasePath = path
	sets := envSets(l, host)
	for _, id := range slices.Sorted(maps.Keys(sets)) {
		p = withSet(p, id, withService(sets[id], p.Service, p.Endpoint))
	}
	return p, true
}

// withSet adds one assumption to a placed answer, at the lower confidence.
func withSet(p Placement, id string, values map[string]string) Placement {
	for _, a := range p.Assumptions {
		if a.ID == id {
			return p
		}
	}
	text, ok := outbound.AssumptionText(id, values)
	c, band, known := evidenceBand(p.Row, id)
	switch {
	case p.Status != StatusPlaced:
		return p
	case !ok || !known:
		return notPlaced(outbound.ReasonBaseNotRead)
	}
	p.Confidence = min(p.Confidence, c)
	if entry.EvidenceRank(band) > entry.EvidenceRank(p.Band) {
		p.Band = band
	}
	p.Assumptions = append(p.Assumptions, AssumptionRef{ID: id, Text: text})
	return p
}

// serviceHostVar is row KS-14: `<SVC>_SERVICE_HOST` names the Service
// whose upper-cased name, dashes as underscores, is SVC, in the caller's
// namespace, when the Service existed before the caller's Pod started.
func (m *Model) serviceHostVar(k k8sCaller, q Query) Placement {
	prefix := strings.TrimSuffix(q.Env, "_SERVICE_HOST")
	var match *k8sServiceView
	for _, s := range m.services {
		if s.namespace != k.w.namespace {
			continue
		}
		if strings.ToUpper(strings.ReplaceAll(s.name, "-", "_")) == prefix {
			if match != nil && match.name != s.name {
				return notPlaced(outbound.ReasonIdentityAmbiguous)
			}
			match = s
		}
	}
	if match == nil {
		return notPlaced(outbound.ReasonEnvValueNotFound)
	}
	tag("KS-14")
	p, _ := m.toKubernetesService(k.w.namespace, match.name, q.Port, q.Scheme, q.Env, nil, k.folder)
	if b, ok := m.kubernetesBase(k, q, nil, match.name, q.Port, q.Scheme, ""); ok {
		p = m.orAddress(p, b)
	}
	return p
}

// toKubernetesService places a host on a Kubernetes Service of the
// caller's namespace: a bare name (KS-1, under SI-V15), or `S.ns`,
// `S.ns.svc`, `S.ns.svc.<cluster domain>` (KS-2); the URL's port must be
// one of the Service's ports (KS-4); the Service's selector must match
// exactly one workload (KS-5) whose image the repository builds from one
// folder (KS-6). found is false when the host names no Service.
func (m *Model) toKubernetesService(ns, host, port, scheme, x string, e *envView, callerFolder *composeView) (Placement, bool) {
	return m.kubernetesTarget(ns, host, port, scheme, x, e, callerFolder, false)
}

// kubernetesBase is the base a workload's variable names, for an address
// of the Service (row SI-D5): what the reading rests on is the manifest
// (SI-V5) and, for a bare name, the caller's namespace (SI-V15); without an
// entry the variable is the one Kubernetes sets (SI-V16).
func (m *Model) kubernetesBase(k k8sCaller, q Query, e *envView, host, port, scheme, path string) (addressBase, bool) {
	list := m.kubernetesNamed(host)
	if len(list) == 0 {
		return addressBase{}, false
	}
	svc := list[0]
	b := addressBase{by: Requester{File: q.File}, host: host, port: port, scheme: scheme, path: path, answered: q.Answered}
	manifest := svc.file
	b.sets = map[string]map[string]string{}
	if e != nil {
		manifest, b.source = e.file, &Source{File: e.file, Line: e.line}
	} else {
		b.sets["SI-V16"] = map[string]string{"s": svc.name, "X": q.Env}
	}
	b.sets["SI-V5"] = map[string]string{"X": q.Env, "s": svc.name, "manifest": manifest}
	if e != nil && !strings.Contains(host, ".") {
		b.sets["SI-V15"] = map[string]string{"s": svc.name, "namespace": namespaceText(k.w.namespace)}
	}
	return b, true
}

// kubernetesHost places a literal host naming a Kubernetes Service (row
// SI-16, under SI-V15 for a bare name): in the caller's namespace when
// workloads run the caller's file (found as for SI-5); otherwise a
// qualified name `S.ns`, `S.ns.svc[.<domain>]`, or a bare name of the one
// namespace that has a Service of that name. found is false when the host
// names no Service.
func (m *Model) kubernetesHost(q Query) (Placement, bool) {
	callers, ambiguous := m.kubernetesCallers(q.File)
	if len(callers) == 0 {
		if ambiguous {
			return Placement{}, false
		}
		ns := ""
		if !strings.Contains(q.Host, ".") {
			namespaces := map[string]bool{}
			for _, s := range m.services {
				if s.name == q.Host {
					namespaces[s.namespace] = true
				}
			}
			if len(namespaces) != 1 {
				if len(namespaces) > 1 {
					return notPlaced(outbound.ReasonIdentityAmbiguous), true
				}
				return Placement{}, false
			}
			for n := range namespaces {
				ns = n
			}
		}
		return m.kubernetesTarget(ns, q.Host, q.Port, q.Scheme, "", nil, nil, true)
	}
	var results []Placement
	for _, k := range callers {
		if p, found := m.kubernetesTarget(k.w.namespace, q.Host, q.Port, q.Scheme, "", nil, k.folder, true); found {
			results = append(results, p)
		}
	}
	if len(results) == 0 {
		return Placement{}, false
	}
	if ambiguous {
		return notPlaced(outbound.ReasonCallerNotInOneService), true
	}
	return decide(results), true
}

// kubernetesTarget is toKubernetesService; literal marks a host written
// in the code (SI-16) rather than an environment value (SI-5).
func (m *Model) kubernetesTarget(ns, host, port, scheme, x string, e *envView, callerFolder *composeView, literal bool) (Placement, bool) {
	name, target, bare := host, ns, true
	if parts := strings.Split(host, "."); len(parts) >= 2 {
		if len(parts) == 2 || parts[2] == "svc" {
			name, target, bare = parts[0], parts[1], false
		} else {
			return Placement{}, false
		}
	}
	var defs []*k8sServiceView
	for _, s := range m.services {
		if s.name == name && s.namespace == target {
			defs = append(defs, s)
		}
	}
	if len(defs) == 0 {
		return Placement{}, false
	}
	if bare {
		tag("KS-1")
		tag("KS-3")
	} else {
		tag("KS-2")
	}
	svc := defs[0]
	for _, d := range defs[1:] {
		if !sameSelector(d.selector, svc.selector) {
			return notPlaced(outbound.ReasonIdentityAmbiguous), true
		}
	}
	if !svc.selectorGiven || len(svc.selector) == 0 {
		return notPlaced(outbound.ReasonServiceFolderUnknown), true
	}
	p := port
	if p == "" {
		p = defaultPort(scheme)
	}
	ok := false
	for _, sp := range svc.ports {
		if sp == p {
			ok = true
		}
	}
	if !ok {
		tag("KS-4")
		return notPlaced(outbound.ReasonPortMismatch), true
	}
	workloads := map[string]*workloadView{}
	for _, w := range m.workloads {
		if w.namespace != target || !selects(svc.selector, w.labels) {
			continue
		}
		workloads[w.kind+"/"+w.name] = w
	}
	if len(workloads) != 1 {
		tag("KS-5")
		if len(workloads) == 0 {
			return notPlaced(outbound.ReasonServiceFolderUnknown), true
		}
		return notPlaced(outbound.ReasonIdentityAmbiguous), true
	}
	tag("KS-5")
	var w *workloadView
	for _, v := range workloads {
		w = v
	}
	var folder *composeView
	image, source := "", ""
	for _, c := range w.containers {
		cs, from, ok := m.imageFolder(c)
		if !ok {
			continue
		}
		if folder != nil && folder.folder != cs.folder {
			return notPlaced(outbound.ReasonIdentityAmbiguous), true
		}
		folder, source = cs, from
		image = c.imageName
		if c.imageTag != "" {
			image += ":" + c.imageTag
		}
	}
	if folder == nil {
		return notPlaced(outbound.ReasonServiceFolderUnknown), true
	}
	out := Placement{Status: StatusPlaced, Row: outbound.RowKubernetes, Deployment: DeploymentKubernetes, Service: svc.name, Endpoint: folder.folder,
		Exclude: m.excluded(folder), Host: host, Port: port, Scheme: scheme}
	manifest := svc.file
	if e != nil {
		manifest = e.file
		out.Source = &Source{File: e.file, Line: e.line}
	}
	// SI-V17: the image join of row KS-6 (developer decision 2026-12-13).
	sets := map[string]map[string]string{"SI-V17": {"image": image, "w": w.kind + "/" + w.name, "folder": folder.folder, "source": source}}
	if literal {
		// A literal host naming the Service (row SI-16).
		out.Row = outbound.RowKubernetesHost
		out.Source = &Source{File: svc.file}
	} else {
		sets["SI-V5"] = map[string]string{"X": x, "s": svc.name, "manifest": manifest, "folder": folder.folder}
	}
	if bare && (e != nil || literal) {
		sets["SI-V15"] = map[string]string{"s": svc.name, "namespace": namespaceText(target)}
	}
	if e == nil && !literal {
		sets["SI-V16"] = map[string]string{"s": svc.name, "X": x}
	}
	if folder.folderRule == "dockerfile" {
		sets["SI-V7"] = map[string]string{"s": folder.service, "path": folder.dockerfile, "context": folder.context}
	}
	// The image join and the folder rest on `.env` values when the Compose
	// image or Dockerfile path is interpolated from it (SI-V8). The
	// caller's side of the join is the same rule: its folder's image is
	// named the same way.
	var vars []string
	vars = appendUnique(vars, folder.imageDotenvVars...)
	if folder.folderRule == "dockerfile" {
		vars = appendUnique(vars, folder.buildDotenvVars...)
	}
	if callerFolder != nil {
		vars = appendUnique(vars, callerFolder.imageDotenvVars...)
	}
	if len(vars) > 0 {
		sets["SI-V8"] = map[string]string{"X": strings.Join(vars, ", "), ".env file": dotenvOf(folder)}
	}
	return withAssumptions(out, sets), true
}

func namespaceText(ns string) string {
	if ns == "" {
		return "none written"
	}
	return ns
}

func sameSelector(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// selects reports whether labels hold every selector pair (equality
// selectors, KS-5).
func selects(selector, labels map[string]string) bool {
	if len(selector) == 0 {
		return false
	}
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return true
}
