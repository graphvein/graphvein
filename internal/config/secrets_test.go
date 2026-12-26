package config

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestRefusalHidesCredentials: a refused graphvein.yaml names the value it
// refuses, without the credential in it (ADR 0122).
func TestRefusalHidesCredentials(t *testing.T) {
	for _, text := range []string{
		"version: 1\nservices:\n  folders:\n    - folder: a\n      service: https://svc:planted@h.example/x?token=planted\n",
		"version: 1\nservices:\n  folders:\n    - folder: https://svc:planted@h.example\n      service: a\n",
		"version: 1\nclients:\n  env_bases:\n    - expression: process.env.A\n      environments:\n        production: https://svc:planted@h.example\n      use: production\n",
	} {
		_, err := Parse(File, []byte(text))
		if err == nil {
			t.Errorf("accepted %q", text)
		} else if strings.Contains(err.Error(), "planted") {
			t.Errorf("the refusal shows the credential: %v", err)
		} else {
			t.Log(err)
		}
	}
}

// TestKeysAreStoredTexts: a declaration names a base expression by the text
// the index holds, whose credential is masked. A file an earlier version
// wrote names it with the credential: it declares the same key, an answer
// replaces that entry instead of adding one, and a removal finds it.
func TestKeysAreStoredTexts(t *testing.T) {
	const plain, old = "process.env.URL||'https://h.example'", "process.env.URL||'https://svc:planted@h.example'"
	text := []byte("version: 1\nclients:\n  external_bases:\n    - \"" + old + "\"\n  env_bases:\n    - expression: \"" + old + "\"\n      environments:\n        production: /v1\n      use: production\n")
	c, err := Parse(File, text)
	if err != nil {
		t.Fatal(err)
	}
	if c.Clients.EnvBases[0].Expression != plain || c.Clients.ExternalBases[0] != plain {
		t.Errorf("keys %q and %q", c.Clients.EnvBases[0].Expression, c.Clients.ExternalBases[0])
	}
	next, err := SetEnvBase(text, EnvBase{Expression: plain, Environments: []EnvValue{{Name: "production", Value: "/v2"}}, Use: "production"})
	if err != nil {
		t.Fatal(err)
	}
	if next, err = SetExternalBase(next, plain); err != nil {
		t.Fatal(err)
	}
	if c, err = Parse(File, next); err != nil || len(c.Clients.EnvBases) != 1 || len(c.Clients.ExternalBases) != 1 || c.Clients.EnvBases[0].UsedValue() != "/v2" {
		t.Errorf("after the answers: %+v (%v)\n%s", c.Clients, err, next)
	}
	next, err = RemoveDeclaration(text, EnvBasesInputKey, func(n *yaml.Node) bool { return EntryField(n, "expression") == plain })
	if err != nil {
		t.Fatal(err)
	}
	if c, err = Parse(File, next); err != nil || len(c.Clients.EnvBases) != 0 {
		t.Errorf("after the removal: %+v (%v)", c.Clients.EnvBases, err)
	}
}
