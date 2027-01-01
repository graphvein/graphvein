package electron

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

var caseFile = regexp.MustCompile(`(?m)^-- (.+) --\n`)

// caseFiles reads one text file of the cases folder: a sentence and the files
// below lines "-- name --".
func caseFiles(t *testing.T, name string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtures, "cases", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	marks := caseFile.FindAllSubmatchIndex(data, -1)
	for i, m := range marks {
		end := len(data)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		if file := string(data[m[2]:m[3]]); !strings.HasPrefix(file, "typed-ipc-package/") && !strings.HasPrefix(file, "gen/") {
			// A package is not part of the repository, nor is an ignored folder.
			files[file] = string(data[m[1]:end])
		}
	}
	if _, ok := files["package.json"]; !ok {
		files["package.json"] = `{"main":"main.js","devDependencies":{"electron":"45.8.1"}}`
	}
	return files
}

func caseNames(t *testing.T) []string {
	t.Helper()
	list, err := filepath.Glob(filepath.Join(fixtures, "cases", "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, file := range list {
		if name := strings.TrimSuffix(filepath.Base(file), ".txt"); name != "said" {
			out = append(out, name)
		}
	}
	return out
}

type caseCall struct {
	Hits []struct {
		Channel string
		At      []string
	}
	Failure string
}

// TestCases compares small apps with what a released Electron does with them
// (scripts/oracle/electron-ipc/cases.cjs): no link to a handler that does not
// run, and no "no handler" where one runs.
func TestCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(fixtures, "oracle", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var real map[string]map[string]caseCall
	if err := json.Unmarshal(data, &real); err != nil {
		t.Fatal(err)
	}
	said, err := os.ReadFile(filepath.Join(fixtures, "cases", "said.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, name := range caseNames(t) {
		if real[name] == nil {
			t.Errorf("%s has no answers of Electron", name)
		}
		files := caseFiles(t, name)
		r := Link(input(t, files))
		targets := linked(r)
		all = append(all, name)
		calls := make([]string, 0, len(real[name]))
		for call := range real[name] {
			calls = append(calls, call)
		}
		sort.Strings(calls)
		for _, call := range calls {
			want := real[name][call]
			file, function, _ := strings.Cut(call, "#")
			line := 0
			for i, text := range strings.Split(files[file], "\n") {
				if regexp.MustCompile(`\b` + function + `\b`).MatchString(text) {
					line = i + 1
				}
			}
			var ran []string
			for _, h := range want.Hits {
				ran = append(ran, h.At...)
			}
			found := false
			for _, n := range r.Nodes {
				if n.Kind != "ipc_call" || n.File != file || n.Span.StartLine != line {
					continue
				}
				found = true
				status := attr(n, "status")
				text := fmt.Sprintf("  %s: %s", call, status)
				if at := attr(n, "unread_at") + attr(n, "condition_at"); at != "" {
					text += " (" + at + ")"
				}
				assumes, _ := n.Attributes["assumes"].([]string)
				for _, to := range targets[n.Identity] {
					place, _, _ := strings.Cut(to, " ")
					text += " " + place
					if !slices.Contains(ran, place) && !slices.Contains(assumes, AssumeCondition) && !slices.Contains(assumes, AssumeRegistered) && !slices.Contains(assumes, AssumeUncalled) && !slices.Contains(assumes, AssumeRemoved) {
						t.Errorf("%s: %s is linked to %s, but Electron runs %v", name, call, to, ran)
					}
				}
				if (status == statusUnmatched || status == statusOtherMethod || status == statusNotLetThrough) && len(want.Hits) > 0 {
					t.Errorf("%s: %s is %s, but Electron runs %v", name, call, status, ran)
				}
				if len(assumes) > 0 {
					text += " " + strings.Join(assumes, " ")
				}
				all = append(all, text)
			}
			if !found {
				all = append(all, "  "+call+": no record")
			}
		}
		for _, d := range r.Diagnostics {
			if d.Code == "electron_bridge_unread" {
				all = append(all, "  "+d.Message)
			}
		}
	}
	got := strings.Join(all, "\n") + "\n"
	if got != string(said) {
		if os.Getenv("UPDATE_CASES") != "" {
			if err := os.WriteFile(filepath.Join(fixtures, "cases", "said.txt"), []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Errorf("cases/said.txt does not hold what is said now:\n%s", got)
	}
}

// TestWorkLimit checks that a call with more ways than are followed leaves
// the app open instead of losing handlers.
func TestWorkLimit(t *testing.T) {
	old := maxSiteWork
	defer func() { maxSiteWork = old }()
	maxSiteWork = 20
	source := "import { ipcMain } from \"electron\";\nconst add = (channel: string) => ipcMain.handle(channel, () => 1);\n"
	for i := range 40 {
		source += fmt.Sprintf("add(\"c%d\");\n", i)
	}
	r := Link(input(t, map[string]string{
		"package.json": `{"devDependencies":{"electron":"45.8.1"}}`,
		"main.ts":      source,
		"pre.ts":       "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"c39\");\nipcRenderer.invoke(\"none\");\n",
	}))
	if got, want := statuses(r), []string{"INVOKE c39: handler_unread", "INVOKE none: handler_unread"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
