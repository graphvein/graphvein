package identity

import (
	"encoding/json"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Model is the identity facts of one repository as stored: the input of
// Resolve. It reads only nodes (compose_identity, kubernetes_service,
// kubernetes_workload, helm_chart), so the in-repository pass and the
// project pass read the same facts from the store.
type Model struct {
	compose   []*composeView
	groups    map[string][]*composeView // by the group's first file
	services  []*k8sServiceView
	workloads []*workloadView
	charts    []chartView
	listeners []listenerView
	// gateways are the read routing tables of gateway services, by
	// group and service.
	gateways map[string]*gatewayView
	// ingresses are the Kubernetes Ingress objects (row SI-G5).
	ingresses []ingressView
	// builds are the read image builds of skaffold.yaml artifacts and
	// build commands (rows KS-19, KS-20), and buildViews their folders as
	// service folders of the image join.
	builds     []buildView
	buildViews map[string]*composeView
	// declared are the services the user named (services.folders) and
	// addresses the service each of their usable addresses is one of (row
	// SI-D5).
	declared  []outbound.NamedService
	addresses map[string]*outbound.NamedService
	tests     testscope.Rules
	// settings are the environments of application folders no Compose
	// service is built from (settings.go).
	settings []folderEnv
	// apps are the application folders.
	apps []string
}

// listenerView is one stored service_listener.
type listenerView struct {
	port, folder, source, file, detail string
	line                               int
	// env is the variable whose default the port is.
	env string
}

type value struct {
	kind, scheme, host, port, path string
	withheld                       string
}

type envView struct {
	name, layer, file string
	line              int
	bare, set         bool
	value             *value
	dotenv            string
	dotenvVars        []string
	shell             []string
	local, example    []string
	failed, uncertain bool
}

type composeView struct {
	service, file, group string
	files                []string
	imageName, imageTag  string
	imageNameHash        string
	imageTagHash         string
	gateway              string
	folder, folderRule   string
	context, dockerfile  string
	dockerfileDotenv     string
	ports                []string
	portsUnread          bool
	portDotenv           map[string][]string
	dotenvPath           string
	buildDotenvVars      []string
	imageDotenvVars      []string
	env                  map[string]*envView
	examples             map[string]*envView
	blocked              []string
	dockerfileEnv        string
	published            []string
	networkMode          string
	line                 int
	// publishedUnread marks a published port that is not read; mounts are
	// the repository folders its container mounts.
	publishedUnread bool
	mounts          []string
	// worksIn is the mounted folder that is its working_dir; ignoredEnv the
	// env files its build context leaves out.
	worksIn        string
	ignoredEnv     []string
	containerName  string
	envFilesUnread bool
}

type k8sServiceView struct {
	name, namespace, file string
	selector              map[string]string
	selectorGiven         bool
	ports                 []string
	line                  int
}

type containerView struct {
	name, image, imageName, imageTag string
	env                              map[string]*envView
	blocked                          []string
}

type workloadView struct {
	kind, name, namespace, file string
	labels                      map[string]string
	containers                  []containerView
}

type chartView struct {
	dir   string
	names map[string]bool
}

func attrString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func attrBool(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}

func attrInt(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	case int64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return 0
}

func attrStrings(m map[string]any, key string) []string {
	var out []string
	switch v := m[key].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	}
	return out
}

func attrMaps(m map[string]any, key string) []map[string]any {
	var out []map[string]any
	switch v := m[key].(type) {
	case []any:
		for _, x := range v {
			if mm, ok := x.(map[string]any); ok {
				out = append(out, mm)
			}
		}
	case []map[string]any:
		out = v
	}
	return out
}

func attrMap(m map[string]any, key string) map[string]any {
	mm, _ := m[key].(map[string]any)
	return mm
}

func stringMapAttr(m map[string]any, key string) map[string]string {
	out := map[string]string{}
	for k, v := range attrMap(m, key) {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func readEnv(a map[string]any) *envView {
	e := &envView{name: attrString(a, "name"), layer: attrString(a, "layer"), file: attrString(a, "file"), line: attrInt(a, "line"),
		bare: attrBool(a, "bare"), set: attrBool(a, "set"), dotenv: attrString(a, "dotenv"), dotenvVars: attrStrings(a, "dotenv_vars"),
		shell: attrStrings(a, "shell"), local: attrStrings(a, "local"), example: attrStrings(a, "example"),
		failed: attrBool(a, "failed"), uncertain: attrBool(a, "uncertain")}
	if v := attrMap(a, "value"); v != nil {
		e.value = &value{kind: attrString(v, "kind"), scheme: attrString(v, "scheme"), host: attrString(v, "host"), port: attrString(v, "port"), path: attrString(v, "path")}
		e.value.withheld = attrString(a, "withheld")
	}
	return e
}

// ModelKinds are the node kinds NewModel reads.
var ModelKinds = []string{KindCompose, KindKubernetesService, KindKubernetesWorkload, KindHelmChart, KindListener, KindGateway, KindIngress, KindImageBuild, KindFolderEnv, KindAppFolders}

// NewModel reads the identity nodes among nodes; other kinds are ignored.
func NewModel(nodes []contract.Node) *Model {
	m := &Model{groups: map[string][]*composeView{}, gateways: map[string]*gatewayView{}}
	for _, n := range nodes {
		a := n.Attributes
		switch n.Kind {
		case KindIngress:
			m.ingresses = append(m.ingresses, readIngress(n.File, a))
		case KindGateway:
			if g := readGateway(a); g != nil {
				m.gateways[attrString(a, "compose_file")+"\x00"+attrString(a, "service")] = g
			}
		case KindCompose:
			files := attrStrings(a, "files")
			c := &composeView{service: attrString(a, "service"), file: n.File, files: files, imageName: attrString(a, "image_name"),
				imageTag: attrString(a, "image_tag"), imageNameHash: attrString(a, "image_name_sha256"), imageTagHash: attrString(a, "image_tag_sha256"), gateway: attrString(a, "gateway"), folder: attrString(a, "folder"), folderRule: attrString(a, "folder_rule"),
				context: attrString(a, "build_context"), dockerfile: attrString(a, "build_dockerfile"), dockerfileDotenv: attrString(a, "build_dockerfile_dotenv"),
				ports: attrStrings(a, "ports"), portsUnread: attrBool(a, "ports_unread"), env: map[string]*envView{}, examples: map[string]*envView{},
				blocked: attrStrings(a, "blocked_by"), dockerfileEnv: attrString(a, "dockerfile_env"),
				published: attrStrings(a, "published_ports"), publishedUnread: attrBool(a, "published_ports_unread"), mounts: attrStrings(a, "mounts"), worksIn: attrString(a, "works_in"), ignoredEnv: attrStrings(a, "ignored_env_files"),
				containerName: attrString(a, "container_name"), envFilesUnread: attrBool(a, "env_files_unread"), networkMode: attrString(a, "network_mode"),
				portDotenv: map[string][]string{}, buildDotenvVars: attrStrings(a, "build_dotenv_vars"), imageDotenvVars: attrStrings(a, "image_dotenv_vars"), dotenvPath: attrString(attrMap(a, "dotenv"), "path")}
			for _, pv := range attrMaps(a, "ports_dotenv") {
				if attrString(pv, "dotenv") != "" {
					c.portDotenv[attrString(pv, "port")] = append(c.portDotenv[attrString(pv, "port")], attrStrings(pv, "vars")...)
				}
			}
			if len(files) > 0 {
				c.group = files[0]
			}
			if n.Span != nil {
				c.line = n.Span.StartLine
			}
			for _, e := range attrMaps(a, "env") {
				c.env[attrString(e, "name")] = readEnv(e)
			}
			for _, e := range attrMaps(a, "examples") {
				c.examples[attrString(e, "name")] = readEnv(e)
			}
			m.compose = append(m.compose, c)
			m.groups[c.group] = append(m.groups[c.group], c)
		case KindKubernetesService:
			s := &k8sServiceView{name: attrString(a, "name"), namespace: attrString(a, "namespace"), file: n.File,
				selector: stringMapAttr(a, "selector"), selectorGiven: attrBool(a, "selector_given")}
			if n.Span != nil {
				s.line = n.Span.StartLine
			}
			for _, p := range attrMaps(a, "ports") {
				s.ports = append(s.ports, attrString(p, "port"))
			}
			m.services = append(m.services, s)
		case KindKubernetesWorkload:
			w := &workloadView{kind: attrString(a, "workload_kind"), name: attrString(a, "name"), namespace: attrString(a, "namespace"), file: n.File,
				labels: stringMapAttr(a, "pod_labels")}
			for _, c := range attrMaps(a, "containers") {
				cv := containerView{name: attrString(c, "name"), image: attrString(c, "image"), imageName: attrString(c, "image_name"), imageTag: attrString(c, "image_tag"),
					env: map[string]*envView{}, blocked: attrStrings(c, "blocked_by")}
				for _, e := range attrMaps(c, "env") {
					ev := readEnv(e)
					ev.set = attrString(e, "unread") == ""
					ev.layer = attrString(e, "source")
					cv.env[ev.name] = ev
				}
				w.containers = append(w.containers, cv)
			}
			m.workloads = append(m.workloads, w)
		case KindAppFolders:
			m.apps = attrStrings(a, "folders")
		case KindFolderEnv:
			f := folderEnv{folder: attrString(a, "folder"), source: attrString(a, "source"), env: map[string][]*envView{}}
			for _, e := range attrMaps(a, "env") {
				f.env[attrString(e, "name")] = append(f.env[attrString(e, "name")], readEnv(e))
			}
			m.settings = append(m.settings, f)
		case KindListener:
			line := attrInt(a, "line")
			if line == 0 && n.Span != nil {
				line = n.Span.StartLine
			}
			m.listeners = append(m.listeners, listenerView{port: attrString(a, "port"), folder: attrString(a, "folder"), source: attrString(a, "source"),
				file: n.File, detail: attrString(a, "detail"), line: line, env: attrString(a, "default_of")})
		case KindImageBuild:
			if attrString(a, "unread") == "" && attrString(a, "folder") != "" {
				m.builds = append(m.builds, buildView{repository: attrString(a, "repository"), tag: attrString(a, "tag"), folder: attrString(a, "folder"),
					source: attrString(a, "source"), file: n.File, line: attrInt(a, "line")})
			}
		case KindHelmChart:
			c := chartView{dir: attrString(a, "chart_dir"), names: map[string]bool{}}
			for _, n := range attrStrings(a, "env_names") {
				c.names[n] = true
			}
			m.charts = append(m.charts, c)
		}
	}
	m.buildViews = map[string]*composeView{}
	for _, b := range m.builds {
		if _, ok := m.buildViews[b.folder]; !ok {
			// The service folder of an image build as the join returns it.
			m.buildViews[b.folder] = &composeView{folder: b.folder, folderRule: "context", context: b.folder, group: buildGroup}
		}
	}
	m.listeners = slices.DeleteFunc(m.listeners, func(l listenerView) bool { return l.env != "" && m.setsPort(l) })
	sort.Slice(m.compose, func(i, j int) bool {
		if m.compose[i].group != m.compose[j].group {
			return m.compose[i].group < m.compose[j].group
		}
		return m.compose[i].service < m.compose[j].service
	})
	return m
}

// setsPort reports that something sets the variable whose default a listener
// has: its port is then another entry's, or not known.
func (m *Model) setsPort(l listenerView) bool {
	for _, c := range m.compose {
		if c.folder != "" && within(l.file, c.folder) && (c.env[l.env] != nil || len(m.envFileSettings(l.file, c, l.env)) > 0) {
			return true
		}
	}
	return len(m.dockerfileSettings(l.file, l.env)) > 0 || len(m.envFileSettings(l.file, nil, l.env)) > 0
}

// within reports whether file lies under folder ("." holds everything, as
// "/" does for a container's paths).
func within(file, folder string) bool {
	return folder == "." || file == folder || strings.HasPrefix(file, strings.TrimSuffix(folder, "/")+"/")
}

// callerGroups returns, per Compose group whose service folders hold the
// file, the services that hold it, in group order.
func (m *Model) callerGroups(file string) [][]*composeView {
	var out [][]*composeView
	var groups []string
	for g := range m.groups {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		var holders []*composeView
		for _, c := range m.groups[g] {
			if c.folder != "" && within(file, c.folder) {
				holders = append(holders, c)
			}
		}
		if len(holders) > 0 {
			out = append(out, holders)
		}
	}
	return out
}

// named returns the service of a group with the given name.
func (m *Model) named(group, name string) *composeView {
	for _, c := range m.groups[group] {
		if c.service == name {
			return c
		}
	}
	return nil
}

// anyServiceNamed reports whether any Compose group defines a service of
// that name.
func (m *Model) anyServiceNamed(name string) bool {
	for _, c := range m.compose {
		if c.service == name {
			return true
		}
	}
	return false
}

// excluded returns the folders of the group's other services that lie
// strictly inside c's folder: their files are not c's routes.
func (m *Model) excluded(c *composeView) []string {
	var out []string
	if c.group == buildGroup {
		for _, b := range m.builds {
			if b.folder != c.folder && within(b.folder, c.folder) {
				out = appendUnique(out, b.folder)
			}
		}
		sort.Strings(out)
		return out
	}
	for _, o := range m.groups[c.group] {
		if o != c && o.folder != "" && o.folder != c.folder && within(o.folder, c.folder) {
			out = append(out, o.folder)
		}
	}
	sort.Strings(out)
	return out
}

// declaresPort reports whether the service declares the container port
// p, and whether it declares any port at all.
func declaresPort(ports []string, p string) (match, any bool) {
	n, err := strconv.Atoi(p)
	for _, d := range ports {
		any = true
		lo, hi, ranged := strings.Cut(d, "-")
		if !ranged {
			if d == p {
				return true, true
			}
			continue
		}
		a, e1 := strconv.Atoi(lo)
		b, e2 := strconv.Atoi(hi)
		if err == nil && e1 == nil && e2 == nil && n >= a && n <= b {
			return true, true
		}
	}
	return false, any
}

// imageFolder finds the build folder of a container's image (rows KS-6,
// KS-19 to KS-21): the folder of the one Compose service (of any group)
// whose `image` names it and that builds it (Compose tags the image it
// builds with that name), of a skaffold.yaml artifact of the same
// repository (skaffold tags the image and rewrites the manifests that name
// it), or of a build command whose tag is the reference the workload
// pulls. Every source that builds the image must give the same folder, and
// a folder another image is also built from is no image's folder. source
// is SI-V17's <source>: the Compose file that defines the service, or the
// file and line of the first skaffold artifact or build command.
func (m *Model) imageFolder(c containerView) (*composeView, string, bool) {
	name, imageTag := c.imageName, c.imageTag
	var found *composeView
	source := ""
	nameHash, tagHash := digest(name), ""
	if imageTag != "" {
		tagHash = digest(imageTag)
	}
	ref, normal := NormalizeImage(c.image)
	for _, cs := range m.compose {
		if cs.folder == "" || cs.context == "" {
			continue
		}
		switch {
		case cs.imageName != "":
			if cs.imageName != name || (imageTag != "" && cs.imageTag != "" && imageTag != cs.imageTag) {
				continue
			}
		case cs.imageNameHash != "":
			if cs.imageNameHash != nameHash || (tagHash != "" && cs.imageTagHash != "" && tagHash != cs.imageTagHash) {
				continue
			}
		default:
			continue
		}
		if found != nil && found.folder != cs.folder {
			return nil, "", false
		}
		found, source = cs, cs.file
	}
	if normal && name != "" {
		for _, b := range m.builds {
			if b.repository != ref.Repository || b.tag != "" && b.tag != ref.Tag {
				continue
			}
			if m.sharedBuildFolder(b) {
				return nil, "", false
			}
			if m.holdsOtherServices(b.folder) {
				tag("KS-22")
				return nil, "", false
			}
			if found != nil && found.folder != b.folder {
				return nil, "", false
			}
			if found == nil {
				found, source = m.buildViews[b.folder], b.sourceText()
			}
		}
	}
	if found == nil {
		return nil, "", false
	}
	return found, source, true
}

// sharedBuildFolder reports a build folder that another image is built
// from too (another repository of a build, or a Compose service building
// a differently named image there): the folder holds more than one
// service's code.
func (m *Model) sharedBuildFolder(b buildView) bool {
	for _, o := range m.builds {
		if o.folder == b.folder && o.repository != b.repository {
			return true
		}
	}
	for _, cs := range m.compose {
		if cs.context == "" || cs.folder != b.folder {
			continue
		}
		// A Compose service that builds the folder without naming an
		// image builds the same code: only a differently named image is
		// another service's.
		if cs.imageName == "" && cs.imageNameHash == "" {
			continue
		}
		r, ok := NormalizeImage(cs.imageName)
		if !ok || r.Repository != b.repository {
			return true
		}
	}
	return false
}

// holdsOtherServices reports a build folder of a skaffold artifact or
// build command that is the repository root, or that holds the folder of
// another service: a Compose service's folder, a listener's folder or
// another image build's folder lies below it (row KS-22). Its image's code
// is not known to be the folder's: the Dockerfile may copy one service's
// folder only, so the join is refused (service_folder_unknown).
func (m *Model) holdsOtherServices(folder string) bool {
	if folder == "." || folder == "" {
		return true
	}
	below := func(f string) bool { return f != "" && f != folder && within(f, folder) }
	for _, cs := range m.compose {
		if below(cs.folder) {
			return true
		}
	}
	for _, l := range m.listeners {
		if below(l.folder) {
			return true
		}
	}
	for _, b := range m.builds {
		if below(b.folder) {
			return true
		}
	}
	return false
}

// buildGroup is the group of the service folders of image builds: their
// nested folders are excluded from each other as a Compose group's.
const buildGroup = "\x00image builds"

func dirOf(p string) string { return path.Dir(p) }
