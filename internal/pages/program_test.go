package pages

import (
	"strings"
	"testing"
)

// PowerShell does not run a program whose path stands in quotes at the start of
// a line, and Git Bash loses the backslashes of a bare one.
func TestProgramStartsInPowerShellAndGitBash(t *testing.T) {
	for _, c := range []struct {
		path    string
		windows bool
		want    string
		hint    bool
	}{
		{`D:\tools\graphvein.exe`, true, "D:/tools/graphvein.exe", false},
		{`C:\Program Files\Graphvein\graphvein.exe`, true, `"C:/Program Files/Graphvein/graphvein.exe"`, true},
		{`C:\a$b\graphvein.exe`, true, "graphvein", false},
		{"", true, "graphvein", false},
		{"/usr/local/bin/graphvein", false, `"/usr/local/bin/graphvein"`, false},
	} {
		got := program(c.path, c.windows)
		if got != c.want {
			t.Errorf("program(%q) = %s, want %s", c.path, got, c.want)
		}
		if hint := strings.Contains(Instruction(got, `"D:/shop"`), "In PowerShell"); hint != c.hint {
			t.Errorf("%s: hint on PowerShell = %v, want %v", got, hint, c.hint)
		}
	}
}
