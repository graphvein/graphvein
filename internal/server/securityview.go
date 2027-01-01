package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file answers GET /api/v0/security (ADR 0142,
// docs/contract/claims/security-overview.md, rows SV-*): what the code and
// the deployment files declare about security, per kind with its rows, and
// what to look at first. A kind joins by one function in securityKinds.

const securityPath = "/api/v0/security"

// firstSecurityVersion is the first extractor version that stores the places
// of passwords and the address of a published port (row SV-1).
const firstSecurityVersion = 72

type securityResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	// Known is false for an index that does not hold these facts, with the
	// reason; First and Kinds are empty then, which says nothing about the
	// repository.
	Known  bool    `json:"known"`
	Reason *string `json:"reason"`
	// Files is the number of files the index read.
	Files int `json:"files"`
	// ConfigError is set when graphvein.yaml does not load: the test and
	// documentation folders it names are not applied then.
	ConfigError *string `json:"config_error,omitempty"`
	// IDE says whether the ide links of the rows could be built; null when
	// Known is false.
	IDE *ideStatus `json:"ide"`
	// First is what to look at first: one entry per cause (row SV-5).
	// FirstMore is the number of causes that are left out of it.
	First     []securityEntry `json:"first"`
	FirstMore int             `json:"first_more"`
	Kinds     []securityKind  `json:"kinds"`
}

// securityKind is one kind of the overview: its count and its rows.
type securityKind struct {
	Kind string `json:"kind"`
	// Count is the number of entries in code, deployment files and CI;
	// Groups counts every group, tests and examples included.
	Count  int            `json:"count"`
	Groups map[string]int `json:"groups,omitempty"`
	// InFiles is the number of files the entries of Count are in.
	InFiles int `json:"in_files"`
	// NotKnown is how many entries of Count could not be decided.
	NotKnown int `json:"not_known"`
	// ToReplace and Public are parts of Count: texts that ask to be replaced,
	// and keys their service means to be public.
	ToReplace int `json:"to_replace,omitempty"`
	Public    int `json:"public_by_design,omitempty"`
	// Read is what was read, so that a count of zero says where nothing was
	// seen.
	Read securityRead `json:"read"`
	// Text is the line under the count.
	Text string `json:"text"`
	// About is what holds for every row.
	About string `json:"about,omitempty"`
	// Assumptions are what the inferred rows rest on, each once with the number
	// of listed rows it covers (row SV-9). A row without one is a fact.
	Assumptions []securityAssumption `json:"assumptions,omitempty"`
	// Notes are the explanations rows share, each once with the number of
	// listed rows it covers (row SV-6). A row names them by id.
	Notes []securityNote `json:"notes"`
	// Rows are the entries; those in tests only with tests=true.
	// The login checks have none here: GET /api/v0/access lists them.
	Rows any `json:"rows,omitempty"`
	// CallsNotKnown are the calls whose address is not known (row SO-11), NotKnown
	// of them outside tests, examples and documentation.
	CallsNotKnown []outsideCall `json:"calls_not_known,omitempty"`
	// Login are the counts of the login checks (row SV-10).
	Login *securityLogin `json:"login,omitempty"`

	entries []securityEntry
	// more is the number of causes entries leaves out.
	more int
}

// securityNote is one explanation. Its id starts with the kind, so an entry of
// the first list can name it too.
type securityNote struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Count int    `json:"count"`
	// one is Text said of a single row, "" when Text fits both.
	one string
}

// securityAssumption is what rows rest on whose place was recognised in one way
// (secretplaces.Family). Right of Judged claims on public repositories held.
type securityAssumption struct {
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
	Right      int     `json:"right"`
	Judged     int     `json:"judged"`
	Count      int     `json:"count"`
}

// securityInferred marks a row or an entry that rests on an assumption, which
// Assumption names by its id.
type securityInferred struct {
	Provenance string  `json:"provenance"`
	Confidence float64 `json:"confidence"`
	Assumption string  `json:"assumption"`
}

// passwordAssumptions are the assumptions of the places of passwords, in the
// order a header shows them.
var passwordAssumptions = []struct {
	family secretplaces.Family
	text   string
}{
	{secretplaces.ByName, "Graphvein recognises passwords by their name and form, so a place may hold something else."},
	{secretplaces.ByFormat, "Graphvein recognises private keys and tokens of known services by their format, so a place may hold a text that only looks like one."},
}

// inferredBy is the mark of a place of this form.
func inferredBy(form string) *securityInferred {
	f := secretplaces.FamilyOf(form)
	return &securityInferred{Provenance: "inferred", Confidence: f.Confidence, Assumption: "passwords." + f.Assumes}
}

// assumptionsOf are the assumptions the listed rows rest on, with their counts.
func assumptionsOf(rows []passwordRow) []securityAssumption {
	var out []securityAssumption
	for _, a := range passwordAssumptions {
		s := securityAssumption{ID: "passwords." + a.family.Assumes, Text: a.text, Confidence: a.family.Confidence, Right: a.family.Right, Judged: a.family.Judged}
		for _, r := range rows {
			if r.Assumption == s.ID {
				s.Count++
			}
		}
		if s.Count > 0 {
			out = append(out, s)
		}
	}
	return out
}

// Explanations rows of the overview share.
const (
	noteNotSet         = "passwords.not_set"
	noteCondition      = "passwords.condition"
	noteLocal          = "passwords.local"
	noteToReplace      = "passwords.to_replace"
	notePublic         = "passwords.public"
	noteNoAddress      = "ports.no_address"
	noteAllAddresses   = "ports.all_addresses"
	noteDefault        = "ports.default"
	noteUnset          = "ports.unset"
	noteUnreadable     = "ports.address_not_read"
	noteNetworkAddress = "ports.network_address"
	noteMachineNetwork = "ports.machine_network"
)

// securityNotes are the texts in the order a header shows them.
var securityNotes = []securityNote{
	{ID: noteNotSet, Text: "The value is used when the variable is not set."},
	{ID: noteCondition, Text: "The code uses the value under a condition."},
	{ID: noteLocal, Text: "The address is on the machine itself, such as localhost."},
	{ID: noteToReplace, Text: "The text asks to be replaced. A program started with this file as it is uses the text as the password."},
	{ID: notePublic, Text: "The service gives this key to every web or mobile client, so it is public by design."},
	{ID: noteNoAddress, Text: "The entry names no address, so Docker opens the port on every address of the machine."},
	{ID: noteAllAddresses, Text: "The entry names 0.0.0.0 or [::], which stands for every address of the machine."},
	{ID: noteMachineNetwork, Text: "The service uses the machine's network (network_mode: host), so every port it listens on is opened there."},
	{ID: noteNetworkAddress, Text: "The entry names no address, and a network of this file sets one (host_binding_ipv4)."},
	{ID: noteDefault, Text: "The port, its address or the network is the default of a variable. Compose uses it when the variable is not set."},
	{ID: noteUnset, Text: "A variable without a default decides the port, its address or the network."},
	{ID: noteUnreadable, Text: "The text where the address stands is no IP address."},
}

// notesOf are the explanations the listed rows name, with their counts.
func notesOf(ids [][]string) []securityNote {
	count := map[string]int{}
	for _, row := range ids {
		for _, id := range row {
			count[id]++
		}
	}
	out := []securityNote{}
	for _, n := range securityNotes {
		if n.Count = count[n.ID]; n.Count > 0 {
			out = append(out, n)
		}
	}
	return out
}

type securityRead struct {
	// Files is the number of files read to the end for this kind.
	Files int `json:"files"`
	// NotRead are the files of the kind that could not be read.
	NotRead []string `json:"not_read"`
	// LeftOut says why the others are not in Files, one entry per cause,
	// those that can change the count first (row SV-3).
	LeftOut []securityLeftOut `json:"left_out"`
}

// securityLeftOut is one reason why files are not in the count.
type securityLeftOut struct {
	Cause string   `json:"cause"`
	Count int      `json:"count"`
	Text  string   `json:"text"`
	Files []string `json:"files"`
}

// Causes of securityLeftOut.
const (
	leftNotRead    = "not_read"
	leftTooLarge   = secretplaces.TooLarge
	leftLongLines  = secretplaces.LongLines
	leftTokensOnly = "tokens_only"
	leftKeysOnly   = "keys_only"
	leftNotInIndex = "not_in_index"
)

// leftOutTexts are the sentence of each cause for one file and for several.
var leftOutTexts = []struct{ cause, one, many string }{
	{leftNotRead, "1 file could not be read, for example because it is not UTF-8 text.", "%d files could not be read, for example because they are not UTF-8 text."},
	{leftNotInIndex, "1 file that include or extends names was not read, because it is not in this index.", "%d files that include or extends names were not read, because they are not in this index."},
	{leftTooLarge, "1 file is larger than 2 MB. It was searched for private keys and tokens of known services only.", "%d files are larger than 2 MB. They were searched for private keys and tokens of known services only."},
	{leftLongLines, "1 file has lines over 5,000 characters. Those lines were searched for private keys and tokens of known services only.", "%d files have lines over 5,000 characters. Those lines were searched for private keys and tokens of known services only."},
	{leftTokensOnly, "1 file is documentation, a translation or of a type without rules for passwords. It was searched for private keys and tokens of known services only.", "%d files are documentation, translations or of a type without rules for passwords. They were searched for private keys and tokens of known services only."},
	{leftKeysOnly, "1 file is a lock file, a bundle or a source map. It was searched for private keys only.", "%d files are lock files, bundles or source maps. They were searched for private keys only."},
}

// leftOut lists the causes that have files. A file can stand under a cause
// more than once, as one that names two others.
func leftOut(files map[string][]string) []securityLeftOut {
	out := []securityLeftOut{}
	for _, t := range leftOutTexts {
		list := files[t.cause]
		if len(list) == 0 {
			continue
		}
		sort.Strings(list)
		e := securityLeftOut{Cause: t.cause, Count: len(list), Text: t.one, Files: slices.Compact(slices.Clone(list))}
		if len(list) > 1 {
			e.Text = fmt.Sprintf(t.many, len(list))
		}
		out = append(out, e)
	}
	return out
}

// securityEntry is one cause in the list of what to look at first.
type securityEntry struct {
	// ID names the cause: it stays when lines move or counts change.
	ID string `json:"id"`
	// Step is the place in the fixed order (row SV-5). It is no rating.
	Step  int    `json:"step"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Detail names the places; names of the code stand between backticks.
	Detail string   `json:"detail"`
	Keys   []string `json:"keys"`
	// The entry rests on the assumption of its rows; nil for facts.
	*securityInferred
	// Notes are the ids of explanations in the kind's notes.
	Notes []string `json:"notes,omitempty"`
	// last puts an entry behind the others of its step, replace behind those
	// of every step.
	last, replace bool
}

// Steps of the first list, in the order of the design.
const (
	stepServiceKeys     = 1
	stepRoutes          = 2
	stepCodePasswords   = 3
	stepDeployPasswords = 4
	stepDatabases       = 5
	stepNotEncrypted    = 6
	stepNotDecided      = 7
)

// maxFirst bounds the first list, maxPasswordFiles the entries of step 4.
const (
	maxFirst         = 6
	maxPasswordFiles = 2
)

// securityInput is what every kind reads.
type securityInput struct {
	files []contract.Node
	tests testscope.Rules
	docs  testscope.Rules
	// withTests lists the rows of test files too.
	withTests bool
	// access are the options login checks are read with.
	access access.Options
	// present builds the editor links of listed rows.
	present *presenter
	// handler and runs answer for the routes without a caller as the API view
	// does.
	handler *apiHandler
	runs    []store.Run
}

// securityKinds are the kinds of the overview in their order.
var securityKinds = []func(rd *reader, in securityInput) (securityKind, error){
	loginKind,
	passwordKind,
	outsideSystems,
	portKind,
	uncalledRoutes,
}

func computeSecurity(h *apiHandler, q url.Values) (readFunc, error) {
	withTests, err := boolParam(q, "tests")
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		out := securityResponse{Repository: h.opt.Repository, Index: indexOf(runs), First: []securityEntry{}, Kinds: []securityKind{}}
		known, reason := factsKnown(out.Index, firstSecurityVersion)
		if !known {
			out.Reason = &reason
			return out, nil
		}
		out.Known = true
		cfg, err := h.opt.loadConfig()
		if err != nil {
			text := secretclass.ParseError(err).Error()
			out.ConfigError, cfg = &text, config.Config{}
		}
		if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
			return nil, err
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		in := securityInput{handler: h, runs: runs, present: h.newPresenterReading(hashes, editor, filesReadOf(ctx).plain(h.opt.Root)), tests: cfg.Tests, docs: cfg.Docs, withTests: withTests}
		if in.access, err = h.opt.accessOptions(ctx, cfg.Access); err != nil {
			return nil, err
		}
		if in.files, err = rd.nodes("file"); err != nil {
			return nil, err
		}
		out.Files, out.IDE = len(in.files), &in.present.ide
		if out.IDE.Error != nil && out.ConfigError != nil {
			// The text without what it quotes of the file.
			out.IDE.Error = out.ConfigError
		}
		for _, read := range securityKinds {
			k, err := read(rd, in)
			if err != nil {
				return nil, err
			}
			out.First = append(out.First, k.entries...)
			out.FirstMore += k.more
			out.Kinds = append(out.Kinds, k)
		}
		sort.SliceStable(out.First, func(i, j int) bool {
			a, b := out.First[i], out.First[j]
			if a.replace != b.replace {
				return b.replace
			}
			if a.Step != b.Step {
				return a.Step < b.Step
			}
			if a.last != b.last {
				return b.last
			}
			return len(a.Keys) > len(b.Keys)
		})
		if len(out.First) > maxFirst {
			out.FirstMore += len(out.First) - maxFirst
			out.First = out.First[:maxFirst]
		}
		return out, nil
	}, nil
}

// counted reports a group whose entries are in the count (row SV-2): tests,
// examples and documentation are counted apart.
func counted(group string) bool {
	return group == secretplaces.GroupCode || group == secretplaces.GroupDeployment || group == secretplaces.GroupCI
}

func newGroups() map[string]int {
	out := map[string]int{}
	for _, g := range secretplaces.Groups {
		out[g] = 0
	}
	return out
}

// entryKeys gives every row a key that holds no line, so moving one keeps it;
// a second row of the same key gets a number.
type entryKeys map[string]int

func (k entryKeys) of(parts ...string) string {
	key := strings.Join(parts, ":")
	if k[key]++; k[key] > 1 {
		return key + "@" + strconv.Itoa(k[key])
	}
	return key
}

// filesWithDiagnostics are the files of diagnostics with one of the codes, a
// file as often as it has one.
func (rd *reader) filesWithDiagnostics(codes ...string) ([]string, error) {
	diagnostics, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, codes, nil)
	if err != nil {
		return nil, fmt.Errorf("reading %s diagnostics: %w", strings.Join(codes, ", "), err)
	}
	var out []string
	for _, d := range diagnostics {
		out = append(out, d.File)
	}
	return out, nil
}

// noTextCodes are the diagnostics of files that have no record in the index:
// a file that is not text or not UTF-8, that could not be opened, or whose
// records were refused.
var noTextCodes = []string{"file_binary", "file_not_utf8", "file_read", "extract_invalid_record"}

// notReadFiles are the files that could not be read, by the kind's own code
// and by those of noTextCodes that wanted accepts: an image is no file a kind
// reads.
func (rd *reader) notReadFiles(code string, wanted func(code, file string) bool) ([]string, error) {
	own, err := rd.filesWithDiagnostics(code)
	if err != nil {
		return nil, err
	}
	other, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, noTextCodes, nil)
	if err != nil {
		return nil, fmt.Errorf("reading the diagnostics of files without a record: %w", err)
	}
	set := map[string]bool{}
	for _, f := range own {
		set[f] = true
	}
	for _, d := range other {
		if wanted(d.Code, d.File) {
			set[d.File] = true
		}
	}
	return sortedKeys(set), nil
}

func countOf(n int, one, many string) string {
	return amount(n, one, many)
}

// noneSeen is a count of zero (row SV-3): it says where nothing was seen.
// The count leaves tests, examples and documentation out, and so does the
// sentence, whatever was found in them.
func noneSeen(read securityRead, one, many string) string {
	out := "none seen outside tests, examples and documentation in " + countOf(read.Files, one, many) + unreadText(read, one, many)
	part := 0
	for _, l := range read.LeftOut {
		if l.Cause != leftNotRead && l.Cause != leftNotInIndex {
			part += l.Count
		}
	}
	if part > 0 {
		out += " · " + countOf(part, one+" was", many+" were") + " read in part"
	}
	return out
}

// unreadText names the files that can make a count too low.
func unreadText(read securityRead, one, many string) string {
	out := ""
	if n := len(read.NotRead); n > 0 {
		out += " · " + countOf(n, one, many) + " could not be read"
	}
	for _, l := range read.LeftOut {
		if l.Cause == leftNotInIndex {
			out += " · " + countOf(l.Count, "file named by include or extends was", "files named by include or extends were") + " not read"
		}
	}
	return out
}

// firstOf joins the first few of a list: "a, b, c and 2 more".
func firstOf(list []string) string {
	const shown = 4
	if len(list) <= shown {
		return strings.Join(list, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(list[:shown], ", "), len(list)-shown)
}

// Passwords and tokens.

// passwordRow is one place (rows SO-1 to SO-7). It holds no value, and
// nothing about one.
type passwordRow struct {
	*securityInferred
	Key   string `json:"key"`
	Row   string `json:"row"`
	Group string `json:"group"`
	File  string `json:"file"`
	Line  int    `json:"line"`
	// Name is what the value is given to, "" when nothing names it.
	Name string `json:"name"`
	Form string `json:"form"`
	// Service names the service of a token, Setting the variable whose
	// absence makes the value apply.
	Service string   `json:"service,omitempty"`
	Setting string   `json:"setting,omitempty"`
	Notes   []string `json:"notes,omitempty"`
	// ToReplace and Public are the marks of rows that are listed last and
	// are not in the count.
	ToReplace bool `json:"to_replace,omitempty"`
	Public    bool `json:"public_by_design,omitempty"`
	// Source is the id GET /api/v0/source shows the lines around the place by,
	// with every value masked; IDE opens the place in the editor.
	Source string         `json:"source,omitempty"`
	IDE    *query.IDELink `json:"ide"`
	local  bool
}

// order is the place of a row's class in the list.
func (r passwordRow) order() int {
	switch {
	case r.Public:
		return 2
	case r.ToReplace:
		return 1
	}
	return 0
}

var passwordForms = map[string]bool{secretplaces.PrivateKey: true, secretplaces.ServiceToken: true, secretplaces.Address: true, secretplaces.FixedValue: true}

// passwordsRead says which files were read to the end for every row, and why
// the others were not.
func passwordsRead(files []contract.Node, unread []string) securityRead {
	left := map[string][]string{leftNotRead: slices.Clone(unread)}
	out := securityRead{NotRead: unread}
	for _, n := range files {
		if slices.Contains(unread, n.File) {
			continue
		}
		held, _ := n.Attributes[secretplaces.Attribute].(map[string]any)
		part, _ := held["part"].(string)
		switch reading := secretplaces.ReadingOf(n.File); {
		case part != "":
			left[part] = append(left[part], n.File)
		case reading == secretplaces.ReadTokens:
			left[leftTokensOnly] = append(left[leftTokensOnly], n.File)
		case reading == secretplaces.ReadKeys:
			left[leftKeysOnly] = append(left[leftKeysOnly], n.File)
		default:
			out.Files++
		}
	}
	out.LeftOut = leftOut(left)
	return out
}

func passwordKind(rd *reader, in securityInput) (securityKind, error) {
	out := securityKind{Kind: "passwords", Groups: newGroups(), About: "Graphvein shows the name and the place of a value, never the value. It doesn't know whether a value is in use."}
	unread, err := rd.notReadFiles(secretplaces.FailedCode, func(code, file string) bool {
		return code != "file_binary" || secretplaces.ReadingOf(file) == secretplaces.ReadAll
	})
	if err != nil {
		return out, err
	}
	out.Read = passwordsRead(in.files, unread)
	keys := entryKeys{}
	var notes [][]string
	rows, all, files := []passwordRow{}, []passwordRow{}, map[string]bool{}
	for _, n := range in.files {
		held, _ := n.Attributes[secretplaces.Attribute].(map[string]any)
		group, _ := held["group"].(string)
		if _, ok := out.Groups[group]; !ok {
			continue
		}
		for _, p := range objects(held["places"]) {
			group := group
			if inTest, _ := p["in_test"].(bool); inTest {
				group = secretplaces.GroupTest
			}
			r := passwordRow{Group: group, File: n.File, Line: intOf(p["line"])}
			r.Row, _ = p["row"].(string)
			r.Name, _ = p["name"].(string)
			r.Form, _ = p["form"].(string)
			r.Service, _ = p["service"].(string)
			r.Setting, _ = p["setting"].(string)
			r.local, _ = p["local"].(bool)
			if r.Setting != "" {
				r.Notes = append(r.Notes, noteNotSet)
			}
			if condition, _ := p["condition"].(bool); condition {
				r.Notes = append(r.Notes, noteCondition)
			}
			if r.local {
				r.Notes = append(r.Notes, noteLocal)
			}
			if r.ToReplace, _ = p["to_replace"].(bool); r.ToReplace {
				r.Notes = append(r.Notes, noteToReplace)
			}
			if r.Public, _ = p["public"].(bool); r.Public {
				r.Notes = append(r.Notes, notePublic)
			}
			if !passwordForms[r.Form] {
				continue
			}
			r.Key, r.securityInferred = keys.of(r.Row, r.File, r.Name), inferredBy(r.Form)
			out.Groups[group]++
			if counted(group) {
				out.Count++
				files[r.File] = true
				switch {
				case r.Public:
					out.Public++
				case r.ToReplace:
					out.ToReplace++
				}
			}
			all = append(all, r)
			if group != secretplaces.GroupTest || in.withTests {
				r.Source, r.IDE = in.present.sourceID(r.File), in.present.link(r.File, contract.Span{StartLine: r.Line, EndLine: r.Line})
				rows = append(rows, r)
				notes = append(notes, r.Notes)
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].order() < rows[j].order() })
	out.InFiles, out.Rows, out.Notes, out.Assumptions = len(files), rows, notesOf(notes), assumptionsOf(rows)
	out.Text = "in " + countOf(len(files), "file", "files") + unreadText(out.Read, "file", "files")
	if out.Count == 0 {
		out.Text = noneSeen(out.Read, "file", "files")
	}
	if out.ToReplace > 0 {
		out.Text += " · " + partOf(out.ToReplace, out.Count, "a text to replace", "texts to replace")
	}
	if out.Public > 0 {
		out.Text += " · " + partOf(out.Public, out.Count, "a key that is public by design", "keys that are public by design")
	}
	out.entries, out.more = firstPasswords(all)
	return out, nil
}

// partOf says how many entries of a count are of one sort.
func partOf(n, all int, one, many string) string {
	switch {
	case all == 1:
		return "it is " + one
	case n == all:
		return fmt.Sprintf("all %d are %s", n, many)
	case n == 1:
		return fmt.Sprintf("1 of %d is %s", all, one)
	}
	return fmt.Sprintf("%d of %d are %s", n, all, many)
}

func intOf(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case json.Number: // the store decodes numbers with UseNumber
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return 0
}

// firstPasswords are steps 1, 3 and 4 of the first list, and the number of
// files left out of step 4. A file is an entry of texts to replace only when it
// holds nothing else; a key that is public by design is none.
func firstPasswords(rows []passwordRow) ([]securityEntry, int) {
	place := func(r passwordRow, withFile bool) string {
		name := "`" + r.Name + "`"
		if r.Name == "" {
			name = map[string]string{secretplaces.PrivateKey: "private key", secretplaces.ServiceToken: r.Service, secretplaces.Address: "an address", secretplaces.FixedValue: "a password or token"}[r.Form]
		}
		if withFile {
			return fmt.Sprintf("%s in %s:%d", name, shortPath(r.File), r.Line)
		}
		return fmt.Sprintf("%s line %d", name, r.Line)
	}
	byFile, order := map[string][]passwordRow{}, []string{}
	put := func(prefix string, r passwordRow) {
		k := prefix + r.File
		if byFile[k] == nil {
			order = append(order, k)
		}
		byFile[k] = append(byFile[k], r)
	}
	var code, codeReplace []passwordRow
	replace := map[string][]passwordRow{}
	for _, r := range rows {
		switch {
		case r.Public:
		case r.ToReplace && r.Group == secretplaces.GroupCode:
			codeReplace = append(codeReplace, r)
		case r.ToReplace && r.Group == secretplaces.GroupDeployment:
			replace[r.File] = append(replace[r.File], r)
		case r.ToReplace:
		case r.Group == secretplaces.GroupTest:
		case r.Service == secretplaces.WebToken && !counted(r.Group):
			// A signed token in an example or a documentation page shows what
			// one looks like, and it expires.
		case r.Form == secretplaces.PrivateKey || r.Form == secretplaces.ServiceToken:
			put("1", r)
		case r.Group == secretplaces.GroupCode:
			code = append(code, r)
		case r.Group == secretplaces.GroupDeployment:
			put("4", r)
		}
	}
	var out []securityEntry
	entry := func(step int, id, title string, rows []passwordRow, withFile bool) securityEntry {
		// The rows of an entry are of one family: keys and tokens of known
		// services have entries of their own.
		e := securityEntry{ID: "passwords." + id, Step: step, Kind: "passwords", Title: title, securityInferred: inferredBy(rows[0].Form), last: true}
		var places []string
		for _, r := range rows {
			e.Keys = append(e.Keys, r.Key)
			places = append(places, place(r, withFile))
			e.last = e.last && r.local
		}
		e.Detail = firstOf(places)
		return e
	}
	if len(code) > 0 {
		out = append(out, entry(stepCodePasswords, "code", "The code may hold "+countOf(len(code), "password or token", "passwords and tokens"), code, true))
	}
	toReplace := func(step int, id, title string, rows []passwordRow, withFile bool) securityEntry {
		e := entry(step, id, title+countOf(len(rows), "text to replace", "texts to replace"), rows, withFile)
		e.replace, e.Notes = true, []string{noteToReplace}
		return e
	}
	if len(code) == 0 && len(codeReplace) > 0 {
		out = append(out, toReplace(stepCodePasswords, "code_to_replace", "The code holds ", codeReplace, true))
	}
	var files []securityEntry
	for _, r := range rows {
		if list := replace[r.File]; len(list) > 0 && byFile["4"+r.File] == nil {
			files = append(files, toReplace(stepDeployPasswords, "to_replace:"+r.File, r.File+" holds ", list, false))
			delete(replace, r.File)
		}
	}
	for _, k := range order {
		rows := byFile[k]
		if k[0] == '4' {
			files = append(files, entry(stepDeployPasswords, "file:"+k[1:], k[1:]+" may hold "+countOf(len(rows), "password or token", "passwords and tokens"), rows, false))
			continue
		}
		what := "a private key"
		if rows[0].Form == secretplaces.ServiceToken {
			what = article(rows[0].Service)
		}
		if len(rows) > 1 {
			what = strconv.Itoa(len(rows)) + " keys and tokens of known services"
		}
		out = append(out, entry(stepServiceKeys, "keys:"+k[1:], k[1:]+" may hold "+what, rows, false))
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].replace != files[j].replace {
			return files[j].replace
		}
		if files[i].last != files[j].last {
			return files[j].last
		}
		return len(files[i].Keys) > len(files[j].Keys)
	})
	shown := min(len(files), maxPasswordFiles)
	return append(out, files[:shown]...), len(files) - shown
}

func article(s string) string {
	if s != "" && strings.ContainsRune("AEIOaeio", rune(s[0])) {
		return "an " + s
	}
	return "a " + s
}

// shortPath is the last two parts of a path.
func shortPath(file string) string {
	parts := strings.Split(file, "/")
	return strings.Join(parts[max(0, len(parts)-2):], "/")
}

// Published ports.

// portRow is one published port of a Compose service (rows SO-12 to SO-14),
// or a service on the machine's network (SO-19).
type portRow struct {
	Key     string `json:"key"`
	Row     string `json:"row"`
	Group   string `json:"group"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Service string `json:"service"`
	// Image is the image as written, "" when the file names none; Built says
	// that the service is built from this repository.
	Image string `json:"image"`
	Built bool   `json:"built_here,omitempty"`
	// ImageFile is the file the image stands in when it is not File: the
	// base file of the folder, to which File adds.
	ImageFile string `json:"image_file,omitempty"`
	// Database names the database of the image (row SO-14).
	Database string `json:"database,omitempty"`
	// Published and Target are ports or ranges; "" when a variable decides
	// them. Chosen says that Docker chooses the published port.
	Published string `json:"published"`
	Target    string `json:"target"`
	Protocol  string `json:"protocol"`
	Chosen    bool   `json:"chosen_by_docker,omitempty"`
	// Opened is every_address, this_machine, named_address, machine_network
	// or not_known; Address is the address the entry names.
	Opened  string `json:"opened"`
	Address string `json:"address,omitempty"`
	// Defaults are variables whose default is used here, Unset those without
	// a default.
	Defaults []string `json:"defaults,omitempty"`
	Unset    []string `json:"unset,omitempty"`
	Notes    []string `json:"notes,omitempty"`
	// Source is the id of the file, as on a password row; IDE opens the entry
	// in the editor.
	Source string         `json:"source,omitempty"`
	IDE    *query.IDELink `json:"ide"`
	// networkAddress says that a network of the file names the address.
	networkAddress bool
}

// portNotes are the explanations of where a port is opened.
func portNotes(r portRow) []string {
	var out []string
	switch {
	case r.Opened == deploy.MachineNetwork:
		out = append(out, noteMachineNetwork)
	case r.networkAddress:
		out = append(out, noteNetworkAddress)
	case r.Opened == deploy.EveryAddress && r.Address == "":
		out = append(out, noteNoAddress)
	case r.Opened == deploy.EveryAddress:
		out = append(out, noteAllAddresses)
	case r.Opened == deploy.AddressNotKnown && len(r.Unset) == 0:
		out = append(out, noteUnreadable)
	}
	if len(r.Defaults) > 0 {
		out = append(out, noteDefault)
	}
	if len(r.Unset) > 0 {
		out = append(out, noteUnset)
	}
	return out
}

// baseImages are the services of the Compose files that Docker Compose reads
// first in their folders, by folder and name. Another file of the folder adds to
// them, and often names no image (row SO-14).
func baseImages(services, files []contract.Node) map[string]contract.Node {
	held := map[string]bool{}
	for _, n := range files {
		held[n.File] = true
	}
	out := map[string]contract.Node{}
	for _, n := range services {
		dir := path.Dir(n.File)
		if base, _ := deploy.DefaultPair(dir, func(f string) bool { return held[f] }); n.File == base {
			out[dir+"\x00"+n.Name] = n
		}
	}
	return out
}

// merged joins two lists of names, each name once.
func merged(a, b []string) []string {
	out := slices.Clone(a)
	for _, name := range b {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func portKind(rd *reader, in securityInput) (securityKind, error) {
	out := securityKind{Kind: "ports", Groups: newGroups(), Read: securityRead{NotRead: []string{}, LeftOut: []securityLeftOut{}},
		About: "Each Compose file is read by itself. Another file, a profile or an environment file can change what is opened."}
	services, err := rd.nodes("deploy_service")
	if err != nil {
		return out, err
	}
	unread, err := rd.notReadFiles(deploy.ComposeUnreadCode, func(_, file string) bool { return deploy.ComposeFile(file) })
	if err != nil {
		return out, err
	}
	named, err := rd.filesWithDiagnostics(deploy.NamedUnreadCode)
	if err != nil {
		return out, err
	}
	out.Read.NotRead, out.Read.LeftOut = unread, leftOut(map[string][]string{leftNotRead: slices.Clone(unread), leftNotInIndex: named})
	images := baseImages(services, in.files)
	read := map[string]bool{}
	for _, n := range in.files {
		if deploy.ComposeFile(n.File) {
			read[n.File] = true
		}
	}
	for _, n := range services {
		read[n.File] = true
	}
	for _, f := range unread {
		delete(read, f)
	}
	out.Read.Files = len(read)
	keys, files, machine := entryKeys{}, map[string]bool{}, 0
	var notes [][]string
	rows, all := []portRow{}, []portRow{}
	sort.SliceStable(services, func(i, j int) bool {
		a, b := services[i], services[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Span != nil && b.Span != nil && a.Span.StartLine < b.Span.StartLine
	})
	for _, n := range services {
		group := secretplaces.Group(n.File, in.tests, in.docs)
		base := portRow{Row: "SO-12", Group: group, File: n.File, Service: n.Name}
		base.Image, _ = n.Attributes["image"].(string)
		imageName, _ := n.Attributes["image_name"].(string)
		if built := n.Attributes["build_context_as_written"] != nil || n.Attributes["build_context"] != nil; built {
			base.Built = true
		} else if base.Image == "" {
			if from, ok := images[path.Dir(n.File)+"\x00"+n.Name]; ok && from.File != n.File {
				base.Image, _ = from.Attributes["image"].(string)
				imageName, _ = from.Attributes["image_name"].(string)
				base.ImageFile = from.File
			}
		}
		base.Database = deploy.Database(imageName)
		if n.Span != nil {
			base.Line = n.Span.StartLine
		}
		var found []portRow
		mode, _ := n.Attributes["network_mode"].(string)
		network := deploy.ReadNetwork(mode)
		bound, _ := n.Attributes["network_address"].(bool)
		switch network.Mode {
		case deploy.NotPublished:
		case deploy.MachineNetwork:
			r := base
			r.Row, r.Opened, r.Defaults, r.Unset = "SO-19", deploy.MachineNetwork, network.Defaults, network.Unset
			r.Key = keys.of(r.Row, r.File, r.Service)
			found = append(found, r)
		default:
			for _, entry := range objects(n.Attributes["ports"]) {
				p, ok := deploy.ReadPort(entry)
				if !ok {
					continue
				}
				r := base
				r.Published, r.Target, r.Protocol, r.Chosen = p.Published, p.Target, p.Protocol, p.Chosen
				r.Opened, r.Address, r.Defaults, r.Unset = p.Opened, p.Address, merged(network.Defaults, p.Defaults), merged(network.Unset, p.Unset)
				if bound && r.Opened == deploy.EveryAddress && r.Address == "" {
					r.Opened, r.networkAddress = deploy.AddressNotKnown, true
				}
				if network.Mode == deploy.NetworkNotKnown {
					r.Opened, r.Address, r.networkAddress = deploy.AddressNotKnown, "", false
				}
				if p.Line > 0 {
					r.Line = p.Line
				}
				r.Key = keys.of(r.Row, r.File, r.Service, r.Published+"/"+r.Target+"/"+r.Protocol)
				found = append(found, r)
			}
		}
		for _, r := range found {
			r.Notes = portNotes(r)
			all = append(all, r)
			if group != secretplaces.GroupTest || in.withTests {
				r.Source, r.IDE = in.present.sourceID(r.File), in.present.link(r.File, contract.Span{StartLine: r.Line, EndLine: r.Line})
				rows = append(rows, r)
				notes = append(notes, r.Notes)
			}
			if r.Opened == deploy.MachineNetwork {
				if counted(group) {
					machine++
				}
				continue
			}
			out.Groups[group]++
			if counted(group) {
				out.Count++
				files[r.File] = true
				if r.Opened == deploy.AddressNotKnown {
					out.NotKnown++
				}
			}
		}
	}
	out.InFiles, out.Rows, out.Notes = len(files), rows, notesOf(notes)
	switch {
	case out.Count > 0:
		out.Text = "in " + countOf(len(files), "Compose file", "Compose files")
		if out.NotKnown > 0 {
			out.Text += fmt.Sprintf(" · %d not known", out.NotKnown)
		}
		out.Text += unreadText(out.Read, "Compose file", "Compose files")
	case out.Read.Files == 0 && len(unread) == 0:
		out.Text = "no Compose file seen in " + countOf(len(in.files), "file", "files")
	default:
		out.Text = noneSeen(out.Read, "Compose file", "Compose files")
	}
	if machine > 0 {
		out.Text += " · " + countOf(machine, "service uses the machine's network", "services use the machine's network")
	}
	out.entries = firstPorts(all)
	return out, nil
}

// firstPorts is step 5 of the first list: databases opened on every address.
// Why the port is open there is a note, stated once however many there are.
func firstPorts(rows []portRow) []securityEntry {
	var out []securityEntry
	for _, r := range rows {
		if r.Database == "" || r.Opened != deploy.EveryAddress || !counted(r.Group) {
			continue
		}
		title := fmt.Sprintf("%s publishes the database %s", r.File, r.Service)
		switch {
		case r.Published != "":
			title += " on port " + r.Published
		case r.Chosen:
			title += " on a port Docker chooses"
		}
		detail := fmt.Sprintf("Line %d. Image: `%s`", r.Line, r.Image)
		if r.ImageFile != "" {
			detail += " in " + r.ImageFile
		}
		out = append(out, securityEntry{ID: "ports." + r.Key, Step: stepDatabases, Kind: "ports", Title: title, Detail: detail, Keys: []string{r.Key}, Notes: r.Notes})
	}
	return out
}
