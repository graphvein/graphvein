package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

// This file answers for a whole project (ADR 0156, rows PW): the components
// of every member in one set of layers, with the links between repositories
// joined at both ends. It holds nothing a member's own answer does not hold,
// except two joins, each with its assumption: a package that another member
// builds, and a Compose service that another member defines.

// projectArchitecturePath is the endpoint of the whole project.
const projectArchitecturePath = "/api/v0/project/architecture"

// projectWholeRows are the rows of the whole-project answer.
var projectWholeRows = []archRow{{ID: "PW-1"}, {ID: "PW-2"}, {ID: "PW-3"}, {ID: "PW-4"}, {ID: "PW-5"}}

// wholeRepository is one member in the answer for the whole project.
type wholeRepository struct {
	Repository string `json:"repository"`
	// Name is the repository without the prefix all members share.
	Name string `json:"name"`
	// State is indexed, older (another extractor version than this server's)
	// or not_indexed, with the reason of the last two.
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
	Index  *lastRun `json:"index"`
}

const (
	wholeIndexed    = "indexed"
	wholeOlder      = "older"
	wholeNotIndexed = "not_indexed"
)

// wholeResponse has the fields of a repository's answer, every identity with
// its repository in front ("shop-api:." and "shop-api:service:redis").
type wholeResponse struct {
	architectureResponse
	ProjectName  string            `json:"project_name"`
	Repositories []wholeRepository `json:"repositories"`
	// Prefix is the start all repository names share, "" when none.
	Prefix   string           `json:"prefix"`
	LinkPass projectPassBrief `json:"link_pass"`
}

// wholeID puts the repository in front of a card's identity. An external
// system is outside every repository and keeps its own.
func wholeID(repository, id string) string {
	if id == "" || strings.HasPrefix(id, externalCardPrefix) {
		return id
	}
	return repository + ":" + id
}

type projectArchitectureHandler struct{ ps *projectState }

func (h projectArchitectureHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	body, err := h.compute(ctx, r.URL.Query())
	if ctx.Err() != nil {
		cancelled(w, ctx)
		return
	}
	var ae *apiError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, body)
	case errors.As(err, &ae):
		writeError(w, ae.status, ae.code, ae.message)
	case errors.Is(err, errIndexChanged):
		writeError(w, http.StatusServiceUnavailable, "index_changed", err.Error())
	default:
		logFailure(h.ps.opt.logger(), r, err)
		writeError(w, http.StatusInternalServerError, "store_error", err.Error())
	}
}

// wholeMember is what the joins read about one member.
type wholeMember struct {
	repository string
	read       *architectureRead
}

func (h projectArchitectureHandler) compute(ctx context.Context, q url.Values) (*wholeResponse, error) {
	scope, err := archScopeParam(q)
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	ps := h.ps
	view, err := ps.view(ctx)
	if err != nil {
		return nil, err
	}
	out := &wholeResponse{ProjectName: ps.project.Name, Repositories: []wholeRepository{}, Prefix: sharedRepositoryPrefix(ps.names), LinkPass: projectPassBrief{State: "none", StaleReasons: []string{}}}
	if view.Stored {
		out.LinkPass = projectPassBrief{State: stateFresh, Pass: view.Set.Pass, StaleReasons: append([]string{}, view.PassReasons()...)}
		if len(out.LinkPass.StaleReasons) > 0 {
			out.LinkPass.State = stateStale
		}
	}
	out.architectureResponse = architectureResponse{Scope: scope, Manifests: "read", Layers: archLayers, Components: []*archComponent{}, Links: []*archLink{}, Databases: []*archDatabase{}, Stubs: []archStub{}, Ghosts: []archGhost{}, Documents: []archDocuments{},
		Hidden: archHidden{TestEdges: map[string]int{}}, NotDrawn: map[string]int{}, NotProven: []archNotProven{}, Libraries: archLibrariesCard{Components: []string{}}, Services: []*archServiceCard{}, Declared: []*archDeclared{},
		FrameworksNotRead: archNotRead{Known: true, Complete: true, Frameworks: []archNotReadFramework{}, ReadInPart: []archReadInPart{}, Lines: []notReadLine{}}}
	var members []wholeMember
	for _, m := range ps.project.Members {
		mo := ps.members[m.Repository]
		api := &apiHandler{opt: mo}
		var runs []store.Run
		body, err := api.consistent(ctx, func(ctx context.Context, rd *reader, rs []store.Run) (any, error) {
			runs = rs
			if len(rs) == 0 {
				return (*architectureRead)(nil), nil
			}
			return api.architecture(ctx, rd, rs, scope, editor, true)
		})
		if err != nil {
			return nil, err
		}
		repo := wholeRepository{Repository: m.Repository, Name: strings.TrimPrefix(m.Repository, out.Prefix), State: wholeIndexed, Index: latestRun(runs)}
		read, _ := body.(*architectureRead)
		if read == nil {
			tagRow("PW-5")
			repo.State, repo.Reason = wholeNotIndexed, notIndexedReason(m)
			out.Repositories = append(out.Repositories, repo)
			continue
		}
		if e := extractorFor(index.Version, repo.Index); e.Matches != nil && !*e.Matches {
			tagRow("PW-5/older")
			repo.State, repo.Reason = wholeOlder, "indexed with "+*e.Indexed+", this version reads "+index.Version
		}
		out.Repositories = append(out.Repositories, repo)
		members = append(members, wholeMember{m.Repository, read})
	}
	for _, m := range members {
		out.add(m)
	}
	joinRepositories(out, members)
	joinPackages(out, members)
	joinServices(out, members)
	sort.Slice(out.Links, func(i, j int) bool { return out.Links[i].ID < out.Links[j].ID })
	sort.Slice(out.Declared, func(i, j int) bool { return out.Declared[i].ID < out.Declared[j].ID })
	sort.Slice(out.ExternalSystems, func(i, j int) bool { return out.ExternalSystems[i].Host < out.ExternalSystems[j].Host })
	return out, nil
}

func notIndexedReason(m config.Member) string {
	if !m.Checkout && m.Path == "" {
		return "no checkout path"
	}
	if !m.Checkout {
		return "no checkout at its path"
	}
	return "not indexed yet"
}

// sharedRepositoryPrefix is the start, ending in "-", "_" or ".", that every
// one of at least three repository names shares.
func sharedRepositoryPrefix(names []string) string {
	if len(names) < 3 {
		return ""
	}
	p := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, p) {
			p = p[:len(p)-1]
		}
	}
	p = p[:strings.LastIndexAny(p, "-_.")+1]
	for _, n := range names {
		if n == p {
			return ""
		}
	}
	return p
}

// add takes a member's own cards and links (row PW-1): the same name in two
// repositories stays two cards.
func (out *wholeResponse) add(m wholeMember) {
	tagRow("PW-1")
	a, repo := m.read.answer, m.repository
	id := func(s string) string { return wholeID(repo, s) }
	for _, c := range a.Components {
		c.ID, c.Repository = id(c.ID), repo
		out.Components = append(out.Components, c)
	}
	for _, d := range a.Databases {
		d.ID, d.Repository = id(d.ID), repo
		for i := range d.Accessors {
			d.Accessors[i].Component = id(d.Accessors[i].Component)
			source, target, ok := strings.Cut(strings.TrimPrefix(d.Accessors[i].Link, familySQL+":"), "->")
			if ok {
				d.Accessors[i].Link = linkKey(familySQL, id(source), id(target))
			}
		}
		out.Databases = append(out.Databases, d)
	}
	for _, s := range a.Services {
		s.ID, s.Repository, s.Database = id(s.ID), repo, id(s.Database)
		out.Services = append(out.Services, s)
	}
	for _, d := range a.Declared {
		d.Source, d.Target = id(d.Source), id(d.Target)
		d.ID = "declared:" + d.Source + "->" + d.Target
		out.Declared = append(out.Declared, d)
	}
	for _, x := range a.ExternalSystems {
		var card *archExternal
		for _, o := range out.ExternalSystems {
			if o.Host == x.Host {
				card = o
			}
		}
		if card == nil {
			card = &archExternal{ID: x.ID, Host: x.Host, Row: x.Row, Callers: []archExternalCaller{}}
			out.ExternalSystems = append(out.ExternalSystems, card)
		}
		card.Calls, card.Facts, card.Inferred, card.Declared = card.Calls+x.Calls, card.Facts+x.Facts, card.Inferred+x.Inferred, card.Declared+x.Declared
		for _, c := range x.Callers {
			c.Component = id(c.Component)
			card.Callers = append(card.Callers, c)
		}
	}
	for _, l := range a.Links {
		if l.Row == "CE8" {
			continue // joined at both ends below
		}
		l.Source, l.Target = id(l.Source), id(l.Target)
		l.ID = linkKey(l.Family, l.Source, l.Target)
		out.Links = append(out.Links, l)
	}
	for _, s := range a.Stubs {
		s.Component = id(s.Component)
		out.Stubs = append(out.Stubs, s)
	}
	for _, g := range a.Ghosts {
		g.Component = id(g.Component)
		out.Ghosts = append(out.Ghosts, g)
	}
	for _, n := range a.NotProven {
		n.Component, n.Database = id(n.Component), id(n.Database)
		if n.File != "" {
			n.File = repo + "/" + n.File
		}
		out.NotProven = append(out.NotProven, n)
	}
	for _, c := range a.Libraries.Components {
		out.Libraries.Components = append(out.Libraries.Components, id(c))
	}
	out.Libraries.LinksIn += a.Libraries.LinksIn
	out.Libraries.LinksOut += a.Libraries.LinksOut
	out.Hidden.TestComponents += a.Hidden.TestComponents
	out.Hidden.DocsComponents += a.Hidden.DocsComponents
	out.Hidden.ConfiguredComponents += a.Hidden.ConfiguredComponents
	for k, v := range a.Hidden.TestEdges {
		out.Hidden.TestEdges[k] += v
	}
	for k, v := range a.NotDrawn {
		out.NotDrawn[k] += v
	}
	out.ParseFailed += a.ParseFailed
	nr := &out.FrameworksNotRead
	nr.Known, nr.Complete = nr.Known && a.FrameworksNotRead.Known, nr.Complete && a.FrameworksNotRead.Complete
	if nr.Reason == nil {
		nr.Reason = a.FrameworksNotRead.Reason
	}
	nr.Frameworks = append(nr.Frameworks, a.FrameworksNotRead.Frameworks...)
	nr.Lines = append(nr.Lines, a.FrameworksNotRead.Lines...)
	if a.assumptionPlaces != nil {
		if out.assumptionPlaces == nil {
			out.assumptionPlaces = &assumptionPlaces{IDE: a.IDE}
		}
	}
}

// joinRepositories is row PW-2: a stored link of the link pass between two
// members, drawn between the components at its two ends.
func joinRepositories(out *wholeResponse, members []wholeMember) {
	models := map[string]*archModel{}
	for _, m := range members {
		models[m.repository] = m.read.model
	}
	for _, m := range members {
		if m.read.links == nil {
			continue
		}
		stored := map[[2]string]store.ProjectLink{}
		for _, l := range m.read.links.out {
			stored[[2]string{l.Source.Identity, l.Target.Identity}] = l
		}
		joined := map[string]*archLink{}
		for _, l := range m.read.graph.links {
			target := models[l.Repository]
			if l.Row != "CE8" || strings.HasPrefix(l.Source, remoteCardPrefix) || target == nil {
				continue
			}
			for _, member := range l.Members {
				to := target.componentOf(member.Target)
				if to == "" {
					continue
				}
				tagRow("PW-2")
				id := linkKey(l.Family, wholeID(m.repository, l.Source), wholeID(l.Repository, to))
				j := joined[id]
				if j == nil {
					j = &archLink{ID: id, Family: l.Family, Row: "PW-2", Source: wholeID(m.repository, l.Source), Target: wholeID(l.Repository, to), Repository: l.Repository, ByKind: map[string]int{}, Tiers: map[string]int{},
						Methods: []string{}, Members: []archMember{}, Origins: []archOrigin{}, Assumptions: []string{}, Assumes: []string{}, Cells: l.Cells, weakest: 2}
					joined[id] = j
				}
				j.Count++
				j.ByKind[projectlink.KindCallsRoute]++
				p := stored[[2]string{member.Source, member.Target}]
				tier, confidence := tierOf(contract.Edge{Provenance: p.Provenance, Confidence: p.Confidence})
				j.Tiers[tier]++
				if confidence < j.weakest {
					j.weakest, j.Weakest = confidence, tier
				}
				if p.Assumption != "" {
					j.Assumptions = distinct(append(j.Assumptions, p.Assumption))
				}
				j.Assumes = distinct(append(j.Assumes, p.Assumes...))
				j.StaleReasons = distinct(append(j.StaleReasons, m.read.links.stale[p.Key()]...))
				if member.Method != nil {
					j.Methods = distinct(append(j.Methods, *member.Method))
				}
				j.Members = append(j.Members, member)
			}
		}
		for _, id := range keysOf(joined) {
			out.Links = append(out.Links, joined[id])
		}
	}
}

// joinPackages is row PW-3: a package a manifest of one member declares and
// a manifest of exactly one other member names as its own. The registry could
// hold another package of that name, so the join names its assumption.
func joinPackages(out *wholeResponse, members []wholeMember) {
	type key struct{ ecosystem, name string }
	type place struct{ repository, dir string }
	built := map[key]place{}
	several := map[key]bool{}
	offer := func(k key, p place) {
		if o, ok := built[k]; ok && o != p {
			several[k] = true
		}
		built[k] = p
	}
	for _, m := range members {
		for _, dir := range m.read.model.order {
			for _, n := range m.read.model.components[dir].packages {
				eco := ecosystemOf(n)
				if private, _ := n.Attributes["private"].(bool); private {
					// Never published: another repository means the package of
					// that name in the registry.
					continue
				}
				if name, _ := n.Attributes["name"].(string); name != "" {
					offer(key{eco, packageName(eco, name)}, place{m.repository, dir})
				} else if eco == "maven" && dir == "." {
					// A Gradle build without a written name is named after its
					// folder, the repository.
					offer(key{"maven artifact", m.repository}, place{m.repository, dir})
				}
			}
		}
	}
	linked := map[[2]string]bool{}
	for _, l := range out.Links {
		linked[[2]string{l.Source, l.Target}] = l.Count > 0
	}
	byPair := map[[2]string]*archDeclared{}
	for _, m := range members {
		for _, dir := range m.read.model.order {
			for _, n := range m.read.model.components[dir].packages {
				eco := ecosystemOf(n)
				for _, dep := range stringList(n.Attributes["dependencies"]) {
					k := key{eco, packageName(eco, dep)}
					t, ok := built[k]
					if _, artifact, cut := strings.Cut(dep, ":"); !ok && eco == "maven" && cut {
						k = key{"maven artifact", artifact}
						t, ok = built[k]
					}
					if !ok || several[k] || t.repository == m.repository {
						continue
					}
					pair := [2]string{wholeID(m.repository, dir), wholeID(t.repository, t.dir)}
					if linked[pair] {
						continue
					}
					d := byPair[pair]
					if d == nil {
						tagRow("PW-3")
						d = &archDeclared{ID: "declared:" + pair[0] + "->" + pair[1], Row: "PW-3", Source: pair[0], Target: pair[1], Kinds: []string{"package"}}
						byPair[pair] = d
					}
					d.Texts = distinct(append(d.Texts, dep+" in "+m.repository+"/"+n.File))
					d.Imports += m.read.graph.importsOf(dir, dep)
					d.Assumptions = distinctAssumptions(append(d.Assumptions, clients.LinkAssumption{ID: "package_of_member", Text: "The package " + dep + " is assumed to be built from " + t.repository + "."}))
				}
			}
		}
	}
	for _, d := range byPair {
		out.Declared = append(out.Declared, d)
	}
}

// importsOf counts a component's imports of an external package.
func (g *archGraph) importsOf(dir, name string) int {
	for _, x := range g.packages[dir] {
		if x.Name == name {
			return x.Imports
		}
	}
	return 0
}

// joinServices is row PW-4: a service a Compose file waits for and no file of
// its repository defines. The member that defines every such service of the
// file is taken, and of several only one that holds no program of its own;
// else nothing is drawn and the service stays named as unresolved.
func joinServices(out *wholeResponse, members []wholeMember) {
	type file struct{ repository, name string }
	needs := map[file][]composeNeed{}
	var order []file
	for _, m := range members {
		for _, n := range m.read.needs {
			f := file{m.repository, n.file}
			if needs[f] == nil {
				order = append(order, f)
			}
			needs[f] = append(needs[f], n)
		}
	}
	defined := map[string]map[string]string{} // repository -> service -> card
	for _, s := range out.Services {
		if defined[s.Repository] == nil {
			defined[s.Repository] = map[string]string{}
		}
		if defined[s.Repository][s.Name] == "" {
			defined[s.Repository][s.Name] = s.ID
		}
	}
	programs := map[string]bool{}
	for _, c := range out.Components {
		if c.Layer != layerPrograms && c.Layer != layerTooling && c.Layer != layerRemaining {
			programs[c.Repository] = true
		}
	}
	for _, f := range order {
		var found []string
		open := false
		for _, n := range needs[f] {
			open = open || !n.own
		}
		if !open {
			// The repository's own files define every one of them.
			continue
		}
		for _, m := range members {
			if m.repository == f.repository {
				continue
			}
			all := false
			for _, n := range needs[f] {
				if imageKnown(members, n.service) {
					if defined[m.repository][n.service] == "" {
						all = false
						break
					}
					all = true
				}
			}
			if all {
				found = append(found, m.repository)
			}
		}
		if len(found) > 1 {
			var only []string
			for _, r := range found {
				if !programs[r] {
					only = append(only, r)
				}
			}
			found = only
		}
		for _, n := range needs[f] {
			if len(found) != 1 || defined[found[0]][n.service] == "" {
				if n.own {
					continue
				}
				out.NotProven = append(out.NotProven, archNotProven{Kind: "service_not_found", Row: "PW-4", Component: wholeID(f.repository, n.source), Service: n.service, File: f.repository + "/" + n.file, Count: 1,
					Reason: "no file of the repository defines it", Text: n.service + " (" + f.repository + "/" + n.file + ") is defined in no file of its repository"})
				continue
			}
			tagRow("PW-4")
			target := defined[found[0]][n.service]
			assumption := clients.LinkAssumption{ID: "compose_of_member", Text: path.Base(n.file) + " of " + f.repository + " waits for services that " + found[0] + " defines. The Compose files are assumed to be used together."}
			// A service of the same name in the repository's own files was
			// taken for it: the file names services only the other one has.
			// Only the text of this file goes; a dependency another file states
			// stays.
			text := "depends_on in " + f.repository + "/" + n.file
			for _, d := range out.Declared {
				if d.Source == wholeID(f.repository, n.source) && ownService(out.Services, d.Target, f.repository, n.service) {
					if d.Texts = slices.DeleteFunc(d.Texts, func(t string) bool { return t == "depends_on in "+n.file }); len(d.Texts) == 0 {
						d.Source = ""
					}
				}
			}
			out.Declared = append(out.Declared, &archDeclared{ID: "declared:" + wholeID(f.repository, n.source) + "->" + target, Row: "PW-4", Source: wholeID(f.repository, n.source), Target: target, Kinds: []string{"depends_on"}, Texts: []string{text}, Assumptions: []clients.LinkAssumption{assumption}})
		}
	}
	kept := out.Declared[:0]
	seen := map[string]*archDeclared{}
	for _, d := range out.Declared {
		if d.Source == "" {
			continue
		}
		if o := seen[d.ID]; o != nil {
			o.Texts, o.Kinds = distinct(append(o.Texts, d.Texts...)), distinct(append(o.Kinds, d.Kinds...))
			o.Assumptions = distinctAssumptions(append(o.Assumptions, d.Assumptions...))
			continue
		}
		seen[d.ID] = d
		kept = append(kept, d)
	}
	out.Declared = kept
}

// ownService reports a card that is a service of a name in a repository.
func ownService(services []*archServiceCard, id, repository, name string) bool {
	for _, s := range services {
		if s.ID == id || s.Database != "" && s.Database == id {
			return s.Repository == repository && s.Name == name
		}
	}
	return false
}

// imageKnown reports a service some member starts from an image of the closed
// lists; another one (a storage emulator) has no card anywhere.
func imageKnown(members []wholeMember, service string) bool {
	for _, m := range members {
		for _, s := range m.read.answer.Services {
			if s.Name == service {
				return true
			}
		}
	}
	return false
}
