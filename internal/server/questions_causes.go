package server

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/scan"
)

// This file places the questions in the causes of the page "What Graphvein
// couldn't read" (ADR 0145, rows HR-53 to HR-55 of
// docs/contract/claims/help-read-more.md) and asks about the folders left
// out because of their name.

// shadowingNote says what an answer about a path assumes when the routes
// beside it were not compared (UP and RO rows: shadowing not checked).
const shadowingNote = "Another route could answer some of these addresses first. Graphvein can't check that here, so links to these routes assume that none does."

// causeUnusedAnswers is the row of the answers that apply to nothing.
const causeUnusedAnswers = "unused_answers"

// questionCause is what the questions add to one cause of the page. A cause
// without a row of its own is shown by Title, Meaning and About.
type questionCause struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Meaning string `json:"meaning"`
	About   string `json:"about"`
	// Help ends the cause's row: "1 answer fixes this".
	Help   string          `json:"help"`
	Open   int             `json:"open"`
	Groups []questionGroup `json:"groups"`
	// Answered are the questions with an answer of the user in use.
	Answered []questionRef `json:"answered"`
}

type questionGroup struct {
	Title     string        `json:"title"`
	Note      string        `json:"note"`
	Questions []questionRef `json:"questions"`
}

type questionRef struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

func refsOf(list []helpkind.Question) []questionRef {
	out := make([]questionRef, len(list))
	for i, q := range list {
		out[i] = questionRef{q.Kind, q.Key}
	}
	return out
}

// questionTopics are the causes a question can belong to, in the page's
// order, with the topic of a row that holds answers only.
var questionTopics = []struct{ id, topic string }{
	{causeLeftOut, "Folders that are read"},
	{causeRoutePaths, "Route paths"},
	{causeClientCalls, "Client calls"},
	{causeBuildFolders, "Folders left out"},
	{causeDecisionFolders, "Decisions"},
}

// causeOfKind is the closed table of row HR-54.
var causeOfKind = map[string]string{
	helpkind.RoutePrefix:    causeRoutePaths,
	helpkind.ClientWrapper:  causeClientCalls,
	helpkind.EnvBase:        causeClientCalls,
	helpkind.Unplaced:       causeClientCalls,
	helpkind.IgnoreFolder:   causeBuildFolders,
	helpkind.DecisionFolder: causeDecisionFolders,
	helpkind.IncludeFolder:  causeLeftOut,
}

// waitingCauses are the causes whose declarations changed since the index
// was made: the keys of graphvein.yaml, and lines of .graphveinignore the
// scan has not read.
func waitingCauses(settings *indexSettingsDoc, list []helpkind.Question) map[string]bool {
	out := map[string]bool{}
	if settings != nil {
		for _, k := range settings.ChangedKeys {
			switch {
			case strings.HasPrefix(k, "routes."):
				out[causeRoutePaths] = true
			case strings.HasPrefix(k, "clients."):
				out[causeClientCalls] = true
			case strings.HasPrefix(k, "decisions."):
				out[causeDecisionFolders] = true
			}
		}
	}
	for _, q := range list {
		if (q.Kind == helpkind.IgnoreFolder || q.Kind == helpkind.IncludeFolder) && q.Declared != nil && q.Declared.Used && q.Declared.Reason != nil {
			out[causeOfKind[q.Kind]] = true
		}
	}
	return out
}

func answers(n int, one, many string) string {
	return amount(n, "answer ", "answers ") + pluralWord(n, one, many)
}

// whatToDo is what the page offers for answers already given: an answer
// without another choice can only be removed.
func whatToDo(given []helpkind.Question, here string) string {
	fixed := 0
	for _, q := range given {
		if q.Kind == helpkind.IncludeFolder || len(q.Presets) == 0 && !q.Answer.Other {
			fixed++
		}
	}
	them := pluralWord(len(given), "it", "them")
	switch fixed {
	case 0:
		return "Change or remove " + them + here
	case len(given):
		return "Remove " + them + here + " if you no longer need " + them
	}
	return "Remove those you no longer need" + here
}

// questionCauses groups the questions by cause (row HR-54). waiting are the
// causes with an answer the latest index run has not read.
func (d *helpData) questionCauses(list []helpkind.Question, waiting map[string]bool) []questionCause {
	out := []questionCause{}
	open, answered := map[string][]helpkind.Question{}, map[string][]helpkind.Question{}
	var unused []helpkind.Question
	for _, q := range list {
		id := causeOfKind[q.Kind]
		switch {
		case q.Declared == nil:
			open[id] = append(open[id], q)
		case q.Declared.Used:
			answered[id] = append(answered[id], q)
		default:
			unused = append(unused, q)
		}
	}
	if n := len(unused); n > 0 {
		out = append(out, questionCause{ID: causeUnusedAnswers, Title: amount(n, "answer is", "answers are") + " no longer used", Meaning: whatToDo(unused, "") + ".",
			About:  "Nothing in the latest index fits " + pluralWord(n, "this answer", "these answers") + ", for example because the code changed. " + whatToDo(unused, "") + ".",
			Groups: []questionGroup{{Questions: refsOf(unused)}}, Answered: []questionRef{}})
	}
	for _, topic := range questionTopics {
		asked, given := open[topic.id], answered[topic.id]
		if len(asked)+len(given) == 0 {
			continue
		}
		c := questionCause{ID: topic.id, Open: len(asked), Groups: []questionGroup{}, Answered: refsOf(given)}
		switch {
		case len(asked) == 0:
			c.Title, c.Meaning = topic.topic+": "+amount(len(given), "answer", "answers")+" by you", whatToDo(given, " here")+"."
			c.About = c.Meaning
		default:
			d.askedCause(&c, asked)
		}
		if waiting[c.ID] && len(given) > 0 {
			c.Help = "Index again to apply your " + pluralWord(len(given), "answer", "answers")
		}
		out = append(out, c)
	}
	return out
}

func (d *helpData) askedCause(c *questionCause, asked []helpkind.Question) {
	n := len(asked)
	switch c.ID {
	case causeRoutePaths:
		c.Title, c.Meaning = amount(n, "question", "questions")+" about route paths", "Some routes have further paths."
		c.About = "Graphvein found a further place where these routes are added, but can't read the path in front of them there."
		c.Groups, c.Help = d.pathGroups(asked)
	case causeClientCalls:
		c.Title, c.Meaning = "Graphvein can list more client calls", "Some routes may look unused."
		c.About = "An answer tells Graphvein how the code sends these requests."
		c.Help = answers(n, "helps", "help")
		c.Groups = callGroups(asked)
	case causeBuildFolders:
		c.Title, c.Meaning = amount(n, "folder looks", "folders look")+" like build output", pluralWord(n, "Its", "Their")+" code is on the map."
		c.About = "Graphvein read " + pluralWord(n, "this folder", "these folders") + ". If the files are generated or copied, leave them out, so that the map shows your own code only."
		c.Help = "Your answer decides"
		c.Groups = []questionGroup{{Questions: refsOf(asked)}}
	case causeDecisionFolders:
		c.Title, c.Meaning = amount(n, "folder holds", "folders hold")+" decisions without a status", "They don't count as accepted."
		c.About = "No decision record in " + pluralWord(n, "this folder", "these folders") + " says whether it was accepted."
		c.Help = "Your answer decides"
		c.Groups = []questionGroup{{Questions: refsOf(asked)}}
	case causeLeftOut:
		c.Title, c.Meaning = amount(n, "folder can", "folders can")+" be read", "They were left out because of their names."
		c.About = leftOutAbout
		c.Groups = []questionGroup{{Questions: refsOf(asked)}}
	}
}

// pathGroups puts the questions about the same routes together: one answer
// places these routes (row HR-55).
func (d *helpData) pathGroups(asked []helpkind.Question) ([]questionGroup, string) {
	key := func(q helpkind.Question) string {
		ids := slices.Clone(d.below[q.Key])
		sort.Strings(ids)
		return strings.Join(slices.Compact(ids), "\n")
	}
	groups := []questionGroup{}
	var single []helpkind.Question
	placed := map[string]bool{}
	needed := 0
	for _, l := range ranked(asked, key) {
		needed++
		for _, id := range d.below[l[0].Key] {
			placed[id] = true
		}
		if len(l) == 1 {
			single = append(single, l[0])
			continue
		}
		both := "All"
		if len(l) == 2 {
			both = "Both"
		}
		groups = append(groups, questionGroup{fmt.Sprintf("Answer one of these %d questions", len(l)), both + " are about the same " + amount(l[0].Records, "route", "routes") + ", so one answer is enough.", refsOf(l)})
	}
	if n := len(single); n > 0 {
		routes := map[string]bool{}
		for _, q := range single {
			for _, id := range d.below[q.Key] {
				routes[id] = true
			}
		}
		count := len(routes)
		if n == 1 {
			count = single[0].Records
		}
		groups = append(groups, questionGroup{Title: answers(n, "places", "place") + " " + amount(count, "route", "routes"), Questions: refsOf(single)})
	}
	fixes := d.doc != nil && len(d.doc.X.Unresolved) > 0
	if fixes {
		for _, u := range d.doc.X.Unresolved {
			fixes = fixes && placed[u.Route]
		}
	}
	if fixes {
		return groups, answers(needed, "fixes this", "fix this")
	}
	return groups, answers(needed, "helps", "help")
}

func callGroups(asked []helpkind.Question) []questionGroup {
	out := []questionGroup{}
	add := func(kind string, title func(n, records int) string, note string) {
		var list []helpkind.Question
		records := 0
		for _, q := range asked {
			if q.Kind == kind {
				list = append(list, q)
				records += q.Records
			}
		}
		if len(list) > 0 {
			out = append(out, questionGroup{title(len(list), records), note, refsOf(list)})
		}
	}
	place := func(n, records int) string {
		return answers(n, "places", "place") + " " + amount(records, "other call", "other calls")
	}
	add(helpkind.EnvBase, place, "Their address starts with a value that only the running program knows.")
	add(helpkind.Unplaced, place, "Graphvein can't tell which service they go to.")
	add(helpkind.ClientWrapper, func(n, _ int) string { return answers(n, "adds", "add") + " the calls of helper functions" }, "These functions send requests for their callers. Your answer says where the callers write the path.")
	return out
}

// withoutSettled drops an open question whose routes all have a path through
// another answer: written and read by the last index run, or written since
// (row HR-55).
func (d *helpData) withoutSettled(list []helpkind.Question) []helpkind.Question {
	placed := map[string]bool{}
	for _, r := range d.routes {
		for _, p := range objects(r.Attributes["paths"]) {
			if hop, _ := p["declared_prefix"].(string); hop != "" {
				placed[r.Identity] = true
			}
		}
	}
	for _, q := range list {
		if q.Declared != nil && q.Declared.Used {
			for _, id := range d.below[q.Key] {
				placed[id] = true
			}
		}
	}
	return slices.DeleteFunc(list, func(q helpkind.Question) bool {
		routes := d.below[q.Key]
		return q.Declared == nil && len(routes) > 0 && !slices.ContainsFunc(routes, func(id string) bool { return !placed[id] })
	})
}

// hopWords names the place of an answer from its key:
// "server/app.go#setup app.use".
func hopWords(key string) string {
	key = strings.TrimPrefix(key, "mount:")
	if s, err := url.PathUnescape(key); err == nil {
		return hopCode(s)
	}
	return key
}

// includeLine is the folder a line of .graphveinignore brings in, "" for any
// other line (row CR-51).
func includeLine(line string) string {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "!/") || !strings.HasSuffix(t, "/") || len(t) < 4 {
		return ""
	}
	folder := strings.NewReplacer(`\\`, `\`, `\*`, `*`, `\?`, `?`, `\[`, `[`).Replace(t[2 : len(t)-1])
	if (scan.LeftOutFolder{Path: folder}).IncludeLine() != t {
		// A pattern, not the name of one folder.
		return ""
	}
	return folder
}

// folderFilesMax is how many files stand for a folder.
const folderFilesMax = 5

// folderFiles lists the first files Git tracks in each folder a question
// offers to read: the folder is not in the index.
func (d *helpData) folderFiles(ctx context.Context, opt Options) (map[string][]string, error) {
	out := map[string][]string{}
	if len(d.includable) == 0 {
		return out, nil
	}
	folders := make([]string, 0, len(d.includable))
	for key := range d.includable {
		folders = append(folders, strings.TrimSuffix(key, "/"))
	}
	for f, files := range scan.TrackedSource(ctx, opt.Root, folders, folderFilesMax) {
		out[f+"/"] = files
	}
	return out, ctx.Err()
}

// includeQuestions asks about each folder left out because of its name that
// a line can bring in, and lists the lines already written (row HR-53).
func (d *helpData) includeQuestions(opt Options, rd *reader, last *lastRun) ([]helpkind.Question, error) {
	if opt.noCheckout {
		return nil, nil
	}
	all := func(string) bool { return true }
	part, folders, err := readLeftOut(rd, last, 0, all, func(string) *bool { return nil })
	if err != nil {
		return nil, err
	}
	written := map[string]int{}
	var order []string
	for i, l := range strings.Split(string(d.ignoreText), "\n") {
		if f := includeLine(l); f != "" {
			if _, seen := written[f]; !seen {
				order = append(order, f)
			}
			written[f] = i + 1
		}
	}
	question := func(folder string) helpkind.Question {
		return helpkind.Question{Kind: helpkind.IncludeFolder, Key: folder + "/", Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}, Evidence: []helpkind.Evidence{},
			Answer: helpkind.Answer{Form: "yes_no"}, Gain: helpkind.Gain{Unit: helpkind.UnitFilesRead, Method: "include_folder.v1", Parts: map[string]int{}}}
	}
	var out []helpkind.Question
	d.includable = map[string]leftOutFolder{}
	listed := map[string]bool{}
	for _, f := range folders {
		if f.Include == nil {
			continue
		}
		listed[f.Path] = true
		d.includable[f.Path+"/"] = f
		q := question(f.Path)
		q.Question = "Should Graphvein read `" + f.Path + "/`? " + f.Text
		q.Records = valueOf(f.SourceFiles)
		q.Gain.Total, q.Gain.Parts["files_read"] = q.Records, q.Records
		q.Evidence = append(q.Evidence, helpkind.Evidence{File: f.Path, Text: "left out: " + f.Reason})
		q.Presets = []helpkind.Preset{{ID: "yes", Value: *f.Include, Label: "Yes: read its files", Source: "choice", Count: q.Records, Evidence: []helpkind.Evidence{}}}
		q.Answer.Hint = "Choose yes when the folder holds your own code."
		q.Answer.More = "Yes writes the line " + *f.Include + " to .graphveinignore. The next index run reads the files of the folder that Git tracks."
		if line, ok := written[f.Path]; ok {
			reason := "written; the next index run reads the folder"
			q.Declared = &helpkind.Declared{Value: *f.Include, Line: line, Used: true, Reason: &reason}
		}
		out = append(out, q)
	}
	for _, folder := range order {
		if listed[folder] || !scan.LeftOutName(folder) {
			continue
		}
		q := question(folder)
		q.Question = "Graphvein reads `" + folder + "/` because of your line in " + ignoreFile + "."
		line := written[folder]
		q.Evidence = append(q.Evidence, helpkind.Evidence{File: ignoreFile, Line: &line, Text: "!/" + folder + "/"})
		q.Declared = &helpkind.Declared{Value: (scan.LeftOutFolder{Path: folder}).IncludeLine(), Line: line, Used: true}
		below := false
		for _, f := range d.files {
			if strings.HasPrefix(f.Path, folder+"/") {
				below = true
				break
			}
		}
		addsNothing := slices.ContainsFunc(part.AddsNothing, func(f includedFolder) bool { return f.Path == folder })
		if !below && !addsNothing && strings.HasPrefix(path.Base(folder), ".") {
			// An ordinary line about a folder that is on no list.
			continue
		}
		if !below {
			reason := "no file of the latest index is in this folder"
			q.Question = "Your line in " + ignoreFile + " asks Graphvein to read `" + folder + "/`."
			if addsNothing {
				reason = "Git tracks no file in this folder"
			}
			q.Declared.Used, q.Declared.Reason = false, &reason
		}
		out = append(out, q)
	}
	return out, nil
}

// includeChecks says what is known of a folder that was left out. Scripts and
// SQL files count as source, but not every reader reads them.
func includeChecks(f leftOutFolder) []string {
	if f.SourceFiles == nil {
		return []string{}
	}
	text := "Git tracks " + amount(*f.SourceFiles, "source file", "source files") + " in this folder"
	if len(f.Languages) > 0 && !slices.ContainsFunc(f.Languages, func(l string) bool { return !index.Reads(l) }) {
		text += " that Graphvein can read"
	}
	return []string{text}
}

// previewInclude previews the line that brings a folder in.
func (d *helpData) previewInclude(opt Options, out *previewResponse, q *helpkind.Question) error {
	data, err := readEditFile(ignoreFilePath(opt))
	if err != nil {
		return err
	}
	if q.Declared != nil {
		refuse(out, ignoreFile+" already has "+q.Declared.Value)
		return nil
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += out.Value + "\n"
	out.File, out.Text, out.Class = ignoreFile, &text, helpkind.PreviewEstimated
	out.BaseHash = editHash(data)
	out.Diff = unifiedDiff(ignoreFile, string(data), text)
	out.Summary["files_read"] = q.Records
	// The folder is not in the index: only what Git says of it holds.
	out.Checks, out.NotRun = includeChecks(d.includable[q.Key]), []string{}
	out.Next = "The next index run shows which routes, calls and functions it holds."
	return nil
}
