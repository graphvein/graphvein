package index_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/store"
)

// TestBaseClassAddresses checks rows SO-26 and SO-27 of the security overview's
// contract: which addresses a class hands to a base class that sends requests to
// them, and which are only noted. The records and the edges are the golden.
func TestBaseClassAddresses(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/security-outside")); err != nil {
		t.Fatal(err)
	}
	s := baseClassStore(t, root)
	files, err := s.Nodes(t.Context(), "fixture", store.Query{Kind: "file"})
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]any{}
	followed, noted := []string{}, []string{}
	for _, n := range files {
		list, _ := n.Attributes[clients.BaseClassAttribute].([]any)
		if list == nil {
			continue
		}
		records[n.File] = list
		for _, raw := range list {
			m := raw.(map[string]any)
			line := fmt.Sprint(m["class"], " ", m["origin"])
			if m["followed"] == true {
				followed = append(followed, line)
			} else {
				noted = append(noted, line)
			}
		}
	}
	sort.Strings(followed)
	sort.Strings(noted)
	if want := []string{"LibraryAPI https://discover.planted-films.com", "LibraryAPI https://discover.planted-films.com", "LibraryAPI https://library.planted-films.com", "MapsAPI https://maps.planted-tiles.com", "MediaAPI <nil>", "WeatherAPI http://weather.planted-sky.com"}; !reflect.DeepEqual(followed, want) {
		t.Errorf("followed %q", followed)
	}
	if want := []string{"A https://a.planted-refused.com", "B https://b.planted-refused.com", "C https://c.planted-refused.com", "D https://d.planted-refused.com", "E https://e.planted-refused.com"}; !reflect.DeepEqual(noted, want) {
		t.Errorf("noted %q", noted)
	}
	edges, err := s.EdgesOfKind(t.Context(), "fixture", "calls_external")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"records": records, "edges": edges})
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("../../testdata/fixtures", "security-outside.golden.json"), out)
}

func baseClassStore(t *testing.T, root string) store.Store {
	t.Helper()
	s := open(t)
	if _, summary, _ := emit(t, root, s, index.Options{Repository: "fixture"}); summary.Dropped != 0 {
		t.Fatalf("%d files dropped", summary.Dropped)
	}
	return s
}

// TestBaseClassForms checks single forms of base classes: the address counts as
// one that is called only when the client surely gets it.
func TestBaseClassForms(t *testing.T) {
	const send = "  load() { return this.http.get('/x'); }\n"
	base := func(constructor, methods string) string {
		return "import axios, { create } from 'axios';\nexport class Base {\n  http: any;\n" + constructor + methods + "}\n"
	}
	child := "import { Base } from './base';\nexport class Child extends Base {\n  constructor() { super('https://api.planted-form.com'); }\n}\n"
	for name, c := range map[string]struct {
		base, child string
		followed    bool
	}{
		"plain":            {base("  constructor(url: string) { this.http = axios.create({ baseURL: url }); }\n", send), child, true},
		"sent below":       {base("  constructor(url: string) { this.http = axios.create({ baseURL: url }); }\n", ""), "import { Base } from './base';\nexport class Child extends Base {\n  constructor() { super('https://api.planted-form.com'); }\n" + send + "}\n", true},
		"spread":           {base("  constructor(url: string, more: object) { this.http = axios.create({ baseURL: url, ...more }); }\n", send), child, false},
		"in a branch":      {base("  constructor(url: string) { if (url) { this.http = axios.create({ baseURL: url }); } }\n", send), child, false},
		"part of it":       {base("  constructor(url: string) { this.http = axios.create({ baseURL: url + '/v1' }); }\n", send), child, false},
		"other parameter":  {base("  constructor(name: string, url: string) { this.http = axios.create({ baseURL: url }); }\n", send), child, false},
		"written later":    {base("  constructor(url: string) { this.http = axios.create({ baseURL: url }); }\n  move(to: string) { this.http.defaults.baseURL = to; }\n", send), child, false},
		"replaced later":   {base("  constructor(url: string) { this.http = axios.create({ baseURL: url }); }\n  reset() { this.http = axios.create(); }\n", send), child, false},
		"given by a child": {base("  constructor(url: string) { this.http = axios.create({ baseURL: url }); }\n", send), "import { Base } from './base';\nexport class Child extends Base {\n  constructor() { super('https://api.planted-form.com'); this.http = null; }\n}\n", false},
		"no axios":         {"const axios = { create: (o: object): any => o };\nexport class Base {\n  http: any;\n  constructor(url: string) { this.http = axios.create({ baseURL: url }); }\n" + send + "}\n", child, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for file, text := range map[string]string{"package.json": `{"dependencies": {"axios": "1.7.9"}}`, "src/base.ts": c.base, "src/child.ts": c.child} {
				path := filepath.Join(root, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s := baseClassStore(t, root)
			files, err := s.Nodes(t.Context(), "fixture", store.Query{Kind: "file"})
			if err != nil {
				t.Fatal(err)
			}
			var got []any
			for _, n := range files {
				list, _ := n.Attributes[clients.BaseClassAttribute].([]any)
				got = append(got, list...)
			}
			if len(got) != 1 || got[0].(map[string]any)["followed"] != c.followed {
				t.Errorf("records %v, want one with followed %v", got, c.followed)
			}
		})
	}
}
