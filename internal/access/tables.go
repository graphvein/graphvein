package access

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/effectrpc"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
)

var pathName = regexp.MustCompile(`:\w+|\{[^}]*\}`)

// tableKey is what an entry and an entry point have in common: a route is the
// same however its parameters are written (`/g/:id`, `/g/{id}`).
func tableKey(key string) string {
	if !strings.Contains(key, " /") {
		return key
	}
	return pathName.ReplaceAllString(key, "{}")
}

// declareTables applies access.tables (ADR 0154, rows PT-2 to PT-4): a
// procedure or route with an entry in a table the user named has a login check
// declared by the user. A check in the code wins; an entry that needs nothing,
// and an entry point without one, stay as they are.
func declareTables(ctx context.Context, s Reader, repository string, out *Report, tables []config.AccessTable) error {
	for _, t := range tables {
		unused := func(text string) {
			out.Unused = append(out.Unused, Unused{Function: t.Table, File: t.File, Line: t.Line, Text: text})
		}
		id, err := contract.Identity("file", t.File, t.File)
		if err != nil {
			unused(fmt.Sprintf("The index has no file %s.", t.File))
			continue
		}
		nodes, err := s.NodesByIdentity(ctx, repository, []string{id})
		if err != nil {
			return fmt.Errorf("reading the declared table %s: %w", t.Table, err)
		}
		if len(nodes) == 0 {
			unused(fmt.Sprintf("The index has no file %s.", t.File))
			continue
		}
		var stored []effectrpc.Table
		for _, n := range nodes {
			data, err := json.Marshal(n.Attributes[effectrpc.TableAttribute])
			if err != nil || json.Unmarshal(data, &stored) != nil {
				return fmt.Errorf("reading the declared table %s of %s: unknown form", t.Table, t.File)
			}
		}
		at := slices.IndexFunc(stored, func(x effectrpc.Table) bool { return x.Name == t.Table })
		if at < 0 {
			unused(fmt.Sprintf("Graphvein found no table %s in %s whose keys are procedures or routes.", t.Table, t.File))
			continue
		}
		entries := map[string]effectrpc.TableEntry{}
		routes, err := spellings(ctx, s, repository, tableKey)
		if err != nil {
			return err
		}
		for _, e := range stored[at].Entries {
			written := tableKey(e.Key)
			if name := routes.of(written); name == written || entries[name].Key == "" {
				entries[name] = e
			}
		}
		used := map[string]bool{}
		for i := range out.Rows {
			r := &out.Rows[i]
			key := r.Path
			if r.Kind == "route" {
				key = r.Name()
			}
			e, ok := entries[tableKey(key)]
			if !ok || !r.PathKnown {
				continue
			}
			used[tableKey(key)] = true
			if r.State == logincheck.Seen || r.Declared != nil || !e.Needs || e.Unsure || slices.Contains(t.Open, e.Value) {
				continue
			}
			r.State, r.Why = logincheck.Declared, ""
			r.Declared = &Declaration{Function: t.Table, File: e.File, Line: e.Line, Needs: e.Value}
		}
		if len(used) == 0 && len(out.Rows) > 1 {
			unused(fmt.Sprintf("No procedure or route has an entry in %s (%s).", t.Table, t.File))
			continue
		}
		var names []string
		unsure := 0
		for _, e := range stored[at].Entries {
			if !used[routes.of(tableKey(e.Key))] && len(out.Rows) > 1 {
				names = append(names, e.Key)
			}
			if e.Unsure {
				unsure++
			}
		}
		if n := len(names); n > 0 {
			unused(fmt.Sprintf("%s in %s (%s) %s no procedure or route that Graphvein lists: %s%s.", count(n, "entry", "entries"), t.Table, t.File, verb(n, "names", "name"), strings.Join(names[:min(n, 5)], ", "), more(n-5)))
		}
		if unsure > 0 {
			unused(fmt.Sprintf("%s in %s (%s) %s not used: a later part of the object, which Graphvein can't read, may replace %s.", count(unsure, "entry", "entries"), t.Table, t.File, verb(unsure, "is", "are"), verb(unsure, "it", "them")))
		}
	}
	return nil
}

func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func count(n int, one, many string) string { return fmt.Sprintf("%d %s", n, verb(n, one, many)) }

func more(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf(" and %d more", n)
}
