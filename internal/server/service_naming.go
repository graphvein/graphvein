package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds "Name this service" (ADR 0116, rows RS-11..RS-15): the
// names offered for a folder whose service is not known, and the preview
// of a declaration. Nothing is written here: the preview gives the whole
// new text of graphvein.yaml with its base hash, and the write goes
// through the Settings edit (POST /api/v0/config), as a Help answer does.

const serviceNamePath = "/api/v0/services/name"

// serviceNameExample is the example of a free name.
const serviceNameExample = "billing"

// serviceNameHint is the expected form of a free name.
const serviceNameHint = "Letters, digits, '.', '_' and '-', at most 63 characters."

type namePreset struct {
	// Value is what services.folders gets as service.
	Value string  `json:"value"`
	Label string  `json:"label"`
	File  *string `json:"file"`
	Line  *int    `json:"line"`
	// Addresses are those the deployment file states for the service: they
	// are ticked when it is picked (row RS-19).
	Addresses []addressPreset `json:"addresses"`
}

type nameResponse struct {
	APIVersion int    `json:"api_version"`
	Repository string `json:"repository"`
	Folder     string `json:"folder"`
	// Choices are the other folders that can be named instead: the
	// repository root, the folder one level up, and the folders below that
	// directly hold routes or are a direct subfolder with routes. The
	// first two only when they hold more routes than Folder does.
	Choices []folderChoice `json:"choices"`
	// Routes counts the routes in the folder and below it.
	Routes int `json:"routes"`
	// Owner is who the folder's files belong to now, with a declaration
	// for it (Current) when there is one.
	Owner   routeservice.Owner     `json:"owner"`
	Current *routeservice.Declared `json:"current"`
	Presets []namePreset           `json:"presets"`
	// Addresses are the addresses offered (row RS-19), Listed those the
	// folder's entry has, and Answered the calls to any of them that an
	// answer in "Help Graphvein read more" decides.
	Addresses []addressPreset `json:"addresses"`
	Listed    []string        `json:"listed"`
	Answered  []answeredBase  `json:"answered"`
	// Links are the links the next index run adds and removes with the
	// file as it is.
	Links   *linkEffect `json:"links"`
	Hint    string      `json:"hint"`
	Example string      `json:"example"`
	// Editable is false without a checkout here; Reason says why.
	Editable bool    `json:"editable"`
	Reason   *string `json:"reason"`
}

type folderChoice struct {
	Folder string `json:"folder"`
	// Routes counts the routes in the folder and below it.
	Routes int `json:"routes"`
}

type nameRequest struct {
	Folder  string `json:"folder"`
	Service string `json:"service"`
	// Addresses are the service's addresses (row RS-18); absent, the
	// entry keeps those it has.
	Addresses *[]string `json:"addresses,omitempty"`
	// Action is "remove" to remove the folder's declaration; empty to set
	// it.
	Action string `json:"action"`
}

type movedRoutes struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Known  bool   `json:"known"`
	Routes int    `json:"routes"`
}

type namePreview struct {
	APIVersion int    `json:"api_version"`
	Folder     string `json:"folder"`
	Service    string `json:"service"`
	Name       string `json:"name"`
	// Refused is set, with Text null, when the declaration cannot be
	// written.
	Refused *string `json:"refused"`
	// Label is the service the folder's routes get, as the views show it.
	Label string `json:"label"`
	// Moves counts the routes whose service changes; From says where they
	// are now and To where they go. Kept are the routes in the folder or
	// below it that stay with a service of a deeper folder.
	Moves   int           `json:"moves"`
	From    []movedRoutes `json:"from"`
	To      []movedRoutes `json:"to"`
	Kept    []movedRoutes `json:"kept"`
	Notices []string      `json:"notices"`
	// Links is what the edit does to links, null when it changes none.
	Links *linkEffect `json:"links"`
	// File, BaseHash and Text are the edit to confirm (POST
	// /api/v0/config with text), Diff what it changes.
	File     string  `json:"file"`
	BaseHash string  `json:"base_hash"`
	Text     *string `json:"text"`
	Diff     string  `json:"diff"`
}

type serviceNameHandler struct{ opt Options }

func (h serviceNameHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body any
	var err error
	if r.Method == http.MethodPost {
		body, err = h.preview(w, r)
	} else {
		body, err = h.presets(r)
	}
	answer(w, r, h.opt, body, err)
}

// nameData is what both answers read.
type nameData struct {
	compose    []contract.Node
	kubernetes []contract.Node
	files      []string // every stored file
	routes     []string // the file of each production route
	declared   []config.ServiceFolder
	// cfg is graphvein.yaml as it is; identity the identity layer's
	// facts, and addressed the calls that name an address, matched by
	// linker.
	cfg        config.Config
	identity   []contract.Node
	addressed  []addressed
	linked     map[[2]string]bool
	routeNodes map[string]contract.Node
	linker     *outboundlink.Linker
	cache      *nameCache
}

func (h serviceNameHandler) read(ctx context.Context) (nameData, error) {
	var d nameData
	cfg, err := h.opt.loadConfig()
	if err != nil {
		return d, &apiError{http.StatusConflict, "invalid_config", "graphvein.yaml does not load: " + err.Error()}
	}
	d.declared, d.cfg, d.cache = cfg.ServiceFolders, cfg, &nameCache{}
	ah := &apiHandler{opt: h.opt}
	_, err = ah.consistent(ctx, func(_ context.Context, rd *reader, _ []store.Run) (any, error) {
		var err error
		if d.cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
			return nil, err
		}
		d.identity = d.identity[:0]
		for _, kind := range identity.ModelKinds {
			list, err := rd.nodes(kind)
			if err != nil {
				return nil, err
			}
			switch kind {
			case identity.KindCompose:
				d.compose = list
			case identity.KindKubernetesService:
				d.kubernetes = list
			}
			d.identity = append(d.identity, list...)
		}
		calls, err := rd.nodes(httpTransport.CallKind)
		if err != nil {
			return nil, err
		}
		routes, err := rd.nodes(httpTransport.EndpointKind)
		if err != nil {
			return nil, err
		}
		d.routes = openapi.ProductionFiles(routes)
		d.linker, d.routeNodes = outboundlink.New(routes), map[string]contract.Node{}
		for _, n := range routes {
			d.routeNodes[n.Identity] = n
		}
		d.addressed, d.linked = addressedCalls(calls, identity.NewModel(d.identity))
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		d.files = d.files[:0]
		for f := range hashes {
			d.files = append(d.files, f)
		}
		sort.Strings(d.files)
		return nil, nil
	})
	return d, err
}

func (d nameData) serviceMap(declared []config.ServiceFolder) *routeservice.Map {
	m := routeservice.New(d.compose, d.files, declared)
	m.CoverRoutes(d.routes)
	return m
}

func below(folder, file string) bool {
	return folder == "." || strings.HasPrefix(file, folder+"/")
}

func (h serviceNameHandler) presets(r *http.Request) (any, error) {
	folder, present, err := param(r.URL.Query(), "folder")
	if err != nil {
		return nil, err
	}
	address, byAddress, err := param(r.URL.Query(), "address")
	if err != nil {
		return nil, err
	}
	if present == byAddress {
		return nil, badRequest("one of folder (a folder of the repository, or . for its root) and address (host:port of a listed address) is required")
	}
	if byAddress {
		// The service an address is listed for: what "Change or remove"
		// beside a link opens.
		cfg, err := h.opt.loadConfig()
		if err != nil {
			return nil, &apiError{http.StatusConflict, "invalid_config", "graphvein.yaml does not load: " + err.Error()}
		}
		entry, ok := config.AddressOwner(cfg.ServiceFolders, address, "")
		if !ok {
			return nil, &apiError{http.StatusNotFound, "not_found", "no service in graphvein.yaml has this address"}
		}
		folder = entry.Folder
	}
	if p := config.ServiceFolderProblem(folder, "x"); p != "" {
		return nil, badRequest("%s", p)
	}
	d, err := h.read(r.Context())
	if err != nil {
		return nil, err
	}
	if !routeservice.HasFiles(folder, d.files) {
		return nil, &apiError{http.StatusNotFound, "not_found", "no indexed file is in " + folder}
	}
	m := d.serviceMap(d.declared)
	out := nameResponse{Repository: h.opt.Repository, Folder: folder, Owner: m.Of(path.Join(folder, "x")), Hint: serviceNameHint, Example: serviceNameExample, Editable: true, Listed: []string{}}
	if h.opt.noCheckout {
		out.Editable, out.Reason = false, newPtr(h.opt.noCheckoutError("editing its graphvein.yaml").message)
	}
	down := map[string]bool{}
	for _, f := range d.routes {
		if !below(folder, f) {
			continue
		}
		out.Routes++
		rest := f
		if folder != "." {
			rest = strings.TrimPrefix(f, folder+"/")
		}
		if dir, _, ok := strings.Cut(rest, "/"); ok {
			down[path.Join(folder, dir)] = true
			down[path.Dir(f)] = true
		}
	}
	out.Choices = d.choices(folder, out.Routes, sortedKeys(down))
	for _, s := range d.declared {
		if s.Folder == folder {
			out.Current = &routeservice.Declared{Folder: s.Folder, Service: s.Service, Addresses: s.Addresses, Line: s.Line}
			out.Listed = append(out.Listed, s.Addresses...)
			if e := d.linkEffect(folder, out.Current.Name(), d.cfg); !e.empty() {
				out.Links = &e
			}
		}
	}
	out.Presets = h.presetsOf(d, m, folder)
	out.Addresses, out.Answered = d.addressPresets(folder, out.Listed), d.answered()
	return out, nil
}

// storeImages are image names (the last part, whatever the registry) of
// databases, caches, brokers, search engines, object stores and the like:
// such a container runs no code of the repository, so its service is not
// offered as the name of a folder. A closed list: any other image is
// offered.
var storeImages = map[string]bool{
	"postgres": true, "postgresql": true, "postgis": true, "pgvector": true, "timescaledb": true, "timescaledb-ha": true, "pgbouncer": true, "pgadmin4": true, "pgadmin": true,
	"mysql": true, "mysql-server": true, "mariadb": true, "percona": true, "phpmyadmin": true, "adminer": true,
	"mongo": true, "mongodb": true, "mongodb-community-server": true, "mongo-express": true,
	"redis": true, "redis-stack": true, "redis-stack-server": true, "redis-commander": true, "valkey": true, "keydb": true, "dragonfly": true, "memcached": true,
	"rabbitmq": true, "kafka": true, "cp-kafka": true, "cp-zookeeper": true, "cp-schema-registry": true, "zookeeper": true, "redpanda": true, "nats": true, "nats-streaming": true, "pulsar": true, "activemq": true, "activemq-artemis": true, "eclipse-mosquitto": true, "emqx": true,
	"elasticsearch": true, "opensearch": true, "kibana": true, "opensearch-dashboards": true, "solr": true, "meilisearch": true, "typesense": true,
	"minio": true, "mc": true, "cassandra": true, "scylla": true, "cockroach": true, "couchdb": true, "couchbase": true, "neo4j": true, "arangodb": true, "influxdb": true, "clickhouse-server": true, "clickhouse": true,
	"qdrant": true, "weaviate": true, "milvus": true, "chroma": true, "etcd": true, "rethinkdb": true,
	"mssql-server": true,
}

// choices are the folders offered instead of folder, which holds routes
// routes.
func (d nameData) choices(folder string, routes int, under []string) []folderChoice {
	count := func(dir string) int {
		n := 0
		for _, f := range d.routes {
			if below(dir, f) {
				n++
			}
		}
		return n
	}
	out := []folderChoice{}
	if up := path.Dir(folder); folder != "." {
		for _, dir := range []string{".", up} {
			if n := count(dir); n > routes && (dir != "." || len(out) == 0) {
				out = append(out, folderChoice{dir, n})
			}
		}
	}
	for _, dir := range under {
		out = append(out, folderChoice{dir, count(dir)})
	}
	return out
}

// presetsOf lists the names offered for folder: the names Compose gives
// it, the Compose and Kubernetes services no folder is known for, the
// name in the folder's manifest and the folder's own name. None is
// preselected: they are places a name was read, not a proof.
func (h serviceNameHandler) presetsOf(d nameData, m *routeservice.Map, folder string) []namePreset {
	out := []namePreset{}
	seen := map[string]bool{}
	add := func(value, label, file string, line *int) {
		if seen[value] || config.ServiceFolderProblem(folder, value) != "" {
			return
		}
		seen[value] = true
		p := namePreset{Value: value, Label: label, Line: line, Addresses: []addressPreset{}}
		if file != "" {
			p.File = &file
			p.Addresses = d.statedAddresses(folder, value, p.File, line)
		}
		out = append(out, p)
	}
	joined := map[string]bool{}
	for _, o := range m.Known() {
		joined[o.Name] = true
	}
	var here, free []contract.Node
	for _, n := range d.compose {
		name, _ := n.Attributes["service"].(string)
		dir, _ := n.Attributes["folder"].(string)
		if dir == "" {
			dir, _ = n.Attributes["build_context"].(string)
		}
		switch {
		case name == "":
		case dir == folder:
			here = append(here, n)
		case joined[name]:
		case storeImages[path.Base(imageOf(n))]:
		default:
			free = append(free, n)
		}
	}
	for _, l := range [][]contract.Node{here, free} {
		sort.SliceStable(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	}
	for _, n := range here {
		name, _ := n.Attributes["service"].(string)
		add(config.ServiceCompose+name, "Compose service "+name+", built from this folder", n.File, lineOf(n))
	}
	for _, n := range free {
		name, _ := n.Attributes["service"].(string)
		label := "Compose service " + name
		if image := imageOf(n); image != "" {
			label += " (image " + image + ")"
		}
		add(config.ServiceCompose+name, label, n.File, lineOf(n))
	}
	for _, n := range d.kubernetes {
		name, _ := n.Attributes["name"].(string)
		ns, _ := n.Attributes["namespace"].(string)
		if ns == "" {
			ns = "default"
		}
		if !joined[name] {
			add(config.ServiceKubernetes+ns+"/"+name, "Kubernetes Service "+name+" (namespace "+ns+")", n.File, lineOf(n))
		}
	}
	if file, name, line := h.manifestName(d, folder); name != "" {
		add(name, name+" (from "+path.Base(file)+")", file, &line)
	}
	if folder != "." {
		add(path.Base(folder), path.Base(folder)+" (folder name)", "", nil)
	}
	return out
}

func imageOf(n contract.Node) string {
	image, _ := n.Attributes["image_name"].(string)
	return image
}

// Names in manifests, read from one line each.
var (
	cargoOrPythonName = regexp.MustCompile(`^name\s*=\s*["']([^"']+)["']`)
	goModule          = regexp.MustCompile(`^module\s+(\S+)`)
)

// manifestName is the package name in a stored manifest of folder itself:
// package.json and deno.json `name` (without its npm scope), Cargo.toml
// `[package]` and pyproject.toml `[project]` name, the last element of
// go.mod's module path. Anything else gives no name.
func (h serviceNameHandler) manifestName(d nameData, folder string) (file, name string, line int) {
	if h.opt.noCheckout || h.opt.Root == "" {
		return "", "", 0
	}
	stored := map[string]bool{}
	for _, f := range d.files {
		stored[f] = true
	}
	for _, base := range routeservice.ManifestNames {
		f := path.Join(folder, base)
		if !stored[f] {
			continue
		}
		data, err := readSmall(filepath.Join(h.opt.Root, filepath.FromSlash(f)))
		if err != nil {
			continue
		}
		switch base {
		case "package.json", "deno.json":
			var p struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(data, &p) == nil && p.Name != "" {
				short := p.Name
				if strings.HasPrefix(short, "@") {
					_, short, _ = strings.Cut(short, "/")
				}
				if config.ServiceNameProblem(short) == "" {
					return f, short, max(1, lineOfText(data, `"name"`))
				}
			}
		case "go.mod", "Cargo.toml", "pyproject.toml":
			section := ""
			for i, text := range strings.Split(string(data), "\n") {
				text = strings.TrimSpace(text)
				if strings.HasPrefix(text, "[") {
					section = text
				}
				var found []string
				if base == "go.mod" {
					found = goModule.FindStringSubmatch(text)
				} else if section == "[package]" || section == "[project]" {
					found = cargoOrPythonName.FindStringSubmatch(text)
				}
				if found == nil {
					continue
				}
				if short := path.Base(found[1]); config.ServiceNameProblem(short) == "" {
					return f, short, i + 1
				}
				break
			}
		}
	}
	return "", "", 0
}

// readNameBody reads the JSON body of a naming request. No message repeats
// what it holds: a typed address may carry a password.
func readNameBody(w http.ResponseWriter, r *http.Request, into any, want string) error {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return &apiError{http.StatusUnsupportedMediaType, "unsupported_media_type", "POST " + r.URL.Path + " needs Content-Type: application/json"}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	if err != nil {
		return &apiError{http.StatusRequestEntityTooLarge, "too_large", "a service name and its addresses are at most 32 KiB"}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if duplicateKeys(body) != nil || dec.Decode(into) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return badRequest("invalid body: %s", want)
	}
	return nil
}

func (h serviceNameHandler) preview(w http.ResponseWriter, r *http.Request) (any, error) {
	if h.opt.noCheckout {
		return nil, h.opt.noCheckoutError("naming a service in its graphvein.yaml")
	}
	var req nameRequest
	if err := readNameBody(w, r, &req, "one JSON object with folder, service, addresses and action expected"); err != nil {
		return nil, err
	}
	if req.Action != "" && req.Action != "remove" || (req.Action == "remove") != (req.Service == "") {
		return nil, badRequest("an answer is {folder, service} or {folder, action: remove}")
	}
	d, err := h.read(r.Context())
	if err != nil {
		return nil, err
	}
	data, err := readEditFile(filepath.Join(h.opt.Root, config.File))
	if err != nil {
		return nil, err
	}
	out := namePreview{Folder: req.Folder, Service: req.Service, Name: config.ServiceRefName(req.Service), File: config.File, BaseHash: editHash(data),
		From: []movedRoutes{}, To: []movedRoutes{}, Kept: []movedRoutes{}, Notices: []string{}}
	refuse := func(format string, args ...any) (any, error) {
		out.Refused = newPtr(fmt.Sprintf(format, args...))
		return out, nil
	}
	if err := config.Editable(filepath.Join(h.opt.Root, config.File)); err != nil {
		return refuse("%v", err)
	}
	var next []byte
	if req.Action == "remove" {
		if next, err = config.RemoveServiceFolder(data, req.Folder); err != nil {
			return refuse("%v", err)
		}
	} else {
		if p := config.ServiceFolderProblem(req.Folder, req.Service); p != "" {
			return refuse("%s", p)
		}
		if !routeservice.HasFiles(req.Folder, d.files) {
			return refuse("no indexed file is in %s", req.Folder)
		}
		entry := config.ServiceFolder{Folder: req.Folder, Service: req.Service}
		for _, s := range d.declared {
			if s.Folder == req.Folder {
				entry.Addresses = s.Addresses
			}
		}
		if req.Addresses != nil {
			entry.Addresses = nil
			for _, typed := range *req.Addresses {
				a := d.readAddress(req.Folder, req.Service, typed)
				if a.Refused != nil {
					return refuse("%s", *a.Refused)
				}
				if a.Note != nil {
					out.Notices = append(out.Notices, *a.Note)
				}
				if !slices.Contains(entry.Addresses, a.Address) {
					entry.Addresses = append(entry.Addresses, a.Address)
				}
			}
		}
		if next, err = config.SetServiceFolder(data, entry); err != nil {
			return refuse("%v", err)
		}
	}
	cfg, err := config.Parse(config.File, next)
	if err != nil {
		return refuse("the edited %s does not validate: %v", config.File, err)
	}
	out.Text, out.Diff = newPtr(string(next)), unifiedDiff(config.File, string(data), string(next))
	d.effect(&out, req, cfg.ServiceFolders)
	linked := out.Label
	if req.Action == "remove" {
		for _, s := range d.declared {
			if s.Folder == req.Folder {
				linked = s.Name()
			}
		}
	}
	if e := d.linkEffect(req.Folder, linked, cfg); !e.empty() {
		out.Links = &e
	}
	if p := d.unknownReference(req.Service); p != "" {
		out.Notices = append(out.Notices, p)
	}
	out.Notices = append(out.Notices, d.unconfirmed(cfg)...)
	if config.RewritesLayout(data) {
		out.Notices = append(out.Notices, "Saving also puts graphvein.yaml in Graphvein's layout (two spaces, LF line ends). Removing the name later does not bring the old layout back.")
	}
	for _, c := range config.LostComments(data, next) {
		out.Notices = append(out.Notices, fmt.Sprintf("The edit drops the comment %s (line %d).", c.Text, c.Line))
	}
	return out, nil
}

// unconfirmed says which try-it addresses the edit leaves without a
// service: an address belongs to a service's folders too (try-it row
// TI-55).
func (d nameData) unconfirmed(after config.Config) []string {
	ids := func(m *routeservice.Map) map[string]routeservice.Owner {
		out := map[string]routeservice.Owner{}
		for _, c := range m.Counts(d.routes) {
			out[c.ID] = c.Owner
		}
		return out
	}
	before, now := ids(d.serviceMap(d.declared)), ids(d.serviceMap(after.ServiceFolders))
	var out []string
	for _, e := range after.TryIt.Environments {
		for _, a := range e.BaseURLs {
			o, was := before[a.Service]
			if _, is := now[a.Service]; was && !is {
				out = append(out, fmt.Sprintf("Try it: the address of %s in %s is not used until you confirm it again.", o.Label, e.Name))
			}
		}
	}
	return out
}

// unknownReference says that a reference names no service of the index, ""
// when it does or service is a free name (row RS-11).
func (d nameData) unknownReference(service string) string {
	if name, ok := strings.CutPrefix(service, config.ServiceCompose); ok {
		for _, n := range d.compose {
			if n.Attributes["service"] == name {
				return ""
			}
		}
		return "No indexed Compose file has a service " + name + "."
	}
	if ref, ok := strings.CutPrefix(service, config.ServiceKubernetes); ok {
		for _, n := range d.kubernetes {
			ns, _ := n.Attributes["namespace"].(string)
			if ns == "" {
				ns = "default"
			}
			if name, _ := n.Attributes["name"].(string); ns+"/"+name == ref {
				return ""
			}
		}
		return "No indexed Kubernetes manifest has a Service " + ref + "."
	}
	return ""
}

// effect compares the services of every production route before and after
// the edit, with the one function the views use.
func (d nameData) effect(out *namePreview, req nameRequest, declared []config.ServiceFolder) {
	before, after := d.serviceMap(d.declared), d.serviceMap(declared)
	from, to, kept := map[string]*movedRoutes{}, map[string]*movedRoutes{}, map[string]*movedRoutes{}
	count := func(m map[string]*movedRoutes, o routeservice.Owner) {
		if m[o.Key] == nil {
			m[o.Key] = &movedRoutes{Key: o.Key, Label: o.Label, Known: o.Known}
		}
		m[o.Key].Routes++
	}
	// A service that is only shown by another key or gains a folder is the
	// same one: its routes do not move.
	same := func(a, b routeservice.Owner) bool {
		if !a.Known || !b.Known {
			return a.Key == b.Key
		}
		return a.Name == b.Name && (a.Folder == b.Folder || a.Service == b.Service)
	}
	target := after.Of(path.Join(req.Folder, "x"))
	out.Label = target.Label
	for _, f := range d.routes {
		a, b := before.Of(f), after.Of(f)
		switch {
		case !same(a, b):
			out.Moves++
			count(from, a)
			count(to, b)
		case below(req.Folder, f) && b.Key != target.Key:
			count(kept, b)
		}
	}
	list := func(m map[string]*movedRoutes) []movedRoutes {
		l := make([]movedRoutes, 0, len(m))
		for _, k := range m {
			l = append(l, *k)
		}
		sort.Slice(l, func(i, j int) bool {
			return routeservice.Less(routeservice.Owner{Key: l[i].Key, Label: l[i].Label, Known: l[i].Known}, routeservice.Owner{Key: l[j].Key, Label: l[j].Label, Known: l[j].Known})
		})
		return l
	}
	out.From, out.To, out.Kept = list(from), list(to), list(kept)
	if len(target.Conflict) > 0 && req.Action == "" {
		var names []string
		for _, c := range target.Conflict {
			names = append(names, fmt.Sprintf("%s (%s:%d)", c.Name, c.File, c.Line))
		}
		out.Notices = append(out.Notices, fmt.Sprintf("Compose gives this folder another name: %s. Both would be shown, and its routes would have no service until one of them is changed.", strings.Join(names, ", ")))
	}
	if req.Action == "" && target.Known {
		var alike []string
		for _, o := range after.Known() {
			if o.Name == target.Name && o.Key != target.Key {
				alike = append(alike, o.Label)
			}
		}
		if len(alike) > 0 {
			out.Notices = append(out.Notices, fmt.Sprintf("Another service has this name. They stay apart and are shown as %s and %s.", strings.Join(alike, ", "), target.Label))
		}
	}
	switch several := after.Several(d.routes); {
	case several:
	case before.Several(d.routes):
		out.Notices = append(out.Notices, "Fewer than two services would then own routes, so no view would name or filter services.")
	case req.Action == "":
		out.Notices = append(out.Notices, "The lists show and filter services once two of them own routes. Until then the name is shown here only.")
	}
}
