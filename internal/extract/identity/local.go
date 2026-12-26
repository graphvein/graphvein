package identity

import (
	"net/netip"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/secretclass"
)

// Local hosts (developer decision 2026-12-13, rows SI-14 and SI-15): a
// loopback host is the caller's own machine. Inside a Compose container
// (a service without `network_mode: host`) that machine is the
// container: a port the service listens on is a call to itself (SI-14),
// another port is unplaced (`localhost_in_container`). Outside a
// container, and for host.docker.internal, private IP addresses and
// .local or .lan names from anywhere, the host is a machine where the
// project's programs run: the call links to the one service listening
// on that port (SI-15, assumption SI-V18); several or none is unplaced
// (`local_port_not_unique`) with the candidate services for the Help
// kind. A local host is never public and never an external system.

// LocalHost reports a host the local rows read: loopback, a container
// engine's name for its machine (host.docker.internal), a private IP address, or a .local or .lan name.
func LocalHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if outbound.LoopbackHost(h) || secretclass.MachineHost(h) || strings.HasSuffix(h, ".local") && !strings.HasSuffix(h, ".cluster.local") || strings.HasSuffix(h, ".lan") {
		return true
	}
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.Unmap().IsPrivate()
	}
	return false
}

// localDefault carries the code default a local host came from (SI-V3), or
// the assumptions of the setting that gives the variable the same value.
type localDefault struct {
	x, file string
	sets    map[string]map[string]string
}

// name adds the assumptions behind the host to a placement's.
func (d *localDefault) name(sets map[string]map[string]string, caller, host, service string) {
	if d == nil {
		return
	}
	if d.sets == nil {
		sets["SI-V3"] = map[string]string{"X": d.x, "caller service": caller, "d": host, "s": service}
	}
	for id, values := range d.sets {
		sets[id] = withService(values, service, "")
	}
}

// withService is values with the service's name and folder added.
func withService(values map[string]string, service, folder string) map[string]string {
	out := map[string]string{"s": service, "folder": folder}
	for k, v := range values {
		out[k] = v
	}
	return out
}

// local places a call to a local host.
func (m *Model) local(file, host, port, scheme string, def *localDefault) Placement {
	p := port
	if p == "" {
		p = defaultPort(scheme)
	}
	if outbound.LoopbackHost(host) {
		var holders []*composeView
		for _, g := range m.callerGroups(file) {
			holders = append(holders, g...)
		}
		distinct := map[string]bool{}
		for _, h := range holders {
			distinct[h.folder] = true
		}
		inContainer := false
		for _, h := range holders {
			if h.networkMode != "host" {
				inContainer = true
			}
		}
		if inContainer {
			if len(distinct) != 1 {
				return notPlaced(outbound.ReasonCallerNotInOneService)
			}
			return m.selfCall(holders[0], host, port, p, scheme, def)
		}
	}
	return m.listenerCall(file, host, port, p, scheme, def)
}

// selfCall is row SI-14: localhost inside the caller's own container.
func (m *Model) selfCall(c *composeView, host, port, p, scheme string, def *localDefault) Placement {
	source := ""
	if match, _ := declaresPort(c.ports, p); match {
		source = c.group
	}
	if source == "" {
		for _, l := range m.listeners {
			if l.port == p && l.folder != "" && m.ownedBy(l.folder, c) {
				source = l.file
				break
			}
		}
	}
	if source == "" {
		return notPlaced(outbound.ReasonLocalhostInContainer)
	}
	out := Placement{Status: StatusPlaced, Row: outbound.RowLocalSelf, Deployment: DeploymentCompose, Service: c.service, ComposeFile: c.group,
		Endpoint: c.folder, Exclude: m.excluded(c), Host: host, Port: port, Scheme: scheme}
	sets := map[string]map[string]string{
		"SI-V1":  {"subject": "this call", "compose file": c.group, "h": host, "s": c.service, "folder": c.folder},
		"SI-V18": {"p": p, "host": host, "s": c.service, "source": source},
	}
	if c.folderRule == "dockerfile" {
		sets["SI-V7"] = map[string]string{"s": c.service, "path": c.dockerfile, "context": c.context}
	}
	if len(c.buildDotenvVars) > 0 && c.folderRule == "dockerfile" {
		sets["SI-V8"] = map[string]string{"X": strings.Join(c.buildDotenvVars, ", "), ".env file": dotenvOf(c)}
	}
	def.name(sets, c.service, host, c.service)
	return withAssumptions(out, sets)
}

// ownedBy reports a folder that lies in c's folder and in no other
// service folder nested inside it.
func (m *Model) ownedBy(folder string, c *composeView) bool {
	if !within(folder, c.folder) {
		return false
	}
	for _, x := range m.excluded(c) {
		if within(folder, x) {
			return false
		}
	}
	return true
}

// portIn reports a port that a published port or range holds.
func portIn(published, p string) bool {
	match, _ := declaresPort([]string{published}, p)
	return match
}

// hostListener is one program listening on a port of a machine outside
// the Compose containers.
type hostListener struct {
	folder, service, source string
	compose                 *composeView
}

// containerFolder reports a folder that lies in a Compose service's
// folder whose ports are the container's own (no `network_mode: host`).
func (m *Model) containerFolder(folder string) bool {
	for _, c := range m.compose {
		if c.folder != "" && c.networkMode != "host" && within(folder, c.folder) {
			return true
		}
	}
	return false
}

// hostListeners returns the programs listening on port p outside the
// containers: Compose published ports, the ports of services with
// `network_mode: host`, and the code and configuration listeners of
// folders no container builds.
func (m *Model) hostListeners(p string) []hostListener {
	var out []hostListener
	for _, c := range m.compose {
		if c.folder == "" {
			continue
		}
		for _, pub := range c.published {
			if h, _, _ := strings.Cut(pub, ":"); portIn(h, p) {
				tag("LP-4")
				out = append(out, hostListener{folder: c.folder, service: c.service, source: c.group, compose: c})
			}
		}
		if c.networkMode == "host" {
			if match, _ := declaresPort(c.ports, p); match {
				out = append(out, hostListener{folder: c.folder, service: c.service, source: c.group, compose: c})
			}
		}
	}
	for _, l := range m.listeners {
		if l.port != p || m.containerFolder(l.folder) && l.folder != "" {
			continue
		}
		name := l.folder
		if name == "" {
			name = "unknown folder (" + l.file + ")"
		}
		out = append(out, hostListener{folder: l.folder, service: name, source: l.file})
	}
	for _, l := range m.listeners {
		if l.port != p || l.folder == "" {
			continue
		}
		for _, c := range m.compose {
			if c.networkMode == "host" && c.folder != "" && m.ownedBy(l.folder, c) {
				out = append(out, hostListener{folder: c.folder, service: c.service, source: l.file, compose: c})
			}
		}
	}
	return out
}

// listenerCall is row SI-15.
func (m *Model) listenerCall(file, host, port, p, scheme string, def *localDefault) Placement {
	found := m.hostListeners(p)
	byFolder := map[string]hostListener{}
	for _, l := range found {
		if _, ok := byFolder[l.folder]; !ok {
			byFolder[l.folder] = l
		}
	}
	if len(byFolder) != 1 || found[0].folder == "" {
		out := notPlaced(outbound.ReasonLocalPortNotUnique)
		out.Host, out.Port, out.Scheme = host, port, scheme
		if len(byFolder) > 1 {
			for f := range byFolder {
				if f != "" {
					out.Candidates = append(out.Candidates, f)
				}
			}
		} else {
			out.Candidates = m.serviceFolders()
		}
		sort.Strings(out.Candidates)
		return out
	}
	l := found[0]
	if outbound.LoopbackHost(host) && m.runsInContainer(file, []string{l.folder}) {
		return notPlaced(outbound.ReasonLocalhostInContainer)
	}
	out := Placement{Status: StatusPlaced, Row: outbound.RowLocalListener, Service: l.service, Endpoint: l.folder, Host: host, Port: port, Scheme: scheme}
	if l.compose != nil {
		out.Deployment, out.ComposeFile, out.Exclude = DeploymentCompose, l.compose.group, m.excluded(l.compose)
	} else {
		out.Exclude = m.nestedFolders(l.folder)
	}
	sets := map[string]map[string]string{"SI-V18": {"p": p, "host": host, "s": l.service, "source": l.source}}
	if def != nil {
		def.name(sets, def.file, host, l.service)
	}
	return withAssumptions(out, sets)
}

// nestedFolders are the other service folders (listeners and Compose
// services) strictly inside folder.
func (m *Model) nestedFolders(folder string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(f string) {
		if f != "" && f != folder && within(f, folder) && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	for _, l := range m.listeners {
		add(l.folder)
	}
	for _, c := range m.compose {
		add(c.folder)
	}
	sort.Strings(out)
	return out
}

// serviceFolders lists every known service folder, for the Help kind's
// choices.
func (m *Model) serviceFolders() []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range m.listeners {
		if l.folder != "" && !seen[l.folder] {
			seen[l.folder] = true
			out = append(out, l.folder)
		}
	}
	for _, c := range m.compose {
		if c.folder != "" && !seen[c.folder] {
			seen[c.folder] = true
			out = append(out, c.folder)
		}
	}
	return out
}
