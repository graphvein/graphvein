package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/graphvein/graphvein/internal/contract"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

func TestCLIQueryGoldens(t *testing.T) {
	var cases []struct{ Language, Term, Target, Ambiguous, File string }
	data, err := os.ReadFile("../../testdata/repos/cli-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Language, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS("../../testdata/repos/"+tc.Language)); err != nil {
				t.Fatal(err)
			}
			if tc.Language == "typescript" {
				for _, p := range [][2]string{{"_graphveinignore", ".graphveinignore"}, {"_claude", ".claude"}, {"nested/_gitignore", "nested/.gitignore"}, {"nested/_skip.ts", "nested/skip.ts"}} {
					if err := os.Rename(filepath.Join(root, p[0]), filepath.Join(root, p[1])); err != nil {
						t.Fatal(err)
					}
				}
			}
			t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(root, ".graphvein", "index.db"))
			t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
			var stdout, stderr bytes.Buffer
			if code := run([]string{"index", root, "--repository", "fixture"}, &stdout, &stderr); code != 0 {
				t.Fatal(code, stderr.String())
			}
			var outputs []query.Response
			fileTarget, _ := contract.Identity("file", tc.File, tc.File)
			for _, tc := range []struct {
				command, term string
				depth, code   string
			}{{"query", tc.Term, "", "0"}, {"callers", tc.Target, "2", "0"}, {"impact", tc.Target, "3", "0"}, {"impact", tc.Ambiguous, "3", "1"}, {"impact", fileTarget, "3", "0"}, {"callers", "absent", "1", "1"}} {
				stdout.Reset()
				stderr.Reset()
				args := []string{tc.command, tc.term, root, "--repository", "fixture", "--json"}
				if tc.depth != "" {
					args = append(args, "--depth", tc.depth)
				}
				code := run(args, &stdout, &stderr)
				if string(rune('0'+code)) != tc.code || stderr.Len() != 0 {
					t.Fatal(code, stderr.String())
				}
				var out query.Response
				if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
					t.Fatal(err, stdout.String())
				}
				outputs = append(outputs, out)
			}
			golden.CheckRoot(t, "../../testdata/repos/"+tc.Language+".cli.golden.json", outputs, root)
			stdout.Reset()
			stderr.Reset()
			if code := run([]string{"impact", tc.Target, root, "--depth", "3", "--repository", "fixture"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Blind spot:") || !strings.HasPrefix(stdout.String(), "0 files changed") {
				t.Fatal(code, stdout.String(), stderr.String())
			}
			// A query opening the index does not publish runs or cache entries.
			s, err := sqlite.OpenRead(context.Background(), os.Getenv("GRAPHVEIN_SQLITE_PATH"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			runs, err := s.Runs(context.Background(), "fixture")
			if err != nil || len(runs) != 1 {
				t.Fatal(runs, err)
			}
			if err := s.SaveFactCache(context.Background(), "fixture", "x", "h", "v", []byte("x")); err == nil {
				t.Fatal("read-only connection accepted write")
			}
		})
	}
}

func TestQueryUsageAndMissingStore(t *testing.T) {
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	root := t.TempDir()
	p := filepath.Join(root, "absent", "index.db")
	t.Setenv("GRAPHVEIN_SQLITE_PATH", p)
	for _, args := range [][]string{{"query"}, {"query", "x", "--limit", "0"}, {"impact", "x", "--depth", "-1"}, {"callers", "x", "--bogus"}, {"query", "x", "a", "b"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 {
			t.Fatal(args, code, errOut.String())
		}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"query", "x", root}, &out, &errOut); code != 1 {
		t.Fatal(code, errOut.String())
	}
	if _, err := os.Stat(filepath.Dir(p)); !os.IsNotExist(err) {
		t.Fatal("query created directory", err)
	}
}

// TestCLIQueryScopeLabels checks the T124 review follow-up: the text
// output of callers labels a documentation example and a test caller with
// their scope, and leaves a production caller unlabelled, also one in a
// documentation folder that Compose builds (row DS-P).
func TestCLIQueryScopeLabels(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/answer-scope")); err != nil {
		t.Fatal(err)
	}
	test := "const { getFlow } = require('../web/src/flows');\n\ntest('gets a flow', async () => {\n  await fetch('/flows/1');\n});\n"
	if err := os.MkdirAll(filepath.Join(root, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tests", "flows.test.js"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(root, ".graphvein", "index.db"))
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"index", root, "--repository", "fixture"}, &stdout, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	stdout.Reset()
	if code := run([]string{"callers", "route:api/server.js#GET%20%2Fflows%2F%3Aid", root, "--repository", "fixture", "--depth", "2"}, &stdout, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	lines := map[string]string{}
	for _, line := range strings.Split(stdout.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "1" || fields[0] == "2") {
			lines[fields[1]] = line
		}
	}
	want := map[string]string{"website/docs/get-flow.js": "scope=documentation", "tests/flows.test.js": "scope=test", "web/src/flows.js": "", "docs/server/index.js": ""}
	for file, label := range want {
		found := false
		for id, line := range lines {
			if !strings.Contains(id, file) {
				continue
			}
			found = true
			if label == "" && strings.Contains(line, "scope=") || label != "" && !strings.Contains(line, " "+label) {
				t.Errorf("%s: %q, want label %q", file, line, label)
			}
		}
		if !found {
			t.Errorf("no caller in %s:\n%s", file, stdout.String())
		}
	}
}

// TestCLIUncalledRoute checks the text output of callers for a route
// without a linked caller (ADR 0114): the verdict and the call that may
// reach it, never "no caller" alone.
func TestCLIUncalledRoute(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/uncalled-routes")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(root, ".graphvein", "index.db"))
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"index", root, "--repository", "fixture"}, &stdout, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	for target, want := range map[string][]string{
		"route:user/server.js#GET%20%2Fhistory%2F%3Aid": {
			"No linked caller found. 1 call could not be followed and may reach it.",
			"may be called by web/static/app.js:9 jQuery ajax GET /api/user/history/{}: fits this route's path, but its client is not read",
		},
		"route:user/server.js#PUT%20%2Fsettings": {"No linked caller found. This repository also has htmx attributes, which Graphvein does not read; they may call it.", "not read: htmx attributes in web/templates/settings.html"},
		"route:user/server.js#DELETE%20%2Fsessions%2F%3Aid": {
			"No linked caller found. 1 helper function that sends requests could not be followed and may reach it.",
			"not followed: client/request.ts:2 fetch DELETE is a request helper that gets its address as an argument, and not all its call sites are followed",
		},
		"route:user/server.js#GET%20%2Fhealth": {"No caller found among the client calls Graphvein reads."},
	} {
		stdout.Reset()
		if code := run([]string{"callers", target, root, "--repository", "fixture"}, &stdout, &stderr); code != 0 {
			t.Fatal(code, stderr.String())
		}
		for _, line := range want {
			if !strings.Contains(stdout.String(), "\n  "+line+"\n") {
				t.Errorf("%s: no line %q in\n%s", target, line, stdout.String())
			}
		}
	}
}
