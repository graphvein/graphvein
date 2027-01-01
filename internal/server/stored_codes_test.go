package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/notread"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// madeElsewhere are the codes a diagnostic gets from a variable, by the file
// that writes it. TestStoredCodes fails when another place does so.
var madeElsewhere = map[string][]string{
	"express.go": {"route_pattern_invalid", "route_pattern_unmodelled"},
	"injects.go": {"angular_injection_invalid", "angular_injection_unresolved"},
	"pass_go.go": {"cli_command_duplicate", "cli_name_dynamic", "cli_child_unproven", "mcp_tool_duplicate", "mcp_tool_name_dynamic"},
}

// TestStoredCodes compares the closed list with every code the indexer's
// source can store, and checks that each note stands on "Couldn't read" (row
// CR-64).
func TestStoredCodes(t *testing.T) {
	made, unread := diagnosticCodes(t, "../extract", "../lang", "../index", "../scan", "../ingest", "../decision", "../parse")
	for _, place := range unread {
		file := strings.Split(filepath.Base(place), ":")[0]
		if madeElsewhere[file] == nil {
			t.Errorf("%s: the code of this diagnostic can't be read; write it as a constant or name it in madeElsewhere", place)
		}
		for _, c := range madeElsewhere[file] {
			made[c] = place
		}
	}
	listed := map[string]storedCode{}
	for _, c := range storedCodes {
		if _, twice := listed[c.code]; twice {
			t.Errorf("%s is listed twice", c.code)
		}
		listed[c.code] = c
		if (c.place == placeNote || c.place == placeNowhere) && c.text == "" || c.place == placeNote && c.kind == 0 {
			t.Errorf("%s has no words: %+v", c.code, c)
		}
		if made[c.code] == "" {
			t.Errorf("%s is listed, but no code stores it", c.code)
		}
	}
	for code, where := range made {
		if _, ok := listed[code]; !ok && !schemaCode(code) {
			t.Errorf("%s (%s) has no place: name the page that shows it, or why none does, in storedCodes", code, where)
		}
	}

	// Lists that need more than a code have tests of their own.
	own := []string{notread.Code, clients.CodeGeneratedMissing, routepaths.CodeUnlisted, scan.CodeLeftOut, scan.CodeNotChecked, scan.CodeAddsNothing, "entry_registrations_unread", "mcp_tools_unread", codeSyntaxError}
	backends(t, func(t *testing.T, w, s store.Store) {
		var extra []any
		file := func(code string) string { return "of/" + code + ".txt" }
		for code := range listed {
			extra = append(extra, contract.Diagnostic{Type: "diagnostic", File: file(code), Severity: "info", Code: code, Message: "x at 1:0-1:4"})
		}
		ingestGraph(t, w, unreadGraphWith(t, "fixture", builtinIndexer, extra))
		rec := get(t, testOptions(t.TempDir(), s), http.MethodGet, unreadCausesPath+"?limit=2000", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var page unreadCausesResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		shown := map[string]string{}
		for _, c := range page.Causes {
			views := []causeView{c.First}
			if c.All != nil {
				views = append(views, *c.All)
			}
			for _, v := range views {
				for _, g := range v.Groups {
					for _, i := range g.Items {
						for _, f := range []string{i.File, i.Code} {
							if f != "" {
								shown[f] = c.ID
							}
						}
					}
				}
			}
		}
		for code, c := range listed {
			on := shown[file(code)]
			switch c.place {
			case placeUnread, placeNote:
				if on == "" && !slices.Contains(own, code) {
					t.Errorf("%s is stored and stands on no list of the page", code)
				}
			default:
				if on != "" {
					t.Errorf("%s stands in %s, but the list says %s", code, on, c.place)
				}
			}
			if want := map[noteKind]string{noteRoutes: causeRoutesMissing, noteSource: causeSourceInPart, noteSettings: causeSettings}[c.kind]; c.kind != 0 && on != want {
				t.Errorf("%s stands in %q, want %s", code, on, want)
			}
		}
	})
}
