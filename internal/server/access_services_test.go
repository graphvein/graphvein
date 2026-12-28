package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

const askFixture = "../../testdata/fixtures/login-check-services"

// askCauses are the causes of the fixture's routes that must stay not
// known, by the file's folder and the route.
var askCauses = map[string]logincheck.Cause{
	"gateway GET /unknown/raised":               logincheck.CauseAsksError,
	"gateway GET /unknown/open":                 logincheck.CauseAsksOpen,
	"gateway GET /unknown/open-timeout":         logincheck.CauseAsksOpen,
	"gateway GET /unknown/open-any":             logincheck.CauseAsksOpen,
	"gateway GET /unknown/orders":               logincheck.CauseAsksOpen,
	"gateway GET /unknown/only-403":             logincheck.CauseOtherService,
	"gateway GET /unknown/server-error":         logincheck.CauseOtherService,
	"gateway GET /unknown/body":                 logincheck.CauseAsksBody,
	"gateway GET /unknown/own-key":              logincheck.CauseAsksOwn,
	"gateway GET /unknown/own-fallback":         logincheck.CauseAsksOwn,
	"gateway GET /unknown/own-default":          logincheck.CauseAsksOwn,
	"gateway GET /unknown/own-mixed":            logincheck.CauseAsksOwn,
	"gateway GET /unknown/own-auth":             logincheck.CauseAsksOwn,
	"gateway GET /unknown/unread-header":        logincheck.CauseAsksUnread,
	"gateway GET /unknown/unread-headers":       logincheck.CauseAsksUnread,
	"gateway GET /unknown/other-option":         logincheck.CauseAsksUnread,
	"gateway GET /unknown/in-query":             logincheck.CauseAsksUnread,
	"gateway GET /unknown/in-body":              logincheck.CauseAsksUnread,
	"gateway GET /unknown/shared-client":        logincheck.CauseAsksUnread,
	"gateway GET /unknown/client-headers":       logincheck.CauseAsksUnread,
	"gateway GET /unknown/client-changed":       logincheck.CauseAsksUnread,
	"gateway GET /unknown/any-value":            logincheck.CauseAsksValue,
	"gateway GET /unknown/asks-open":            logincheck.CauseAsksRoute,
	"gateway GET /unknown/asks-unknown":         logincheck.CauseAsksRoute,
	"gateway GET /unknown/asks-page":            logincheck.CauseAsksRoute,
	"gateway GET /unknown/asks-marked":          logincheck.CauseAsksRoute,
	"gateway GET /unknown/external":             logincheck.CauseAsksExternal,
	"gateway GET /unknown/unplaced":             logincheck.CauseAsksUnplaced,
	"gateway GET /unknown/several":              logincheck.CauseAsksSeveral,
	"gateway GET /unknown/chain-without-header": logincheck.CauseAsksRoute,
	"gateway GET /unknown/loop":                 logincheck.CauseAsksLoop,
	"gateway GET /unknown/cached":               logincheck.CauseAsksCached,
	"gateway GET /unknown/cached-refusal":       logincheck.CauseAsksCached,
	"gateway GET /unknown/decorated":            logincheck.CauseAsksCached,
	"gateway GET /unknown/some-paths":           logincheck.CauseSomeRequests,
	"gateway GET /unknown/written":              logincheck.CauseAfterWrite,
	"gateway GET /unknown/scheme-ignored":       logincheck.CausePresence,
	"gateway GET /unknown/late":                 logincheck.CauseAfterWrite,
	"users GET /unknown/loop-back":              logincheck.CauseAsksLoop,
	"users GET /unknown/status":                 logincheck.CauseLibrary,
	"web GET /unknown/any-value":                logincheck.CauseAsksValue,
	"web GET /unknown/open":                     logincheck.CauseAsksOpen,
	"web GET /unknown/axios-status":             logincheck.CauseAsksValue,
	"web GET /unknown/any-status":               logincheck.CauseAsksUnread,
	"web GET /unknown/own-instance":             logincheck.CauseAsksUnread,
	"web GET /unknown/own-key":                  logincheck.CauseAsksOwn,
	"web GET /unknown/own-fallback":             logincheck.CauseAsksOwn,
	"web GET /unknown/unread":                   logincheck.CauseAsksUnread,
	"edge GET /unknown/open":                    logincheck.CauseAsksOpen,
	"edge GET /unknown/own-key":                 logincheck.CauseAsksOwn,
	"edge GET /unknown/another-request":         logincheck.CauseSomeCases,
	"edge GET /unknown/unread-client":           logincheck.CauseAsksUnread,
	"edge GET /unknown/body":                    logincheck.CauseSomeCases,
}

// askLine is a row as the goldens of login checks across services hold it.
func askLine(row access.Row) (line map[string]any, checks, reasons []string) {
	for _, c := range row.Checks {
		text := fmt.Sprintf("%s %s:%d %s %s %.1f", c.Name, c.File, c.Line, c.Rule, strings.Join(c.Answers, "/"), c.Confidence)
		for _, a := range c.Assumptions {
			text += "; " + a.ID + " " + a.Text
		}
		checks = append(checks, text)
	}
	for _, r := range row.Reasons {
		reasons = append(reasons, string(r.Cause)+": "+r.Text)
	}
	var asks []string
	for _, a := range row.Asks {
		asks = append(asks, a.Text)
	}
	line = map[string]any{"state": row.State, "why": row.Why, "checks": checks, "reasons": reasons, "asks": asks}
	if row.Front != nil {
		line["front"], line["only_behind_checks"] = row.Front.Text, row.Front.OnlyChecked
	}
	return line, checks, reasons
}

// TestLoginHub reads the smallest case: an orchestrator whose services never
// call each other (testdata/fixtures/login-check-hub).
func TestLoginHub(t *testing.T) {
	const fixture = "../../testdata/fixtures/login-check-hub"
	want := map[string]logincheck.State{"GET /a-local": logincheck.Seen, "GET /b-remote": logincheck.Seen, "GET /c-remote-guarded": logincheck.Seen, "GET /d-open": logincheck.NoneSeen, "GET /verify": logincheck.Seen, "GET /orders": logincheck.NoneSeen}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		out := map[string]any{}
		for _, row := range accessOf(t, testOptions(root, s), "").Rows {
			if row.State != want[row.Name()] {
				t.Errorf("%s: %s, want %s", row.Name(), row.State, want[row.Name()])
			}
			out[row.Name()], _, _ = askLine(row)
		}
		if len(out) != len(want) {
			t.Errorf("%d routes, want %d", len(out), len(want))
		}
		golden.Check(t, fixture+".golden.json", out)
	})
}

// TestLoginAcrossServices reads the login checks that ask another service
// (rows LC-29 to LC-39). The first part of a route's path says its state; a
// route that must stay not known has the cause of the table.
func TestLoginAcrossServices(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(askFixture)); err != nil {
			t.Fatal(err)
		}
		// A user's mark on the asked route is no evidence for another one.
		if err := os.WriteFile(root+"/graphvein.yaml", []byte("version: 1\naccess:\n  checks:\n    - function: trusted\n      file: users/main.py\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		out := map[string]any{}
		words := map[string]logincheck.State{"seen": logincheck.Seen, "none": logincheck.NoneSeen, "unknown": logincheck.NotKnown}
		left := map[string]bool{}
		for name := range askCauses {
			left[name] = true
		}
		for _, row := range accessOf(t, testOptions(root, s), "").Rows {
			folder, _, _ := strings.Cut(row.File, "/")
			name := folder + " " + row.Name()
			word, _, _ := strings.Cut(strings.TrimPrefix(row.Path, "/"), "/")
			want := words[word]
			if name == "users GET /unknown/marked" {
				want = logincheck.Declared
			}
			line, checks, reasons := askLine(row)
			if row.State != want {
				t.Errorf("%s: %s, want %s\n  checks %q\n  reasons %q", name, row.State, want, checks, reasons)
			}
			if row.State == logincheck.NotKnown {
				if len(row.Reasons) != 1 || row.Reasons[0].Cause != askCauses[name] {
					t.Errorf("%s: want the cause %q alone, got %q", name, askCauses[name], reasons)
				}
			}
			delete(left, name)
			out[name] = line
		}
		for name := range left {
			t.Errorf("no route %s", name)
		}
		golden.Check(t, askFixture+".golden.json", out)
	})
}

// TestLoginBehindNginx reads what an nginx asks before it forwards to a route
// (row LC-42). None of it changes a state.
func TestLoginBehindNginx(t *testing.T) {
	const fixture = "../../testdata/fixtures/login-check-gateway"
	// refuses are the locations whose login check stops a request without one.
	refuses := map[string]bool{"checked": true, "same": true, "basic": true}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		out := map[string]any{}
		for _, row := range accessOf(t, testOptions(root, s), "").Rows {
			parts := strings.Split(row.Path, "/")
			if want := map[string]logincheck.State{"seen": logincheck.Seen, "none": logincheck.NoneSeen}[parts[1]]; row.State != want {
				t.Errorf("%s: %s, want %s", row.Name(), row.State, want)
			}
			if len(parts) == 4 {
				got := row.Front != nil && len(row.Front.Gateways) == 1 && row.Front.Gateways[0].Refuses
				if got != refuses[parts[2]] {
					t.Errorf("%s: a login check of nginx refuses: %v, want %v", row.Name(), got, !got)
				}
				if row.Front != nil && row.Front.OnlyChecked {
					// "satisfy any" in the same file may forward anywhere.
					t.Errorf("%s: only behind checks beside a location that is not read", row.Name())
				}
			}
			out[row.Name()], _, _ = askLine(row)
		}
		golden.Check(t, fixture+".golden.json", out)
	})
}

// TestLoginAcrossMembers reads the same services as members of a project:
// every route has the state that the single repository gives it, and without
// the project no question leads anywhere.
func TestLoginAcrossMembers(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		whole := t.TempDir()
		if err := os.CopyFS(whole, os.DirFS(askFixture)); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(askFixture)); err != nil {
			t.Fatal(err)
		}
		names := []string{"gateway", "users", "auth", "orders", "stock", "web", "edge"}
		manifest := "version: 1\nname: shop\nmembers:\n"
		for _, n := range names {
			manifest += "  - repository: " + n + "\n    path: " + n + "\n"
			indexRepository(t, filepath.Join(dir, n), w, n)
		}
		indexRepository(t, whole, w, "whole")
		if err := os.WriteFile(filepath.Join(dir, config.ProjectFile), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		project, err := config.LoadProject(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := projectlink.Run(t.Context(), w, project, projectlink.ManifestHash(project)); err != nil {
			t.Fatal(err)
		}
		alone := testOptions(whole, s)
		alone.Repository = "whole"
		want := map[string]access.Row{}
		for _, r := range accessOf(t, alone, "").Rows {
			folder, _, _ := strings.Cut(r.File, "/")
			want[folder+" "+r.Name()] = r
		}
		for _, n := range names {
			answer := accessOf(t, projectOptions(project, s), "?repository="+n)
			if answer.Across != "project" {
				t.Errorf("%s is read across the %s", n, answer.Across)
			}
			for _, r := range answer.Rows {
				o, ok := want[n+" "+r.Name()]
				if !ok {
					t.Errorf("%s %s is no route of the whole", n, r.Name())
					continue
				}
				if r.State != o.State || len(r.Reasons) > 0 && r.Reasons[0].Cause != o.Reasons[0].Cause {
					t.Errorf("%s %s: %s %q, want %s %q", n, r.Name(), r.State, r.Why, o.State, o.Why)
				}
				if len(r.Checks) > 0 && r.Checks[0].Confidence != o.Checks[0].Confidence {
					t.Errorf("%s %s: confidence %.1f, want %.1f", n, r.Name(), r.Checks[0].Confidence, o.Checks[0].Confidence)
				}
				if n == "orders" && r.Path == "/none/orders" && (r.Front == nil || r.Front.Text[0] != o.Front.Text[0]) {
					t.Errorf("in front of %s: %+v, want %q", r.Name(), r.Front, o.Front.Text)
				}
			}
			single := testOptions(filepath.Join(dir, n), s)
			single.Repository = n
			for _, r := range accessOf(t, single, "").Rows {
				if len(r.Checks) > 0 && r.Checks[0].Rule == "LC-29" {
					t.Errorf("%s %s has a login check without the project: %q", n, r.Name(), r.Checks[0].Assumptions)
				}
			}
		}
	})
}
