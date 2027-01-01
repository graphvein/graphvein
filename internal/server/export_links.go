package server

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/models"
)

// This file makes the workbook of the links of the architecture view (row XL-50
// of docs/contract/claims/export.md): the ledger of its Links tab.

var familyWords = map[string]string{"http": "HTTP", "tauri_ipc": "desktop command", "sql": "SQL", "in_process": "in the same program", "server_action": "server action", "rpc": "procedure", "edge_function": "edge function"}

var cellStateWords = map[string]string{"proven": "read in the code", "as_written": "as written in the code", "documented": "from a description, not from the code", "as_configured": "as configured", "not_applicable": "does not apply", "unknown": "not known", "mixed": "differs between the links"}

func word(words map[string]string, key string) string {
	if w := words[key]; w != "" {
		return w
	}
	return strings.ReplaceAll(key, "_", " ")
}

// memberText is one linked route, command or table: the path as served, and
// the one the code writes when it differs.
func memberText(m archMember) string {
	text := m.Target
	if _, _, name, err := contract.ParseIdentity(m.Target); err == nil {
		text = name
	}
	served := m.FullPath
	if served == nil {
		served = m.PrefixPath
	}
	switch {
	case served != nil:
		text = *served
		if m.Path != nil && *m.Path != *served {
			text += " (as written " + *m.Path + ")"
		}
	case m.Path != nil:
		text = *m.Path
	}
	if m.Method != nil {
		text = *m.Method + " " + text
	}
	return text
}

// linkCell is a cell's value; the views write "TLS ?" for one that is not known.
func linkCell(c archCell) string {
	if c.State == "unknown" || c.State == "not_applicable" {
		return cellStateWords[c.State]
	}
	return c.Value
}

func (b *bookBuilder) links() error {
	keep := b.keep("links")
	if keep == nil {
		return badRequest("rows must name the sheet links")
	}
	scope := scopeProduction
	if b.req.Tests {
		scope = scopeAll
	}
	a, err := view[architectureResponse](b, computeArchitecture, url.Values{"scope": {scope}})
	if err != nil {
		return err
	}
	names, roles := map[string]string{}, map[string]string{}
	for _, c := range a.Components {
		names[c.ID] = c.Name
		roles[c.ID] = c.Role.Label
	}
	for _, d := range a.Databases {
		tool := "database"
		if d.Tool != nil {
			tool = models.ToolName(*d.Tool)
		}
		names[d.ID] = tool + " schema"
		roles[d.ID] = roleLabels[roleDatabase]
	}
	if a.Project != nil {
		for _, m := range a.Project.Members {
			names[m.ID] = m.Name
			roles[m.ID] = roleLabels[roleRepository]
		}
	}
	name := func(id string) string {
		if n := names[id]; n != "" {
			return n
		}
		return id
	}
	s := export.Sheet{Key: "links", Title: "Links", Columns: []export.Column{
		{Key: "from", Title: "From", Exact: true},
		{Key: "from_role", Title: "From is"},
		{Key: "to", Title: "To", Exact: true},
		{Key: "to_role", Title: "To is"},
		{Key: "kind", Title: "Kind"},
		{Key: "count", Title: "Links", Number: true},
		{Key: "back_count", Title: "Links back", Number: true},
		{Key: "found", Title: "Found"},
		{Key: "protocol", Title: "Protocol"},
		{Key: "protocol_known", Title: "Protocol is"},
		{Key: "middleware", Title: "Runs before the routes", Exact: true, Wrap: true},
		{Key: "middleware_known", Title: "What runs before is"},
		{Key: "tls", Title: "TLS"},
		{Key: "tls_known", Title: "TLS is"},
		{Key: "assumptions", Title: "Rests on assumption"},
		{Key: "linked", Title: "What is linked", Exact: true, Wrap: true},
	}}
	links := slices.Clone(a.Links)
	// Between the parts first, then to databases, as the view lists them.
	sort.SliceStable(links, func(i, j int) bool { return links[i].Family != "sql" && links[j].Family == "sql" })
	for _, l := range links {
		if !keep(l.ID) {
			continue
		}
		rests := slices.Clone(l.Assumptions)
		var members []string
		for _, m := range l.Members {
			members = append(members, memberText(m))
			for _, x := range m.Assumptions {
				rests = append(rests, x.Text)
			}
		}
		s.Rows = append(s.Rows, []any{name(l.Source), roles[l.Source], name(l.Target), roles[l.Target], word(familyWords, l.Family), l.Count, l.BackCount, tiersText(l.Tiers),
			linkCell(l.Cells.Protocol), word(cellStateWords, l.Cells.Protocol.State), linkCell(l.Cells.Auth), word(cellStateWords, l.Cells.Auth.State), linkCell(l.Cells.TLS), word(cellStateWords, l.Cells.TLS.State),
			b.assumed.of(rests), strings.Join(slices.Compact(members), "\n")})
	}
	b.add(s, "The links between the parts of the project and to its databases, one row per pair and kind.")
	inferred, fact := false, false
	for _, l := range links {
		for tier := range l.Tiers {
			fact, inferred = fact || tier == "fact", inferred || tier != "fact"
		}
	}
	b.value(fact, "Found: in the code", "The code itself names what is linked.")
	b.value(inferred, "Found: inferred", "Graphvein concluded the link, for example because an address and a route agree. The number is the confidence, from 0 to 1.")
	calls := 0
	for _, n := range a.NotProven {
		if n.Kind == "calls_not_linked" {
			calls += n.Count
		}
	}
	b.missing("Calls without a route", calls, "1 call leads to no route that Graphvein found.", "%d calls lead to no route that Graphvein found.", "Some go to other systems, and some may be links that are missing here.")
	b.noProof = "Two parts without a link between them are not proven to be independent. Graphvein lists what it could read in the code."
	return b.unread(b.scope(), unreadLinks, unreadFileCauses)
}

// tiersText says how the links of a row were found: "12 in the code, 3 inferred
// (0.9)".
func tiersText(tiers map[string]int) string {
	var keys []string
	for k := range tiers {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if (keys[i] == "fact") != (keys[j] == "fact") {
			return keys[i] == "fact"
		}
		return keys[i] > keys[j]
	})
	var out []string
	for _, k := range keys {
		if k == "fact" {
			out = append(out, fmt.Sprintf("%d in the code", tiers[k]))
			continue
		}
		kind, confidence, _ := strings.Cut(k, " ")
		text := fmt.Sprintf("%d %s", tiers[k], strings.ReplaceAll(kind, "_", " "))
		if confidence != "" {
			text += " (" + confidence + ")"
		}
		out = append(out, text)
	}
	return strings.Join(out, ", ")
}
