package config

import (
	"fmt"
	"strings"
	"testing"
)

// TestReadServiceAddress: only the host and the port of a typed address are
// kept (row RS-18); no message repeats a user name or a password.
func TestReadServiceAddress(t *testing.T) {
	for _, tc := range [][3]string{
		{"billing:8080", "billing:8080", ""},
		{" Billing.Internal.:9000 ", "billing.internal:9000", ""},
		{"http://billing", "billing:80", ""},
		{"https://billing/", "billing:443", ""},
		{"grpc://billing:50051", "billing:50051", ""},
		{"[::1]:80", "localhost:80", ""}, {"http://127.0.0.1:3000/", "localhost:3000", ""}, {"0.0.0.0:3000", "localhost:3000", ""}, {"shop.localhost:80", "shop.localhost:80", ""},
		{"[fd00::1]:80", "[fd00::1]:80", ""},
		{"http://shop:s3cr3t@users.internal:8080/api?key=s3cr3t#s3cr3t", "users.internal:8080", "user name,password,path,query,fragment"},
		{"s3cr3t@users:8080", "users:8080", "user name"},
		{"http://a:s3cr3t@b@users:8080", "users:8080", "user name,password"},
	} {
		a := ReadServiceAddress(tc[0])
		if a.Problem != "" || a.Address != tc[1] || strings.Join(a.LeftOut, ",") != tc[2] {
			t.Errorf("%s: %+v", tc[0], a)
		}
		if strings.Contains(fmt.Sprintf("%+v", a), "s3cr3t") {
			t.Errorf("%s: a secret is kept: %+v", tc[0], a)
		}
	}
	for text, want := range map[string]string{
		"billing": "Add the port, for example billing:8080.", "u:s3cr3t@billing": "Add the port, for example billing:8080.",
		"": addressForm, "a b:80": addressForm, "billing:0": addressForm, "billing:99999": addressForm, "billing:http": addressForm, "shop:s3cr3t": addressForm,
		"http://shop:12/s3cr3t@billing:8080": addressForm, "postgres://shop:s3/cr3t@db:5432": addressForm, "http://": addressForm, "-x:80": addressForm,
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789:80": addressForm, "\\\\host:80": addressForm,
	} {
		a := ReadServiceAddress(text)
		if a.Problem != want || a.Address != "" {
			t.Errorf("%q: %+v", text, a)
		}
	}
}

// TestServiceAddressesConfig: the section's `addresses` load, are written
// and are refused without repeating a text that may hold a password.
func TestServiceAddressesConfig(t *testing.T) {
	entry := func(addresses string) string {
		return "version: 1\nservices:\n  folders:\n    - folder: a\n      service: x\n      addresses: " + addresses + "\n    - folder: b\n      service: y\n      addresses: [\"y:1\"]\n"
	}
	c, err := Parse(File, []byte(entry(`["X:80", "x:80", "x:81"]`)))
	if err != nil || strings.Join(c.ServiceFolders[0].Addresses, " ") != "x:80 x:81" {
		t.Fatalf("%+v %v", c.ServiceFolders, err)
	}
	for _, tc := range [][2]string{
		{`["http://u:s3cr3t@h:80"]`, "line 6: an address of services.folders must be host:port"},
		{`["u:s3cr3t@h:80/x"]`, "line 6: an address of services.folders must be host:port"},
		{`["x"]`, "must be host:port"}, {`[80]`, "must be host:port"}, {`[[s3cr3t]]`, "must be host:port"}, {`{s3cr3t: 1}`, "addresses must be a list"}, {`s3cr3t`, "addresses must be a list"},
		{`["y:1"]`, "line 7: y:1 already belongs to x (graphvein.yaml:4)"},
		{"[\"localhost:1\"]\n    - folder: c\n      service: q\n      addresses: [\"host.docker.internal:1\"]", "host.docker.internal:1 already belongs to x (graphvein.yaml:4)"},
	} {
		_, err := Parse(File, []byte(entry(tc[0])))
		if err == nil || !strings.Contains(err.Error(), tc[1]) || strings.Contains(err.Error(), "s3cr3t") {
			t.Errorf("%s: %v", tc[0], err)
		}
	}
	next, err := SetServiceFolder([]byte(entry(`["x:80"]`)), ServiceFolder{Folder: "b", Service: "z", Addresses: []string{"z:2", "z:3"}})
	if err != nil || !strings.Contains(string(next), "    - folder: b\n      service: z\n      addresses: ['z:2', 'z:3']\n") {
		t.Errorf("%v\n%s", err, next)
	}
	if next, err = SetServiceFolder(next, ServiceFolder{Folder: "b", Service: "z"}); err != nil || strings.Contains(string(next), "z:2") {
		t.Errorf("%v\n%s", err, next)
	}
}

// TestSetServiceFolderKeeps: an edit changes the service and the addresses
// only; every comment and the line of an address that stays are kept, and an
// entry that says the same is no edit.
func TestSetServiceFolderKeeps(t *testing.T) {
	file := "version: 1\nservices:\n  folders:\n    # the shop's users\n    - folder: b # as built\n      # chosen by hand\n      service: z\n      addresses:\n        # from compose\n        - z:2 # public\n        - 127.0.0.1:3 # local\n"
	same, err := SetServiceFolder([]byte(file), ServiceFolder{Folder: "b", Service: "z", Addresses: []string{"z:2", "localhost:3"}})
	if err != nil || string(same) != file {
		t.Errorf("the same entry: %v\n%s", err, same)
	}
	next, err := SetServiceFolder([]byte(file), ServiceFolder{Folder: "b", Service: "y", Addresses: []string{"localhost:3", "z:2", "y:1"}})
	want := "version: 1\nservices:\n  folders:\n    # the shop's users\n    - folder: b # as built\n      # chosen by hand\n      service: y\n      addresses:\n        - 127.0.0.1:3 # local\n        # from compose\n        - z:2 # public\n        - y:1\n"
	if err != nil || string(next) != want {
		t.Errorf("%v\n%s", err, next)
	}
	if lost := LostComments([]byte(file), next); len(lost) != 0 {
		t.Errorf("%+v", lost)
	}
}

// TestServiceAddressesInput: row ST-52, services.folders is an index input
// through what links by it and in no other way.
func TestServiceAddressesInput(t *testing.T) {
	head := "version: 1\nservices:\n  folders:\n"
	plain := head + "    - {folder: a, service: x}\n    - {folder: a/sub, service: s}\n    - {folder: b, service: y}\n"
	listed := head + "    - {folder: b, service: y}\n    - {folder: a/sub, service: s}\n    - {folder: a, service: x, addresses: [\"x:2\", \"x:1\"]}\n"
	changed := func(a, b string) string { return strings.Join(DeclarationsChanged([]byte(a), []byte(b)), " ") }
	for _, tc := range []struct{ name, a, b, want string }{
		{"names only", "version: 1\n", plain, ""},
		{"an address added", plain, listed, ServiceFoldersKey},
		{"order and lines", listed, head + "    # x\n    - {folder: a, service: x, addresses: [\"x:1\", \"x:2\"]}\n    - {folder: a/sub, service: s}\n    - {folder: b, service: y}\n", ""},
		{"an address changed", listed, strings.Replace(listed, "x:2", "x:3", 1), ServiceFoldersKey},
		{"a folder inside renamed", listed, strings.Replace(listed, "service: s", "service: t", 1), ServiceFoldersKey},
		{"another folder renamed", listed, strings.Replace(listed, "service: y", "service: z", 1), ""},
		{"the service an address names", listed, strings.Replace(listed, "service: y", "service: \"compose:x\"", 1), ServiceFoldersKey},
	} {
		if got := changed(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// An address on localhost needs to know which folders run as a service
	// of a container.
	local := head + "    - {folder: a, service: x, addresses: [\"localhost:1\"]}\n    - {folder: b, service: y}\n"
	if got := changed(local, strings.Replace(local, "service: y", "service: \"compose:y\"", 1)); got != ServiceFoldersKey {
		t.Errorf("a container's folder beside localhost: %q", got)
	}
	answer := "clients:\n  service_bases:\n    - {base: K, service: \"named:y\"}\n"
	if got := changed(plain+answer, strings.Replace(plain, "folder: b", "folder: c", 1)+answer); got != ServiceFoldersKey {
		t.Errorf("a folder an answer needs: %q", got)
	}
}
