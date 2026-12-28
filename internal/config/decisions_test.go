package config

import (
	"reflect"
	"strings"
	"testing"
)

// TestAcceptedFolders reads decisions.accepted_folders and its refusals.
func TestAcceptedFolders(t *testing.T) {
	const head = "version: 1\nrepository: r\n"
	c, err := Parse(File, []byte(head+"decisions:\n  accepted_folders:\n    - text\n    - docs/rfcs\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []AcceptedFolder{{"text", 5}, {"docs/rfcs", 6}}; !reflect.DeepEqual(c.AcceptedFolders, want) {
		t.Errorf("%+v, want %+v", c.AcceptedFolders, want)
	}
	for text, want := range map[string]string{
		"decisions: [text]\n":                                 "line 3: decisions must be a mapping",
		"decisions:\n  folders: [text]\n":                     "line 4: unknown decisions key folders",
		"decisions:\n  accepted_folders: text\n":              "line 4: decisions.accepted_folders must be a list",
		"decisions:\n  accepted_folders: [/text]\n":           "line 4: decisions.accepted_folders must list folders inside the repository",
		"decisions:\n  accepted_folders: [text/]\n":           "line 4: decisions.accepted_folders must list folders inside the repository",
		"decisions:\n  accepted_folders: [7]\n":               "line 4: decisions.accepted_folders must list folders inside the repository",
		"decisions:\n  accepted_folders:\n  - a\n  - a\n":     "line 6: decisions.accepted_folders names a again (first at line 5)",
		"decisions:\n  accepted_folders: []\n  other: true\n": "line 5: unknown decisions key other",
	} {
		if _, err := Parse(File, []byte(head+text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	// The index input: recorded only when set, without order.
	none, _ := IndexInputsOf([]byte(head))
	if _, ok := none.values[AcceptedFoldersKey]; ok {
		t.Error("recorded without a declaration")
	}
	a, b := head+"decisions: {accepted_folders: [a, b]}\n", head+"decisions: {accepted_folders: [b, a]}\n"
	if got := DeclarationsChanged([]byte(a), []byte(b)); len(got) != 0 {
		t.Errorf("order changed %v", got)
	}
	if got := DeclarationsChanged([]byte(head), []byte(a)); !reflect.DeepEqual(got, []string{AcceptedFoldersKey}) {
		t.Errorf("changed %v", got)
	}
}
