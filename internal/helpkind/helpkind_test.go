package helpkind

import (
	"reflect"
	"strings"
	"testing"
)

func TestEnvironmentOf(t *testing.T) {
	cases := []struct {
		path, name, label string
		example           bool
	}{
		{".env", "default", "default", false},
		{"web/.env.production", "production", "production (web)", false},
		{".env.example", "example", "example", true},
		{"api/.env.local.sample", "local.sample", "local.sample (api)", true},
	}
	for _, c := range cases {
		n, l, e := EnvironmentOf(c.path)
		if n != c.name || l != c.label || e != c.example || !EnvFile(c.path) {
			t.Errorf("%s: %s %s %v", c.path, n, l, e)
		}
	}
	if EnvFile("web/env.ts") || EnvFile(".envrc") {
		t.Error("not environment files")
	}
}

func TestParseEnv(t *testing.T) {
	got := ParseEnv("# c\nA=1\nexport B=\"x y\"\nC=v # note\n\nD='q'\nbad line\r\n")
	want := []EnvEntry{{"A", "1", 2}, {"B", "x y", 3}, {"C", "v", 4}, {"D", "q", 6}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestEnvVariables(t *testing.T) {
	got := EnvVariables(`process.env.API ?? import.meta.env.VITE_X + process.env["Y"] + os.environ.get("Z") + process.env.API`)
	if !reflect.DeepEqual(got, []string{"API", "VITE_X", "Y", "Z"}) {
		t.Errorf("%v", got)
	}
	// Go (os.Getenv, os.LookupEnv) and Rust (env::var, env::var_os, env!).
	got = EnvVariables(`os.Getenv("A") + os.LookupEnv("B") + std::env::var("C") + env::var_os("D") + env!("E")`)
	if !reflect.DeepEqual(got, []string{"A", "B", "C", "D", "E"}) {
		t.Errorf("%v", got)
	}
}

func TestBuildRowsHidesSecrets(t *testing.T) {
	files := map[string][]EnvEntry{".env": {{"API_URL", "https://u:planted@h.example.com", 1}, {"PORT", "8080", 2}, {"OTHER", "x", 3}, {"BASE", "/api", 4},
		{"DB_URL", "postgres://app:planted@db/app", 5}, {"HOOK_URL", "https://hooks.chat-relay.net/services/T0/B0/q8Zr4LmT2vXw9KpN3sYc7HdEplanted", 6},
		{"AUTH_SERVICE_URL", "http://auth:8080", 7}, {"GITHUB_TOKEN_URL", "https://x.example.org/planted", 8}}}
	rows, notListed := BuildRows(files, map[string]int{"BASE": 2})
	if len(rows) != 7 || notListed[".env"] != 1 || rows[0].Key != "BASE" {
		t.Fatalf("%+v %v", rows, notListed)
	}
	// The shared classifier (secretclass.Redact): a URL value is shown
	// masked, a value it withholds is hidden, a service address is kept.
	want := map[string]string{"API_URL": "https://{redacted}@h.example.com", "HOOK_URL": "https://hooks.chat-relay.net/services/T0/B0/{redacted}",
		"AUTH_SERVICE_URL": "http://auth:8080", "DB_URL": "", "GITHUB_TOKEN_URL": ""}
	for _, r := range rows {
		w, ok := want[r.Key]
		if !ok {
			continue
		}
		v := r.Values[0]
		switch {
		case w == "" && (v.Value != nil || v.Hidden == nil):
			t.Errorf("%s not hidden: %+v", r.Key, v)
		case w != "" && (v.Value == nil || *v.Value != w):
			t.Errorf("%s shown as %+v, want %q", r.Key, v, w)
		}
		if v.Value != nil && strings.Contains(*v.Value, "planted") {
			t.Errorf("%s shows a planted secret: %q", r.Key, *v.Value)
		}
	}
}
