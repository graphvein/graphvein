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
	for _, name := range []string{"user_wrappers.go", "declared_reading.go", "calls.go"} {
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

// TestDeclaredWrapperText: the assumption names the function, the default
// export by its file, and the text in front of the path (row UD-L1).
func TestDeclaredWrapperText(t *testing.T) {
	for want, attrs := range map[string]map[string]any{
		"graphvein.yaml declares get (web/http.ts) an HTTP client wrapper (clients.wrappers): the source does not prove it sends this request":                                                         {"module": "web/http.ts", "function": "get"},
		"graphvein.yaml declares get (web/http.ts) an HTTP client wrapper that puts /api/v1 in front of the path (clients.wrappers): the source does not prove it sends this request":                  {"module": "web/http.ts", "function": "get", "prefix": "/api/v1"},
		"graphvein.yaml declares the default export of web/useQuery.ts an HTTP client wrapper that puts /api in front of the path (clients.wrappers): the source does not prove it sends this request": {"module": "web/useQuery.ts", "function": "default", "prefix": "/api"},
	} {
		if got := DeclaredWrapperText(map[string]any{"declared_wrapper": attrs}); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
