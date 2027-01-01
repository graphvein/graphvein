package server

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/electron"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/packages"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/frameworkname"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file holds the component model of the architecture view (T026, ADR
// 0079): GET /api/v0/architecture and /api/v0/architecture/component
// (docs/cli/serve.md). Components, kinds, visibility, deploy markers, links
// and annotation cells are computed from stored facts on every request and
// never stored, so a configuration change (test scope, architecture.hide)
// applies without a re-index. architecture_links.go holds the links and
// annotation cells. The claim contract rows (CM-A1, CM-R1, CK, CV, CD, CE,
// AP, AA, AT, AE) are in docs/contract/claims/architecture-graph.md; the code
// tables below list them in the same order, and TestComponentContract,
// TestComponentLinkContract and TestAnnotationContract keep them 1:1.

// archRow is one server row of a T026 claim contract. Pending names the
// Implementation step whose facts the row reads when this server has no branch for
// it yet (the row's cells stay on the default branch until it lands).
type archRow struct {
	ID      string
	Pending string
}

// componentRows are the server rows of the components contract, in table
// order (the indexer rows CM-M1..CM-U1 are internal/extract/packages').
var componentRows = []archRow{
	{ID: "CM-S1"}, {ID: "CM-A1"}, {ID: "CM-R1"},
	{ID: "CK1"}, {ID: "CK2"}, {ID: "CK3"}, {ID: "CK4"}, {ID: "CK5"}, {ID: "CK6"}, {ID: "CK7"}, {ID: "CK8"}, {ID: "CK9"}, {ID: "CK10"}, {ID: "CK11"}, {ID: "CK12"}, {ID: "CK13"}, {ID: "CKD"},
	{ID: "CV1"}, {ID: "CV2"}, {ID: "CV3"}, {ID: "CV4"}, {ID: "CVD"},
	{ID: "CD1"}, {ID: "CD2"}, {ID: "CD3"}, {ID: "CD4"}, {ID: "CDD"},
}

// archTag is a test-only hook: every branch of the architecture rows
// reports its row ("<row>" or "<row>/<form>").
var archTag func(row string)

func tagRow(row string) {
	if archTag != nil {
		archTag(row)
	}
}

// docsGenerators is row CK6's closed list (O1 (a)): an npm package that
// declares one of them is a docs site.
var docsGenerators = []string{"@docusaurus/core", "vitepress", "@astrojs/starlight", "nextra"}

// manifestBaseNames are the manifest file names of rows CM-M1..M5; an index
// that stated no manifest at all shows their directories as unread.
var manifestBaseNames = map[string]bool{"package.json": true, "Cargo.toml": true, "pyproject.toml": true, "go.mod": true, "setup.py": true, "setup.cfg": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true}

// Component states.
const (
	componentRead       = "read"
	componentUnread     = "unread"
	componentUnassigned = "unassigned"
	// componentService (row CM-S1) is a deploy service's folder that no
	// package manifest claims: a Compose service builds from it.
	componentService = "deploy_service"
)

// Component kinds (CK rows).
const (
	kindServer    = "server"
	kindTauriCore = "tauri_core"
	// kindCLI and kindMCPServer (T104, rows CK8 and CK9): a component
	// holding a non-test cli_command or mcp_tool.
	kindCLI          = "cli"
	kindMCPServer    = "mcp_server"
	kindClient       = "client"
	kindSchemaSource = "schema_source"
	kindBinary       = "binary"
	kindDocsSite     = "docs_site"
	kindPackage      = "package"
	kindUnassigned   = "unassigned_files"
	// kindDeployService (row CK12): a CM-S1 component with no other
	// kind; a service Compose builds, no role read in its code.
	kindDeployService = "deploy_service"
	kindUnknown       = "unknown"
)

// Visibility values (CV rows).
const (
	visibleShown  = "shown"
	visibleFolded = "folded"
	visibleHidden = "hidden"
)

// archManifest is one manifest of a component: a stored package node, or
// an unread manifest (CM-U1) with the reason.
type archManifest struct {
	File      string  `json:"file"`
	Package   *string `json:"package"`
	Ecosystem *string `json:"ecosystem"`
	Name      *string `json:"name"`
	Unread    *string `json:"unread"`
}

// archMarker is a deploy marker (CD rows). A marker never creates a link.
type archMarker struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	File  string `json:"file"`
	Row   string `json:"row"`
	// Basis is CD4's stated basis: Compose's default merge, or the
	// assumption that two compose files are combined.
	Basis string `json:"basis,omitempty"`
}

// archCounts are a component's stored nodes by kind, test scope excluded.
type archCounts struct {
	Files       int `json:"files"`
	TestFiles   int `json:"test_files"`
	Manifests   int `json:"manifests"`
	Routes      int `json:"routes"`
	ClientCalls int `json:"client_calls"`
	IPCCommands int `json:"ipc_commands"`
	IPCCalls    int `json:"ipc_calls"`
	// Procedures and ProcedureCalls are the remote procedures and their
	// calls (ADR 0104).
	Procedures     int `json:"rpc_procedures"`
	ProcedureCalls int `json:"rpc_calls"`
	// WrapperCalls are client and IPC calls with status wrapper: a
	// recognized wrapper's forwarding call, whose requests are the
	// wrapper's call sites (counted above); neither linked nor in the
	// ghost (review fix).
	WrapperCalls int `json:"wrapper_calls"`
	// ClientWrapperCalls and IPCWrapperCalls split WrapperCalls by kind
	// (T096 B): /api/endpoints counts a transport's wrapper calls in its
	// calls.total, so the UI names them next to the client or IPC calls
	// of the same component and the two pages add up.
	ClientWrapperCalls int `json:"client_wrapper_calls"`
	IPCWrapperCalls    int `json:"ipc_wrapper_calls"`
	// IPCFramework is "electron" when the IPC records are channels and
	// messages of an Electron app, "mixed" beside Tauri's, else absent.
	IPCFramework string `json:"ipc_framework,omitempty"`
	Tables       int    `json:"tables"`
}

// archComponent is one L1 component.
type archComponent struct {
	ID string `json:"id"`
	// Repository is the member it belongs to, in the answer for a whole
	// project only.
	Repository string         `json:"repository,omitempty"`
	Directory  string         `json:"directory"`
	Name       string         `json:"name"`
	State      string         `json:"state"`
	Reason     *string        `json:"reason"`
	Manifests  []archManifest `json:"manifests"`
	Kinds      []string       `json:"kinds"`
	Frameworks []string       `json:"frameworks"`
	// ProcedureFrameworks names the frameworks of its remote procedures.
	ProcedureFrameworks []string      `json:"procedure_frameworks,omitempty"`
	Visibility          string        `json:"visibility"`
	HiddenBy            *string       `json:"hidden_by"`
	Rows                []string      `json:"rows"`
	Markers             []archMarker  `json:"markers"`
	Ingress             []archIngress `json:"ingress,omitempty"`
	// InferredKinds are the kinds the component has only under named
	// assumptions (rows CK10 and CK11): never part of Kinds or Counts;
	// omitted when empty.
	InferredKinds []archInferredKind `json:"inferred_kinds,omitempty"`
	Counts        archCounts         `json:"counts"`
	// Role is what the component is and Layer where it stands on the map
	// (ADR 0156, rows CR and CL); Start is the command that starts it, and
	// Gateway says that it hands requests on.
	Role    *archRole    `json:"role"`
	Layer   string       `json:"layer"`
	Start   *archStart   `json:"start,omitempty"`
	Gateway *archGateway `json:"gateway,omitempty"`
	// Technology names what serves its routes and procedures, as its makers
	// write it ("Express", "Spring Boot", "Effect RPC").
	Technology []string `json:"technology,omitempty"`
	// Inside is the start of what a component holds, the largest first: its
	// procedures by group, its routes, or its folders.
	Inside *archInside `json:"inside,omitempty"`
	// Functions, Subfolders and Between are the inside of a folder (row
	// CL-F); absent on every other component.
	Functions  int             `json:"functions,omitempty"`
	Subfolders []archSubfolder `json:"subfolders,omitempty"`
	Between    []archBetween   `json:"between,omitempty"`

	packages     []contract.Node
	dependencies map[string][]string // dependency name -> manifests declaring it
	// services are the Compose services (name and file) that build from
	// a CM-S1 component's folder.
	services []archService
	// code marks a folder that holds program code besides tests.
	code bool
	// unreadManifests are the build manifests among the component's files
	// that the component reader does not read (row FN-S7).
	unreadManifests []string
}

// archService is one Compose service a CM-S1 component is made of.
type archService struct{ name, file string }

// archInferredKind is a component kind whose every record holds only
// under named assumptions (rows CK10 and CK11; ADR 0103 Revision 4 tiers):
// a component whose non-test CLI commands (or MCP tools) are all inferred
// is a command-line program (or an MCP server) only under those
// assumptions. It names the union of the records' assumptions with their
// texts, the weakest evidence band among them (row EF-17 of
// docs/contract/claims/entry-points.md) and how many records it rests on;
// a component with any fact record of the kind has the fact kind (CK8,
// CK9) instead.
type archInferredKind struct {
	Kind string `json:"kind"`
	Row  string `json:"row"`
	// Tier is always "inferred".
	Tier string `json:"tier"`
	// Records counts the non-test inferred records; Programs, for the
	// CLI, how many of them are a program's root command (a program is
	// not one of its commands, row EF-41), so Commands is Records minus
	// Programs.
	Records  int `json:"records"`
	Programs int `json:"programs,omitempty"`
	Commands int `json:"commands,omitempty"`
	// Text is the count in words: "2 commands, all inferred".
	Text        string          `json:"text"`
	Assumes     []string        `json:"assumes"`
	Assumptions []assumptionDoc `json:"assumptions"`
	// Evidence and Adjudicated are the weakest band among the records and
	// that band's smallest adjudicated count, EvidenceLabel its words;
	// nil and empty when a record states no band (an older index).
	Evidence      *string `json:"evidence"`
	Adjudicated   *int    `json:"adjudicated"`
	EvidenceLabel string  `json:"evidence_label,omitempty"`
}

// archModel is the component model of one request.
type archModel struct {
	components  map[string]*archComponent
	order       []string
	fileOf      map[string]string // stored file -> component directory
	testFile    map[string]bool
	files       []string
	manifests   string  // "read" or "not_read"
	notice      *string // why manifests were not read
	unmapped    []archNotProven
	nodesByKind map[string][]contract.Node
	services    map[string]serviceMap // deploy_service identity -> CD3/CD4 mapping
	// tiedTo is the database card a database service's image is tied to
	// by AE2 (deploy_service identity -> card id), filled by buildLinks.
	tiedTo map[string]string
	// tests and docs are the rules the project states about its files.
	tests, docs testscope.Rules
	// routers is, per component, the import of an HTTP library nothing reads.
	routers map[string]string
	// signs are what settings files say for a role, by file; unlisted the
	// components with registrations of routes that are not read; facts what
	// the role rows read; codeUsers how many components use its code.
	signs     map[string]map[string]any
	unlisted  map[string]bool
	facts     map[string]*roleFacts
	codeUsers map[string]int
	// startsUnread is the sentence of an index that does not hold what starts
	// a component, "" for one that does.
	startsUnread string
}

// componentOfFile is the component directory of a stored file, or of a
// node's file; "" for synthetic nodes.
func (m *archModel) componentOfFile(file string) string {
	if c, ok := m.fileOf[file]; ok {
		return c
	}
	return ""
}

// componentOfNode is the component a node counts for: its file's, and for a
// remote procedure its handler's (row CK13).
func (m *archModel) componentOfNode(n contract.Node) string {
	c := m.componentOfFile(n.File)
	if n.Kind == rpc.KindProcedure {
		c, _ = m.procedureComponent(n, c)
	}
	return c
}

// componentOf is the component directory of a node identity.
func (m *archModel) componentOf(id string) string {
	file, ok := identityFile(id)
	if !ok {
		return ""
	}
	return m.componentOfFile(file)
}

// identityFile is the file part of a node identity. Most identities hold
// no escape in their file part, which is then the file as stored; the
// overview reads it for every calls and imports edge, so it skips the full
// parse then (about 0.2 s on langflow).
func identityFile(id string) (string, bool) {
	colon := strings.IndexByte(id, ':')
	hash := strings.IndexByte(id, '#')
	if colon > 0 && hash > colon {
		if part := id[colon+1 : hash]; !strings.Contains(part, "%") {
			return part, true
		}
	}
	_, file, _, err := contract.ParseIdentity(id)
	return file, err == nil
}

// archKinds are the node kinds the model reads besides package nodes.
var archKinds = []string{"route", "client_call", "ipc_command", "ipc_call", rpc.KindProcedure, rpc.KindCall, "table", "dockerfile", "deploy_service", "cli_command", "mcp_tool", "external_system", identity.KindCompose, identity.KindListener, identity.KindGateway}

// buildComponents applies rows CM-A1, CM-R1, CK, CV and CD to the stored
// facts.
func buildComponents(rd *reader, cfg config.Config) (*archModel, error) {
	m, hashes, err := assignComponents(rd, cfg)
	if err != nil {
		return nil, err
	}
	for _, kind := range archKinds {
		if _, read := m.nodesByKind[kind]; read {
			continue
		}
		nodes, err := rd.nodes(kind)
		if err != nil {
			return nil, err
		}
		m.nodesByKind[kind] = nodes
	}
	for dir := range m.components {
		m.order = append(m.order, dir)
	}
	sort.Slice(m.order, func(i, j int) bool { return lessRoot(m.order[i], m.order[j]) })
	for _, dir := range m.order {
		c := m.components[dir]
		if c.Counts.Files == 0 {
			// A manifest directory with no stored file cannot occur (the
			// manifest is a file); keep the model total anyway.
			continue
		}
		m.kinds(c, hashes)
		m.visibility(c, cfg)
		m.markers(c, hashes)
		c.Name = componentName(c)
		if c.State == componentUnread {
			reason := "manifest unread: kind unknown"
			c.Reason = &reason
		}
		if c.State == componentUnassigned {
			reason := "files under no package manifest Graphvein reads" + foundNotRead(c.unreadManifests)
			c.Reason = &reason
		}
		if c.State == componentService {
			reason := "no package manifest Graphvein reads" + foundNotRead(c.unreadManifests) + "; " + serviceWords(c.services) + " builds from this folder"
			c.Reason = &reason
		}
		sort.Strings(c.Rows)
	}
	if top := m.components["."]; top != nil && len(m.components) == 1 && top.State == componentUnassigned {
		top.Name = rd.repo
	}
	runs, err := rd.runs()
	if err != nil {
		return nil, err
	}
	if known, reason := factsKnown(latestRun(runs), firstStartsVersion); !known {
		m.startsUnread = noStarts
		if reason == reasonBeforePass {
			m.startsUnread = indexAgain
		}
	}
	if err := m.unreadRouters(rd); err != nil {
		return nil, err
	}
	if err := m.readSigns(rd); err != nil {
		return nil, err
	}
	m.roles(hashes)
	m.inside()
	m.unmappedServices()
	m.ingress()
	return m, nil
}

// assignComponents reads the components and the component of every file,
// without what the components hold (their kinds, names and markers): all a
// node's chain needs, from the manifests, the Compose services and the file
// list instead of every route, call and table. It also returns the file
// hashes it read.
func assignComponents(rd *reader, cfg config.Config) (*archModel, map[string]string, error) {
	hashes, err := rd.fileHashes()
	if err != nil {
		return nil, nil, err
	}
	pkgs, err := rd.nodes("package")
	if err != nil {
		return nil, nil, err
	}
	unread, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{packages.UnreadCode}, nil)
	if err != nil {
		return nil, nil, err
	}
	m := &archModel{tests: cfg.Tests, docs: cfg.Docs, components: map[string]*archComponent{}, fileOf: map[string]string{}, testFile: map[string]bool{}, manifests: "read", nodesByKind: map[string][]contract.Node{}}
	if m.nodesByKind[identity.KindCompose], err = rd.nodes(identity.KindCompose); err != nil {
		return nil, nil, err
	}
	for p := range hashes {
		m.files = append(m.files, p)
		m.testFile[p] = testscope.Classify(p, cfg.Tests) == testscope.Test
	}
	sort.Strings(m.files)
	component := func(dir string) *archComponent {
		c, ok := m.components[dir]
		if !ok {
			c = &archComponent{ID: dir, Directory: dir, Manifests: []archManifest{}, Kinds: []string{}, Frameworks: []string{}, Rows: []string{}, Markers: []archMarker{}, dependencies: map[string][]string{}}
			m.components[dir] = c
		}
		return c
	}
	for _, n := range pkgs {
		dir := path.Dir(n.File)
		c := component(dir)
		c.State = componentRead
		c.packages = append(c.packages, n)
		id, file := n.Identity, n.File
		mf := archManifest{File: file, Package: &id, Ecosystem: stringAttr(n, "ecosystem"), Name: stringAttr(n, "name")}
		c.Manifests = append(c.Manifests, mf)
		for _, dep := range stringList(n.Attributes["dependencies"]) {
			c.dependencies[dep] = append(c.dependencies[dep], file)
		}
	}
	for _, d := range unread {
		if _, stored := hashes[d.File]; !stored {
			continue
		}
		tagRow("CM-U1")
		c := component(path.Dir(d.File))
		if c.State == "" {
			c.State = componentUnread
		}
		reason := d.Message
		c.Manifests = append(c.Manifests, archManifest{File: d.File, Unread: &reason})
	}
	if len(pkgs) == 0 && len(unread) == 0 {
		// No manifest stated at all: an index from before the package pass
		// or an indexer that does not read manifests. Every manifest
		// directory is unread rather than guessed (CM-U1).
		for _, p := range m.files {
			if manifestBaseNames[path.Base(p)] {
				if m.manifests == "read" {
					notice := "this index states no package manifests; re-index with a Graphvein indexer that reads them"
					m.manifests, m.notice = "not_read", &notice
				}
				tagRow("CM-U1/stale")
				c := component(path.Dir(p))
				c.State = componentUnread
				reason := "manifest not read by this index (re-index to read manifests)"
				c.Manifests = append(c.Manifests, archManifest{File: p, Unread: &reason})
			}
		}
	}
	m.serviceComponents(component)
	// CM-A1: each file to the nearest enclosing component directory, else
	// the root (CM-R1).
	for _, p := range m.files {
		dir := path.Dir(p)
		for {
			if _, ok := m.components[dir]; ok {
				break
			}
			if dir == "." {
				break
			}
			dir = path.Dir(dir)
		}
		if _, ok := m.components[dir]; ok {
			tagRow("CM-A1")
		} else {
			tagRow("CM-R1")
			c := component(".")
			c.State = componentUnassigned
		}
		m.fileOf[p] = dir
		c := m.components[dir]
		if unreadManifestNames[path.Base(p)] {
			// Row FN-S7 (T124): a manifest the component reader does not
			// read, named in the component's reason.
			c.unreadManifests = append(c.unreadManifests, p)
		}
		c.Counts.Files++
		if m.testFile[p] {
			c.Counts.TestFiles++
		}
		for _, mf := range c.Manifests {
			if mf.File == p {
				c.Counts.Manifests++
				break
			}
		}
	}
	return m, hashes, nil
}

// unreadManifestNames are the build manifests the component reader does
// not read (rows CM-M1..CM-M7 read none of them) and the frameworks
// not-read pass reads as text (rows FN-M6..FN-M8, T124): a component whose
// reason says "no package manifest Graphvein reads" names them (row
// FN-S7).
var unreadManifestNames = map[string]bool{"composer.json": true}

// foundNotRead is the reason's part naming the unread manifests found in a
// component's files (row FN-S7): " (found shipping/pom.xml, not read)",
// at most three named; "" when there is none.
func foundNotRead(files []string) string {
	if len(files) == 0 {
		return ""
	}
	sort.Strings(files)
	shown := files
	if len(shown) > 3 {
		shown = shown[:3]
	}
	more := ""
	if n := len(files) - len(shown); n > 0 {
		more = fmt.Sprintf(" and %d more", n)
	}
	return " (found " + strings.Join(shown, ", ") + more + ", not read)"
}

// serviceComponents applies row CM-S1: the folder of a Compose service
// as the identity layer stores it (compose_identity `folder`: the build
// context, or the Dockerfile's folder when services share a context)
// becomes a component when it holds stored files and no CM-M or CM-U1
// component is at it or above it, so its files would otherwise fall to
// the CM-R1 root. The repository root is never such a component (the
// unassigned root stays what it is). It runs before CM-A1, so the folder's
// files, routes and calls belong to the service.
func (m *archModel) serviceComponents(component func(string) *archComponent) {
	claimed := func(dir string) bool {
		for {
			if _, ok := m.components[dir]; ok {
				return true
			}
			if dir == "." {
				return false
			}
			dir = path.Dir(dir)
		}
	}
	byFolder := map[string][]archService{}
	for _, n := range m.nodesByKind[identity.KindCompose] {
		folder, _ := n.Attributes["folder"].(string)
		name, _ := n.Attributes["service"].(string)
		if folder == "" || folder == "." || name == "" || claimed(folder) {
			continue
		}
		byFolder[folder] = append(byFolder[folder], archService{name: name, file: n.File})
	}
	for folder, services := range byFolder {
		prefix := folder + "/"
		i := sort.SearchStrings(m.files, prefix)
		if i == len(m.files) || !strings.HasPrefix(m.files[i], prefix) {
			// A folder with no stored file has nothing to hold.
			continue
		}
		tagRow("CM-S1")
		sort.Slice(services, func(i, j int) bool {
			if services[i].name != services[j].name {
				return services[i].name < services[j].name
			}
			return services[i].file < services[j].file
		})
		c := component(folder)
		c.State = componentService
		c.services = services
	}
}

// serviceWords names a CM-S1 component's services: "Compose service
// payment (docker-compose.yaml)", several joined.
func serviceWords(list []archService) string {
	var parts []string
	for _, s := range list {
		parts = append(parts, s.name+" ("+s.file+")")
	}
	word := "Compose service "
	if len(list) > 1 {
		word = "Compose services "
	}
	return word + strings.Join(parts, ", ")
}

// componentName is the package names joined, else the directory.
func componentName(c *archComponent) string {
	var names []string
	for _, mf := range c.Manifests {
		if mf.Name != nil {
			names = append(names, *mf.Name)
		}
	}
	names = distinct(names)
	if c.State == componentService {
		for _, s := range c.services {
			names = append(names, s.name)
		}
		return strings.Join(distinct(names), ", ")
	}
	switch {
	case c.State == componentUnassigned:
		return "unassigned"
	case len(names) > 0:
		return strings.Join(names, ", ")
	case c.Directory == ".":
		return "."
	}
	return path.Base(c.Directory)
}

// kinds applies rows CK1..CK11 and CKD.
func (m *archModel) kinds(c *archComponent, hashes map[string]string) {
	has := map[string]bool{}
	frameworks, procedureFrameworks := map[string]bool{}, map[string]bool{}
	// tauri are the record kinds of the component outside Electron.
	tauri, electronIPC := map[string]bool{}, false
	// inferred are the non-test CLI commands and MCP tools that hold only
	// under assumptions, by node kind (rows CK10 and CK11).
	inferred := map[string][]contract.Node{}
	for _, kind := range []string{"route", "client_call", "ipc_command", "ipc_call", rpc.KindProcedure, rpc.KindCall, "table", "cli_command", "mcp_tool"} {
		for _, n := range m.nodesByKind[kind] {
			if m.componentOfNode(n) != c.Directory {
				continue
			}
			test := n.Attributes["scope"] == "test"
			ofElectron := n.Attributes["framework"] == electron.Framework
			if !test && !ofElectron {
				tauri[kind] = true
			}
			electronIPC = electronIPC || !test && ofElectron
			if !test {
				switch kind {
				case "route":
					c.Counts.Routes++
					if f := stringAttr(n, "framework"); f != nil {
						frameworks[*f] = true
					}
				case "client_call", "ipc_call":
					switch {
					case statusOf(n) == "wrapper":
						c.Counts.WrapperCalls++
						if kind == "client_call" {
							c.Counts.ClientWrapperCalls++
						} else {
							c.Counts.IPCWrapperCalls++
						}
					case kind == "client_call":
						c.Counts.ClientCalls++
					default:
						c.Counts.IPCCalls++
					}
				case "ipc_command":
					c.Counts.IPCCommands++
				case rpc.KindProcedure:
					c.Counts.Procedures++
					if f := stringAttr(n, "framework"); f != nil {
						procedureFrameworks[frameworkname.Of(*f)] = true
					}
				case rpc.KindCall:
					c.Counts.ProcedureCalls++
				case "table":
					c.Counts.Tables++
				}
			}
			// CK8 and CK9 read fact records only: a command or tool that
			// holds only under assumptions (tier inferred, T104 design
			// record D2) never makes a component a command-line program
			// or an MCP server; CK10 and CK11 name such a kind as
			// inferred when no fact record holds it. A fact record with a
			// refinement (row EF-18) is a fact record.
			if (kind == "cli_command" || kind == "mcp_tool") && nodeTier(n) != tierFact {
				if !test {
					inferred[kind] = append(inferred[kind], n)
				}
				continue
			}
			// CK4 reads any table node; the others only non-test ones.
			if kind == "table" || !test {
				has[kind] = true
			}
		}
	}
	add := func(row, kind string) {
		tagRow(row)
		c.Rows = append(c.Rows, row)
		c.Kinds = append(c.Kinds, kind)
	}
	if c.State == componentUnread {
		// CM-U1: an unread manifest's directory has kind unknown.
		c.Kinds = append(c.Kinds, kindUnknown)
		return
	}
	if has["route"] {
		add("CK1", kindServer)
		for f := range frameworks {
			c.Frameworks = append(c.Frameworks, f)
		}
		sort.Strings(c.Frameworks)
	}
	if has[rpc.KindProcedure] {
		// CK13 (ADR 0104): remote procedures make a component a server too.
		if !has["route"] {
			add("CK13", kindServer)
		}
		c.ProcedureFrameworks = sortedKeys(procedureFrameworks)
	}
	switch {
	case electronIPC && (tauri["ipc_command"] || tauri["ipc_call"]):
		c.Counts.IPCFramework = "mixed"
	case electronIPC:
		c.Counts.IPCFramework = electron.Framework
	}
	if tauri["ipc_command"] {
		add("CK2", kindTauriCore)
	}
	// An Electron app sends messages to itself: they say nothing about its
	// kind (ADR 0155).
	if (has["client_call"] || tauri["ipc_call"] || has[rpc.KindCall]) && !has["route"] && !has[rpc.KindProcedure] {
		add("CK3", kindClient)
	}
	if has["table"] {
		add("CK4", kindSchemaSource)
	}
	if m.binary(c, hashes) {
		add("CK5", kindBinary)
	}
	if docsSite(c) {
		add("CK6", kindDocsSite)
	}
	// CK8 and CK9 (T104): command-line commands and MCP tools, next to
	// CK5's binary; several kinds may hold.
	if has["cli_command"] {
		add("CK8", kindCLI)
	}
	if has["mcp_tool"] {
		add("CK9", kindMCPServer)
	}
	// CK10 and CK11: a component whose commands (tools) are all inferred
	// has the kind only as inferred, apart from Kinds and Counts.
	if !has["cli_command"] && len(inferred["cli_command"]) > 0 {
		tagRow("CK10")
		c.Rows = append(c.Rows, "CK10")
		c.InferredKinds = append(c.InferredKinds, newInferredKind("CK10", kindCLI, inferred["cli_command"]))
	}
	if !has["mcp_tool"] && len(inferred["mcp_tool"]) > 0 {
		tagRow("CK11")
		c.Rows = append(c.Rows, "CK11")
		c.InferredKinds = append(c.InferredKinds, newInferredKind("CK11", kindMCPServer, inferred["mcp_tool"]))
	}
	switch {
	case len(c.Kinds) == 0 && c.State == componentUnassigned:
		// CK7 (review fix): the CM-R1 root holds files under no
		// manifest; it is no package, so it is never folded (CV3).
		add("CK7", kindUnassigned)
	case len(c.Kinds) == 0 && c.State == componentService:
		// CK12: a Compose service's folder whose code states no role is
		// a deploy service, never a folded library.
		add("CK12", kindDeployService)
	case len(c.Kinds) == 0:
		add("CKD", kindPackage)
	}
}

// newInferredKind is rows CK10 and CK11 over a component's inferred
// records of one kind: their count in words, the union of their
// assumptions (texts for a list of records: EA-2's names "the release
// that was read") and the weakest evidence band among them.
func newInferredKind(row, kind string, nodes []contract.Node) archInferredKind {
	out := archInferredKind{Kind: kind, Row: row, Tier: tierInferred, Records: len(nodes), Assumes: []string{}}
	var ids []string
	weakest, known := -1, true
	for _, n := range nodes {
		ids = append(ids, nodeAssumes(n)...)
		if kind == kindCLI && len(stringList(n.Attributes["path"])) == 0 {
			out.Programs++
		}
		band, count := nodeEvidence(n)
		if band == nil {
			known = false
			continue
		}
		rank := entrypoint.EvidenceRank(*band)
		c := 0
		if count != nil {
			c = *count
		}
		if rank > weakest || rank == weakest && out.Adjudicated != nil && c < *out.Adjudicated {
			weakest = rank
			b := *band
			out.Evidence, out.Adjudicated = &b, &c
		}
	}
	if !known || out.Evidence == nil {
		// A record without a band: the weakest band is not known.
		out.Evidence, out.Adjudicated = nil, nil
	} else {
		out.EvidenceLabel = entrypoint.EvidenceLabel(*out.Evidence, *out.Adjudicated)
	}
	out.Assumptions = assumptionDocs(ids, nil)
	if out.Assumptions == nil {
		out.Assumptions = []assumptionDoc{}
	}
	for _, a := range out.Assumptions {
		out.Assumes = append(out.Assumes, a.ID)
	}
	if kind == kindCLI {
		out.Commands = out.Records - out.Programs
		switch {
		case out.Programs == 0:
			out.Text = countWords(out.Commands, "command", "commands") + ", all inferred"
		case out.Commands == 0:
			out.Text = countWords(out.Programs, "program", "programs") + ", all inferred"
		default:
			out.Text = countWords(out.Programs, "program", "programs") + " with " + countWords(out.Commands, "command", "commands") + ", all inferred"
		}
	} else {
		out.Text = countWords(out.Records, "tool", "tools") + ", all inferred"
	}
	return out
}

// countWords is n with the singular or plural noun.
func countWords(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// binary is row CK5 over the component's package nodes and stored files.
func (m *archModel) binary(c *archComponent, hashes map[string]string) bool {
	for _, n := range c.packages {
		dir := path.Dir(n.File)
		prefix := ""
		if dir != "." {
			prefix = dir + "/"
		}
		switch n.Attributes["ecosystem"] {
		case "cargo":
			if len(stringList(n.Attributes["bins"])) > 0 {
				tagRow("CK5/cargo-bin")
				return true
			}
			if autobins, _ := n.Attributes["autobins"].(bool); autobins {
				if _, ok := hashes[prefix+"src/main.rs"]; ok {
					tagRow("CK5/cargo-main")
					return true
				}
				for p := range hashes {
					if path.Dir(p) == prefix+"src/bin" && strings.HasSuffix(p, ".rs") {
						tagRow("CK5/cargo-src-bin")
						return true
					}
				}
			}
		case "python":
			if len(stringList(n.Attributes["scripts"])) > 0 {
				tagRow("CK5/python-scripts")
				return true
			}
		case "npm":
			if len(stringList(n.Attributes["bins"])) > 0 {
				tagRow("CK5/npm-bin")
				return true
			}
		case "go":
			for _, f := range stringList(n.Attributes["main_files"]) {
				if _, ok := hashes[f]; ok {
					tagRow("CK5/go-main")
					return true
				}
			}
		}
	}
	return false
}

// docsSite is row CK6: an npm package declaring a docs generator.
func docsSite(c *archComponent) bool {
	for _, n := range c.packages {
		if n.Attributes["ecosystem"] != "npm" {
			continue
		}
		deps := stringList(n.Attributes["dependencies"])
		for _, g := range docsGenerators {
			if contains(deps, g) {
				return true
			}
		}
	}
	return false
}

// visibility applies rows CV1..CV4 and CVD, first match wins. CV1 reads
// the component's files other than its manifests: a manifest is never
// test scope, so "every file" would never hold.
func (m *archModel) visibility(c *archComponent, cfg config.Config) {
	hide := func(row, by string) {
		tagRow(row)
		c.Rows = append(c.Rows, row)
		c.Visibility = visibleHidden
		c.HiddenBy = &by
	}
	switch {
	case c.Counts.Files > c.Counts.Manifests && c.Counts.TestFiles == c.Counts.Files-c.Counts.Manifests:
		hide("CV1", "tests")
	case contains(c.Kinds, kindDocsSite) && !contains(c.Kinds, kindServer) && !contains(c.Kinds, kindBinary):
		// A program whose manifest also builds its documentation is no
		// documentation site.
		hide("CV2", "docs")
	case cfg.Architecture.HideGiven && hiddenByConfig(c.Directory, cfg.Architecture.Hide):
		hide("CV4", "configured")
	case len(c.Kinds) == 1 && c.Kinds[0] == kindPackage && len(c.InferredKinds) == 0:
		// A package with an inferred kind (CK10, CK11) is shown: its
		// card names the kind as inferred.
		tagRow("CV3")
		c.Rows = append(c.Rows, "CV3")
		c.Visibility = visibleFolded
	default:
		tagRow("CVD")
		c.Visibility = visibleShown
	}
}

// hiddenByConfig matches a component directory against architecture.hide.
func hiddenByConfig(dir string, rules testscope.Rules) bool {
	included, _ := rules.Match(dir + "/")
	return included
}

// markers applies rows CD1..CD4; CDD is every other directory (no marker).
func (m *archModel) markers(c *archComponent, hashes map[string]string) {
	prefix := ""
	if c.Directory != "." {
		prefix = c.Directory + "/"
	}
	for _, n := range m.nodesByKind["dockerfile"] {
		if path.Dir(n.File) == c.Directory {
			tagRow("CD1")
			c.Markers = append(c.Markers, archMarker{Kind: "dockerfile", Label: "Dockerfile " + n.File, File: n.File, Row: "CD1"})
		}
	}
	for _, p := range []string{prefix + "tauri.conf.json", prefix + "src-tauri/tauri.conf.json"} {
		if _, ok := hashes[p]; ok {
			tagRow("CD2")
			c.Markers = append(c.Markers, archMarker{Kind: "tauri_app", Label: "Tauri app", File: p, Row: "CD2"})
		}
	}
	for _, n := range m.nodesByKind["deploy_service"] {
		if mp := m.serviceMapping(n); mp.dir == c.Directory {
			tagRow(mp.tag)
			label := "compose service " + n.Name + " (" + n.File + ")"
			if mp.basis != "" {
				label += ", " + mp.basis
			}
			c.Markers = append(c.Markers, archMarker{Kind: "compose_service", Label: label, File: n.File, Row: mp.row, Basis: mp.basis})
		}
	}
	if len(c.Markers) == 0 {
		tagRow("CDD")
	}
}

// serviceComponent is the component a compose service maps to by rows
// CD3 and CD4 (internal/server/architecture_deploy.go), "" when none.
func (m *archModel) serviceComponent(n contract.Node) (string, string) {
	mp := m.serviceMapping(n)
	return mp.dir, mp.tag
}

// unmappedServices lists compose services CD3 and CD4 map to no component,
// with the reason.
func (m *archModel) unmappedServices() {
	for _, n := range m.nodesByKind["deploy_service"] {
		if mp := m.serviceMapping(n); mp.dir == "" {
			tagRow("CDD/service")
			m.unmapped = append(m.unmapped, archNotProven{Kind: "service_not_mapped", Row: "CD3", Text: "? not mapped: compose service " + n.Name + " (" + n.File + "): " + mp.reason, Count: 1,
				Service: n.Name, File: n.File, Reason: mp.reason, identity: n.Identity})
		}
	}
}

// GET /api/v0/architecture

type architectureResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	Scope      string   `json:"scope"`
	Manifests  string   `json:"manifests"`
	Notice     *string  `json:"notice"`
	// ParseFailed counts the files the run could not parse (T074): the
	// components, links and counts below miss their facts. Omitted when
	// zero; GET /api/v0/unread lists the files.
	ParseFailed int              `json:"parse_failed,omitempty"`
	Components  []*archComponent `json:"components"`
	Links       []*archLink      `json:"links"`
	Databases   []*archDatabase  `json:"databases"`
	// ExternalSystems are the CE9 cards, one per external host; omitted
	// when the repository's calls target none.
	ExternalSystems []*archExternal   `json:"external_systems,omitempty"`
	Stubs           []archStub        `json:"stubs"`
	Ghosts          []archGhost       `json:"ghosts"`
	Documents       []archDocuments   `json:"documents"`
	Hidden          archHidden        `json:"hidden"`
	NotDrawn        map[string]int    `json:"not_drawn"`
	NotProven       []archNotProven   `json:"not_proven"`
	Libraries       archLibrariesCard `json:"libraries"`
	// Layers are the layers of the map from top to bottom (rows CL),
	// Services the databases, queues and gateways Compose files start from an
	// image (row CR-D2), Declared the dependencies files declare without a
	// stored link (row CE12). Folders is the inside of a repository of one
	// component (row CL-F).
	Layers   []archLayer        `json:"layers"`
	Services []*archServiceCard `json:"services"`
	Declared []*archDeclared    `json:"declared"`
	Folders  *archFolders       `json:"folders,omitempty"`
	// FrameworksNotRead are the frameworks the manifests declare and no
	// reader reads, counts only (T084, ADR 0095, rows FN-S1..FN-S5).
	FrameworksNotRead archNotRead `json:"frameworks_not_read"`
	// Project is the link pass's view in project mode (serve --project,
	// row CE8); absent on a single-repository server.
	Project           *archProjectDoc `json:"project,omitempty"`
	*assumptionPlaces                 // of the members' links
}

// archHidden is the Hidden note: what default visibility leaves out.
type archHidden struct {
	TestComponents       int            `json:"test_components"`
	DocsComponents       int            `json:"docs_components"`
	ConfiguredComponents int            `json:"configured_components"`
	TestEdges            map[string]int `json:"test_edges"`
}

// archLibrariesCard is the folded "Workspace libraries (n)" card (CV3, AG4).
type archLibrariesCard struct {
	Components []string `json:"components"`
	LinksIn    int      `json:"links_in"`
	LinksOut   int      `json:"links_out"`
}

// archNotProven is one entry of the Not proven list.
type archNotProven struct {
	Kind      string `json:"kind"`
	Row       string `json:"row"`
	Component string `json:"component,omitempty"`
	Text      string `json:"text"`
	Count     int    `json:"count"`
	// Service, File and Reason name a compose service entry
	// (service_not_mapped) so a client can group them; Database is the
	// database card of a may_also_use entry, and for a service_not_mapped
	// entry the card AE2 ties the service's database image to (the service
	// maps to no component, but its image is on that card).
	Service  string `json:"service,omitempty"`
	File     string `json:"file,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Database string `json:"database,omitempty"`

	identity string
}

func archScopeParam(q url.Values) (string, error) {
	v, present, err := param(q, "scope")
	if err != nil || !present {
		return scopeProduction, err
	}
	if v == scopeProduction || v == scopeAll {
		return v, nil
	}
	return "", badRequest("scope must be production or all, not %q", v)
}

func computeArchitecture(h *apiHandler, q url.Values) (readFunc, error) {
	scope, err := archScopeParam(q)
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		r, err := h.architecture(ctx, rd, runs, scope, editor, false)
		if err != nil {
			return nil, err
		}
		return r.answer, nil
	}, nil
}

// architectureRead is one repository's answer with what the answer for a
// whole project joins across repositories.
type architectureRead struct {
	answer architectureResponse
	model  *archModel
	graph  *archGraph
	links  *archProjectIn
	needs  []composeNeed
}

// architecture reads one repository's answer. whole leaves its folders out:
// a whole project shows the repository as one card.
func (h *apiHandler) architecture(ctx context.Context, rd *reader, runs []store.Run, scope string, editor *editorChoice, whole bool) (*architectureRead, error) {
	cfg, err := h.opt.loadConfig()
	if err != nil {
		return nil, badRequest("reading graphvein.yaml: %v", err)
	}
	if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
		return nil, err
	}
	m, err := buildComponents(rd, cfg)
	if err != nil {
		return nil, err
	}
	if !whole && m.onlyComponent() != "" {
		// Its folders read the same edges again (row CL-F).
		rd = rd.keepingEdges()
	}
	px, err := h.opt.project.archProject(ctx, h.opt.Repository)
	if err != nil {
		return nil, err
	}
	g, err := buildLinks(rd, m, scope, px)
	if err != nil {
		return nil, err
	}
	setUsedPackages(m, g.links)
	setClientLayer(m, g.links)
	services, serviceOf := m.serviceCards()
	declared, needs := m.declaredDependencies(serviceOf, services, g.links)
	out := architectureResponse{Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope, Manifests: m.manifests, Notice: m.notice,
		Components: []*archComponent{}, Links: g.links, Databases: g.databases, ExternalSystems: g.externals, Stubs: g.stubs, Ghosts: g.ghosts, Documents: g.documents,
		Hidden: archHidden{TestEdges: g.testEdges}, NotDrawn: g.notDrawn, NotProven: []archNotProven{}, Libraries: archLibrariesCard{Components: []string{}},
		Layers: archLayers, Services: services, Declared: declared}
	if out.FrameworksNotRead, err = readNotRead(rd, out.Index, cfg.Tests, scope); err != nil {
		return nil, err
	}
	for _, dir := range m.order {
		c := m.components[dir]
		if c.Counts.Files == 0 {
			continue
		}
		out.Components = append(out.Components, c)
		if c.HiddenBy != nil {
			switch *c.HiddenBy {
			case "tests":
				out.Hidden.TestComponents++
			case "docs":
				out.Hidden.DocsComponents++
			case "configured":
				out.Hidden.ConfiguredComponents++
			}
		}
		if c.State == componentUnread {
			out.NotProven = append(out.NotProven, archNotProven{Kind: "component_unread", Row: "CM-U1", Component: dir, Text: "kind unknown: manifest unread", Count: 1})
		}
		if c.Visibility == visibleFolded {
			out.Libraries.Components = append(out.Libraries.Components, dir)
		}
	}
	for _, l := range g.links {
		if l.Family != familyInProcess {
			continue
		}
		src, dst := m.components[l.Source], m.components[l.Target]
		if src.Visibility == visibleFolded && dst.Visibility != visibleFolded {
			out.Libraries.LinksOut += l.Count
			out.Libraries.LinksIn += l.BackCount
		}
		if dst.Visibility == visibleFolded && src.Visibility != visibleFolded {
			out.Libraries.LinksIn += l.Count
			out.Libraries.LinksOut += l.BackCount
		}
	}
	if px != nil {
		out.Project = px.doc
	}
	if out.ParseFailed, err = parseFailedFiles(ctx, rd.s, rd.repo); err != nil {
		return nil, err
	}
	for _, np := range g.notProven {
		if np.Kind != "database_not_tied" {
			// Such a database stands on the map as its own card (CR-D2).
			out.NotProven = append(out.NotProven, np)
		}
	}
	if len(g.externals) > 0 {
		tagRow("CL-6")
	}
	for _, np := range m.unmapped {
		if np.Kind == "service_not_mapped" {
			np.Database = m.tiedTo[np.identity]
		}
		out.NotProven = append(out.NotProven, onMap([]archNotProven{np}, serviceOf)...)
	}
	if !whole {
		if out.Folders, err = buildFolders(rd, m, cfg, scope, func() (*archProjectIn, error) { return h.opt.project.archProject(ctx, h.opt.Repository) }); err != nil {
			return nil, err
		}
	}
	var assumed [][]clients.LinkAssumption
	for _, l := range g.links {
		for _, member := range l.Members {
			assumed = append(assumed, member.Assumptions)
		}
	}
	if out.assumptionPlaces, err = h.assumptionPlaces(rd, editor, assumed); err != nil {
		return nil, err
	}
	return &architectureRead{answer: out, model: m, graph: g, links: px, needs: needs}, nil
}

// GET /api/v0/architecture/component

type componentResponse struct {
	APIVersion int               `json:"api_version"`
	Repository string            `json:"repository"`
	Index      *lastRun          `json:"index"`
	Component  *archComponent    `json:"component"`
	Files      []componentFile   `json:"files"`
	Routes     []presentedNode   `json:"routes"`
	Calls      []presentedNode   `json:"calls"`
	Commands   []presentedNode   `json:"commands"`
	Procedures []presentedNode   `json:"procedures"`
	Tables     []presentedNode   `json:"tables"`
	Unlinked   map[string]int    `json:"unlinked"`
	External   []componentExtern `json:"external_packages"`
}

type componentFile struct {
	Path string `json:"path"`
	Test bool   `json:"test"`
}

// componentExtern is one imported external package (O2 (a): the list
// behind the component's single stub).
type componentExtern struct {
	Identity  string `json:"identity"`
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Imports   int    `json:"imports"`
}

func computeArchitectureComponent(h *apiHandler, q url.Values) (readFunc, error) {
	id, present, err := param(q, "id")
	if err != nil {
		return nil, err
	}
	if !present || id == "" {
		return nil, badRequest("parameter id is required: a component directory")
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		cfg, err := h.opt.loadConfig()
		if err != nil {
			return nil, badRequest("reading graphvein.yaml: %v", err)
		}
		if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
			return nil, err
		}
		m, err := buildComponents(rd, cfg)
		if err != nil {
			return nil, err
		}
		c, ok := m.components[id]
		if !ok || c.Counts.Files == 0 {
			// A folder of a repository with one component (row CL-F).
			fm, _, err := folderModel(rd, m, cfg)
			if err != nil {
				return nil, err
			}
			if fm != nil {
				if c, ok = fm.components[id]; ok {
					m = fm
				}
			}
		}
		if !ok || c.Counts.Files == 0 {
			return nil, &apiError{404, "not_found", "no component " + id}
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		out := componentResponse{Repository: h.opt.Repository, Index: indexOf(runs), Component: c, Files: []componentFile{},
			Routes: []presentedNode{}, Calls: []presentedNode{}, Commands: []presentedNode{}, Procedures: []presentedNode{}, Tables: []presentedNode{}, Unlinked: map[string]int{}, External: []componentExtern{}}
		for _, f := range m.files {
			if m.fileOf[f] == id {
				out.Files = append(out.Files, componentFile{Path: f, Test: m.testFile[f]})
			}
		}
		lists := map[string]*[]presentedNode{"route": &out.Routes, "client_call": &out.Calls, "ipc_call": &out.Calls, "ipc_command": &out.Commands, rpc.KindProcedure: &out.Procedures, rpc.KindCall: &out.Calls, "table": &out.Tables}
		for _, kind := range []string{"route", "client_call", "ipc_call", rpc.KindCall, "ipc_command", rpc.KindProcedure, "table"} {
			nodes := m.nodesByKind[kind]
			sort.Slice(nodes, func(i, j int) bool { return lessBySite(nodes[i], nodes[j]) })
			for _, n := range nodes {
				if m.componentOfNode(n) != id {
					continue
				}
				*lists[kind] = append(*lists[kind], p.node(n))
				if (kind == "client_call" || kind == "ipc_call" || kind == rpc.KindCall) && n.Attributes["scope"] != "test" && unlinkedStatus(n) {
					out.Unlinked[statusOf(n)]++
				}
			}
		}
		ext, err := externalImports(rd, m, scopeProduction, nil)
		if err != nil {
			return nil, err
		}
		out.External = ext[id]
		if out.External == nil {
			out.External = []componentExtern{}
		}
		return out, nil
	}, nil
}
