// Package routeservice names the service a stored file belongs to: the
// one rule every view, the generated OpenAPI documents, "try it" and the
// MCP tools share (ADR 0116, docs/contract/claims/route-services.md, rows
// RS-1..RS-20; Rows lists them and a test keeps the two 1:1).
//
// A service is a Compose service whose build folder the identity layer
// stored (compose_identity `folder`, ADR 0107). Nothing is inferred from a
// folder's name: a file no single service folder holds has no known
// service, and is grouped by its application folder instead, always
// labelled as a folder.
package routeservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/store"
)

// Selector values besides a service's key.
const (
	// FolderPrefix starts the key of an application folder whose service is
	// not known (row RS-7). A Compose service name holds no colon, so a
	// folder's key never equals a service's.
	FolderPrefix = "folder:"
	// NotKnown selects every file whose service is not known (row RS-10).
	NotKnown = FolderPrefix + "*"
)

// Rules a service is known by: the identity layer's folder rules
// (`folder_rule`, rows RS-1, RS-2) and the user's declaration.
const (
	RuleContext    = "context"
	RuleDockerfile = "dockerfile"
	// RuleDeclared is a service only graphvein.yaml names (row RS-11).
	RuleDeclared = "declared"
)

// AssumptionDockerfile is the assumption of row RS-2, from the identity
// contract.
const AssumptionDockerfile = "SI-V7"

// Row is one row of the claim contract; Test is the test that checks it.
type Row struct{ ID, Topic, Test string }

// Rows is the claim contract in table order.
var Rows = []Row{
	{"RS-1", "build context", "TestOwner"},
	{"RS-2", "Dockerfile folder", "TestOwner"},
	{"RS-3", "deepest folder", "TestOwner"},
	{"RS-4", "several names for one folder", "TestOwner"},
	{"RS-5", "repository root", "TestOwner"},
	{"RS-6", "one name for several folders", "TestOwner"},
	{"RS-7", "application folder by manifest", "TestOwner"},
	{"RS-8", "application folder without a manifest", "TestOwner"},
	{"RS-9", "when services are shown", "TestSeveral"},
	{"RS-10", "selecting", "TestSelect"},
	{"RS-11", "declared by you", "TestDeclared"},
	{"RS-12", "declaration that agrees with Compose or decides between its names", "TestDeclared"},
	{"RS-13", "declaration that contradicts Compose", "TestDeclared"},
	{"RS-14", "declared name another service has", "TestDeclared"},
	{"RS-15", "declaration of a folder that is not in the index", "TestDeclared"},
	{"RS-16", "identity of a service", "TestIdentity"},
	{"RS-17", "where a service can be named", "TestIdentity"},
	{"RS-18", "addresses of a service", "TestNamed"},
	{"RS-19", "addresses offered", "server TestServiceLinks"},
	{"RS-20", "what an address changes", "server TestServiceLinks"},
	{"RS-21", "one route in two places", "server TestNameTwins"},
	{"D", "everything else", "TestOwner"},
}

// Assumption is a named assumption with its text.
type Assumption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Owner is the service a file belongs to, or its application folder when
// the service is not known.
type Owner struct {
	// Key names the owner in requests and links: the service's name
	// (name@folder when several services have the name), or folder:<dir>.
	Key string `json:"key"`
	// ID is the owner's identity: what it is and which code that covers
	// (row RS-16), compose:cart@cart or folder:legacy@legacy,legacy/admin.
	// Addresses, auth, grants and typed values belong to it, never to the
	// name: another service that takes the name, or an application that
	// joins the folder, makes another ID. "" for a folder whose service is
	// not known while the map has no production routes (CoverRoutes).
	ID string `json:"id,omitempty"`
	// Label is what a view shows: the service's name, or the folder with a
	// trailing slash.
	Label string `json:"label"`
	// Name is a known service's Compose name.
	Name  string `json:"name,omitempty"`
	Known bool   `json:"known"`
	// Folder is the service's build folder, or the application folder ("."
	// for the repository root).
	Folder string `json:"folder"`
	// Rule, File, Line and Assumption are the evidence of a known service:
	// the folder rule and the Compose file that declares it.
	Rule       string      `json:"rule,omitempty"`
	File       string      `json:"file,omitempty"`
	Line       int         `json:"line,omitempty"`
	Assumption *Assumption `json:"assumption,omitempty"`
	// Service is the reference of a known service: compose:<service>, what
	// a declaration chose (kubernetes:<namespace>/<name>), or the free name.
	Service string `json:"service,omitempty"`
	// Folders lists every folder of a service that has several.
	Folders []string `json:"folders,omitempty"`
	// Declared are the declarations of graphvein.yaml behind the owner:
	// "declared by you".
	Declared []Declared `json:"declared,omitempty"`
	// Conflict is set, with Declared, on a folder whose declaration names
	// another service than Compose does: neither is picked (row RS-13).
	Conflict []ComposeName `json:"conflict,omitempty"`
}

// Declared is one services.folders entry of graphvein.yaml.
type Declared struct {
	Folder  string `json:"folder"`
	Service string `json:"service"`
	// Addresses are the hosts and ports calls to the service are linked by
	// (row RS-18).
	Addresses []string `json:"addresses,omitempty"`
	Line      int      `json:"line"`
}

// Name is the declared name.
func (d Declared) Name() string { return config.ServiceRefName(d.Service) }

// ComposeName is a service name Compose gives a folder.
type ComposeName struct {
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Map answers which service a file belongs to, for one repository.
type Map struct {
	// folders holds the owner of each claimed folder; nil where the folder
	// does not name one service, an owner that is not known where a
	// declaration contradicts Compose.
	folders map[string]*Owner
	known   int
	stored  map[string]bool
	// sources is every Compose service and declaration the map was built
	// from (Sources).
	sources []string
	// cover are the folders that directly hold the production routes of
	// each owner whose service is not known, by key; nil before
	// CoverRoutes.
	cover map[string][]string
	mu    sync.Mutex // guards cache and cover
	cache map[string]Owner
}

// claim is one compose_identity node's statement about a folder.
type claim struct {
	folder, name, rule, file, dockerfile, context string
	line                                          int
	files                                         []any
	extends, extendsFile                          string
	extendsUnread                                 bool
}

// service is one service while the map is built: a Compose service with a
// folder of its own, a declared one, or both.
type service struct {
	compose  *claim
	ref      string
	name     string
	declared []Declared
}

// New builds the map from the stored compose_identity nodes and the
// declarations of graphvein.yaml. files are the stored file paths, read
// only for the application folders of files without a known service.
func New(compose []contract.Node, files []string, declared []config.ServiceFolder) *Map {
	m := &Map{folders: map[string]*Owner{}, stored: map[string]bool{}, cache: map[string]Owner{}}
	for _, f := range files {
		m.stored[f] = true
	}
	byFolder := map[string][]claim{}
	var claims []claim
	for _, n := range compose {
		c := claim{file: n.File}
		c.name, _ = n.Attributes["service"].(string)
		c.folder, _ = n.Attributes["folder"].(string)
		c.rule, _ = n.Attributes["folder_rule"].(string)
		c.dockerfile, _ = n.Attributes["build_dockerfile"].(string)
		c.context, _ = n.Attributes["build_context"].(string)
		if n.Span != nil {
			c.line = n.Span.StartLine
		}
		c.files, _ = n.Attributes["files"].([]any)
		c.extends, _ = n.Attributes["extends"].(string)
		c.extendsFile, _ = n.Attributes["extends_file"].(string)
		c.extendsUnread, _ = n.Attributes["extends_file_unread"].(bool)
		m.sources = append(m.sources, fmt.Sprintf("%q %q %q %q %q %q", n.File, c.name, c.folder, c.rule, c.context, c.extends))
		if c.folder == "" {
			// Services that share a build folder without a folder of their
			// own still say that several services are built there (RS-4).
			c.folder, c.rule = c.context, ""
		}
		claims = append(claims, c)
	}
	for _, d := range declared {
		m.sources = append(m.sources, fmt.Sprintf("declared %q %q", d.Folder, d.Service))
	}
	sort.Strings(m.sources)
	for _, c := range append(claims, extended(claims)...) {
		if c.name == "" || c.folder == "" || c.folder == "." {
			continue // RS-5: the whole repository is no service's folder
		}
		byFolder[c.folder] = append(byFolder[c.folder], c)
	}
	owned := map[string]*service{} // folder -> its one service
	var folders []string
	for folder := range byFolder {
		folders = append(folders, folder)
	}
	sort.Strings(folders)
	for _, folder := range folders {
		if c := single(byFolder[folder]); c != nil {
			owned[folder] = &service{compose: c, ref: config.ServiceCompose + c.name, name: c.name}
		} else {
			m.folders[folder] = nil
		}
	}
	composeNamed := map[string][]*service{}
	for _, folder := range folders {
		if s := owned[folder]; s != nil {
			composeNamed[s.name] = append(composeNamed[s.name], s)
		}
	}
	byRef := map[string]*service{}
	for _, d := range declared {
		entry := Declared{Folder: d.Folder, Service: d.Service, Addresses: d.Addresses, Line: d.Line}
		claims := byFolder[d.Folder]
		named := false
		for _, c := range claims {
			named = named || c.name == d.Name()
		}
		switch {
		case len(claims) > 0 && !named:
			// RS-13: both are shown and the folder has no single service.
			delete(owned, d.Folder)
			m.folders[d.Folder] = &Owner{Key: FolderPrefix + d.Folder, Label: folderLabel(d.Folder), Folder: d.Folder, Declared: []Declared{entry}, Conflict: conflictOf(claims)}
		case len(claims) > 0 && owned[d.Folder] != nil:
			owned[d.Folder].declared = append(owned[d.Folder].declared, entry) // both say the same
		default:
			// RS-11, RS-12: a folder no service had, or whose several names
			// the declaration decides.
			s := byRef[d.Service]
			if s == nil && strings.HasPrefix(d.Service, config.ServiceCompose) && len(composeNamed[d.Name()]) == 1 {
				s = composeNamed[d.Name()][0]
			}
			if s == nil {
				s = &service{ref: d.Service, name: d.Name()}
			}
			byRef[d.Service] = s
			s.declared = append(s.declared, entry)
			owned[d.Folder] = s
		}
	}
	m.name(owned)
	return m
}

// extended are the claims of services with `extends`: such a service
// inherits the build of the service it names, so it is built from that
// service's folder too (RS-4). Without a file it names a service of its own
// project; a file that does not resolve may be any.
func extended(claims []claim) []claim {
	inProject := func(c, from claim) bool {
		if from.extendsUnread {
			return true
		}
		want := from.extendsFile
		if want == "" {
			want = from.file
		}
		if c.file == want {
			return true
		}
		for _, f := range c.files {
			if f == want {
				return true
			}
		}
		return false
	}
	var out []claim
	for _, start := range claims {
		seen := map[int]bool{}
		for queue := []claim{start}; len(queue) > 0; queue = queue[1:] {
			from := queue[0]
			if from.extends == "" {
				continue
			}
			for i, c := range claims {
				if seen[i] || c.name != from.extends || !inProject(c, from) {
					continue
				}
				seen[i] = true
				if c.folder != "" {
					out = append(out, claim{folder: c.folder, name: start.name, file: start.file, line: start.line})
				}
				queue = append(queue, c)
			}
		}
	}
	return out
}

// single is the one service that claims name for their folder, or nil
// (RS-4).
func single(claims []claim) *claim {
	sort.Slice(claims, func(i, j int) bool {
		a, b := claims[i], claims[j]
		if a.rule != b.rule {
			return ruleRank(a.rule) < ruleRank(b.rule)
		}
		if x, y := strings.Count(a.file, "/"), strings.Count(b.file, "/"); x != y {
			return x < y // the Compose file nearest the root is named
		}
		if a.file != b.file {
			return a.file < b.file
		}
		return a.line < b.line
	})
	first := claims[0]
	if first.rule != RuleContext && first.rule != RuleDockerfile {
		return nil
	}
	for _, c := range claims {
		if c.name != first.name || !validName(c.name) {
			return nil
		}
	}
	return &first
}

// conflictOf names what Compose says about a folder.
func conflictOf(claims []claim) []ComposeName {
	var out []ComposeName
	seen := map[string]bool{}
	for _, c := range claims {
		if !seen[c.name] {
			seen[c.name] = true
			out = append(out, ComposeName{Name: c.name, File: c.file, Line: c.line})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// name gives every service its key and label (RS-6, RS-14) and fills the
// folders.
func (m *Map) name(owned map[string]*service) {
	folders := map[*service][]string{}
	for folder, s := range owned {
		folders[s] = append(folders[s], folder)
	}
	alike := map[string]int{}
	for s := range folders {
		alike[s.name]++
	}
	for s, list := range folders {
		sort.Strings(list)
		o := &Owner{Key: s.name, Label: s.name, Name: s.name, Service: s.ref, Known: true, Folder: list[0], Declared: s.declared}
		if c := s.compose; c != nil {
			o.Folder, o.Rule, o.File, o.Line = c.folder, c.rule, c.file, c.line
			if c.rule == RuleDockerfile {
				o.Assumption = &Assumption{ID: AssumptionDockerfile, Text: fmt.Sprintf(
					"service %s is built from the folder of its Dockerfile %s (its build context %s is shared with other services)", c.name, c.dockerfile, c.context)}
			}
		} else {
			o.Rule, o.File, o.Line = RuleDeclared, config.File, s.declared[0].Line
		}
		if len(list) > 1 {
			o.Folders = list
		}
		if alike[s.name] > 1 {
			// Services of one name keep apart, and none keeps the plain
			// name: it then selects nobody.
			o.Label = s.name + " (" + folderLabel(o.Folder) + ")"
			o.Key = s.name + "@" + o.Folder
		}
		m.known++
		for _, folder := range list {
			m.folders[folder] = o
		}
	}
	for s, list := range folders {
		// What was taken out of the service's folders is part of what it
		// covers: when that ends, its files join the service.
		var without []string
		for folder := range m.folders {
			if owned[folder] != s && inside(folder, list) {
				without = append(without, folder)
			}
		}
		sort.Strings(without)
		m.folders[list[0]].ID = identityOf(s.ref, list, without)
	}
}

// inside reports that folder is below one of list.
func inside(folder string, list []string) bool {
	for _, f := range list {
		if folder != f && (f == "." || strings.HasPrefix(folder, f+"/")) {
			return true
		}
	}
	return false
}

// CoverRoutes tells the map the files of the repository's production
// routes, which the identities of folders whose service is not known are
// made of (row RS-16).
func (m *Map) CoverRoutes(files []string) {
	cover, seen := map[string][]string{}, map[string]bool{}
	for _, f := range files {
		if o := m.Of(f); !o.Known && !seen[path.Dir(f)] {
			seen[path.Dir(f)] = true
			cover[o.Key] = append(cover[o.Key], path.Dir(f))
		}
	}
	for _, dirs := range cover {
		sort.Strings(dirs)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cover, m.cache = cover, map[string]Owner{}
}

// identityOf is RS-16: the reference, "@", the folders covered and, after
// "!", the folders inside them that are not (each sorted). The separators
// inside a folder are percent-encoded, so two owners never have one
// identity.
func identityOf(ref string, folders, without []string) string {
	id := ref + "@" + folderList(folders)
	if len(without) > 0 {
		id += "!" + folderList(without)
	}
	return id
}

// maxFolderList is the longest list an identity spells out; a longer one
// is its length and a digest.
const maxFolderList = 160

func folderList(folders []string) string {
	enc := make([]string, len(folders))
	for i, f := range folders {
		enc[i] = folderEncoder.Replace(f)
	}
	list := strings.Join(enc, ",")
	if len(list) <= maxFolderList {
		return list
	}
	sum := sha256.Sum256([]byte(list))
	return fmt.Sprintf("#%d-folders-%s", len(folders), hex.EncodeToString(sum[:16]))
}

var (
	folderEncoder = strings.NewReplacer("%", "%25", ",", "%2C", "@", "%40", "!", "%21", "#", "%23")
	folderDecoder = strings.NewReplacer("%2C", ",", "%40", "@", "%21", "!", "%23", "#", "%25", "%")
)

// IdentityName is the name an identity (or a bare name) was given for: the
// service's name, or the folder with a trailing slash.
func IdentityName(id string) string {
	ref, _, _ := strings.Cut(id, "@")
	if dir, ok := strings.CutPrefix(ref, FolderPrefix); ok {
		return folderLabel(folderDecoder.Replace(dir))
	}
	return config.ServiceRefName(ref)
}

// Related reports that id, an identity (or a bare name) that is no
// service's now, may have been given for o: the same name, or a folder in
// common. It only decides what is offered for confirmation (row RS-16).
func Related(id string, o Owner) bool {
	folders := []string{}
	ref, list, listed := strings.Cut(id, "@")
	if dir, ok := strings.CutPrefix(ref, FolderPrefix); ok {
		folders = append(folders, folderDecoder.Replace(dir))
	} else if o.Known && config.ServiceRefName(ref) == o.Name {
		return true
	}
	if list, _, _ = strings.Cut(list, "!"); listed && !strings.HasPrefix(list, "#") {
		for _, f := range strings.Split(list, ",") {
			folders = append(folders, folderDecoder.Replace(f))
		}
	}
	own := o.Folders
	if len(own) == 0 {
		own = []string{o.Folder}
	}
	for _, a := range folders {
		for _, b := range own {
			if a == b {
				return true
			}
		}
	}
	return false
}

// Sources names everything that says which service a route of files belongs
// to: every Compose service with its folders, every declaration, and the
// identities of the routes' owners. What a user grants for the services
// ends when it changes (try-it row TI-55).
func (m *Map) Sources(files []string) string {
	m.CoverRoutes(files)
	out := append([]string{}, m.sources...)
	for _, c := range m.Counts(files) {
		out = append(out, "owner "+c.ID)
	}
	return strings.Join(out, "\n")
}

func ruleRank(rule string) int {
	switch rule {
	case RuleContext:
		return 0
	case RuleDockerfile:
		return 1
	}
	return 2
}

// validName reports a name Compose accepts ([a-zA-Z0-9._-]+).
func validName(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return s != ""
}

// Read reads the map of repository from s. The file list is read only when
// at least two services have a folder: with fewer, no view shows services
// (RS-9) and nothing asks for a folder.
func Read(ctx context.Context, s store.Store, repository string, declared []config.ServiceFolder) (*Map, error) {
	compose, err := s.Nodes(ctx, repository, store.Query{Kind: identity.KindCompose})
	if err != nil {
		return nil, fmt.Errorf("reading %s nodes: %w", identity.KindCompose, err)
	}
	m := New(compose, nil, declared)
	if !m.Possible() {
		return m, nil
	}
	return m, m.ReadFiles(ctx, s, repository)
}

// ReadFiles reads the stored file list, which the application folders of
// files without a known service need, for a caller that asks for them
// where Read left it out.
func (m *Map) ReadFiles(ctx context.Context, s store.Store, repository string) error {
	hashes, err := s.FileHashes(ctx, repository)
	if err != nil {
		return fmt.Errorf("reading file hashes: %w", err)
	}
	for f := range hashes {
		m.stored[f] = true
	}
	return nil
}

// Possible reports that at least two services have a folder of their own,
// the least RS-9 needs whatever the routes are.
func (m *Map) Possible() bool { return m != nil && m.known >= 2 }

// Of returns the owner of file (rows RS-1..RS-8).
func (m *Map) Of(file string) Owner {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o, ok := m.cache[file]; ok {
		return o
	}
	o := m.owner(file)
	m.cache[file] = o
	return o
}

func (m *Map) owner(file string) Owner {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if o, claimed := m.folders[dir]; claimed {
			if o != nil && !o.Known {
				return m.covered(*o)
			}
			if o != nil {
				return *o
			}
			break // RS-4: the deepest folder names no single service
		}
		if dir == "." || dir == "/" {
			break
		}
	}
	root, _ := SourceRoot(file, m.stored)
	return m.covered(folderOwner(root))
}

// covered gives an owner whose service is not known its identity; the
// caller holds mu.
func (m *Map) covered(o Owner) Owner {
	if m.cover != nil {
		o.ID = identityOf(FolderPrefix+folderEncoder.Replace(o.Folder), m.cover[o.Key], nil)
	}
	return o
}

func folderOwner(dir string) Owner {
	return Owner{Key: FolderPrefix + dir, Label: folderLabel(dir), Folder: dir}
}

func folderLabel(dir string) string {
	if dir == "." {
		return "./"
	}
	return dir + "/"
}

// HasFiles reports whether a stored file is in folder or below it (row
// RS-15).
func HasFiles(folder string, files []string) bool {
	if folder == "." {
		return len(files) > 0
	}
	for _, f := range files {
		if strings.HasPrefix(f, folder+"/") {
			return true
		}
	}
	return false
}

// Has reports that key is a known service's, or the folder:<dir> of a
// stored file's application folder.
func (m *Map) Has(key string) bool {
	if !strings.HasPrefix(key, FolderPrefix) {
		for _, o := range m.folders {
			if o != nil && o.Known && o.Key == key {
				return true
			}
		}
		return false
	}
	for f := range m.stored {
		if m.Of(f).Key == key {
			return true
		}
	}
	return false
}

// Several reports whether the files of the listed routes belong to at
// least two known services (row RS-9): only then does anything name or
// filter services.
func (m *Map) Several(files []string) bool {
	if !m.Possible() {
		return false
	}
	seen := map[string]bool{}
	for _, f := range files {
		if o := m.Of(f); o.Known {
			seen[o.Key] = true
			if len(seen) > 1 {
				return true
			}
		}
	}
	return false
}

// Selects reports whether the selector names o (row RS-10): o's key, or
// NotKnown for every owner without a known service.
func Selects(selector string, o Owner) bool {
	return selector == o.Key || selector == NotKnown && !o.Known
}

// Count is an owner with the number of listed routes it holds.
type Count struct {
	Owner
	Routes int `json:"routes"`
}

// Counts groups the files of the listed routes by owner: known services by
// label, then the folders whose service is not known by folder.
func (m *Map) Counts(files []string) []Count {
	byKey := map[string]int{}
	var out []Count
	for _, f := range files {
		o := m.Of(f)
		i, ok := byKey[o.Key]
		if !ok {
			i = len(out)
			byKey[o.Key] = i
			out = append(out, Count{Owner: o})
		}
		out[i].Routes++
	}
	sort.Slice(out, func(i, j int) bool { return Less(out[i].Owner, out[j].Owner) })
	return out
}

// Less orders owners: known services by label, then folders.
func Less(a, b Owner) bool {
	if a.Known != b.Known {
		return a.Known
	}
	if a.Label != b.Label {
		return a.Label < b.Label
	}
	return a.Key < b.Key
}

// ManifestNames are the file names that make a directory a source root, in
// byte order so the reported manifest is the first one of a directory.
var ManifestNames = []string{"Cargo.toml", "deno.json", "deno.jsonc", "go.mod", "package.json", "pyproject.toml", "setup.cfg", "setup.py"}

// SourceRoot finds the application folder of a file: the deepest directory
// holding a stored manifest (a key of stored), else the file's first path
// segment, else "." for a file at the repository root or a synthetic node.
// manifest is the manifest's path, or nil for a fallback. Only stored files
// count, so an ignored manifest never makes a root and the result is
// reproducible from the index alone.
func SourceRoot(file string, stored map[string]bool) (root string, manifest *string) {
	if file == "." || file == "" {
		return ".", nil
	}
	dir := path.Dir(file)
	for {
		for _, name := range ManifestNames {
			candidate := name
			if dir != "." {
				candidate = dir + "/" + name
			}
			if stored[candidate] {
				return dir, &candidate
			}
		}
		if dir == "." {
			break
		}
		dir = path.Dir(dir)
	}
	first, _, found := strings.Cut(file, "/")
	if !found {
		return ".", nil
	}
	return first, nil
}

// Known lists every known service of the repository, by label, whether or
// not it owns a route.
func (m *Map) Known() []Owner {
	var out []Owner
	seen := map[string]bool{}
	for _, o := range m.folders {
		if o != nil && o.Known && !seen[o.Key] {
			seen[o.Key] = true
			out = append(out, *o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return Less(out[i], out[j]) })
	return out
}

// Named are the services the declarations name, with their folders and
// addresses, as calls are linked to them (row RS-18; rows SI-D3 and SI-D5
// of the outbound HTTP claim contract). A folder whose declaration
// contradicts Compose names no service (RS-13) and is left out. nodes are
// stored nodes; only the compose_identity ones are read.
func Named(nodes []contract.Node, declared []config.ServiceFolder) []outbound.NamedService {
	if len(declared) == 0 {
		return nil
	}
	var compose []contract.Node
	for _, n := range nodes {
		if n.Kind == identity.KindCompose {
			compose = append(compose, n)
		}
	}
	m := New(compose, nil, declared)
	byID := map[string]int{}
	var out []outbound.NamedService
	for _, d := range declared {
		o := m.folders[d.Folder]
		if o == nil || !o.Known {
			continue
		}
		i, seen := byID[o.ID]
		if !seen {
			i, byID[o.ID] = len(out), len(out)
			out = append(out, outbound.NamedService{Name: o.Name, Reference: o.Service})
		}
		// Only the folders the entries name: a Compose service of the same
		// name in another project may build from a folder of its own.
		out[i].Folders = append(out[i].Folders, d.Folder)
		out[i].Addresses = append(out[i].Addresses, d.Addresses...)
	}
	for i := range out {
		sort.Strings(out[i].Folders)
		out[i].Exclude = m.without(out[i].Folders)
		sort.Strings(out[i].Addresses)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Folders[0] < out[j].Folders[0] })
	return out
}

// without are the claimed folders inside folders that are not theirs.
func (m *Map) without(folders []string) []string {
	own := map[string]bool{}
	for _, f := range folders {
		own[f] = true
	}
	var out []string
	for folder := range m.folders {
		if !own[folder] && inside(folder, folders) {
			out = append(out, folder)
		}
	}
	sort.Strings(out)
	return out
}
