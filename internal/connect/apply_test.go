//go:build unix

package connect

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, file, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, mode); err != nil {
		t.Fatal(err)
	}
}

// TestLocked covers files that writing would take away from their user.
func TestLocked(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	put(t, at("plain"), "a", 0o600)
	put(t, at("readonly"), "a", 0o444)
	put(t, at("two"), "a", 0o600)
	for _, err := range []error{os.Symlink(at("dot/absent"), at("dangling")), os.Symlink(at("plain"), at("linked")), os.Link(at("two"), at("second"))} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{"plain": "", "linked": "", "new": "", "no/such/folder/new": "",
		"readonly": "is read-only", "two": "a hard link", "dangling": "is a link to " + at("dot/absent") + ", which does not exist"}
	if os.Geteuid() == 0 {
		put(t, at("theirs"), "a", 0o600)
		put(t, at("home/x"), "a", 0o600)
		if err := os.Chown(at("theirs"), 1000, 1000); err != nil {
			t.Skip(err)
		}
		if err := os.Chown(at("home"), 1000, 1000); err != nil {
			t.Fatal(err)
		}
		want["theirs"], want["home/.codex/new"] = "belongs to another user", "the folder "+at("home")+" belongs to another user"
	}
	for name, why := range want {
		if got := locked(at(name)); (got == "") != (why == "") || !strings.Contains(got, why) {
			t.Errorf("%s: %q, want %q", name, got, why)
		}
		p := Plan{File: at(name), After: []byte("b"), New: true}
		if _, err := p.Apply(nil, nil, time.Now()); why != "" && (err == nil || !strings.Contains(err.Error(), why)) {
			t.Errorf("%s written: %v", name, err)
		}
	}
	if _, err := os.Stat(at("dot")); err == nil {
		t.Error("something was written for the link")
	}
}

// TestKeep: two changes in one second keep two copies, and the access rights
// do not pass through the umask.
func TestKeep(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	put(t, file, "a = 1\n", 0o664)
	now := time.Now()
	for i, text := range []string{"a = 2\n", "a = 3\n", "a = 4\n"} {
		before, _ := os.ReadFile(file)
		backup, err := Plan{File: file, Before: before, After: []byte(text)}.Apply(nil, nil, now)
		if err != nil {
			t.Fatal(err)
		}
		if kept, _ := os.ReadFile(backup); !bytes.Equal(kept, before) {
			t.Errorf("copy %d: %q", i, kept)
		}
		for _, f := range []string{file, backup} {
			if info, err := os.Stat(f); err != nil || info.Mode().Perm() != 0o664 {
				t.Errorf("%s: %v %v", f, info.Mode(), err)
			}
		}
	}
}

// TestClaudeFails: when claude removes the old entry and cannot add the new
// one, the user reads that and gets the command. The program runs with no
// search in the current folder.
func TestClaudeFails(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "claude"), "#!/bin/sh\necho \"$2 $NoDefaultCurrentDirectoryInExePath\" >> "+dir+"/log\n[ \"$2\" = remove ]\n", 0o755)
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	state := filepath.Join(dir, ".claude.json")
	put(t, state, `{"mcpServers": {"gv": {"command": "/old/graphvein", "args": ["mcp", "`+dir+`"]}}}`, 0o600)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	s, err := ThisSystem()
	if err != nil {
		t.Fatal(err)
	}
	s.Exists = func(p string) bool { return !strings.HasPrefix(p, "/old/") }
	target := Target{Path: dir}
	p, err := s.Make(agent(t, "claude"), target, false)
	if err != nil || p.State != Change {
		t.Fatalf("%+v %v", p, err)
	}
	p.Manual = "" // the settings stand in the folder of this test
	var out bytes.Buffer
	_, err = p.Apply(&out, &out, time.Now())
	if err == nil || !strings.Contains(err.Error(), "The old entry was removed and the new one was not added. To add it, run in "+dir+":\n  claude mcp add --scope user gv -- ") {
		t.Errorf("%v", err)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); string(log) != "remove 1\nadd 1\n" {
		t.Errorf("%q", log)
	}
}
