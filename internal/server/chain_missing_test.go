package server

import (
	"net/url"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestChainMissingCalls checks row CH17: every function names its calls that
// could not be followed, also beside calls that are.
func TestChainMissingCalls(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"go.mod": "module example.com/notify\n\ngo 1.26\n",
			"notify.go": `package notify

// Notifier is told about pushes.
type Notifier interface {
	Push(n int)
	Odd(n int)
}

type mail struct{}

func (mail) Push(n int) {}

var notifiers []Notifier

func guard() {}

func Push(n int) {
	defer guard()
	for _, notifier := range notifiers {
		notifier.Push(n)
		notifier.Push(n + 1)
		notifier.Odd(n)
	}
}

func Alone(notifier Notifier) { notifier.Push(1) }

func Outside(notifier Notifier) { notifier.Odd(1) }

func Done() { guard() }
`,
		})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		says := func(name string) string {
			q := url.Values{"id": {"function:notify.go#" + name}, "direction": {"down"}}
			text := ""
			for _, e := range notReadBody[chainResponse](t, opt, "/api/v0/architecture/chain?"+q.Encode()).Down.Ends {
				if e.Member == "function:notify.go#"+name {
					text += e.Row + " " + e.Text
				}
			}
			return text
		}
		for name, want := range map[string]string{
			"Push":    "CH17 2 more calls in this function could not be followed: notifier.Push (line 20 and 1 more). 1 other call matches no function in the project.",
			"Alone":   "CH17 1 call in this function could not be followed: notifier.Push (line 26).",
			"Outside": "CH17 1 call in this function matches no function in the project.",
			"Done":    "",
			"guard":   "",
		} {
			if got := says(name); got != want {
				t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
			}
		}
		// A file that changed since names the stored part alone.
		writeFiles(t, root, map[string]string{"notify.go": "package notify\n"})
		if got := says("Alone"); got != "CH17 1 call in this function could not be followed: Push (line 26)." {
			t.Errorf("changed file: %s", got)
		}
	})
}
