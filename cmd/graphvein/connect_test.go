package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/connect"
)

// TestConnect runs graphvein connect on a computer without agents: settings
// are written only after a yes in a terminal, and taken out the same way.
func TestConnect(t *testing.T) {
	home, repository := t.TempDir(), t.TempDir()
	settings := filepath.Join(home, ".codex", "config.toml")
	for _, name := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME", "T3CODE_HOME", "GRAPHVEIN_POSTGRES_URL", "GRAPHVEIN_SQLITE_PATH"} {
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
