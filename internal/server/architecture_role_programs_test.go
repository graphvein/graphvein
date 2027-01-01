package server

import (
	"encoding/json"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

var (
	namedFile   = regexp.MustCompile(`\(([^()\s]+)\)|^Its (?:page is|settings are) (\S+)$|^(\S+) (?:builds|starts) it `)
	namedFolder = regexp.MustCompile(`in \d+ folders?: (.+)$|^Holds \d+ programs: (.+)$`)
)

// checkSentences finds every file and folder a sentence names among the files
// of the repository.
func checkSentences(t *testing.T, evidence []string, files map[string]string) {
	t.Helper()
	for _, text := range evidence {
		for _, m := range namedFile.FindAllStringSubmatch(text, -1) {
			if file := m[1] + m[2] + m[3]; files[file] == "" {
				if _, ok := files[file]; !ok {
					t.Errorf("%q names %s, which is no file", text, file)
				}
			}
		}
		if m := namedFolder.FindStringSubmatch(text); m != nil {
			for _, dir := range strings.Split(m[1]+m[2], ", ") {
				if !slices.ContainsFunc(slices.Collect(maps.Keys(files)), func(f string) bool { return strings.HasPrefix(f, dir+"/") }) {
					t.Errorf("%q names %s, which is no folder", text, dir)
				}
			}
		}
	}
}

// TestRolePrograms reads small programs whose role is known
// (testdata/role-programs.json). A role stated as a fact is always one of
// them; an inferred one is, or the role is not known. No sentence gives
// something missing as a reason.
func TestRolePrograms(t *testing.T) {
	data, err := os.ReadFile("testdata/role-programs.json")
	if err != nil {
		t.Fatal(err)
	}
	var programs []struct {
		Name, ID string
		Roles    []string
		// Open is a miss that is known: only a fact fails.
		Open  bool
		Files map[string]string
	}
	if err := json.Unmarshal(data, &programs); err != nil {
		t.Fatal(err)
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		facts, unknown := 0, 0
		for _, p := range programs {
			t.Run(p.Name, func(t *testing.T) {
				found := false
				for _, c := range roleAnswerOf(t, w, s, "program-"+p.Name, p.Files).Components {
					fact := len(c.Role.Assumptions) == 0 && c.Role.ID != roleNotKnown
					text := strings.Join(c.Role.Evidence, " | ")
					for _, word := range []string{"nothing", "no manifest", " no "} {
						if strings.Contains(strings.ToLower(text), word) {
							t.Errorf("the evidence %q rests on something missing", text)
						}
					}
					checkSentences(t, c.Role.Evidence, p.Files)
					if c.ID != p.ID {
						continue
					}
					found = true
					t.Logf("%s (%s) fact %v: %s", c.Role.ID, c.Role.Row, fact, text)
					switch {
					case fact:
						facts++
					case c.Role.ID == roleNotKnown:
						unknown++
						return
					}
					if !slices.Contains(p.Roles, c.Role.ID) && (fact || !p.Open) {
						t.Errorf("%s (%s), fact %v: %s; want one of %v", c.Role.ID, c.Role.Row, fact, text, p.Roles)
					}
				}
				if !found {
					t.Errorf("no component %s", p.ID)
				}
			})
		}
		t.Logf("%d programs, %d facts, %d not known", len(programs), facts, unknown)
	})
}
