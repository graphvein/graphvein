package entry

import "strings"

// Tiers of cli_command and mcp_tool records (ADR 0103 Revision 4, design
// record D1). A fact record holds by the audited forms alone (confidence 1).
// An inferred record holds only under the named assumptions it lists in its
// `assumes` attribute; every view shows those assumptions with it and keeps
// it out of fact answers.
const (
	TierFact     = "fact"
	TierInferred = "inferred"
)

// Assumption is one named assumption an inferred record may rest on.
// Text is shown to users wherever the record appears; it never changes
// meaning between releases (a changed meaning gets a new id).
type Assumption struct {
	ID   string
	Text string
}

// Assumptions lists every assumption an inferred entry record may name, in
// id order. The per-language detail of each one is in the language's claim
// file (docs/contract/claims/entry-<language>.md, section "Assumptions").
// A form whose violation is visible in the repository's code is never
// covered by an assumption: it refuses in both tiers.
var Assumptions = []Assumption{
	{"EA-1", "The program does not change its commands, tools or the library's objects through reflection or code built at run time."},
	{"EA-2", "The library code the program is built with (installed, vendored or replaced) behaves like release <x.y.z> that was read."},
	{"EA-3", "The committed program starts: its own startup code and the library's checks at startup run without error."},
	{"EA-4", "Middleware and hooks on the server pass calls to the registered handler, apart from calls they reject (for example failed authentication), and do not hide, rename or replace tools."},
	{"EA-5", "Calls Graphvein cannot follow (into dependencies, or through function values and interface methods) return normally and do not register, rename or replace commands, tools or handlers."},
	{"EA-6", "Nothing outside the repository changes the program's arguments before it parses them."},
	{"EA-7", "The program runs as its source reads: its build steps, module loading and launchers do not change which code runs or in what order."},
	{"EA-8", "The list of subcommands that the program builds when it runs holds every command named in the file that builds it."},
	{"EA-9", "The program runs this command: of those that stand below no other, the one with the most subcommands."},
}

// Premise is the standing premise of every cli_command and mcp_tool
// record, fact and inferred alike, in every language (developer decision
// 2026-12-09; ADR 0103 Revision 4; row EF-38 of
// docs/contract/claims/entry-points.md): the committed program is valid
// for the runtime that starts it. Graphvein does not check it (each
// language's claim file lists what it leaves to the premise under
// "Standing premise"). It is shown once per answer that holds CLI or MCP
// records, never per record, and no record names it in `assumes`. It
// adds no refusal and removes none: a program the pass proves never
// loads still claims nothing. Its id cannot collide with an EA-n id.
var Premise = Assumption{
	ID:   "EP-1",
	Text: "Assumes the committed program is valid for the runtime that starts it: it parses, its modules resolve and load, and its build and launch options are valid.",
}

// ReleasePlaceholder stands in an assumption text for the release a record
// was read at (EA-2); AssumptionTextRead substitutes it.
const ReleasePlaceholder = "<x.y.z>"

// AssumptionTextRead returns the text of an assumption id for one record:
// the release placeholder replaced by the release of versionRead
// ("<module>@<release>"), or, when the record names none (a list of
// several records), by the words "the release" ("behaves like the
// release that was read").
func AssumptionTextRead(id, versionRead string) (string, bool) {
	text, ok := assumptionTemplate(id)
	if !ok || !strings.Contains(text, ReleasePlaceholder) {
		return text, ok
	}
	// The release follows the last "@" (a scoped npm name starts with one).
	if i := strings.LastIndex(versionRead, "@"); i >= 0 && versionRead[i+1:] != "" {
		release := versionRead[i+1:]
		return strings.Replace(text, "release "+ReleasePlaceholder, "release "+release, 1), true
	}
	return strings.Replace(text, "release "+ReleasePlaceholder, "the release", 1), true
}

// AssumptionTextsRead returns the texts of an assumption id for one
// record that read the releases of several libraries (releases_read,
// "<module>@<release>" each): one text per library, naming it ("The code
// of <module> the program is built with ... behaves like release x.y.z
// that was read."), in the order given; with one release or none, the one
// text of AssumptionTextRead. Only EA-2 names a release.
func AssumptionTextsRead(id string, releases []string) ([]string, bool) {
	if len(releases) < 2 {
		read := ""
		if len(releases) == 1 {
			read = releases[0]
		}
		text, ok := AssumptionTextRead(id, read)
		return []string{text}, ok
	}
	template, ok := assumptionTemplate(id)
	if !ok || !strings.Contains(template, ReleasePlaceholder) {
		return []string{template}, ok
	}
	var out []string
	for _, r := range releases {
		text, _ := AssumptionTextRead(id, r)
		if i := strings.LastIndex(r, "@"); i > 0 {
			text = strings.Replace(text, "The library code", "The code of "+r[:i], 1)
		}
		out = append(out, text)
	}
	return out, true
}

// AssumptionText returns the text of an assumption id as a list of
// several records shows it (no release substituted: "the release that was
// read"), and false for an id that is not in Assumptions.
func AssumptionText(id string) (string, bool) {
	return AssumptionTextRead(id, "")
}

// assumptionTemplate returns the stored text of an id, with its release
// placeholder.
func assumptionTemplate(id string) (string, bool) {
	for _, a := range Assumptions {
		if a.ID == id {
			return a.Text, true
		}
	}
	return "", false
}
