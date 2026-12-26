package projectlink

import (
	"bytes"
	"context"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// Row PL-L8 across project members (ADR 0107; developer decision
// 2026-12-14: microservices in separate repositories): the members of a
// project are often the services of one deployment that no single
// repository describes. The deployment that names them is read from the
// files on disk, as one tree:
//
//   - the project folder's own files outside every member (a project-level
//     Compose file, Kubernetes manifests, env files), and
//   - every member checkout's files (a member's Compose file whose build
//     contexts name sibling members, `build: ../orders`),
//
// each at its path relative to the folder that holds the project folder
// and every member checkout (the deployment root), so that a build
// context leaving one member lands in the sibling it names. The identity
// pass reads that tree exactly as it reads one repository (same rows,
// same classifier, same env file rules; nothing of it is stored) and
// answers a server-side call that its own repository left unplaced. A
// placement whose endpoint folder lies inside another member's checkout
// links the call to that member's routes under the endpoint (method and
// path only, never by path alone), with the placement's assumptions.
// Everything else keeps the member's own result (PL-R14): a placement on
// the caller's own member (its own index decides), on a folder of no
// member, on nested members both holding the folder, a conditional
// alternative, or any refusal of the identity layer.

// Deployment is the project's deployment tree as the identity layer reads
// it, and where each member's checkout lies in it.
type Deployment struct {
	model *identity.Model
	// members maps a member repository to its folder in the tree ("" for a
	// member at the deployment root).
	members map[string]string
	// linkers are each member's routes, filed at their tree path.
	linkers map[string]*outboundlink.Linker
}

// DeploymentLoader reads a project's deployment tree once, when a pass
// first asks (NewDeploymentLoader).
type DeploymentLoader struct {
	once    sync.Once
	project config.Project
	d       *Deployment
}

// NewDeploymentLoader is the deployment of project for Input.Deployment.
func NewDeploymentLoader(project config.Project) *DeploymentLoader {
	return &DeploymentLoader{project: project}
}

func (l *DeploymentLoader) load() *Deployment {
	l.once.Do(func() { l.d = ReadDeployment(context.Background(), l.project) })
	return l.d
}

// ReadDeployment reads the deployment tree of a project: nil when fewer
// than two members have a checkout (nothing to place across) or nothing
// could be read.
func ReadDeployment(ctx context.Context, project config.Project) *Deployment {
	type checkout struct{ repo, dir string }
	var checkouts []checkout
	for _, m := range project.Members {
		if m.Checkout && m.Path != "" {
			checkouts = append(checkouts, checkout{m.Repository, filepath.Clean(m.Path)})
		}
	}
	if len(checkouts) < 2 {
		return nil
	}
	dirs := []string{filepath.Clean(project.Dir)}
	for _, c := range checkouts {
		dirs = append(dirs, c.dir)
	}
	root := commonDir(dirs)
	d := &Deployment{members: map[string]string{}, linkers: map[string]*outboundlink.Linker{}}
	sources := map[string][]byte{}
	local := map[string]string{}
	read := func(dir string, skip func(string) bool) {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return
		}
		prefix := filepath.ToSlash(rel)
		if prefix == "." {
			prefix = ""
		}
		scanned, err := scan.Walk(ctx, dir)
		if err != nil {
			return
		}
		for _, f := range scanned.Files {
			p := f.Record.Path
			if skip != nil && skip(p) || !deploymentFile(p) {
				continue
			}
			sources[path.Join(prefix, p)] = f.Source
		}
		// Ignored env files are read as local files (row CE-19), never
		// stored, as the member's own index reads them.
		for _, p := range scanned.Skipped {
			if !strings.HasSuffix(p, "/") && envFileName(path.Base(p)) {
				local[path.Join(prefix, p)] = filepath.Join(dir, filepath.FromSlash(p))
			}
		}
	}
	for _, c := range checkouts {
		rel, err := filepath.Rel(root, c.dir)
		if err != nil {
			return nil
		}
		folder := filepath.ToSlash(rel)
		if folder == "." {
			folder = ""
		}
		d.members[c.repo] = folder
		read(c.dir, nil)
	}
	// The project folder's own files: those inside a member are read with
	// the member.
	projectRel, _ := filepath.Rel(root, filepath.Clean(project.Dir))
	projectPrefix := filepath.ToSlash(projectRel)
	if projectPrefix == "." {
		projectPrefix = ""
	}
	read(filepath.Clean(project.Dir), func(p string) bool {
		full := path.Join(projectPrefix, p)
		for _, folder := range d.members {
			if within(full, folder) {
				return true
			}
		}
		return false
	})
	if len(sources) == 0 {
		return nil
	}
	nodes, _ := identity.Link(identity.Input{Sources: sources, Local: func(p string) ([]byte, bool) {
		full, ok := local[p]
		if !ok {
			return nil, false
		}
		return readLocal(full)
	}})
	d.model = identity.NewModel(nodes)
	return d
}

// deploymentFile reports the files the identity pass reads: Compose files
// and the commands that name them, Dockerfiles, YAML manifests and charts,
// env files and their templates, and gateway configuration files.
func deploymentFile(p string) bool {
	base := path.Base(p)
	ext := path.Ext(base)
	return ext == ".yml" || ext == ".yaml" || ext == ".conf" || ext == ".template" || strings.HasPrefix(base, "Dockerfile") || strings.HasSuffix(base, ".Dockerfile") ||
		base == "Containerfile" || envFileName(base) || base == "Chart.yaml" || base == "Makefile" || strings.HasSuffix(base, ".sh") ||
		base == "Procfile" || base == "package.json"
}

func envFileName(base string) bool {
	return base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".env") || identity.TemplateFile(base)
}

// within reports a path at or under folder ("" is the root).
func within(p, folder string) bool {
	return folder == "" || p == folder || strings.HasPrefix(p, folder+"/")
}

// commonDir is the deepest folder holding every dir.
func commonDir(dirs []string) string {
	root := dirs[0]
	for _, d := range dirs[1:] {
		for !withinDir(d, root) {
			parent := filepath.Dir(root)
			if parent == root {
				return root
			}
			root = parent
		}
	}
	return root
}

func withinDir(d, root string) bool {
	rel, err := filepath.Rel(root, d)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// memberOf is the member whose checkout holds a tree folder: the
// deepest such member; ok is false for a folder of no member, or one two
// members with the same checkout folder hold.
func (d *Deployment) memberOf(folder string) (string, bool) {
	best, bestFolder, tie := "", "", false
	for repo, f := range d.members {
		if !within(folder, f) {
			continue
		}
		switch {
		case best == "" || len(f) > len(bestFolder):
			best, bestFolder, tie = repo, f, false
		case f == bestFolder:
			tie = true
		}
	}
	return best, best != "" && !tie
}

// linker is the endpoint linker over a member's routes, filed at their
// tree path.
func (d *Deployment) linker(repo string, routes map[string]contract.Node) *outboundlink.Linker {
	if l, ok := d.linkers[repo]; ok {
		return l
	}
	folder := d.members[repo]
	var list []contract.Node
	var ids []string
	for id := range routes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		n := routes[id]
		n.File = path.Join(folder, n.File)
		list = append(list, n)
	}
	l := outboundlink.New(list)
	d.linkers[repo] = l
	return l
}

// placeQuery is the identity question of one stored server-side call
// alternative, its file at its tree path; ok is false for a base the
// layer does not read.
func placeQuery(file string, sa serverAttributes, path serverPath) (identity.Query, bool) {
	b := outbound.Base{File: file}
	switch {
	case path.Origin != nil && *path.Origin != "":
		b.Origin = *path.Origin
		host, port := splitOrigin(*path.Origin)
		b.Host, b.Port = host, port
	case sa.BaseEnv != "":
		b.Env = sa.BaseEnv
		if sa.BaseEnvDefault != nil {
			b.EnvDefault, b.HasDefault = *sa.BaseEnvDefault, true
		}
	case sa.AuthorityHostEnv != "":
		b.AuthorityHostEnv, b.AuthorityPort, b.Scheme = sa.AuthorityHostEnv, sa.AuthorityPort, "http"
	default:
		return identity.Query{}, false
	}
	return identity.QueryFor(b)
}

// splitOrigin is the host and port of `scheme://host[:port]`.
func splitOrigin(origin string) (string, string) {
	rest := origin
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if strings.HasPrefix(rest, "[") {
		if i := strings.Index(rest, "]"); i >= 0 {
			host, after := rest[:i+1], rest[i+1:]
			return strings.ToLower(host), strings.TrimPrefix(after, ":")
		}
	}
	if i := strings.LastIndex(rest, ":"); i >= 0 {
		return strings.ToLower(rest[:i]), rest[i+1:]
	}
	return strings.ToLower(rest), ""
}

// DeploymentNote names the reading on a PL-L8 link across members.
const DeploymentNote = "placed across project members by the project's deployment files"

// acrossMembers applies PL-L8 across members to one unplaced alternative
// of member m; it reports whether it recorded an outcome.
func (p *pass) acrossMembers(m *Member, n contract.Node, a callAttributes, sa serverAttributes, path serverPath, several bool, recorded func(string) *Outcome) bool {
	if p.deployment == nil || several || path.Template == nil || a.Method == nil {
		return false
	}
	d := p.deployment.load()
	if d == nil || d.model == nil {
		return false
	}
	own, ok := d.members[m.Repository]
	if !ok {
		return false
	}
	q, ok := placeQuery(pathJoin(own, n.File), sa, path)
	if !ok {
		return false
	}
	placement := d.model.Resolve(q)
	if placement.Row == outbound.RowGatewayNotRead {
		placement = d.model.Hop(placement, outbound.JoinPath(placement.BasePath, *path.Template, path.BaseJoin))
	}
	if placement.Status != identity.StatusPlaced {
		return false
	}
	target, ok := d.memberOf(placement.Endpoint)
	if !ok {
		p.deploymentNote = "the project's deployment files name service " + placement.Service + " (built from " + placement.Endpoint + "), which is in no project member"
		return false
	}
	if target == m.Repository || p.whole[target] == nil {
		return false
	}
	var provider *Member
	for _, other := range p.members {
		if other.Repository == target {
			provider = other
		}
	}
	if provider == nil || provider.Run == "" {
		return false
	}
	id := identity.FromPlacement(placement)
	full := outboundlink.EndpointPath(id, *path.Template, path.BaseJoin)
	r := d.linker(target, p.whole[target].routes).Link(id, *a.Method, full, path.TrailingSlash, a.Scope == "test")
	switch r.Status {
	case "linked":
	case "ambiguous", "test_only":
		o := recorded(RowProviderAmbiguous)
		if r.Status == "test_only" {
			o = recorded(RowTestOnly)
		}
		for _, c := range r.Candidates {
			o.Candidates = append(o.Candidates, Endpoint{Repository: target, Identity: c})
		}
		o.Reason = "placed on member " + target + " (" + placement.Endpoint + ") by the project's deployment files"
		return true
	default:
		o := recorded(RowNoCandidate)
		o.Reason = "no route of member " + target + " under " + placement.Endpoint + " (the service the base names, by the project's deployment files) matches"
		return true
	}
	routeNode := p.whole[target].routes[r.Candidates[0]]
	o := recorded(RowAcrossMembers)
	o.Target = &Endpoint{Repository: target, Identity: routeNode.Identity}
	o.Candidates = []Endpoint{*o.Target}
	assumption := DeploymentNote
	if len(id.Texts) > 0 {
		assumption += ": " + strings.Join(id.Texts, "; ")
	}
	evidence := []contract.Evidence{}
	if n.Span != nil {
		evidence = append(evidence, contract.Evidence{File: n.File, Span: *n.Span})
	}
	attributes := map[string]any{"row": RowAcrossMembers, "match": r.Match, "template": full, "identity_row": placement.Row, "endpoint": placement.Endpoint}
	if placement.Source != nil {
		attributes["identity_source"] = placement.Source.File
	}
	link := store.ProjectLink{
		Kind:       KindCallsRoute,
		Source:     store.ProjectEndpoint{Repository: m.Repository, Identity: n.Identity, Run: m.Run, ContentHash: n.ContentHash},
		Target:     store.ProjectEndpoint{Repository: target, Identity: routeNode.Identity, Run: provider.Run, ContentHash: routeNode.ContentHash},
		Provenance: "inferred",
		Confidence: r.Confidence,
		Evidence:   evidence,
		Assumption: assumption,
		Assumes:    r.Assumes,
		Attributes: attributes,
	}
	if old, ok := p.links[link.Key()]; !ok || link.Confidence > old.Confidence {
		p.links[link.Key()] = link
	}
	return true
}

// maxLocalEnv bounds a local env file read from a checkout.
const maxLocalEnv = 1 << 20

// readLocal reads a local env file (never stored), lines ending in LF.
func readLocal(full string) ([]byte, bool) {
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxLocalEnv {
		return nil, false
	}
	raw, err := os.ReadFile(full)
	if err != nil || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, false
	}
	return bytes.ReplaceAll(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n")), true
}

func pathJoin(folder, file string) string {
	if folder == "" {
		return file
	}
	return folder + "/" + file
}
