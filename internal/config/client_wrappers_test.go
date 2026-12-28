package config

import (
	"reflect"
	"strings"
	"testing"
)

// TestClientWrappersConfig checks the clients.wrappers decoder (ADR 0097,
// rows UD-C1..UD-C3): a key that is no list is a config error; every
// other invalid entry is a problem with its line, and the valid entries
// load.
func TestClientWrappersConfig(t *testing.T) {
	for _, body := range []string{"clients: {wrappers: {}}", "clients: {wrappers: x}", "clients: {wrappers: [], wrappers: []}"} {
		if _, err := Parse(File, []byte("version: 1\n"+body+"\n")); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	c, err := Parse(File, []byte("version: 1\nclients: {wrappers: []}\n"))
	if err != nil || len(c.Clients.Wrappers) != 0 || len(c.Clients.WrapperProblems) != 0 {
		t.Fatalf("an empty list: %v %+v", err, c.Clients)
	}
	invalid := []string{
		"x",
		"{function: f, url: 0, method: GET}",
		"{module: a.ts, url: 0, method: GET}",
		"{module: a.ts, function: f, method: GET}",
		"{module: a.ts, function: f, url: 0}",
		"{module: a.ts, function: f, url: 0, method: GET, base: /api}",
		"{module: /a.ts, function: f, url: 0, method: GET}",
		"{module: ../a.ts, function: f, url: 0, method: GET}",
		"{module: a.ts, function: a.b, url: 0, method: GET}",
		"{module: a.ts, function: f, url: -1, method: GET}",
		"{module: a.ts, function: f, url: 16, method: GET}",
		"{module: a.ts, function: f, url: '0', method: GET}",
		"{module: a.ts, function: f, url: {argument: 0}, method: GET}",
		"{module: a.ts, function: f, url: {argument: 0, property: 'a-b'}, method: GET}",
		"{module: a.ts, function: f, url: 0, method: 'GET POST'}",
		"{module: a.ts, function: f, url: 0, method: GET, prefix: api}",
		"{module: a.ts, function: f, url: 0, method: GET, prefix: /}",
		"{module: a.ts, function: f, url: 0, method: GET, prefix: /api/}",
		"{module: a.ts, function: f, url: 0, method: GET, prefix: 'https://x.org/api'}",
		"{module: a.ts, function: f, url: {attribute: 'data-to'}, method: GET}",
		"{module: a.ts, function: f, url: {attribute: to, argument: 0}, method: GET}",
		"{module: a.ts, function: f, url: {attribute: to}, method: {argument: 0, default: GET}}",
		"{module: a.ts, function: f, url: 0, method: {attribute: verb, default: GET}}",
		"{module: a.ts, function: f, url: {attribute: to}, method: {attribute: verb, argument: 0, default: GET}}",
		"{module: a.ts, function: f, url: {attribute: to}, method: {attribute: verb}}",
		"{module: a.ts, function: f, url: 0, method: CONNECT}",
		"{module: a.ts, function: f, url: 0, method: trace}",
		"{module: a.ts, function: f, url: 0, method: 1}",
		"{module: a.ts, function: f, url: 0, method: {argument: 1}}",
		"{module: a.ts, function: f, url: 0, method: {default: GET}}",
		"{module: a.ts, function: f, url: 0, method: {argument: 1, default: GET, from: x}}",
		"{module: a.ts, function: f, url: 0, url: 1, method: GET}",
	}
	var text strings.Builder
	text.WriteString("version: 1\nclients:\n  wrappers:\n")
	for _, e := range invalid {
		text.WriteString("    - " + e + "\n")
	}
	text.WriteString("    - {module: web/api.ts, function: fetchData, url: 0, method: {argument: 1, property: method, default: GET}}\n")
	text.WriteString("    - {module: web/api.ts, function: request, url: {argument: 0, property: url}, method: unknown}\n")
	text.WriteString("    - {module: web/api.ts, function: twice, url: 0, method: GET}\n")
	text.WriteString("    - {module: web/api.ts, function: twice, url: 0, method: GET}\n")
	c, err = Parse(File, []byte(text.String()))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(c.Clients.WrapperProblems); got != len(invalid)+2 {
		t.Errorf("%d problems, want %d: %+v", got, len(invalid)+2, c.Clients.WrapperProblems)
	}
	for i, p := range c.Clients.WrapperProblems[:len(invalid)] {
		if p.Line != 4+i || p.Duplicate {
			t.Errorf("problem %d at line %d (duplicate %v), want line %d: %s", i, p.Line, p.Duplicate, 4+i, p.Message)
		}
	}
	for _, p := range c.Clients.WrapperProblems[len(invalid):] {
		if !p.Duplicate {
			t.Errorf("not marked a duplicate: %+v", p)
		}
	}
	want := []ClientWrapper{
		{Module: "web/api.ts", Function: "fetchData", URL: WrapperArgument{Argument: 0}, Method: WrapperMethod{Argument: &WrapperArgument{Argument: 1, Property: "method"}, Default: "GET"}, Line: 4 + len(invalid)},
		{Module: "web/api.ts", Function: "request", URL: WrapperArgument{Argument: 0, Property: "url"}, Method: WrapperMethod{Fixed: "unknown"}, Line: 5 + len(invalid)},
	}
	if !reflect.DeepEqual(c.Clients.Wrappers, want) {
		t.Errorf("wrappers %+v, want %+v", c.Clients.Wrappers, want)
	}
}

// TestWrappersIndexInput checks the clients.wrappers index input (ADR
// 0097): recorded only when a declaration is valid, line-free and
// order-free, a record without it reads as no declaration, and adding,
// changing or removing one is a changed key.
func TestWrappersIndexInput(t *testing.T) {
	none := []byte("version: 1\n")
	one := []byte("version: 1\nclients:\n  wrappers:\n    - {module: a.ts, function: f, url: 0, method: GET}\n")
	moved := []byte("version: 1\n# a comment\nclients:\n  wrappers:\n\n    - {module: a.ts, function: f, url: 0, method: GET}\n")
	other := []byte("version: 1\nclients:\n  wrappers:\n    - {module: a.ts, function: f, url: 0, method: POST}\n")
	invalidOnly := []byte("version: 1\nclients:\n  wrappers:\n    - {module: a.ts}\n")
	inputs := func(data []byte) IndexInputs {
		in, err := IndexInputsOf(data)
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	base := inputs(none)
	if _, ok := base.values[WrappersInputKey]; ok {
		t.Fatal("recorded without a declaration")
	}
	if inputs(invalidOnly).Hash() != base.Hash() {
		t.Error("an ignored entry changed the inputs")
	}
	if inputs(moved).Hash() != inputs(one).Hash() {
		t.Error("a comment or a blank line changed the inputs")
	}
	for _, tc := range []struct {
		name   string
		before []byte
		after  []byte
		state  string
	}{
		{"none", none, none, IndexSettingsUnchanged},
		{"same", one, moved, IndexSettingsUnchanged},
		{"added", none, one, IndexSettingsChanged},
		{"removed", one, none, IndexSettingsChanged},
		{"changed", one, other, IndexSettingsChanged},
	} {
		got := CompareIndexInputs(inputs(tc.before).Record(), inputs(tc.after))
		if got.State != tc.state {
			t.Errorf("%s: state %s (%+v), want %s", tc.name, got.State, got, tc.state)
		}
		if tc.state == IndexSettingsChanged && !reflect.DeepEqual(got.ChangedKeys, []string{WrappersInputKey}) {
			t.Errorf("%s: changed keys %v", tc.name, got.ChangedKeys)
		}
		if WrappersChanged(tc.before, tc.after) != (tc.state == IndexSettingsChanged) {
			t.Errorf("%s: WrappersChanged disagrees", tc.name)
		}
	}
}

// TestClientWrapperForms: the forms of ADR 0136 load, and the writer writes
// each back as it was read.
func TestClientWrapperForms(t *testing.T) {
	for _, want := range []ClientWrapper{
		{Module: "a.ts", Function: "default", URL: WrapperArgument{Argument: 0, Property: "path"}, Method: WrapperMethod{Fixed: "GET"}, Prefix: "/api/v1"},
		{Module: "a.tsx", Function: "Field", URL: WrapperArgument{Attribute: "apiPath"}, Method: WrapperMethod{Argument: &WrapperArgument{Attribute: "verb"}, Default: "POST"}, Prefix: "/api"},
		{Module: "a.ts", Function: "f", URL: WrapperArgument{Argument: 1}, Method: WrapperMethod{Argument: &WrapperArgument{Argument: 0, Property: "method"}, Default: "GET"}},
	} {
		text, err := SetClientWrapper([]byte("version: 1\n"), want)
		if err != nil {
			t.Fatal(err)
		}
		c, err := Parse(File, text)
		if err != nil || len(c.Clients.Wrappers) != 1 || len(c.Clients.WrapperProblems) != 0 {
			t.Fatalf("%v %+v\n%s", err, c.Clients, text)
		}
		got := c.Clients.Wrappers[0]
		got.Line = 0
		if !reflect.DeepEqual(got, want) {
			t.Errorf("read %+v, want %+v\n%s", got, want, text)
		}
	}
}
