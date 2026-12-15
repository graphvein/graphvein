package outboundrs

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// TestRowsReached keeps the code and the claim table 1:1 on the fixture:
// every row tag the pass records names a row of the contract (or a form
// of one), every first-version OB-RS row and OB-E4 is reached, and no
// later row is.
func TestRowsReached(t *testing.T) {
	files, modules := load(t, loadDir(t, "../../../testdata/fixtures/outbound-rust"))
	l := run(Input{Files: files, Modules: modules})
	ids := map[string]string{}
	forms := map[string]bool{}
	var all []outbound.Row
	all = append(all, outbound.URLRows...)
	all = append(all, outbound.EnvRows...)
	all = append(all, outbound.RustRows...)
	all = append(all, outbound.DefaultRows...)
	for _, r := range outbound.IdentityRows {
		all = append(all, r.Row)
	}
	for _, r := range all {
		ids[r.ID] = r.Version
		for _, f := range r.Forms {
			forms[f] = true
		}
	}
	ids[outbound.RowProjectIdentity] = outbound.VersionFirst
	for tag := range l.rows {
		head, rest, _ := strings.Cut(tag, "/")
		switch {
		case strings.Contains(head, ":"):
			if !forms[head] {
				t.Errorf("tag %s is no form of the contract", tag)
			}
		case ids[head] == "":
			t.Errorf("tag %s names no row", tag)
		case ids[head] == outbound.VersionLater:
			t.Errorf("tag %s reaches a later row", tag)
		case head == "OB-RS1" || head == "OB-RS2" || head == "OB-RS3" || head == "OB-RS4":
			if rest != "" && !forms["call:"+rest] {
				t.Errorf("tag %s names no call head", tag)
			}
		}
	}
	for _, r := range outbound.RustRows {
		if r.Version == outbound.VersionFirst && l.rows[r.ID] == 0 && !reachedPrefix(l.rows, r.ID+"/") {
			t.Errorf("row %s is not reached by the fixture", r.ID)
		}
	}
	for _, want := range []string{"OB-E4", "env:" + outbound.EnvRustVar, "env:" + outbound.EnvRustMacro, "type:" + outbound.TypeReqwestClient, "type:" + outbound.TypeReqwestBlocking, "type:" + outbound.TypeUreqAgent, "OB-RS5/" + outbound.FormatRustFormat, "OB-RS5/" + outbound.FormatRustConcat} {
		if l.rows[want] == 0 {
			t.Errorf("%s not reached", want)
		}
	}
	for _, form := range []string{"builder_not_sent", "client_not_read", "hyper_uri_not_literal"} {
		if l.rows[outbound.RowUnknown+"/"+form] == 0 {
			t.Errorf("OB-U form %s not reached", form)
		}
	}
}

func reachedPrefix(rows map[string]int, prefix string) bool {
	for k, n := range rows {
		if n > 0 && strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// TestUndeclaredCrate checks that a path naming a crate the package does
// not declare is no call, and that a local module named reqwest shadows
// the crate.
func TestUndeclaredCrate(t *testing.T) {
	files, modules := load(t, map[string]string{
		"a/Cargo.toml":  "[package]\nname = \"a\"\nedition = \"2021\"\n",
		"a/src/main.rs": "async fn f() { let _ = reqwest::get(\"https://api.github.com/zen\").await; }\nfn main() {}\n",
		"b/Cargo.toml":  "[package]\nname = \"b\"\nedition = \"2021\"\n[dependencies]\nreqwest = \"0.13\"\n",
		"b/src/main.rs": "mod reqwest { pub async fn get(_: &str) {} }\nasync fn f() { reqwest::get(\"https://api.github.com/zen\").await; }\nfn main() {}\n",
		"c/Cargo.toml":  "[package]\nname = \"c\"\nedition = \"2021\"\n[dependencies]\nreqwest = \"0.13\"\n",
		"c/src/main.rs": "async fn f() { let _ = reqwest::get(\"https://api.github.com/zen\").await; }\nfn main() {}\n",
	})
	nodes, _, _ := Link(Input{Files: files, Modules: modules})
	var calls []string
	for _, n := range nodes {
		if n.Kind == "client_call" {
			calls = append(calls, n.File)
		}
	}
	if len(calls) != 1 || calls[0] != "c/src/main.rs" {
		t.Fatalf("calls %v, want only c/src/main.rs", calls)
	}
}
