package clients

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestUDContract keeps the user-declared wrapper claim contract of
// docs/extract/clients.md and the code table UserWrapperRows 1:1 (ADR
// 0097), and checks that every row has a branch that reports it. The
// fixture test TestUserWrappers (internal/index) checks every row is
// reached.
func TestUDContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	const heading = "\n### User-declared wrapper claim contract\n"
	i := strings.Index(text, heading)
	if i < 0 {
		t.Fatal("no user-declared wrapper claim contract table")
	}
	var rows []string
	started := false
	for _, line := range strings.Split(text[i+len(heading):], "\n") {
		if !strings.HasPrefix(line, "|") {
			if started {
				break
			}
			continue
		}
		started = true
		if strings.HasPrefix(line, "| Row |") || strings.HasPrefix(line, "|---") {
			continue
		}
		rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
	}
	if !slices.Equal(rows, UserWrapperRows) {
		t.Errorf("docs rows %v, code rows %v", rows, UserWrapperRows)
	}
	if n := strings.Count(text, "| UD-"); n != len(UserWrapperRows) {
		t.Errorf("docs/extract/clients.md has %d UD rows, the code table %d", n, len(UserWrapperRows))
	}
	if last := UserWrapperRows[len(UserWrapperRows)-1]; last != "UD-U" {
		t.Errorf("the default branch must come last, got %s", last)
	}
	var source strings.Builder
	for _, name := range []string{"user_wrappers.go", "calls.go"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		source.Write(b)
	}
	for _, row := range UserWrapperRows {
		if !strings.Contains(source.String(), `udTag("`+row+`")`) {
			t.Errorf("no branch reports %s", row)
		}
	}
}
