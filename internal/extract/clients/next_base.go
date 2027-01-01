package clients

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/routes"
)

// The basePath of a Next.js application that comes from a setting (row NX-L4 of
// docs/extract/routes.md): `basePath: env.NEXT_PUBLIC_BASE_PATH ?? ""`. Next.js
// accepts only an empty value or a path there, so an address of the same
// application that is a route's whole template reaches the route when the
// setting is empty. A path that the code or a committed file gives it counts
// instead.

// AssumeNextBase is the id of what such a link rests on.
const AssumeNextBase = "NX-V5"

// nextBaseAdjudicated counts the judged settings behind such links.
const nextBaseAdjudicated = 0

// sameBaseConfidence is that of row NX-L1 for a path whose start is not known.
const sameBaseConfidence = 0.6

// nextBase is the basePath of one application: the setting, and the path that
// file gives it; without a file it is the path the code takes when the setting
// is not there.
type nextBase struct{ setting, path, file string }

// Attributes of a call's address that is linked under AssumeNextBase, and of one
// that has the application's own basePath setting in front of it.
const (
	routeBase     = "route_base_setting"
	routeBasePath = "route_base_path"
	routeBaseFile = "route_base_path_file"
	sameSetting   = "same_base_setting"
	// callSettings are, until the address is matched, the environment variables
	// that its base reads.
	callSettings = "call_settings"
)

// withNextBases gives the Next.js routes the setting of their basePath.
func (r *resolver) withNextBases(m matcher) matcher {
	bases := map[string]*nextBase{}
	for i := range m {
		if !nextFramework(m[i].framework) || !unresolvedBasePath(m[i]) {
			continue
		}
		base, known := bases[m[i].project]
		if !known {
			base = r.nextBaseOf(m[i].project)
			bases[m[i].project] = base
		}
		m[i].base = base
	}
	return m
}

func (r *resolver) nextBaseOf(project string) *nextBase {
	file := routes.NextConfigFile(r.sources, project)
	f := r.files[file]
	if file == "" || f.Next == nil || f.Next.Config == nil || f.Next.Config.BasePathExpression == nil {
		return nil
	}
	v := r.baseValuesOf(baseSource{file: file, checked: true, value: *f.Next.Config.BasePathExpression})
	if v.unread || v.several || v.never || len(v.origins) > 0 || len(v.written) > 1 {
		return nil
	}
	if len(v.written) == 1 {
		w := v.written[0]
		if w.behind || w.named || w.page {
			return nil
		}
		if w.setting != "" && len(v.settings) == 0 {
			// A committed file gives the setting the path.
			return &nextBase{setting: w.setting, path: w.path, file: w.file}
		}
		if len(v.settings) == 1 && v.settings[0].environment && !v.empty {
			return &nextBase{setting: v.settings[0].name, path: w.path}
		}
		return nil
	}
	if len(v.settings) == 1 && v.settings[0].environment {
		return &nextBase{setting: v.settings[0].name}
	}
	return nil
}

// sameBase reports an address with the basePath setting of a route's application
// in front of it.
func sameBase(r route, attrs map[string]any) bool {
	list, _ := attrs[callSettings].([]string)
	return r.base != nil && len(list) == 1 && list[0] == r.base.setting
}

// dropCallSettings removes callSettings from a call that is not matched.
func dropCallSettings(attrs map[string]any) {
	paths, _ := attrs["paths"].([]map[string]any)
	for _, p := range paths {
		delete(p, callSettings)
	}
}

// linkNextBase links an address that no row above gives a route (row NX-L4). It
// returns the one route of the calling application whose template it is, and the
// ids of what the route's path rests on.
func (m matcher) linkNextBase(file, method string, call []string, attrs map[string]any) (string, *nextBase, []string) {
	project, _ := m.nextOrigin(file)
	if project == "" || attrs["origin"] != nil || attrs["origin_resolution"] == "unresolved" || attrs["exact_only"] == true || attrs[exactOnly] == true {
		return "", nil, nil
	}
	switch attrs["base"] {
	case "none", "literal", "constant", "configured":
	default:
		return "", nil, nil
	}
	var found []route
	var assumes []string
	best, bestMethod := 0, -1
	for _, r := range m {
		if r.base == nil || r.project != project || !nextFramework(r.framework) {
			continue
		}
		methodScore := 1
		if r.method != method {
			if r.method != "ANY" && !(method == "HEAD" && r.method == "GET" && headServesGet[r.framework]) {
				continue
			}
			methodScore = 0
		}
		for _, p := range r.paths {
			if p.Template == "" || p.Resolution != "unresolved" || p.Scope == "test" && attrs["scope"] != "test" {
				continue
			}
			whole := append(segments(r.base.path), segments(p.Template)...)
			variants := [][]string{whole}
			if p.Optional && len(whole) > 0 && param(whole[len(whole)-1]) {
				variants = append(variants, whole[:len(whole)-1])
			}
			for _, v := range variants {
				score, ok := pathScore(call, v)
				if !ok || score == 0 || strings.HasPrefix(v[len(v)-1], "{*") {
					continue
				}
				if score < best || score == best && methodScore < bestMethod {
					continue
				}
				if score > best || methodScore > bestMethod {
					found, assumes = nil, nil
				}
				best, bestMethod = score, methodScore
				if !slices.ContainsFunc(found, func(f route) bool { return f.identity == r.identity }) {
					found, assumes = append(found, r), append(assumes, p.Assumptions...)
				}
			}
		}
	}
	if len(found) != 1 {
		return "", nil, nil
	}
	// A rewrite of the configuration may take the address first.
	at := found[0]
	at.basePath = &at.base.path
	if plan := m.nextPlan(at, call, attrs); plan.mode != "" {
		nextTag("NX-L3")
		return "", nil, nil
	}
	return at.identity, at.base, assumes
}

// nextBaseConfidence is the confidence of a link under AssumeNextBase.
func nextBaseConfidence() float64 {
	c, _, ok := entry.InferredFamily{Family: "NX-L4", Set: AssumeNextBase, Adjudicated: nextBaseAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// NextBaseText is the shown text of AssumeNextBase for a call's stored
// attributes: one text for each address, joined.
func NextBaseText(attrs map[string]any) string {
	var out []string
	for _, p := range objectList(attrs["paths"]) {
		text := func(key string) string { s, _ := p[key].(string); return s }
		setting, template := text(routeBase), text("template")
		if setting == "" || p["status"] != "linked" {
			continue
		}
		s := ""
		switch path, file := text(routeBasePath), text(routeBaseFile); {
		case path == "":
			s = fmt.Sprintf("`%s` is empty, so `%s` is the whole address", setting, template)
		case file == "":
			s = fmt.Sprintf("`%s` is not set, so the code uses `%s` and `%s` is the whole address", setting, path, template)
		default:
			s = fmt.Sprintf("`%s` is `%s`, as in `%s`, so `%s` is the whole address", setting, path, file, template)
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return strings.Join(out, "; ")
}

// SamePrefixText names the setting that stands in front of a call and of the
// route (UP-V2), "" when they are not known to be one setting.
func SamePrefixText(attrs map[string]any) string {
	var out []string
	for _, p := range objectList(attrs["paths"]) {
		if name, _ := p[sameSetting].(string); name != "" && p["status"] == "linked" {
			if s := fmt.Sprintf("`%s` stands in front of the address of this call and of the route", name); !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return strings.Join(out, "; ")
}
