package identity

import (
	"encoding/json"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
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
}

// listenerView is one stored service_listener.
type listenerView struct {
	port, folder, source, file, detail string
	line                               int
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
}

type k8sServiceView struct {
	name, namespace, file string
	selector              map[string]string
	selectorGiven         bool
	ports                 []string
}

type containerView struct {
	name, imageName, imageTag string
	env                       map[string]*envView
	blocked                   []string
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
				published: attrStrings(a, "published_ports"), networkMode: attrString(a, "network_mode"),
				portDotenv: map[string][]string{}, buildDotenvVars: attrStrings(a, "build_dotenv_vars"), imageDotenvVars: attrStrings(a, "image_dotenv_vars"), dotenvPath: attrString(attrMap(a, "dotenv"), "path")}
			for _, pv := range attrMaps(a, "ports_dotenv") {
				if attrString(pv, "dotenv") != "" {
					c.portDotenv[attrString(pv, "port")] = append(c.portDotenv[attrString(pv, "port")], attrStrings(pv, "vars")...)
				}
			}
			if len(files) > 0 {
				c.group = files[0]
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
			for _, p := range attrMaps(a, "ports") {
				s.ports = append(s.ports, attrString(p, "port"))
			}
			m.services = append(m.services, s)
		case KindKubernetesWorkload:
			w := &workloadView{kind: attrString(a, "workload_kind"), name: attrString(a, "name"), namespace: attrString(a, "namespace"), file: n.File,
				labels: stringMapAttr(a, "pod_labels")}
			for _, c := range attrMaps(a, "containers") {
				cv := containerView{name: attrString(c, "name"), imageName: attrString(c, "image_name"), imageTag: attrString(c, "image_tag"),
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
		case KindListener:
			m.listeners = append(m.listeners, listenerView{port: attrString(a, "port"), folder: attrString(a, "folder"), source: attrString(a, "source"),
				file: n.File, detail: attrString(a, "detail"), line: attrInt(a, "line")})
		case KindHelmChart:
			c := chartView{dir: attrString(a, "chart_dir"), names: map[string]bool{}}
			for _, n := range attrStrings(a, "env_names") {
				c.names[n] = true
			}
			m.charts = append(m.charts, c)
		}
	}
	sort.Slice(m.compose, func(i, j int) bool {
		if m.compose[i].group != m.compose[j].group {
			return m.compose[i].group < m.compose[j].group
		}
		return m.compose[i].service < m.compose[j].service
	})
	return m
}

// within reports whether file lies under folder ("." holds everything).
func within(file, folder string) bool {
	return folder == "." || file == folder || strings.HasPrefix(file, folder+"/")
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

// imageFolder finds the build folder of an image: the folder of the one
// Compose service (of any group) whose `image` names it and that builds
// it (Compose tags the image it builds with that name).
func (m *Model) imageFolder(name, imageTag string) (*composeView, bool) {
	var found *composeView
	nameHash, tagHash := digest(name), ""
	if imageTag != "" {
		tagHash = digest(imageTag)
	}
	for _, c := range m.compose {
		if c.folder == "" || c.context == "" {
			continue
		}
		switch {
		case c.imageName != "":
			if c.imageName != name || (imageTag != "" && c.imageTag != "" && imageTag != c.imageTag) {
				continue
			}
		case c.imageNameHash != "":
			if c.imageNameHash != nameHash || (tagHash != "" && c.imageTagHash != "" && tagHash != c.imageTagHash) {
				continue
			}
		default:
			continue
		}
		if found != nil && found.folder != c.folder {
			return nil, false
		}
		found = c
	}
	return found, found != nil
}

func dirOf(p string) string { return path.Dir(p) }
