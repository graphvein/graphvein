package clients

import (
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Workspace build outputs in the axios rows (row AX-B1 of
// docs/extract/clients.md). The tracking of axios objects (AX-T1) and the
// check of dynamic loads (WO-R2) refuse an import of a workspace package
// whose build output the checkout does not hold. When they refuse, they
// run once more over the sources rows WS-1 and WS-2 of
// docs/lang/typescript-structure.md name for such outputs; every rule
// applies to those sources as to any other, so a function there that is
// not read, or a rewrite, refuses as before. A link accepted only that way
// rests on AssumeWorkspaceBuild for every output read.

// AssumeWorkspaceBuild is the id of typescript.BuildAssumption (text
// approved 2026-12-22).
const AssumeWorkspaceBuild = "WS-V1"

// workspaceBuildAdjudicated counts the adjudicated links under
// AssumeWorkspaceBuild (all correct); it changes only with an adjudication
// of real links.
const workspaceBuildAdjudicated = 0

// WorkspaceBuildBand is the confidence of a link under
// AssumeWorkspaceBuild.
func WorkspaceBuildBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "AX-B1", Set: AssumeWorkspaceBuild, Adjudicated: workspaceBuildAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// builtAudit is audit's second run, over the build outputs' sources; nil
// when there are none.
func (r *resolver) builtAudit() *axiosAudit {
	built := r.modules.NewBuilt()
	if built == nil {
		return nil
	}
	plain := r.modules
	r.modules = built
	a := r.runAudit()
	r.modules = plain
	a.builds = built.BuildUses()
	if len(a.builds) == 0 {
		return nil
	}
	return &a
}

// builtLoads repeats row WO-R2's check of dynamic loads over the build
// outputs' sources: whether a load writes the default object of file then,
// and whether every load is read.
func (r *resolver) builtLoads(file string, rules testscope.Rules) (bool, bool) {
	if r.loadBuilt == nil {
		built := r.modules.NewBuilt()
		if built == nil {
			return false, false
		}
		b := *r
		b.modules = built
		b.woLoaded, b.woReached, b.woHanded = nil, nil, nil
		r.loadBuilt = &b
	}
	written, places := r.loadBuilt.dynamicallyLoaded(file, rules)
	if written || len(places) > 0 {
		return written, false
	}
	uses := r.loadBuilt.modules.BuildUses()
	if len(uses) == 0 {
		return false, false
	}
	r.loadBuilds = uses
	return false, true
}

// callBuilds are the build outputs a call's reading rests on: the axios
// audit's for an axios request, and the load check's for a call through a
// wrapper (any wrapper: which object it reaches is not kept).
func (r *resolver) callBuilds(q request) []typescript.BuildUse {
	var out []typescript.BuildUse
	if q.library == "axios" {
		out = append(out, r.axiosReadingOf(q.object).builds...)
	}
	if q.wrapper != "" {
		for _, b := range r.loadBuilds {
			if !slices.Contains(out, b) {
				out = append(out, b)
			}
		}
	}
	return out
}

// markWorkspaceBuilds puts the assumption on the linked alternatives of
// an axios call whose URL is read only under builds, and lowers its links
// to the band.
func markWorkspaceBuilds(attrs map[string]any, builds []typescript.BuildUse, edges []contract.Edge) {
	if len(builds) == 0 || len(edges) == 0 {
		return
	}
	woTag("AX-B1")
	var list []map[string]any
	for _, b := range builds {
		list = append(list, map[string]any{"package": b.Package, "output": b.Output, "source": b.Source, "config": b.Config})
	}
	attrs["workspace_builds"] = list
	band := WorkspaceBuildBand()
	for i := range edges {
		if edges[i].Confidence > band {
			edges[i].Confidence = band
		}
	}
}

// workspaceBuildAssumes adds the assumption's id to the call's assumes.
func workspaceBuildAssumes(attrs map[string]any) {
	if len(objectList(attrs["workspace_builds"])) == 0 {
		return
	}
	assumes, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), assumes...), AssumeWorkspaceBuild)
}

// WorkspaceBuildTexts are the shown texts of a call's AssumeWorkspaceBuild,
// one per build output read.
func WorkspaceBuildTexts(attrs map[string]any) []LinkAssumption {
	var out []LinkAssumption
	for _, b := range objectList(attrs["workspace_builds"]) {
		text := func(key string) string { s, _ := b[key].(string); return s }
		use := typescript.BuildUse{Package: text("package"), Output: text("output"), Source: text("source"), Config: text("config")}
		out = append(out, LinkAssumption{ID: AssumeWorkspaceBuild, Text: use.Text()})
	}
	return out
}
