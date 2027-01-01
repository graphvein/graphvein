package server

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
)

// This file states what the Compose files of a repository add to the
// architecture view beyond the components (ADR 0156, rows CR-D2 and CE12):
// the databases, queues and gateways a Compose file only names by their image,
// and the dependencies a file declares without a stored call. A declared
// dependency is never a call: it has no count, no protocol and its own list.

// serviceCardPrefix names the card of a Compose service without a component.
const serviceCardPrefix = "service:"

// archServiceCard is a database, queue or gateway that Compose files start
// from an image (row CR-D2): one per name, image and project, the Compose
// files of one folder and those that include or extend each other.
type archServiceCard struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Label tells two services of one name apart, by the image or the folder.
	Label string    `json:"label,omitempty"`
	Role  *archRole `json:"role"`
	// Layer is the role's layer (rows CL).
	Layer string `json:"layer"`
	// Images are the images as written, the one of the main Compose file
	// first; Files are the Compose files.
	Images []string `json:"images"`
	Files  []string `json:"files"`
	// Repository is the member that defines it, in the answer for a whole
	// project; Database the schema card the stored facts tie it to (AE2),
	// which then stands for it on the map.
	Repository string `json:"repository,omitempty"`
	Database   string `json:"database,omitempty"`
}

// archDeclared is row CE12: a dependency a file declares and no stored link
// between the two states.
type archDeclared struct {
	ID     string `json:"id"`
	Row    string `json:"row"`
	Source string `json:"source"`
	Target string `json:"target"`
	// Kinds are "depends_on" and "package"; Texts say where each is written.
	Kinds []string `json:"kinds"`
	Texts []string `json:"texts"`
	// Imports counts the imports of a declared package of another member.
	Imports int `json:"imports,omitempty"`
	// Assumptions are what the two ends rest on; absent for a fact.
	Assumptions []clients.LinkAssumption `json:"assumptions,omitempty"`
}

// composeNeed is a service a Compose file waits for and does not define: a
// project looks for it in the files of its other members. own says that
// another file of the same folder defines a service of this name.
type composeNeed struct {
	source, service, file string
	own                   bool
}

// imageBase is the last part of an image's name, without its registry.
func imageBase(name string) string { return path.Base(name) }

// serviceCards groups the Compose services that rows CD3 and CD4 map to no
// component and whose image is in the closed lists. The second value is the
// card of every such service.
func (m *archModel) serviceCards() ([]*archServiceCard, map[string]string) {
	cards := map[string]*archServiceCard{}
	// first is the best file of each image, per card.
	first := map[string]map[string]string{}
	of := map[string]string{}
	project := m.composeProjects()
	// used is the card of each name, image and project.
	used := map[[3]string]string{}
	nodes := slices.Clone(m.nodesByKind["deploy_service"])
	sort.SliceStable(nodes, func(i, j int) bool { return composeRank(nodes[i].File) < composeRank(nodes[j].File) })
	for _, n := range nodes {
		image := stringAttr(n, "image_name")
		if m.serviceMapping(n).dir != "" || image == nil || m.testFile[n.File] {
			continue
		}
		role := imageRole(*image)
		if role == "" {
			continue
		}
		k := [3]string{n.Name, imageBase(*image), project[path.Dir(n.File)]}
		id := used[k]
		if id == "" {
			id = serviceCardPrefix + n.Name
			if cards[id] != nil {
				// One name, two programs or two projects: two cards.
				id += " (" + imageBase(*image) + ")"
			}
			if cards[id] != nil {
				id += "@" + path.Dir(n.File)
			}
			used[k] = id
		}
		c := cards[id]
		if c == nil {
			c = &archServiceCard{ID: id, Name: n.Name, Role: newRole(role, "CR-D2"), Layer: roleLayers[role]}
			cards[id] = c
		}
		if n.Attributes["own_command"] == true {
			// The image is started with a command of the file's own.
			c.Role.assume()
		}
		written, _ := n.Attributes["image"].(string)
		c.Images, c.Files = distinct(append(c.Images, written)), distinct(append(c.Files, n.File))
		if first[id] == nil {
			first[id] = map[string]string{}
		}
		if f := first[id][written]; f == "" || composeRank(n.File) < composeRank(f) {
			first[id][written] = n.File
		}
		of[n.Identity] = id
		if card := m.tiedTo[n.Identity]; card != "" {
			c.Database = card
		}
	}
	out := []*archServiceCard{}
	for _, id := range keysOf(cards) {
		c := cards[id]
		sort.SliceStable(c.Images, func(i, j int) bool { return composeRank(first[id][c.Images[i]]) < composeRank(first[id][c.Images[j]]) })
		c.Label = serviceLabel(c, cards)
		c.Role.Evidence = []string{"Runs the image " + strings.Join(c.Images, ", "), "Defined in " + strings.Join(c.Files, ", ")}
		out = append(out, c)
	}
	return out, of
}

// composeProjects groups the folders of Compose files: a file that includes
// or extends another one belongs to its project.
func (m *archModel) composeProjects() map[string]string {
	root := map[string]string{}
	var find func(string) string
	find = func(d string) string {
		if root[d] == "" || root[d] == d {
			root[d] = d
			return d
		}
		root[d] = find(root[d])
		return root[d]
	}
	for _, n := range m.nodesByKind["deploy_service"] {
		dir := find(path.Dir(n.File))
		for _, f := range stringList(n.Attributes["names_files"]) {
			root[find(path.Dir(f))] = dir
			dir = find(dir)
		}
	}
	for d := range root {
		root[d] = find(d)
	}
	return root
}

// serviceLabel is the name of a card with its image, or its folder, where
// another card has the same name.
func serviceLabel(c *archServiceCard, cards map[string]*archServiceCard) string {
	twin, images := false, true
	for _, o := range cards {
		if o != c && o.Name == c.Name {
			twin = true
			images = images && o.Images[0] != c.Images[0]
		}
	}
	switch {
	case !twin:
		return ""
	case images:
		image, _, _ := strings.Cut(imageBase(c.Images[0]), "@")
		return c.Name + " · " + image
	}
	return c.Name + " · " + orText(strings.TrimPrefix(path.Dir(c.Files[0]), "."), "top folder")
}

// composeRank orders Compose files: the one nearest the top first, and of one
// folder the one Compose reads by default.
func composeRank(file string) string {
	name := "1"
	switch path.Base(file) {
	case "compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml":
		name = "0"
	}
	return fmt.Sprintf("%03d %s %s", strings.Count(file, "/"), name, file)
}

// declaredDependencies is row CE12 over depends_on and the manifests. linked
// holds the pairs a stored link joins: they need no declaration.
func (m *archModel) declaredDependencies(of map[string]string, cards []*archServiceCard, links []*archLink) ([]*archDeclared, []composeNeed) {
	linked := map[[2]string]bool{}
	for _, l := range links {
		if l.Count > 0 {
			linked[[2]string{l.Source, l.Target}] = true
		}
		if l.BackCount > 0 {
			linked[[2]string{l.Target, l.Source}] = true
		}
	}
	database := map[string]string{}
	for _, c := range cards {
		if c.Database != "" {
			database[c.ID] = c.Database
		}
	}
	byPair := map[[2]string]*archDeclared{}
	add := func(source, target, kind, text string, assumptions ...clients.LinkAssumption) {
		pair := [2]string{source, target}
		if source == "" || target == "" || source == target || linked[pair] {
			return
		}
		d := byPair[pair]
		if d == nil {
			tagRow("CE12")
			d = &archDeclared{ID: "declared:" + source + "->" + target, Row: "CE12", Source: source, Target: target}
			byPair[pair] = d
		}
		tagRow("CE12/" + kind)
		fact := len(d.Texts) > 0 && len(d.Assumptions) == 0
		d.Kinds, d.Texts = distinct(append(d.Kinds, kind)), distinct(append(d.Texts, text))
		// One written dependency without an assumption is enough.
		if len(assumptions) == 0 {
			d.Assumptions = nil
		} else if !fact {
			d.Assumptions = distinctAssumptions(append(d.Assumptions, assumptions...))
		}
	}
	// end is the card of a Compose service: its component, its schema card or
	// its own.
	end := func(n contract.Node) string {
		if dir := m.serviceMapping(n).dir; dir != "" {
			return dir
		}
		id := of[n.Identity]
		if db := database[id]; db != "" {
			return db
		}
		return id
	}
	type place struct{ dir, name string }
	inFile, inFolder := map[place]contract.Node{}, map[place][]contract.Node{}
	for _, n := range m.nodesByKind["deploy_service"] {
		inFile[place{n.File, n.Name}] = n
		k := place{path.Dir(n.File), n.Name}
		inFolder[k] = append(inFolder[k], n)
	}
	var needs []composeNeed
	for _, n := range m.nodesByKind["deploy_service"] {
		source := end(n)
		if source == "" || m.testFile[n.File] {
			continue
		}
		var basis []clients.LinkAssumption
		if mp := m.serviceMapping(n); mp.row == "CD4" && strings.HasPrefix(mp.basis, "assumption: ") {
			basis = []clients.LinkAssumption{{ID: "compose_files_combined", Text: sentence(strings.TrimPrefix(mp.basis, "assumption: "))}}
		}
		text := "depends_on in " + n.File
		for _, name := range stringList(n.Attributes["depends_on"]) {
			if t, ok := inFile[place{n.File, name}]; ok && (end(t) != "" || t.Attributes["image"] != nil) {
				add(source, end(t), "depends_on", text, basis...)
				continue
			}
			found := false
			for _, t := range inFolder[place{path.Dir(n.File), name}] {
				if e := end(t); e != "" && t.File != n.File {
					add(source, e, "depends_on", text, clients.LinkAssumption{ID: "compose_files_combined", Text: "The Compose files " + n.File + " and " + t.File + " are assumed to be used together."})
					found = true
					break
				}
			}
			needs = append(needs, composeNeed{source, name, n.File, found})
		}
	}
	for _, d := range m.packageDependencies() {
		add(d.source, d.target, "package", d.name+" in "+d.file)
	}
	out := []*archDeclared{}
	for _, d := range byPair {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, needs
}

func distinctAssumptions(list []clients.LinkAssumption) []clients.LinkAssumption {
	seen := map[string]bool{}
	var out []clients.LinkAssumption
	for _, a := range list {
		if !seen[a.Text] {
			seen[a.Text] = true
			out = append(out, a)
		}
	}
	return out
}

// onMap leaves out of the unresolved services those that stand on the map as
// their own card: they have a place now.
func onMap(list []archNotProven, of map[string]string) []archNotProven {
	var out []archNotProven
	for _, np := range list {
		if np.Kind == "service_not_mapped" && of[np.identity] != "" && np.Database == "" {
			continue
		}
		out = append(out, np)
	}
	return out
}
