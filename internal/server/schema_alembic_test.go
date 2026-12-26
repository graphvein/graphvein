package server

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// TestAlembicReadMarker drops the "found, not read" entry of an Alembic
// script directory the schema pass read (T101) and keeps the others.
func TestAlembicReadMarker(t *testing.T) {
	files := []string{"alembic.ini", "alembic/env.py", "alembic/versions/a.py", "other/alembic.ini", "other/migrations/env.py", "other/migrations/versions/b.py"}
	list := unreadTools(files, nil, nil, nil, nil)
	if len(list) != 2 {
		t.Fatalf("unread tools %+v, want two Alembic directories", list)
	}
	diags := []contract.Diagnostic{{File: "alembic.ini", Code: codePrismaMigrations, Message: "alembic.ini: " + alembicReadMarker + "alembic"}}
	read := namedMigrations(diags, map[string]string{"alembic.ini": "h"}, alembicReadMarker)
	got := withoutReadAlembic(list, read, refusedAlembic([]contract.Diagnostic{{File: "other/alembic.ini", Code: codeAlembicUnread, Message: "other/alembic.ini: Alembic set other/migrations is not read: the repository pins alembic 1.12.1, outside the releases read [contract AL-K1]"}}))
	if len(got) != 1 || got[0].Path == nil || *got[0].Path != "other/migrations" {
		t.Fatalf("after the read marker: %+v, want only other/migrations", got)
	}
	if got[0].Reason == nil || *got[0].Reason != "the repository pins alembic 1.12.1, outside the releases read" {
		t.Errorf("a refused set without its reason: %+v", got[0])
	}
}

// TestAlembicRestsOn serves what an Alembic record rests on: the table's
// stored assumptions, the group's union with those single facts add, and
// the evidence of the inferred tier in a set assumption's text.
func TestAlembicRestsOn(t *testing.T) {
	table := contract.Node{Kind: "table", Attributes: map[string]any{"assumptions": []any{"AL-V2", "AL-V3"}, "reasons": []any{},
		"inferred_facts": map[string]any{"unique_keys": map[string]any{"assumes": []any{"AL-A1"}, "evidence": "unchecked", "adjudicated": json.Number("2")}}}}
	column := contract.Node{Kind: "column", Attributes: map[string]any{"tier": "inferred", "assumes": []any{"AL-A2"}, "claims": []any{map[string]any{"fact": "exists", "row": "AL-O3"}}}}
	if got := tableRestsOn(table, []contract.Node{column}); !slices.Equal(got, []string{"AL-V2", "AL-V3"}) {
		t.Errorf("the table rests on %v", got)
	}
	if got := groupRestsOn(false, []contract.Node{table}, []contract.Node{column}, nil); !slices.Equal(got, []string{"AL-A1", "AL-A2", "AL-V2", "AL-V3"}) {
		t.Errorf("the group rests on %v", got)
	}
	served := setAssumptions([]any{map[string]any{"id": "AL-A3", "text": "x", "evidence": "checked", "adjudicated": json.Number("93")}, map[string]any{"id": "AL-V3", "text": "y"}}).([]any)
	if a := served[0].(map[string]any); a["text"] != "x (inferred; checked on 93 claims)" || served[1].(map[string]any)["text"] != "y" {
		t.Errorf("served %v", served)
	}
}

// TestAlembicSetState treats an Alembic set of unknown dialect as modeled
// and names unread operations as a table list reason.
func TestAlembicSetState(t *testing.T) {
	unknown := "unknown"
	m := func(open []any) contract.Node {
		return contract.Node{Kind: "migration", Attributes: map[string]any{"tool": "alembic", "dialect": "unknown", "applied": true, "unsupported": 0,
			"set_opaque_statements": map[string]any{"total": 0, "by_kind": map[string]any{}}, "table_list_open": open}}
	}
	st := deriveSetState(&unknown, []contract.Node{m([]any{})}, map[string]int{})
	if st.objects != objectsModeled || st.tableList != tableListComplete {
		t.Errorf("complete Alembic set: objects %q, table list %q", st.objects, st.tableList)
	}
	st = deriveSetState(&unknown, []contract.Node{m([]any{"x.py: a for statement"})}, map[string]int{})
	if !slices.Contains(st.tableListReasons, "unread_operations") || st.tableList != tableListMaybe {
		t.Errorf("open Alembic set: %+v", st)
	}
	sqlx := contract.Node{Kind: "migration", Attributes: map[string]any{"tool": "sqlx"}}
	if st := deriveSetState(&unknown, []contract.Node{sqlx}, map[string]int{}); st.objects != objectsNotModeled {
		t.Errorf("an sqlx set of unknown dialect is modeled: %+v", st)
	}
}

// TestAlembicServed indexes the alembic-tiers fixture and reads the answer:
// what the store returns, not hand-written attributes.
func TestAlembicServed(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/alembic-tiers")); err != nil {
		t.Fatal(err)
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		indexRoot(t, root, w)
		var sets schemaSetsResponse
		decodeInto(t, get(t, testOptions(root, s), http.MethodGet, "/api/v0/schema/sets", nil), &sets)
		want := map[string]struct {
			rests []string
			text  string
		}{
			"guards/migrations":      {[]string{"AL-A1", "AL-V1", "AL-V2", "AL-V3", "AL-V4"}, "(inferred; checked on 2 claims)"},
			"application/migrations": {[]string{"AL-A3", "AL-V1", "AL-V2", "AL-V3", "AL-V4"}, "(inferred; checked on 93 claims)"},
		}
		for _, g := range sets.Sets {
			if g.Set == nil {
				continue
			}
			exp, ok := want[*g.Set]
			if !ok {
				t.Errorf("unexpected set %s", *g.Set)
				continue
			}
			delete(want, *g.Set)
			if !slices.Equal(g.RestsOn, exp.rests) {
				t.Errorf("%s rests on %v, want %v", *g.Set, g.RestsOn, exp.rests)
			}
			if raw, _ := json.Marshal(g.SetAssumptions); !strings.Contains(string(raw), exp.text) {
				t.Errorf("%s: set assumptions %s lack %q", *g.Set, raw, exp.text)
			}
		}
		if len(want) > 0 {
			t.Errorf("sets not served: %v", want)
		}
	})
}
