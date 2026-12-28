package server

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/decision"
	"github.com/graphvein/graphvein/internal/helpkind"
)

// This file asks whether the records of a folder without any status count as
// accepted (rows HR-51 and HR-52). The question's key is the record folder.

// decisionFolderMin is the fewest records a folder is asked about with.
const decisionFolderMin = 2

func (d *helpData) decisionFolderQuestions(rd *reader) ([]helpkind.Question, error) {
	set, err := readDecisions(rd)
	if err != nil {
		return nil, err
	}
	type folder struct {
		records, open int
		first         []string
	}
	folders := map[string]*folder{}
	var names []string
	// covered counts, per declared folder, the records that an entry of
	// graphvein.yaml makes or will make accepted.
	covered := map[string]int{}
	for _, n := range set.records {
		r, err := recordOf(n)
		if err != nil {
			return nil, err
		}
		f := folders[r.Folder]
		if f == nil {
			f = &folder{}
			folders[r.Folder] = f
			names = append(names, r.Folder)
		}
		f.records++
		if r.Status.Reason != decision.NoStatus {
			continue
		}
		if a := acceptedFolderOf(n.File, d.cfg.AcceptedFolders); a != nil {
			covered[a.Folder]++
			continue
		}
		f.open++
		if len(f.first) < 3 {
			f.first = append(f.first, n.File)
		}
	}
	slices.Sort(names)
	answer := helpkind.Answer{Form: "yes_no", Hint: "Choose yes when a record in this folder is accepted once it is merged."}
	question := func(key, text string, records int) helpkind.Question {
		return helpkind.Question{Kind: helpkind.DecisionFolder, Key: key, Question: text, Records: records, Answer: answer,
			Evidence: []helpkind.Evidence{}, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
			Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "decision_folder.v1", Total: records, Parts: map[string]int{"records_accepted": records}}}
	}
	var out []helpkind.Question
	for _, name := range names {
		f := folders[name]
		if f.open < decisionFolderMin || f.open != f.records {
			continue
		}
		q := question(name, fmt.Sprintf("None of the %d records in `%s` states a status. Do records in this folder count as accepted?", f.records, name), f.records)
		q.Answer.Example, q.Answer.Result = "yes", fmt.Sprintf("up to %d records read \"accepted, declared by you\"", f.records)
		q.Answer.More = "A yes writes the folder to graphvein.yaml " + config.AcceptedFoldersKey + ". It applies at the next index run. A record that states a status, or speaks of it in another form, keeps what its file says."
		for _, p := range f.first {
			q.Evidence = append(q.Evidence, helpkind.Evidence{File: p, Text: "record without a status"})
		}
		q.Presets = []helpkind.Preset{{ID: "yes", Value: "yes", Label: "Yes, they do", Source: "choice", Count: f.records, Evidence: []helpkind.Evidence{}},
			{ID: "no", Value: "no", Label: "Leave as it is", Source: "choice", Evidence: []helpkind.Evidence{}}}
		out = append(out, q)
	}
	for _, a := range d.cfg.AcceptedFolders {
		n := covered[a.Folder]
		q := question(a.Folder, fmt.Sprintf("Records in `%s` count as accepted.", a.Folder), n)
		q.Evidence = []helpkind.Evidence{{File: config.File, Line: intPtr(a.Line), Text: a.Folder}}
		// The entry's folder is what a removal looks for.
		q.Declared = &helpkind.Declared{Value: a.Folder, Line: a.Line, Used: n > 0}
		if n == 0 {
			reason := "no record in this folder takes its status from this line"
			q.Declared.Reason = &reason
		}
		out = append(out, q)
	}
	return out, nil
}

// acceptedFolderOf is the deepest declared folder that holds a file, or nil
// (row DR-A1).
func acceptedFolderOf(file string, list []config.AcceptedFolder) *config.AcceptedFolder {
	var best *config.AcceptedFolder
	for i, a := range list {
		if (a.Folder == "." || strings.HasPrefix(file, a.Folder+"/")) && (best == nil || len(a.Folder) > len(best.Folder)) {
			best = &list[i]
		}
	}
	return best
}

func (d *helpData) previewDecisionFolder(out *previewResponse, q *helpkind.Question) {
	if q.Declared != nil {
		refuse(out, config.File+" already lists "+q.Key)
		return
	}
	if out.Value != "yes" {
		refuse(out, "nothing to write: the records keep \"status not read\"")
		return
	}
	text, err := config.SetListKey(d.cfgText, config.AcceptedFoldersKey, q.Key)
	if err != nil {
		refuse(out, err.Error())
		return
	}
	t := string(text)
	out.File, out.Text, out.Class = config.File, &t, helpkind.PreviewEstimated
	out.Summary["records_accepted"] = q.Records
	var items []previewItem
	for _, e := range q.Evidence {
		items = append(items, previewItem{Change: "changed", Name: e.File, File: e.File})
	}
	out.Items = listOf(items, 50)
	out.Checks = append(out.Checks, "no record in the folder has a status field")
	out.NotRun = append(out.NotRun, "whether a record speaks of its status in another form: such a record is not counted as accepted (exact after the next index run)")
}
