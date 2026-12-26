package clientsnotread

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// markHelpers sets HelperAttribute on every request helper (a client_call
// of status wrapper) whose call sites are not all followed: no production
// function calls it (row UC-H1), or its file uses its name as a value, as
// `export default { get: _get }` does, so callers may reach it through an
// object no pass follows (row UC-H2), or a call of it is known only under an
// assumption (an inferred calls edge: a module alias, a workspace build) and
// no client pass reads it (row UC-H4). A helper with none of these is
// covered by its call sites, which are client calls of their own (row
// UC-H3).
func markHelpers(in Input, built func(string) bool) {
	values := map[string]map[string]bool{}
	owner := map[string]string{}
	called, assumed := map[string]bool{}, map[string]bool{}
	read := map[string]bool{}
	for _, c := range in.Calls {
		if c.Kind != "client_call" || c.Span == nil {
			continue
		}
		read[callAt(c.File, *c.Span)] = true
		if fn, _ := c.Attributes["wrapper"].(string); fn != "" && testscope.Classify(c.File, in.Tests) != testscope.Test {
			// A call through an object that holds the helper has no
			// calls edge.
			called[fn] = true
		}
	}
	for _, e := range in.Edges {
		switch e.Kind {
		case "contains":
			if strings.HasPrefix(e.Target, "client_call:") {
				owner[e.Target] = e.Source
			}
		case "calls":
			if e.Source == e.Target {
				continue
			}
			if _, file, _, err := contract.ParseIdentity(e.Source); err == nil && testscope.Classify(file, in.Tests) != testscope.Test {
				if e.Provenance != "inferred" {
					called[e.Target] = true
					continue
				}
				for _, v := range e.Evidence {
					if read[callAt(v.File, v.Span)] {
						called[e.Target] = true
					} else {
						assumed[e.Target] = true
					}
				}
			}
		}
	}
	for i := range in.Calls {
		c := &in.Calls[i]
		if status, _ := c.Attributes["status"].(string); c.Kind != "client_call" || status != "wrapper" {
			continue
		}
		if built(c.File) {
			// A built bundle's helper is a helper of its source again.
			tag("UC-X4")
			continue
		}
		fn := owner[c.Identity]
		_, file, qualified, err := contract.ParseIdentity(fn)
		if err != nil {
			continue
		}
		name := qualified[strings.LastIndexByte(qualified, '.')+1:]
		if values[file] == nil {
			values[file] = namesUsedAsValue(string(in.Sources[file]))
		}
		switch {
		case assumed[fn]:
			tag("UC-H4")
			c.Attributes[HelperAttribute] = HelperAssumedSite
		case !called[fn]:
			tag("UC-H1")
			c.Attributes[HelperAttribute] = HelperNoCallSite
		case values[file][name]:
			tag("UC-H2")
			c.Attributes[HelperAttribute] = HelperUsedAsValue
		default:
			tag("UC-H3")
		}
	}
}

// callAt names the place a call begins at.
func callAt(file string, s contract.Span) string {
	return fmt.Sprintf("%s:%d:%d", file, s.StartLine, s.StartColumn)
}

var (
	// resolvedExport matches the exports import resolution follows: a use
	// of the name there is no use as a value.
	resolvedExport = regexp.MustCompile(`(?s)\bexport\s*\{[^}]*\}|\bexport\s+default\s+[\w$]+\s*;?`)
	lineComment    = regexp.MustCompile(`(?m)(^|[^:])//.*$`)
	nameToken      = regexp.MustCompile(`(?:^|[^\w$.])([A-Za-z_$][\w$]*)`)
)

// namesUsedAsValue are the names source mentions without calling or
// declaring them. A mistake here only makes an answer say less.
func namesUsedAsValue(source string) map[string]bool {
	out := map[string]bool{}
	source = resolvedExport.ReplaceAllString(lineComment.ReplaceAllString(withoutStrings(source), "$1"), " ")
	for at := 0; at < len(source); {
		m := nameToken.FindStringSubmatchIndex(source[at:])
		if m == nil {
			break
		}
		start, end := at+m[2], at+m[3]
		at = end
		name := source[start:end]
		if out[name] {
			continue
		}
		before, after := strings.TrimRight(source[:start], " \t\r\n"), strings.TrimLeft(source[end:], " \t\r\n")
		declared := false
		for _, word := range []string{"function", "const", "let", "var", "function*", "async", "typeof"} {
			declared = declared || strings.HasSuffix(before, word)
		}
		key := strings.HasPrefix(after, ":") && (strings.HasSuffix(before, "{") || strings.HasSuffix(before, ","))
		if declared || key || strings.HasPrefix(after, "(") || strings.HasPrefix(after, "<") || strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "==") {
			continue
		}
		out[name] = true
	}
	return out
}
