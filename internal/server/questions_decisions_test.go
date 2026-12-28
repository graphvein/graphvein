package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
)

// TestQuestionsDecisionFolder: rows HR-51 and HR-52. A folder in which no
// record states a status is asked about, the answer is written to
// graphvein.yaml, and removing it asks again.
func TestQuestionsDecisionFolder(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		for name, text := range map[string]string{
			"docs/rfcs/0001-one.md":    "# One\n\nFirst.\n",
			"docs/rfcs/0002-two.md":    "# Two\n\nSecond.\n",
			"docs/adr/0001-three.md":   "# Three\n\nStatus: Accepted\n",
			"docs/adr/0002-four.md":    "# Four\n\nNone.\n",
			"docs/decisions/0001-a.md": "# Alone\n\nOne record only.\n",
			"graphvein.yaml":           "version: 1\n",
		} {
			file := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		hs := newHelpServerAt(t, root, write, read)
		folders := func() []helpkind.Question {
			return hs.questions("?kind=" + helpkind.DecisionFolder).Questions.Items
		}
		open := folders()
		if len(open) != 1 || open[0].Key != "docs/rfcs" || open[0].Records != 2 || open[0].Declared != nil ||
			open[0].Question != "None of the 2 records in `docs/rfcs` states a status. Do records in this folder count as accepted?" {
			t.Fatalf("questions: %+v", open)
		}
		if _, no, _ := hs.preview(`{"kind":"decision_folder","key":"docs/rfcs","preset":"no"}`); no.Refused == nil || no.Text != nil {
			t.Errorf("leaving it writes something: %+v", no)
		}
		_, yes, body := hs.preview(`{"kind":"decision_folder","key":"docs/rfcs","preset":"yes"}`)
		if yes.Text == nil || !strings.Contains(*yes.Text, "accepted_folders") || yes.Summary["records_accepted"] != 2 {
			t.Fatalf("preview: %s", body)
		}
		hs.confirm(yes)
		for _, indexed := range []bool{false, true} {
			if indexed {
				indexRoot(t, root, write)
			}
			q := folders()
			if len(q) != 1 || q[0].Declared == nil || !q[0].Declared.Used || q[0].Records != 2 {
				t.Fatalf("answered (indexed %v): %+v", indexed, q)
			}
		}
		_, removed, body := hs.preview(`{"kind":"decision_folder","key":"docs/rfcs","action":"remove"}`)
		if removed.Text == nil || strings.Contains(*removed.Text, "docs/rfcs") || removed.Summary["records_not_read"] != 2 {
			t.Fatalf("removal: %s", body)
		}
		hs.confirm(removed)
		indexRoot(t, root, write)
		if q := folders(); len(q) != 1 || q[0].Declared != nil {
			t.Fatalf("after the removal: %+v", q)
		}
	})
}
