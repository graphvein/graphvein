package openapi

import (
	"archive/zip"
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/routeservice"
)

// This file splits a repository of several services into one document per
// service (ADR 0116, rows OG-53..OG-55). An OpenAPI document cannot hold
// one path twice, and no fact says under which prefix a client would see
// two services at once, so the documents are never merged and no prefix is
// invented.

// Groups of x-graphvein.group (rows OG-50, OG-53, OG-54).
const (
	GroupRepository = "repository"
	GroupService    = "service"
	GroupFolder     = "folder"
)

// Parts lists the owners of the production routes of in, each with its
// number of routes, in document order. It is nil when the routes are not
// split by service: fewer than two known services own one (row RS-9).
func Parts(in Input) []routeservice.Count {
	files := ProductionFiles(in.Routes)
	if in.Services == nil || !in.Services.Several(files) {
		return nil
	}
	in.Services.CoverRoutes(files)
	return in.Services.Counts(files)
}

// GeneratePart builds the document of one owner of Parts. in.Servers are
// the servers of that owner (ServiceServers).
func GeneratePart(in Input, owner routeservice.Owner) *Document {
	in.Part = &owner
	return Generate(in)
}

func partGroup(o routeservice.Owner) string {
	if o.Known {
		return GroupService
	}
	return GroupFolder
}

func partTitle(repository string, o routeservice.Owner) string {
	if o.Known {
		return repository + " " + o.Label + " routes extracted by Graphvein"
	}
	return repository + " routes in " + o.Label + " (service not known) extracted by Graphvein"
}

// partMounts keeps the hops above the part's own routes.
func (g *generator) partMounts(own []*routeInfo) {
	keys := map[string]bool{}
	for _, r := range own {
		for _, m := range r.mounts {
			keys[m.key] = true
		}
	}
	var kept []Mount
	for _, m := range g.doc.Mounts {
		if keys[m.Key] {
			kept = append(kept, m)
		}
	}
	g.doc.Mounts = kept
}

// partSpecs are the imported specs of a part: the ones in its own files,
// and the ones that document one of its routes.
func (g *generator) partSpecs(own []*routeInfo) []contract.Node {
	if g.in.Part == nil {
		return g.in.Specs
	}
	files := map[string]bool{}
	for _, r := range own {
		for _, d := range g.documents[r.id] {
			files[d.File] = true
		}
	}
	var out []contract.Node
	for _, n := range g.in.Specs {
		if files[n.File] || g.in.owns(n.File) {
			out = append(out, n)
		}
	}
	return out
}

// conflictPlaces adds file and line of every route of a conflict.
func (g *generator) conflictPlaces(own []*routeInfo) {
	byID := map[string]*routeInfo{}
	for _, r := range own {
		byID[r.id] = r
	}
	for i := range g.conflicts {
		for _, id := range g.conflicts[i].Routes {
			if r := byID[id]; r != nil {
				g.conflicts[i].Places = append(g.conflicts[i].Places, RouteRef{Route: r.id, File: r.file, Line: r.line, Framework: r.framework})
			}
		}
	}
}

// ServicesInConflict are the owners whose equal routes the repository's
// document lists as conflicts although each could answer in a service of
// its own, with the number of such conflicts. It is empty when the routes
// are not split by service.
func ServicesInConflict(in Input, doc *Document) (int, []routeservice.Owner) {
	if Parts(in) == nil {
		return 0, nil
	}
	files := map[string]string{}
	for _, n := range in.Routes {
		files[n.Identity] = n.File
	}
	conflicts, owners := 0, map[string]routeservice.Owner{}
	for _, c := range doc.X.Conflicts {
		of := map[string]routeservice.Owner{}
		for _, id := range c.Routes {
			o := in.Services.Of(files[id])
			of[o.Key] = o
		}
		if len(of) < 2 {
			continue
		}
		conflicts++
		for k, o := range of {
			owners[k] = o
		}
	}
	out := make([]routeservice.Owner, 0, len(owners))
	for _, o := range owners {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return routeservice.Less(out[i], out[j]) })
	return conflicts, out
}

// File is one written document of a repository of several services.
type File struct {
	Name string
	Data []byte
}

// Files writes one document per part, named after its service, or after
// its folder with ".folder" when the service is not known (row OG-55).
// servers gives the servers of each owner.
func Files(in Input, parts []routeservice.Count, format string, servers func(routeservice.Owner) []Server) ([]File, error) {
	owners := make([]routeservice.Owner, len(parts))
	for i, p := range parts {
		owners[i] = p.Owner
	}
	names := FileNames(owners, format)
	out := make([]File, len(parts))
	for i, o := range owners {
		in.Servers = servers(o)
		data, err := Encode(GeneratePart(in, o), format)
		if err != nil {
			return nil, fmt.Errorf("the document of %s: %w", o.Label, err)
		}
		out[i] = File{names[i], data}
	}
	return out, nil
}

// FileNames gives each owner's document a file name every common file
// system accepts, distinct without regard to case.
func FileNames(owners []routeservice.Owner, format string) []string {
	if format == "" {
		format = FormatJSON
	}
	used := map[string]bool{}
	out := make([]string, len(owners))
	for i, o := range owners {
		stem := safeName(strings.ReplaceAll(o.Key, "@", "-"))
		if !o.Known {
			stem = "root.folder"
			if o.Folder != "." {
				stem = safeName(o.Folder) + ".folder"
			}
		}
		name := stem + "." + format
		for n := 2; used[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s-%d.%s", stem, n, format)
		}
		used[strings.ToLower(name)] = true
		out[i] = name
	}
	return out
}

// SafeFileName makes a repository's name a file name.
func SafeFileName(s string) string { return safeName(s) }

// safeName keeps letters, digits, '-', '_' and '.', writes anything else as
// '-', never starts with a dot or dash and avoids Windows' device names.
func safeName(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' {
			b.WriteRune(c)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), ".-")
	if len(out) > 100 {
		out = strings.TrimRight(out[:100], ".-")
	}
	if out == "" {
		return "service"
	}
	first, _, _ := strings.Cut(strings.ToLower(out), ".")
	device := first == "con" || first == "prn" || first == "aux" || first == "nul" ||
		len(first) == 4 && (strings.HasPrefix(first, "com") || strings.HasPrefix(first, "lpt")) && first[3] >= '0' && first[3] <= '9'
	if device {
		return "_" + out
	}
	return out
}

// Zip archives files and nothing else. The bytes depend only on the files:
// no time or owner is written.
func Zip(files []File) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := z.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate})
		if err != nil {
			return nil, fmt.Errorf("archiving %s: %w", f.Name, err)
		}
		if _, err := w.Write(f.Data); err != nil {
			return nil, fmt.Errorf("archiving %s: %w", f.Name, err)
		}
	}
	if err := z.Close(); err != nil {
		return nil, fmt.Errorf("closing the archive: %w", err)
	}
	return buf.Bytes(), nil
}
