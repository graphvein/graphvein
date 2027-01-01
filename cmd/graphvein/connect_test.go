package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/connect"
)

// TestConnect runs graphvein connect on a computer without agents: settings
// are written only after a yes in a terminal, and taken out the same way.
func TestConnect(t *testing.T) {
	home, repository := t.TempDir(), t.TempDir()
	settings := filepath.Join(home, ".codex", "config.toml")
	for _, name := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME", "T3CODE_HOME", "GRAPHVEIN_POSTGRES_URL", "GRAPHVEIN_SQLITE_PATH",
		"COPILOT_HOME", "CLINE_DIR", "CLINE_DATA_DIR", "CLINE_MCP_SETTINGS_PATH", "KILO_CONFIG", "KILO_CONFIG_DIR", "LOCALAPPDATA", "APPDATA", "VSCODE_APPDATA", "WSL_DISTRO_NAME"} {
		t.Setenv(name, "")
	}
	savedSystem, savedAsks, savedStdin := connectSystem, connectAsks, stdinOf
	defer func() { connectSystem, connectAsks, stdinOf = savedSystem, savedAsks, savedStdin }()
	connectSystem = func() (connect.System, error) {
		s, err := connect.ThisSystem()
		s.Home = home
		s.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
		return s, err
	}
	call := func(terminal bool, answer string, args ...string) (int, string, string) {
		connectAsks = func() bool { return terminal }
		stdinOf = func() io.Reader { return strings.NewReader(answer) }
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"connect"}, args...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	files := func(dir string) int {
		n := 0
		_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, _ error) error {
			if d != nil && !d.IsDir() {
				n++
			}
			return nil
		})
		return n
	}
	for _, c := range []struct {
		terminal bool
		answer   string
		args     []string
		want     string
	}{
		{true, "\n", []string{"codex", repository}, "Nothing was changed."},
		{true, "", []string{"codex", repository}, "Nothing was changed."},
		{true, "no\n", []string{"codex", repository}, "Nothing was changed."},
		{false, "y\n", []string{"codex", repository}, "Nothing was changed. In a terminal"},
		{true, "y\n", []string{"codex", repository, "--print"}, "[mcp_servers.graphvein]"},
		{true, "no\n", []string{"codex", repository}, "Codex was not found on this computer."},
		{true, "y\n", []string{"claude-code", repository}, "claude was not found on the PATH"},
		{true, "y\n", []string{"opencode", repository}, "Please make this change yourself"},
		{true, "y\n", []string{repository}, "graphvein connect antigravity"},
		{true, "y\n", []string{"codex", repository, "--remove"}, "has no entry that starts graphvein mcp"},
	} {
		code, out, errOut := call(c.terminal, c.answer, c.args...)
		if code != 0 || !strings.Contains(out, c.want) || errOut != "" {
			t.Errorf("connect %v: exit %d\n%s%s", c.args, code, out, errOut)
		}
		if files(home)+files(repository) != 0 {
			t.Fatalf("connect %v wrote a file", c.args)
		}
	}
	if code, out, errOut := call(true, "y\n", "codex", "--print=false", repository); code != 0 || !strings.Contains(out, "Done. Restart Codex") {
		t.Fatalf("yes: exit %d\n%s%s", code, out, errOut)
	}
	if data, err := os.ReadFile(settings); err != nil || !strings.Contains(string(data), "[mcp_servers.graphvein]") {
		t.Fatalf("settings: %s %v", data, err)
	}
	if _, out, _ := call(true, "y\n", "codex", repository); !strings.Contains(out, "Codex is connected to") {
		t.Errorf("a second time:\n%s", out)
	}
	if code, out, errOut := call(true, "yes\n", "codex", repository, "--remove"); code != 0 || !strings.Contains(out, "The settings as they were: ") {
		t.Errorf("remove: exit %d\n%s%s", code, out, errOut)
	}
	if data, err := os.ReadFile(settings); err != nil || len(bytes.TrimSpace(data)) != 0 {
		t.Errorf("after removing: %q %v", data, err)
	}
	// An old Cline in both editors keeps a file in each: each is shown, and
	// asked for by itself.
	for _, editor := range []string{".vscode", ".vscode-insiders"} {
		if err := os.MkdirAll(filepath.Join(home, editor, "extensions", "saoudrizwan.claude-dev-3.89.2"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errOut := call(true, "n\ny\n", "cline", repository)
	if code != 0 || strings.Count(out, "Make this change now?") != 2 || !strings.Contains(out, "Nothing was changed.") || !strings.Contains(out, "Done. Run Developer: Reload Window") {
		t.Errorf("two editors: exit %d\n%s%s", code, out, errOut)
	}
	if _, out, _ = call(true, "", "cline", repository); !strings.Contains(out, "Connect Cline in VS Code to") || !strings.Contains(out, "Cline in VS Code Insiders is connected to") {
		t.Errorf("one of two:\n%s", out)
	}
	if _, out, _ = call(true, "", "cline", repository, "--print"); strings.Contains(out, "Make this change now?") || !strings.Contains(out, "Cline in VS Code Insiders") {
		t.Errorf("--print:\n%s", out)
	}
	// A Cline that may read another file: its entry is not called connected.
	for _, editor := range []string{".vscode", ".vscode-insiders"} {
		if err := os.RemoveAll(filepath.Join(home, editor)); err != nil {
			t.Fatal(err)
		}
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(home, ".cline", "data", "settings", "cline_mcp_settings.json")
	for _, dir := range []string{filepath.Dir(shared), filepath.Join(home, ".vscode", "extensions", "saoudrizwan.claude-dev-4.1.20")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	entry := fmt.Sprintf(`{"mcpServers": {"gv": {"command": %q, "args": ["mcp", %q]}}}`, program, repository)
	if err := os.WriteFile(shared, []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, out, _ = call(true, "", repository); !regexp.MustCompile(`(?m)^  Cline +not certain `).MatchString(out) {
		t.Errorf("the list:\n%s", out)
	}
	if code, out, _ = call(true, "y\n", "cline", repository); code != 0 || !strings.Contains(out, "but it is not certain that Cline uses it: ") || strings.Contains(out, "Make this change now?") {
		t.Errorf("not certain: exit %d\n%s", code, out)
	}
	// A folder that no entry can name.
	odd := filepath.Join(t.TempDir(), "{env:X}")
	if err := os.Mkdir(odd, 0o755); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	} else if err == nil {
		if code, out, _ = call(true, "y\n", "kilo-code", odd); code != 0 || !strings.Contains(out, "Kilo Code would replace {env:X} in the path") || strings.Contains(out, "Make this change now?") {
			t.Errorf("odd folder: exit %d\n%s", code, out)
		}
	}
	if files(repository) != 0 {
		t.Error("the repository was written to")
	}
	for _, args := range [][]string{{"vim"}, {"codex", "a", "b"}, {"--remove"}, {"codex", repository, "--project", repository}, {"codex", "no-such-folder"}, {"codex", "--yes"}} {
		if code, _, errOut := call(true, "y\n", args...); code != 2 || errOut == "" {
			t.Errorf("connect %v: exit %d, %q", args, code, errOut)
		}
	}
}

// TestConnectReadsServerArgs: connect reads every flag graphvein mcp has, so
// that it recognises an entry whatever its arguments.
func TestConnectReadsServerArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	run([]string{"mcp", "-h"}, &out, &errOut)
	flags := regexp.MustCompile(`(?m)^  -(\S+)( \S+)?$`).FindAllStringSubmatch(errOut.String(), -1)
	if len(flags) < 3 {
		t.Fatalf("flags of graphvein mcp:\n%s", errOut.String())
	}
	for _, f := range flags {
		args := []string{"--" + f[1]}
		if f[2] != "" {
			args = append(args, "x")
		}
		if f[1] != "project" {
			args = append(args, "/src/shop")
		}
		if folder, _, ok := connect.ServerArgs(args); !ok || folder != "/src/shop" && folder != "x" {
			t.Errorf("%v: %q %v", args, folder, ok)
		}
	}
}
