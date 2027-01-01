package routes

import (
	"encoding/json"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// Reading the stored unknown-prefix paths for display (T033, rows
// UP-29..UP-33 and UP-36 of docs/contract/claims/unknown-prefix-paths.md).
// Every view that shows a route's path reads it through these functions, so
// a path whose prefix the code does not fix is never shown, sorted or
// counted as a full path.

// NextBasePathUnresolved is the prefix reason of a Next.js route whose
// project's basePath is not read as a literal (row NX-R4: its paths entry
// has resolution "unresolved" and holds the template without the base).
const NextBasePathUnresolved = "nextjs_base_path_unresolved"

// PrefixReasonText words each prefix reason for a reader, by code.
var PrefixReasonText = map[string]string{
	"route_prefix_unresolved": "the code puts a path in front of this route that Graphvein can't read, for example one from configuration",
	"route_mount_unresolved":  "Graphvein can't follow how the router of this route is mounted",
	NextBasePathUnresolved:    "Graphvein can't read the basePath in the Next.js configuration",
}

// PrefixSettingText says why a path's prefix is not known when the code puts
// one unread value in front of it: setting is that value as the code writes it
// (cfg.BaseURL).
func PrefixSettingText(setting string) string {
	return "the code puts `" + setting + "` in front of this path, and Graphvein can't read its value"
}

// PrefixUnknownPath is one path of a route whose prefix the code does not
// fix, as the views show it: Path is the display form, the known part
// above the unknown prefix, "…" for the unknown part and the proven
// template below it (dozzle: "…/api/hosts/{host}/logs/stream"). It is
// never a full path: no view may sort, filter, place or try it as one.
type PrefixUnknownPath struct {
	Path          string  `json:"path"`
	Above         string  `json:"above,omitempty"`
	Template      string  `json:"template"`
	TrailingSlash bool    `json:"trailing_slash,omitempty"`
	Scope         string  `json:"scope"`
	Reason        string  `json:"reason"`
	Hop           *string `json:"hop"`
	// Text says why the prefix is not known where the route stores its own
	// reason (Spring MVC) or the entry names a value (PrefixSettingText);
	// PrefixReasonText words the reason code otherwise.
	Text string `json:"reason_text,omitempty"`
	// Assumptions are the ids the part below the prefix rests on (NX-V4); Texts
	// those of their texts that name something of this path.
	Assumptions []string          `json:"assumptions,omitempty"`
	Texts       map[string]string `json:"assumption_texts,omitempty"`
}

// AssumptionText is the shown text of one of the path's assumptions.
func (p PrefixUnknownPath) AssumptionText(id string) string {
	return PathAssumption{Texts: p.Texts}.Text(id)
}

// FullPathEntry reports whether a stored "paths" entry is a full composed
// path. A Next.js entry whose basePath is unresolved (row NX-R4) holds the
// template without the deployment's base, so it is not.
func FullPathEntry(entry map[string]any) bool {
	return entry["resolution"] != "unresolved"
}

// PrefixDisplay is the display form of an unknown-prefix path: above, then
// "…" for the unknown part, then the template, with the served trailing
// slash restored as servedPath does for full paths.
func PrefixDisplay(above, template string, trailingSlash bool) string {
	if trailingSlash && template != "/" {
		template += "/"
	}
	if above == "" {
		return "…" + template
	}
	return strings.TrimSuffix(above, "/") + "/…" + template
}

// PrefixUnknownPaths lists a route's paths whose prefix is unknown, from
// its stored attributes, in stored order and without repeats: the entries
// of unresolved_prefix_paths (rows UP-1..UP-8), then the "paths" entries a
// Next.js unresolved basePath leaves without their base (row NX-R4). Empty
// when the route has none.
func PrefixUnknownPaths(attrs map[string]any) []PrefixUnknownPath {
	out := []PrefixUnknownPath{}
	type shown struct {
		path, reason, text, scope string
	}
	seen := map[shown]bool{}
	add := func(p PrefixUnknownPath) {
		if text, _ := attrs[PrefixReasonAttribute].(string); text != "" {
			p.Text = text
		}
		key := shown{p.Path, p.Reason, p.Text, p.Scope}
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	for _, e := range storedEntries(attrs[UnknownPrefixAttribute]) {
		template, ok := e["template"].(string)
		if !ok {
			continue
		}
		above, _ := e["above"].(string)
		slash := e["trailing_slash"] == true
		p := PrefixUnknownPath{Path: PrefixDisplay(above, template, slash), Above: above, Template: template, TrailingSlash: slash, Scope: entryScope(e)}
		p.Reason, _ = e["prefix_reason"].(string)
		p.Assumptions, p.Texts = storedStrings(e["assumptions"]), storedTextMap(e["assumption_texts"])
		if hop, ok := e["hop"].(string); ok {
			p.Hop = &hop
		}
		if setting, _ := e["prefix_setting"].(string); setting != "" {
			p.Text = PrefixSettingText(setting)
		}
		add(p)
	}
	for _, e := range storedEntries(attrs["paths"]) {
		template, ok := e["template"].(string)
		if !ok || FullPathEntry(e) {
			continue
		}
		slash := e["trailing_slash"] == true
		add(PrefixUnknownPath{Path: PrefixDisplay("", template, slash), Template: template, TrailingSlash: slash, Scope: entryScope(e), Reason: NextBasePathUnresolved,
			Assumptions: storedStrings(e["assumptions"]), Texts: storedTextMap(e["assumption_texts"])})
	}
	return out
}

// ShownPrefixPath picks the unknown-prefix path a view shows for a route
// in a scope, as the views pick a full path: the first entry in scope
// ("test" or not), else the first; nil when there is none.
func ShownPrefixPath(list []PrefixUnknownPath, scope string) *PrefixUnknownPath {
	if len(list) == 0 {
		return nil
	}
	for i := range list {
		if (scope == "test") == (list[i].Scope == "test") {
			return &list[i]
		}
	}
	return &list[0]
}

// entryScope is a stored entry's scope: "test" when test code mounts it,
// else "production".
func entryScope(e map[string]any) string {
	if e["scope"] == "test" {
		return "test"
	}
	return "production"
}

// storedEntries reads a stored list of objects, typed (as an extractor
// builds it) or decoded from JSON (as a store returns it).
func storedEntries(v any) []map[string]any {
	if v == nil {
		return nil
	}
	if list, ok := v.([]any); ok {
		out := make([]map[string]any, 0, len(list))
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	if list, ok := v.([]map[string]any); ok {
		return list
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return out
}

// PathAssumptionText words each path assumption a full path entry can
// rest on, by id, for the views and the MCP answers: GR-V5
// (Go, docs/extract/routes.md "Go claim contract"), RO-V1 and RO-V2
// (route order, docs/extract/routes.md "FastAPI" and "Composition and
// diagnostics"), MA-3 (a path composed through a module-alias specifier,
// row CJ-U5; the entry's alias_registrations name the registering files).
var PathAssumptionText = map[string]string{
	"GR-V5":  "the wrapper function around this route passes requests on with their path unchanged",
	"GR-V7":  "the router is served from http.DefaultServeMux: assumes no package outside the module registers a handler on it at a path of its choosing (the standard library's own patterns, of net/http/pprof, expvar and net/rpc's HandleHTTP, are read)",
	"GR-V8":  "the factory returns its router; on its error path the program does not serve",
	"GR-V9":  "the router is read from a struct field: assumes no code outside the writes Graphvein reads (reflection, unsafe code, a decoder, or a write it cannot see) stores another router in that field",
	"GR-V10": "the prefix is a constant read from the repository's copy of a module that go.mod requires by version: assumes that version holds the same value",
	"GR-V11": "the value in front of this path is only a path, without a method or a host",
	"GR-V12": "another route of the same router, which Graphvein can't compare with this one, doesn't take this path",
	"MA-3":   strings.Replace(typescript.AliasAssumption, "<file>", "the file that registers it", 1),
	"NX-V4":  "no unread Next.js setting changes pageExtensions",
	"RO-V1":  "a mount at an unknown prefix may answer first: assumes the mount added before the route, whose prefix the code does not read, does not take this path",
	"RO-V2":  "a mounted app's catch-all may answer first: assumes the app or router mounted earlier below this path's prefix passes the request on",
	"RO-V3":  "this route is added before the mount that would otherwise take its path",
	"RO-V4":  "the app runs without the mount that is made only under a condition and would take this path",
}

// PathAssumptionPending are the path assumptions without an adjudicated
// evidence band (task T126; texts approved 2026-12-20 and 2026-12-21;
// GR-V10's and MA-3's on 2026-12-22): a
// link through a path entry resting on one is inferred in the "not yet
// checked on real code" band, confidence PendingPathConfidence, in-repo
// and project links alike, until an adjudication sets its band (T126
// review 2, V7: GR-V8 and GR-V9 as GR-V7).
var PathAssumptionPending = map[string]bool{"GR-V7": true, "GR-V8": true, "GR-V9": true, "GR-V10": true, "GR-V11": true, "GR-V12": true, assumeModuleAlias: true, orderAssumption: true, conditionAssumption: true, nextExtensionsAssumption: true}

// PendingPathConfidence is the confidence of a link resting on a pending
// path assumption: the fixed confidence of the "not yet checked on real
// code" evidence band (developer decision 2026-12-08).
const PendingPathConfidence = 0.3

// CapPendingPathConfidence returns confidence, lowered to
// PendingPathConfidence when ids name a pending path assumption.
func CapPendingPathConfidence(confidence float64, ids []string) float64 {
	for _, id := range ids {
		if PathAssumptionPending[id] && confidence > PendingPathConfidence {
			return PendingPathConfidence
		}
	}
	return confidence
}

// PathAssumption is one full path of a route that rests on assumptions,
// as the views and the MCP answers show it: the served path, its scope,
// the assumption ids and what they name (the wrappers of GR-V5, the
// earlier mounts of RO-V1 and RO-V2).
type PathAssumption struct {
	Path           string   `json:"path"`
	Scope          string   `json:"scope"`
	Assumptions    []string `json:"assumptions"`
	ServedThrough  []string `json:"served_through,omitempty"`
	MayAnswerFirst []string `json:"may_answer_first,omitempty"`
	// AliasRegistrations are the files of MA-3's registrations.
	AliasRegistrations []string `json:"alias_registrations,omitempty"`
	// Texts are the texts that name something of this path (SM-V1, SM-V7),
	// by id; PathAssumptionText holds the others.
	Texts map[string]string `json:"assumption_texts,omitempty"`
}

// Text is the shown text of one of the path's assumptions.
func (p PathAssumption) Text(id string) string {
	if text := p.Texts[id]; text != "" {
		return text
	}
	return PathAssumptionText[id]
}

// PathAssumptions lists a route's full paths that rest on an assumption,
// in stored order; empty when none does.
func PathAssumptions(attrs map[string]any) []PathAssumption {
	out := []PathAssumption{}
	for _, e := range storedEntries(attrs["paths"]) {
		template, ok := e["template"].(string)
		if !ok || !FullPathEntry(e) {
			continue
		}
		ids := storedStrings(e["assumptions"])
		if len(ids) == 0 {
			continue
		}
		path := template
		if e["trailing_slash"] == true && path != "/" {
			path += "/"
		}
		out = append(out, PathAssumption{Path: path, Scope: entryScope(e), Assumptions: ids, ServedThrough: storedStrings(e["served_through"]), MayAnswerFirst: storedStrings(e["may_answer_first"]), AliasRegistrations: storedStrings(e["alias_registrations"]), Texts: storedTextMap(e["assumption_texts"])})
	}
	return out
}

// storedTextMap reads a stored map of texts, typed or decoded.
func storedTextMap(v any) map[string]string {
	switch m := v.(type) {
	case map[string]string:
		return m
	case map[string]any:
		out := map[string]string{}
		for k, x := range m {
			if text, ok := x.(string); ok {
				out[k] = text
			}
		}
		return out
	}
	return nil
}

// storedStrings reads a stored list of strings, typed or decoded.
func storedStrings(v any) []string {
	switch list := v.(type) {
	case []string:
		return append([]string(nil), list...)
	case []any:
		var out []string
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
