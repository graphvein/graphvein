package config

import (
	"strings"
	"testing"
)

func TestAccessDeclarations(t *testing.T) {
	text := []byte("version: 1\n# keep\n")
	hash := "sha256:" + strings.Repeat("a", 64)
	text, err := SetAccessCheck(text, AccessCheck{Function: "authenticateMcpRequest", File: "src/lib/mcp/auth.ts", Hash: hash})
	if err != nil {
		t.Fatal(err)
	}
	if text, err = SetAccessOpen(text, AccessOpen{Route: "POST /api/send", Reason: "tracker requests come from visitors"}); err != nil {
		t.Fatal(err)
	}
	c, err := Parse(File, text)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if len(c.Access.Checks) != 1 || c.Access.Checks[0].Hash != hash || len(c.Access.Open) != 1 || c.Access.Open[0].Route != "POST /api/send" {
		t.Fatalf("read back %+v", c.Access)
	}
	// A second mark of the same function replaces the first.
	again, err := SetAccessCheck(text, AccessCheck{Function: "authenticateMcpRequest", File: "src/lib/mcp/auth.ts"})
	if err != nil {
		t.Fatal(err)
	}
	if c, err = Parse(File, again); err != nil || len(c.Access.Checks) != 1 || c.Access.Checks[0].Hash != "" {
		t.Fatalf("second mark: %+v, %v", c.Access, err)
	}
	if text, err = RemoveAccessCheck(text, "src/lib/mcp/auth.ts", "authenticateMcpRequest"); err != nil {
		t.Fatal(err)
	}
	if text, err = RemoveAccessOpen(text, "POST /api/send"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "access") {
		t.Errorf("an empty section stays:\n%s", text)
	}
	if _, err := RemoveAccessOpen(text, "POST /api/send"); err == nil {
		t.Error("removing an absent mark succeeds")
	}
}

func TestAccessRefusals(t *testing.T) {
	for name, text := range map[string]string{
		"unknown key":   "access:\n  roles: []\n",
		"no file":       "access:\n  checks:\n    - function: f\n",
		"absolute file": "access:\n  checks:\n    - function: f\n      file: /etc/x\n",
		"outside":       "access:\n  checks:\n    - function: f\n      file: ../x.go\n",
		"bad hash":      "access:\n  checks:\n    - function: f\n      file: x.go\n      hash: abc\n",
		"twice":         "access:\n  checks:\n    - function: f\n      file: x.go\n    - function: f\n      file: x.go\n",
		"route":         "access:\n  open:\n    - route: /api/send\n",
		"route twice":   "access:\n  open:\n    - route: GET /a\n    - route: GET /a\n",
	} {
		if _, err := Parse(File, []byte("version: 1\n"+text)); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
