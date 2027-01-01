package server

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file serves the folders left out because of their name (ADR 0144,
// rows CR-48 to CR-52 of docs/contract/claims/couldnt-read.md), as a part of
// GET /api/v0/unread and on their own at leftOutFoldersPath, which an MCP
// answer reads without building the page.

const leftOutFoldersPath = "/api/v0/left-out-folders"

// firstLeftOutVersion is the first extractor version whose scan records
// these folders: an older run without a record says nothing.
const firstLeftOutVersion = 72

// Sentences every folder shares, said once (row CR-48).
const (
	leftOutAbout   = "Folders with these names usually hold build output or copied libraries."
	leftOutInclude = "If a folder holds your own code, add its line to .graphveinignore. The next index run then reads its files that Git tracks."
)

// unreadLeftOut is the part left_out_folders.
type unreadLeftOut struct {
	unreadPart
	// Count is the number of folders that may hold the project's own code;
	// null when the part is not available or Git did not answer.
	Count *int `json:"count"`
	// Text is the one line for the reader, null when there is nothing to
	// say; About and HowToInclude hold for every folder of the count.
	Text *string `json:"text"`
	// Copies has one line for each folder of copied repositories.
	Copies       []string `json:"copies"`
	About        *string  `json:"about"`
	HowToInclude *string  `json:"how_to_include"`
	// AddsNothing names the folders a line of .graphveinignore includes in
	// which Git tracks no file, each with its sentence (row CR-51).
	AddsNothing []includedFolder `json:"adds_nothing"`
	// NotChecked names the folder names met while Git did not answer (row
	// CR-52).
	NotChecked []string                  `json:"not_checked"`
	Folders    unreadList[leftOutFolder] `json:"folders"`
}

type includedFolder struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

type leftOutFolder struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Text   string `json:"text"`
	// Counted is false for a folder that holds no code of the project
	// (agent folders, installed packages, copied repositories).
	Counted     bool     `json:"counted"`
	SourceFiles *int     `json:"source_files"`
	Languages   []string `json:"languages"`
	// Generated is a file in the folder that shows it was generated.
	Generated *string `json:"generated"`
	// Include is the line of the root .graphveinignore that includes the
	// folder, null when no line can.
	Include *string `json:"include"`
	Test    *bool   `json:"test"`
}

func missingLeftOut(reason string, limit int) unreadLeftOut {
	return unreadLeftOut{unreadPart: missingPart(reason), Copies: []string{}, AddsNothing: []includedFolder{}, NotChecked: []string{}, Folders: listOf[leftOutFolder](nil, limit)}
}

// leftOutUnknown says why a run's missing records prove nothing, "" when
// they do.
func leftOutUnknown(last *lastRun) string {
	switch {
	case last == nil:
		return reasonNotIndexed
	case last.Indexer.Name != builtinIndexer:
		return reasonExternalIndexer
	}
	m := extractorsVersion.FindStringSubmatch(last.Indexer.Version)
	if m == nil {
		return reasonVersionUnreadable
	}
	if n, err := strconv.Atoi(m[1]); err != nil || n < firstLeftOutVersion {
		return reasonBeforePass
	}
	return ""
}

// readLeftOut builds the part from the stored records. keep and test decide
// by the folder's path; test answers null when the rules are not known. The
// second result is every folder, the list before its limit.
func readLeftOut(rd *reader, last *lastRun, limit int, keep func(folder string) bool, test func(folder string) *bool) (unreadLeftOut, []leftOutFolder, error) {
	if reason := leftOutUnknown(last); reason != "" {
		return missingLeftOut(reason, limit), nil, nil
	}
	records, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{scan.CodeLeftOut, scan.CodeNotChecked, scan.CodeAddsNothing}, nil)
	if err != nil {
		return unreadLeftOut{}, nil, fmt.Errorf("reading the folders left out: %w", err)
	}
	folders, notChecked := parseLeftOut(records)
	kept := folders[:0]
	for _, f := range folders {
		if keep(f.Path) {
			kept = append(kept, f)
		}
	}
	scan.SortLeftOut(kept)
	out := unreadLeftOut{unreadPart: availablePart(), Copies: append([]string{}, scan.CopiesSummary(kept)...), AddsNothing: []includedFolder{}, NotChecked: notChecked}
	for _, d := range records {
		if d.Code == scan.CodeAddsNothing {
			out.AddsNothing = append(out.AddsNothing, includedFolder{d.File, scan.AddsNothingText(d.File)})
		}
	}
	items := make([]leftOutFolder, 0, len(kept))
	count := 0
	for _, f := range kept {
		item := leftOutFolder{Path: f.Path, Name: f.Name(), Reason: f.Reason, Text: f.Text(), Counted: f.OwnCode(), Languages: f.Languages, Test: test(f.Path)}
		if item.Languages == nil {
			item.Languages = []string{}
		}
		if f.SourceFiles >= 0 {
			n := f.SourceFiles
			item.SourceFiles = &n
		}
		if f.Generated != "" {
			item.Generated = &f.Generated
		}
		if line := f.IncludeLine(); line != "" {
			item.Include = &line
		}
		if item.Counted {
			count++
		}
		items = append(items, item)
	}
	out.Folders = listOf(items, limit)
	if len(notChecked) == 0 {
		out.Count = &count
	}
	if text := scan.LeftOutSummary(kept, notChecked); text != "" {
		about, how := leftOutAbout, leftOutInclude
		out.Text, out.About, out.HowToInclude = &text, &about, &how
	}
	return out, items, nil
}

func parseLeftOut(records []contract.Diagnostic) ([]scan.LeftOutFolder, []string) {
	var folders []scan.LeftOutFolder
	notChecked := []string{}
	for _, d := range records {
		if f, ok := scan.ParseLeftOut(d); ok {
			folders = append(folders, f)
		}
		if names, ok := scan.ParseNotChecked(d); ok {
			notChecked = append(notChecked, names...)
		}
	}
	return folders, notChecked
}

// leftOutFoldersResponse is the answer of leftOutFoldersPath.
type leftOutFoldersResponse struct {
	APIVersion     int           `json:"api_version"`
	Repository     string        `json:"repository"`
	Index          *lastRun      `json:"index"`
	Scope          string        `json:"scope"`
	LeftOutFolders unreadLeftOut `json:"left_out_folders"`
}

func computeLeftOutFolders(h *apiHandler, q url.Values) (readFunc, error) {
	scope, err := archScopeParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		cfg, err := h.opt.loadConfig()
		if err != nil {
			return nil, badRequest("reading graphvein.yaml: %v", err)
		}
		if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
			return nil, err
		}
		test := func(folder string) *bool {
			t := testscope.ClassifyFolder(folder, cfg.Tests) == testscope.Test
			return &t
		}
		keep := func(folder string) bool { return scope != scopeProduction || !*test(folder) }
		out := leftOutFoldersResponse{Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope}
		if out.LeftOutFolders, _, err = readLeftOut(rd, out.Index, unreadDefaultLimit, keep, test); err != nil {
			return nil, err
		}
		return out, nil
	}, nil
}
