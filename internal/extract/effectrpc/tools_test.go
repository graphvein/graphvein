package effectrpc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const toolFixtures = "../../../testdata/fixtures/effect-tools"

// TestTools compares the tools of the fixture with the ones the library
// registers with an MCP server. A hint is compared when the code writes it: the
// library has a default for the others.
func TestTools(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(toolFixtures, "oracle", "v4.json"))
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Tools map[string]struct{ ReadOnly, Destructive bool }
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	reached := map[string]bool{}
	SetTagHook(func(row string) { reached[row] = true })
	defer SetTagHook(nil)
	tools, unlisted := Tools(fixtureAt(t, toolFixtures, "v4"))
	handlers := map[string]string{}
	for _, x := range tools {
		want, ok := oracle.Tools[x.Name]
		if !ok {
			t.Errorf("%s is claimed; the server has no such tool", x.Name)
		}
		delete(oracle.Tools, x.Name)
		if x.ReadOnly != nil && *x.ReadOnly != want.ReadOnly || x.Destructive != nil && *x.Destructive != want.Destructive {
			t.Errorf("%s has other hints than the server says: %+v", x.Name, want)
		}
		handlers[x.Name] = x.Handler + " " + x.Identity
		if x.Filtered != strings.HasPrefix(x.Name, "beta_") || x.Conditional != (x.Name == "extra") {
			t.Errorf("%s: filtered %v, conditional %v", x.Name, x.Filtered, x.Conditional)
		}
		if x.Steps != (x.Name == "clock_now") {
			t.Errorf("%s: steps %v", x.Name, x.Steps)
		}
	}
	for name := range oracle.Tools {
		t.Errorf("%s is not read", name)
	}
	if handlers["note_find"] != "function function:src/tools.ts#findNotes" || handlers["note_save"] != "inline " || handlers["clock_now"] != "inline " {
		t.Errorf("handlers %v", handlers)
	}
	if len(unlisted) != 1 || unlisted[0].Count != 2 {
		t.Errorf("unlisted %+v", unlisted)
	}
	for _, id := range []string{"ET-1", "ET-2", "ET-3", "ET-D"} {
		if !reached[id] {
			t.Errorf("the fixture does not reach row %s", id)
		}
	}
}
