package server

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// This file is the kind "uncalled_routes" of the security overview (rows SO-15
// and SV-13): the routes without a caller, with the verdicts of ADR 0114 as
// GET /api/v0/api/endpoints gives them.

const uncalledKind = "uncalled_routes"

// uncalledNote is the id of a verdict's sentence.
func uncalledNote(verdict string) string { return uncalledKind + "." + verdict }

// uncalledRow is a route without a linked caller.
type uncalledRow struct {
	// Key is the route's identity.
	Key    string `json:"key"`
	Row    string `json:"row"`
	Method string `json:"method"`
	Path   string `json:"path"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	// Verdict is the one of ADR 0114. Known is true for "no caller found" only:
	// for any other verdict, whether something calls the route is not known.
	Verdict string `json:"verdict"`
	Known   bool   `json:"known"`
	// PossibleCallers counts the calls that may reach the route.
	PossibleCallers int            `json:"possible_caller_count,omitempty"`
	Notes           []string       `json:"notes"`
	IDE             *query.IDELink `json:"ide"`
}

func uncalledRoutes(rd *reader, in securityInput) (securityKind, error) {
	out := securityKind{Kind: uncalledKind, Notes: []securityNote{}, Read: securityRead{Files: len(in.files), NotRead: []string{}, LeftOut: []securityLeftOut{}},
		About: "Other programs may call a route. That no caller was found here is no proof that the route is unused."}
	read, err := computeEndpoints(in.handler, url.Values{"transport": {httpTransport.Name}})
	if err != nil {
		return out, err
	}
	body, err := read(rd.ctx, rd, in.runs)
	if err != nil {
		return out, fmt.Errorf("reading the routes without a caller: %w", err)
	}
	answer, ok := body.(endpointsResponse)
	if !ok {
		return out, fmt.Errorf("the routes answer with %T", body)
	}
	rows, routes, files := []uncalledRow{}, 0, map[string]bool{}
	for _, t := range answer.Transports {
		list, _ := t.Endpoints.([]routeRow)
		routes += len(list)
		for _, r := range list {
			if r.Uncalled == nil {
				continue
			}
			row := uncalledRow{Key: r.ID, Row: "SO-15", Method: textOf(r.Method), Path: uncalledPath(r), File: r.File, Verdict: r.Uncalled.Verdict, Known: r.Uncalled.Verdict == uncalled.NoCaller,
				PossibleCallers: r.Uncalled.PossibleCount, Notes: []string{uncalledNote(r.Uncalled.Verdict)}}
			if r.Line != nil {
				row.Line = *r.Line
			}
			row.IDE = in.present.link(row.File, contract.Span{StartLine: row.Line, EndLine: row.Line})
			if row.Known {
				out.Count++
				files[row.File] = true
			} else {
				out.NotKnown++
			}
			rows = append(rows, row)
		}
		if t.Uncalled != nil {
			for _, v := range t.Uncalled.Verdicts {
				out.Notes = append(out.Notes, securityNote{ID: uncalledNote(v.Verdict), Text: v.Text, Count: v.Count, one: v.One})
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Known != rows[j].Known {
			return rows[i].Known
		}
		return rows[i].Path < rows[j].Path || rows[i].Path == rows[j].Path && rows[i].Method < rows[j].Method
	})
	out.Rows, out.InFiles = rows, len(files)
	switch {
	case routes == 0:
		out.Text = "no routes seen in " + countOf(len(in.files), "file", "files")
		n, err := readNotRead(rd, indexOf(in.runs), in.tests, scopeProduction)
		if err != nil {
			return out, err
		}
		if left := n.of(notReadIn[httpTransport.Name]...); left != nil {
			out.Text = "routes not read"
			out.Read.LeftOut = append(out.Read.LeftOut, routesLeftOut(left))
		}
	case out.Count > 0:
		out.Text = "of " + countOf(routes, "route", "routes")
	default:
		out.Text = "none seen"
	}
	if out.NotKnown > 0 {
		out.Text += fmt.Sprintf(" · %d not known", out.NotKnown)
	}
	return out, nil
}

// uncalledPath is the path of a route as the API page shows it. "…" stands for
// the address its router is mounted below, when that is not known.
func uncalledPath(r routeRow) string {
	path := listedPath(r.Path, r.PrefixUnknown, r.Pattern, textOf(r.Method))
	if path == "" {
		path = r.Name
	}
	if textOf(r.Path) == "" && r.PrefixUnknown == nil && slices.ContainsFunc(r.Flags, func(f string) bool { return f == "path_withheld" || f == "shadowed" }) {
		// The path is whole, but another route may answer it.
		return strings.TrimPrefix(path, "…")
	}
	return path
}

func textOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
