package mcp

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/uncalled"
)

// This file maps the verdicts of routes without a linked caller (ADR 0114,
// docs/contract/claims/uncalled-routes.md) into answers: rows MC-49 (lists),
// MC-50 (one route and walks) and MC-51 (the filter).

// uncalledValues are the values of the endpoints argument uncalled.
func uncalledValues() []string {
	out := []string{"any"}
	for _, v := range uncalled.Verdicts {
		// No tool filters by a source root.
		if v.Key != uncalled.OtherRoot {
			out = append(out, v.Key)
		}
	}
	return out
}

// uncalledVerdict is a row's verdict, "" for a row with a caller.
func uncalledVerdict(row map[string]any) string {
	m, _ := row["uncalled"].(map[string]any)
	return str(m["verdict"])
}

// uncalledSummary says once what the verdicts of a list's rows mean.
func uncalledSummary(e *Envelope, val any) {
	tagRow("MC-49")
	m, _ := val.(map[string]any)
	var parts []string
	for _, v := range listOf(m["verdicts"]) {
		vm, _ := v.(map[string]any)
		verdict := str(vm["verdict"])
		parts = append(parts, fmt.Sprintf("%s (%s): %s", verdict, str(vm["count"]), str(vm["text"])))
	}
	if len(parts) == 0 {
		return
	}
	e.unknown("MC-49", "callers_not_followed", "routes without a linked caller, by the row's uncalled verdict: "+strings.Join(parts, " ")+" A possible_callers row is not uncalled: call endpoint with the route for the calls that may reach it", nil)
}

// uncalledResult adds one route's verdict and evidence and returns the
// sentence for the answer's own "no caller" unknown.
func uncalledResult(e *Envelope, val any) string {
	m, ok := val.(map[string]any)
	if !ok {
		return ""
	}
	tagRow("MC-50")
	e.label("uncalled", str(m["verdict"]))
	return str(m["text"])
}
