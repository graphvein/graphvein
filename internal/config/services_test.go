package config

import (
	"strings"
	"testing"
)

// TestServiceFolders reads services.folders strictly and checks its
// writers.
func TestServiceFolders(t *testing.T) {
	parse := func(body string) (Config, error) { return Parse("graphvein.yaml", []byte("version: 1\n"+body)) }
	c, err := parse("services:\n  folders:\n    - {folder: legacy, service: billing}\n    - {folder: ., service: \"compose:app\"}\n    - {folder: a/b, service: \"kubernetes:prod/api\"}\n")
	if err != nil || len(c.ServiceFolders) != 3 || c.ServiceFolders[0].Line != 4 || c.ServiceFolders[1].Name() != "app" || c.ServiceFolders[2].Name() != "api" {
		t.Fatalf("%v %+v", err, c.ServiceFolders)
	}
	for body, msg := range map[string]string{
		"services: []\n":                                                               "services must be a mapping",
		"services: {names: []}\n":                                                      "unknown services key names",
		"services: {folders: {}}\n":                                                    "must be a list",
		"services: {folders: [{folder: a}]}":                                           "missing service",
		"services: {folders: [{folder: a, service: b, note: c}]}":                      "unknown services.folders key note",
		"services: {folders: [{folder: a, service: b}, {folder: a, service: c}]}":      "declares a again",
		"services: {folders: [{folder: a/, service: b}]}":                              "must be a folder inside the repository",
		"services: {folders: [{folder: \"a:b\", service: b}]}":                         "must be a folder inside the repository",
		"services: {folders: [{folder: ../a, service: b}]}":                            "must be a folder inside the repository",
		"services: {folders: [{folder: /a, service: b}]}":                              "must be a folder inside the repository",
		"services: {folders: [{folder: a, service: b c}]}":                             "may contain only letters",
		"services: {folders: [{folder: a, service: \"x:b\"}]}":                         "must be a name",
		"services: {folders: [{folder: a, service: \"member:b\"}]}":                    "must be a name",
		"services: {folders: [{folder: a, service: \"compose:a:b\"}]}":                 "must be a name",
		"services: {folders: [{folder: a, service: \"kubernetes:a:b/c\"}]}":            "must be a name",
		"services: {folders: [{folder: a, service: \"compose:\"}]}":                    "1 to 63",
		"services: {folders: [{folder: a, service: \"kubernetes:b\"}]}":                "must be a name",
		"services: {folders: [{folder: a, service: " + strings.Repeat("a", 64) + "}]}": "1 to 63",
	} {
		if _, err := parse(body); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: %v, want %q", body, err, msg)
		}
	}
	next, err := SetServiceFolder(nil, ServiceFolder{Folder: "a", Service: "x"})
	if err == nil {
		next, err = SetServiceFolder(next, ServiceFolder{Folder: "b", Service: "y"})
	}
	if err == nil {
		next, err = SetServiceFolder(next, ServiceFolder{Folder: "a", Service: "z"})
	}
	if err != nil || string(next) != "version: 1\nservices:\n  folders:\n    - folder: a\n      service: z\n    - folder: b\n      service: y\n" {
		t.Fatalf("%v\n%s", err, next)
	}
	if next, err = RemoveServiceFolder(next, "a"); err != nil {
		t.Fatal(err)
	}
	if next, err = RemoveServiceFolder(next, "b"); err != nil || string(next) != "version: 1\n" {
		t.Errorf("%v\n%s", err, next)
	}
	if _, err := RemoveServiceFolder(next, "b"); err == nil {
		t.Error("removing nothing succeeded")
	}
}

// TestWithoutServicesHash: only the services section may differ (row
// ST-51).
func TestWithoutServicesHash(t *testing.T) {
	same := func(a, b string) bool { return WithoutServicesHash([]byte(a)) == WithoutServicesHash([]byte(b)) }
	const services = "services:\n  folders:\n    - {folder: a, service: b}\n"
	for _, p := range [][2]string{{"", "version: 1\n" + services}, {"version: 1\nide: zed\n", "version: 1\n" + services + "ide: zed\n"}, {"version:  1\r\nide:   zed\r\n", "version: 1\nide: zed\n" + services}} {
		if !same(p[0], p[1]) {
			t.Errorf("%q and %q differ", p[0], p[1])
		}
	}
	for _, p := range [][2]string{{"", "version: 1\nide: zed\n"}, {"version: 1\n# a\nide: zed\n", "version: 1\nide: zed\n"}, {"version: 1\ntests: {include: [a]}\n", "version: 1\n" + services}} {
		if same(p[0], p[1]) {
			t.Errorf("%q and %q are the same", p[0], p[1])
		}
	}
	if WithoutServicesHash([]byte("a: [")) != "" {
		t.Error("a file that does not parse has a hash")
	}
	if RewritesLayout([]byte("version: 1\nide: zed\n")) || !RewritesLayout([]byte("version: 1\r\nide:   zed\r\n")) || RewritesLayout(nil) {
		t.Error("RewritesLayout")
	}
}
