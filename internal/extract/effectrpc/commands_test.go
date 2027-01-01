package effectrpc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
)

const commandFixtures = "../../../testdata/fixtures/effect-commands"

// TestCommands compares the commands of the fixtures with the ones the real
// library has: path, alias and whether help leaves it out.
func TestCommands(t *testing.T) {
	for _, project := range []string{"v4", "v3", "given", "handed", "twins"} {
		data, err := os.ReadFile(filepath.Join(commandFixtures, "oracle", project+".json"))
		if err != nil {
			t.Fatal(err)
		}
		type entry struct {
			Path     []string
			Alias    string
			Unlisted bool
		}
		var oracle struct{ Commands map[string][]entry }
		if err := json.Unmarshal(data, &oracle); err != nil {
			t.Fatal(err)
		}
		var want, got []string
		line := func(e entry) string {
			s := strings.Join(e.Path, " ")
			if e.Alias != "" {
				s += " alias " + e.Alias
			}
			if e.Unlisted {
				s += " unlisted"
			}
			return s
		}
		for _, list := range oracle.Commands {
			for _, e := range list {
				want = append(want, line(e))
			}
		}
		commands, unlisted := Commands(fixtureAt(t, commandFixtures, project))
		adopted := 0
		for _, c := range commands {
			e := entry{Path: append([]string{c.Program}, c.Path...), Unlisted: c.Hidden}
			if len(c.Aliases) > 0 {
				e.Alias = c.Aliases[0]
			}
			got = append(got, line(e))
			if c.Adopted {
				adopted++
			}
		}
		sort.Strings(want)
		sort.Strings(got)
		if project == "twins" {
			// Refused: counted in the file instead.
			if len(commands) != 0 || len(unlisted) != 1 || unlisted[0].Count != 5 {
				t.Errorf("twins: %+v, unlisted %+v", got, unlisted)
			}
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: commands\n%s\nthe library has\n%s", project, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if project == "v4" && (adopted != 3 || len(unlisted) != 1 || unlisted[0].Count != 1 || unlisted[0].File != "src/main.ts") {
			t.Errorf("%d commands of a built list, unlisted %+v", adopted, unlisted)
		}
	}
}

// TestCommandRows checks that a fixture reaches every row of the commands.
func TestCommandRows(t *testing.T) {
	reached := map[string]bool{}
	SetTagHook(func(row string) { reached[row] = true })
	defer SetTagHook(nil)
	for _, project := range []string{"v4", "v3", "given", "handed", "twins"} {
		Commands(fixtureAt(t, commandFixtures, project))
	}
	for _, id := range entrypoint.EffectTable.Rows {
		if strings.HasPrefix(id, "ET-") {
			continue // TestTools
		}
		if !reached[id] {
			t.Errorf("no fixture reaches row %s", id)
		}
	}
}
