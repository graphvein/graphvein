// Package helpkind is the closed kind table of "Help Graphvein read more"
// (ADR 0108, claim contract docs/contract/claims/help-read-more.md): the
// questions the "What Graphvein couldn't read" page asks about unknowns
// with a deterministic answer, the shape of a question and its answer
// presets, the ranking rule and the environment file reader the
// environments section and the presets share. The server detects the
// questions from the stored index and serves them (GET /api/v0/questions);
// the MCP server lists them read-only through the same view (tool
// unknowns).
package helpkind

import (
	"sort"
)

// Kind ids, in kind order (the ranking's tie break).
const (
	RoutePrefix   = "route_prefix"
	ClientWrapper = "client_wrapper"
	EnvBase       = "env_base"
	Unplaced      = "unplaced_outbound"
	IgnoreFolder  = "ignore_folder"
	// DecisionFolder asks whether the records of a folder in which none
	// states a status count as accepted.
	DecisionFolder = "decision_folder"
	// IncludeFolder reads a folder that was left out because of its name.
	IncludeFolder = "include_folder"
)

// When a declaration applies (ADR 0088's words).
const (
	AppliesNextIndexRun = "next_index_run"
)

// Preview classes (row HR-9).
const (
	PreviewExact     = "exact"
	PreviewEstimated = "estimated"
)

// Gain units (row HR-5, CR-31: never one mixed total). ReadsMore counts
// links and records an answer adds or changes; LeftOut counts records an
// answer removes from the map; FilesRead counts source files an answer has
// read, whose records are not known before.
const (
	UnitReadsMore = "reads_more"
	UnitLeftOut   = "left_out"
	UnitFilesRead = "files_read"
)

// Kind is one row of the kind table.
type Kind struct {
	ID string `json:"id"`
	// Label is the kind's plain name; Plural the filter chip's.
	Label string `json:"label"`
	// File and Key are where the declaration is written.
	File string `json:"file"`
	Key  string `json:"key"`
	// Applies says when a declaration takes effect.
	Applies string `json:"applies"`
	// Preview is exact (the matcher rerun over stored calls) or estimated.
	Preview string `json:"preview"`
	// Assumption is the id every record or link resting on the
	// declaration carries.
	Assumption string `json:"assumption"`
	// Unit is the gain unit the kind ranks by.
	Unit string `json:"unit"`
	// Wired is false for a kind whose detector reads a stored status no
	// pass on this build writes yet.
	Wired bool `json:"wired"`
	// Row is the kind's block of rows in the claim contract.
	Row string `json:"row"`
}

// Kinds is the closed kind table in kind order (row HR-1). A kind not in
// it is never served (row HR-D).
var Kinds = []Kind{
	{RoutePrefix, "Route prefix", "graphvein.yaml", "routes.prefixes", AppliesNextIndexRun, PreviewExact, "user_declared_route_prefix", UnitReadsMore, true, "HR-15"},
	{ClientWrapper, "Request helper", "graphvein.yaml", "clients.wrappers", AppliesNextIndexRun, PreviewEstimated, "user_declared_wrapper", UnitReadsMore, true, "HR-24"},
	{EnvBase, "Base address", "graphvein.yaml", "clients.env_bases", AppliesNextIndexRun, PreviewExact, "user_declared_env_base", UnitReadsMore, true, "HR-20"},
	{Unplaced, "Outside service", "graphvein.yaml", "clients.external_bases", AppliesNextIndexRun, PreviewEstimated, "user_declared_external_base", UnitReadsMore, true, "HR-27"},
	{IgnoreFolder, "Leave out folder", ".graphveinignore", "(one line per folder)", AppliesNextIndexRun, PreviewEstimated, "", UnitLeftOut, true, "HR-29"},
	{DecisionFolder, "Decision folder", "graphvein.yaml", "decisions.accepted_folders", AppliesNextIndexRun, PreviewEstimated, "", UnitReadsMore, true, "HR-51"},
	{IncludeFolder, "Read folder", ".graphveinignore", "(one line per folder)", AppliesNextIndexRun, PreviewEstimated, "", UnitFilesRead, true, "HR-53"},
}

// KindByID returns the kind row of id.
func KindByID(id string) (Kind, bool) {
	for _, k := range Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

func kindOrder(id string) int {
	for i, k := range Kinds {
		if k.ID == id {
			return i
		}
	}
	return len(Kinds)
}

// Evidence is one place a question or a preset rests on.
type Evidence struct {
	File string `json:"file"`
	Line *int   `json:"line"`
	// Text is the stored expression or a short description; never a
	// hidden value.
	Text string `json:"text"`
}

// Preset is one answer Graphvein found while indexing (row HR-7). It is
// never applied without a confirm and never pre-selected.
type Preset struct {
	ID    string `json:"id"`
	Value string `json:"value"`
	Label string `json:"label"`
	// Source says where the preset was found: calls, path_value,
	// env_file, parameter, choice.
	Source string `json:"source"`
	// Environment names the environment of an env_file preset.
	Environment string     `json:"environment,omitempty"`
	Count       int        `json:"count"`
	Evidence    []Evidence `json:"evidence"`
	// Gain is the preset's preview count in the kind's unit, when the
	// server computed one for the list (null: preview on request).
	Gain *int `json:"gain"`
}

// Hidden is a value the classifier withholds: its file, line and rule,
// never the value (row HR-8).
type Hidden struct {
	Key  string `json:"key"`
	File string `json:"file"`
	Line int    `json:"line"`
	Rule string `json:"rule"`
	Text string `json:"text"`
}

// Answer is how a question is answered. The panel shows Hint and the
// example under "Other"; More is the technical rule, shown on request
// (the "more" tooltip), never in the hint itself.
type Answer struct {
	// Form is path (a path or "/"), base (a path or an http(s) origin),
	// argument (a parameter of the function), yes_no, choice.
	Form string `json:"form"`
	// Hint is one short plain sentence: what to enter or choose.
	Hint string `json:"hint"`
	// Example is a value built from this repository's own data that gives
	// a sensible result; Result is what that value gives (the URL called,
	// the path served), empty when there is nothing to show.
	Example string `json:"example"`
	Result  string `json:"result"`
	// More is the technical rule: the accepted forms and what uses the
	// answer (links, try-it, the next index run).
	More string `json:"more"`
	// Other is false when only the presets can be chosen.
	Other bool `json:"other"`
	// Prefix asks for the text a function puts in front of the path, beside
	// a preset (client wrapper, row HR-25); nil for every other kind.
	Prefix *PrefixAnswer `json:"prefix,omitempty"`
}

// PrefixAnswer is the text in front of the path: Suggested is what the
// function writes there, "" when that was not read, with the place it stands.
type PrefixAnswer struct {
	Suggested string    `json:"suggested"`
	Evidence  *Evidence `json:"evidence"`
	Hint      string    `json:"hint"`
}

// Gain is a question's ranking count with its parts (row HR-5).
type Gain struct {
	Unit   string `json:"unit"`
	Total  int    `json:"total"`
	Method string `json:"method"`
	// Parts in the unit's words, e.g. {"routes_placed": 3, "links_changed": 5}.
	Parts map[string]int `json:"parts"`
}

// Declared is the declaration already written for a question's key.
type Declared struct {
	Value string `json:"value"`
	Line  int    `json:"line"`
	// Used is false for a stale declaration (row HR-12); Reason says why.
	Used   bool    `json:"used"`
	Reason *string `json:"reason"`
	// Prefix is the text in front of the path a clients.wrappers entry
	// names, so a changed answer keeps it.
	Prefix string `json:"prefix,omitempty"`
}

// Question is one unknown asked about.
type Question struct {
	Kind     string     `json:"kind"`
	Key      string     `json:"key"`
	Question string     `json:"question"`
	Evidence []Evidence `json:"evidence"`
	// Records is how many stored records stand behind the unknown.
	Records  int       `json:"records"`
	Answer   Answer    `json:"answer"`
	Presets  []Preset  `json:"presets"`
	Hidden   []Hidden  `json:"hidden"`
	Gain     Gain      `json:"gain"`
	Declared *Declared `json:"declared"`
	// DependsOn names other questions whose answers this one's gain
	// needs (owncast's wrapper calls need the environment base).
	DependsOn []string `json:"depends_on"`
	// Notes are plain sentences the panel shows under the question.
	Notes []string `json:"notes"`
	// Suggested is the one route of the repository an unplaced call's
	// path matches (row SI-6's suggested target, never a link), as the
	// user sees routes; null when there is none.
	Suggested *Suggested `json:"suggested"`
}

// Suggested is a suggested target route: its identity (for a link to
// the route), method, shown path, file and line, and Text, the whole in
// words ("ANY /plugins/*  webserver/router/router.go:42").
type Suggested struct {
	Route  string `json:"route"`
	Method string `json:"method"`
	Path   string `json:"path"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Text   string `json:"text"`
}

// Rank orders questions (row HR-5): stale declarations first, then open
// questions of the reads-more unit by gain, then folders to read by their
// files, then left-out ones by gain, then answered ones; ties by kind order, then key.
func Rank(list []Question) {
	group := func(q Question) int {
		switch {
		case q.Declared != nil && !q.Declared.Used:
			return 0
		case q.Declared != nil:
			return 4
		case q.Gain.Unit == UnitLeftOut:
			return 3
		case q.Gain.Unit == UnitFilesRead:
			return 2
		}
		return 1
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if ga, gb := group(a), group(b); ga != gb {
			return ga < gb
		}
		if a.Gain.Total != b.Gain.Total {
			return a.Gain.Total > b.Gain.Total
		}
		if oa, ob := kindOrder(a.Kind), kindOrder(b.Kind); oa != ob {
			return oa < ob
		}
		return a.Key < b.Key
	})
}

// SortPresets orders presets by evidence (row HR-7): count descending,
// then value.
func SortPresets(list []Preset) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Value < list[j].Value
	})
}
