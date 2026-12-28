package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// securityOf indexes files and answers a query of the overview.
func securityOf(t *testing.T, files map[string]string) func(query string) (int, string) {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read, write := sqliteStores(t)
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	return func(query string) (int, string) {
		rec := get(t, opt, http.MethodGet, securityPath+query, nil)
		return rec.Code, rec.Body.String()
	}
}

// sqliteStores is a store to read and one to write, on one file.
func sqliteStores(t *testing.T) (read, write store.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index.db")
	write, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { write.Close() })
	if read, err = sqlite.OpenRead(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { read.Close() })
	return read, write
}

// overviewOf is the answer without a query.
func overviewOf(t *testing.T, files map[string]string) map[string]any {
	t.Helper()
	code, text := securityOf(t, files)("")
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); code != http.StatusOK || err != nil {
		t.Fatalf("%d %v %s", code, err, text)
	}
	return out
}

func kindRows(t *testing.T, body map[string]any, name string) map[string]any {
	t.Helper()
	for _, k := range objects(body["kinds"]) {
		if k["kind"] == name {
			return k
		}
	}
	t.Fatalf("no kind %s", name)
	return nil
}

// portsText is a line per listed port: service, published port, where it is
// opened, and the notes.
func portsText(k map[string]any) string {
	var out []string
	for _, r := range objects(k["rows"]) {
		text := fmt.Sprintf("%v %v %v", r["service"], r["published"], r["opened"])
		if d, ok := r["database"]; ok {
			text += fmt.Sprintf(" %v", d)
		}
		if f, ok := r["image_file"]; ok {
			text += fmt.Sprintf(" of %v", f)
		}
		notes, _ := r["notes"].([]any)
		for _, n := range notes {
			text += " " + strings.TrimPrefix(n.(string), "ports.")
		}
		out = append(out, text)
	}
	return strings.Join(out, "\n")
}

// TestSecurityNetworks checks rows SO-19 and SO-22: the network of a service
// decides whether its ports are published, and a network can name the address.
func TestSecurityNetworks(t *testing.T) {
	service := func(name, mode string) string {
		return "  " + name + ":\n    image: postgres:18\n    network_mode: " + mode + "\n    ports: [\"5432:5432\"]\n"
	}
	k := kindRows(t, overviewOf(t, map[string]string{
		"compose.yml": "services:\n" + service("a", "none") + service("b", "${MODE:-host}") + service("c", "${MODE}") + service("d", `"service:a"`) + service("e", `"container:x"`) + service("f", "bridge") + service("g", "host") + service("h", "${MODE:-bridge}"),
	}), "ports")
	if got, want := portsText(k), strings.Join([]string{
		"b  machine_network machine_network default",
		"c 5432 not_known PostgreSQL unset",
		"f 5432 every_address PostgreSQL no_address",
		"g  machine_network machine_network",
		"h 5432 every_address PostgreSQL no_address default",
	}, "\n"); strings.ReplaceAll(got, "machine_network PostgreSQL", "machine_network") != want {
		t.Errorf("ports\n%s\nwant\n%s", got, want)
	}
	if k["count"] != 3.0 || k["not_known"] != 1.0 {
		t.Errorf("count %v, not known %v", k["count"], k["not_known"])
	}
	k = kindRows(t, overviewOf(t, map[string]string{
		"compose.yml": "services:\n  db:\n    image: postgres:18\n    ports: [\"5432:5432\", \"0.0.0.0:5433:5432\"]\nnetworks:\n  default:\n    driver_opts:\n      com.docker.network.bridge.host_binding_ipv4: 127.0.0.1\n",
	}), "ports")
	if got, want := portsText(k), "db 5432 not_known PostgreSQL network_address\ndb 5433 every_address PostgreSQL all_addresses"; got != want {
		t.Errorf("ports\n%s\nwant\n%s", got, want)
	}
}

// TestSecurityIncluded checks row SO-23: a file named by include or extends is
// read as a Compose file, and one that is not in the index is named.
func TestSecurityIncluded(t *testing.T) {
	database := "services:\n  db:\n    image: postgres:18\n    ports: [\"5432:5432\"]\n"
	k := kindRows(t, overviewOf(t, map[string]string{
		"compose.yml":    "include:\n  - infra/db.yml\n  - path: [infra/more.yml, infra/lost.yml]\n  - oci://registry.corp.io/planted\n",
		"infra/db.yml":   database,
		"infra/more.yml": "services:\n  web:\n    extends:\n      file: base.yml\n      service: web\n",
		"infra/base.yml": "services:\n  web:\n    image: nginx\n    ports: [\"80:80\"]\n",
		"other.yml":      database,
	}), "ports")
	if got, want := portsText(k), "web 80 every_address no_address\ndb 5432 every_address PostgreSQL no_address"; got != want {
		t.Errorf("ports\n%s\nwant\n%s", got, want)
	}
	left := objects(k["read"].(map[string]any)["left_out"])
	if len(left) != 1 || left[0]["cause"] != "not_in_index" || left[0]["count"] != 2.0 {
		t.Errorf("left out: %v", left)
	}
	k = kindRows(t, overviewOf(t, map[string]string{"compose.yml": "include: [\"infra/lost.yml\"]\n"}), "ports")
	if want := "none seen outside tests, examples and documentation in 1 Compose file · 1 file named by include or extends was not read"; k["text"] != want {
		t.Errorf("text %q, want %q", k["text"], want)
	}
}

// TestSecurityOverrideImage checks row SO-14 for a file that adds a port to a
// service whose image stands in the folder's base file.
func TestSecurityOverrideImage(t *testing.T) {
	k := kindRows(t, overviewOf(t, map[string]string{
		"compose.yml":          "services:\n  db:\n    image: postgres:18\n  app:\n    image: postgres:18\n",
		"compose.override.yml": "services:\n  db:\n    ports: [\"5432:5432\"]\n  app:\n    build: .\n    ports: [\"80:80\"]\n",
	}), "ports")
	if got, want := portsText(k), "db 5432 every_address PostgreSQL of compose.yml no_address\napp 80 every_address no_address"; got != want {
		t.Errorf("ports\n%s\nwant\n%s", got, want)
	}
	if k["about"] == "" || k["about"] == nil {
		t.Error("the kind does not say that every file is read by itself")
	}
}

// TestSecurityNotRead checks row SV-3: only files read to the end stand in
// "none seen outside tests, examples and documentation in N files", and the others are named by their cause.
func TestSecurityNotRead(t *testing.T) {
	utf16 := "\xff\xfeP\x00A\x00S\x00S\x00W\x00O\x00R\x00D\x00=\x00x\x00\n\x00"
	files := map[string]string{
		"src/a.ts":       "export const a = 1;\n",
		"src/b.ts":       "export const b = 2;\n",
		"src/image.ts":   "export const image = '" + strings.Repeat("a", 6000) + "';\n",
		"src/large.json": "[" + strings.Repeat("1,\n", 800000) + "1]\n",
		"README.md":      "# A\n",
		"yarn.lock":      "x\n",
		".env":           utf16,
		"logo.png":       "\x89PNG\x00\x00",
		"latin.py":       "a = '\xe9'\n",
	}
	k := kindRows(t, overviewOf(t, files), "passwords")
	read := k["read"].(map[string]any)
	var got []string
	for _, l := range objects(read["left_out"]) {
		if l["text"] == "" {
			t.Errorf("%v has no text", l["cause"])
		}
		got = append(got, fmt.Sprintf("%v %v %v", l["cause"], l["count"], l["files"]))
	}
	want := []string{"not_read 2 [.env latin.py]", "too_large 1 [src/large.json]", "long_lines 1 [src/image.ts]", "tokens_only 1 [README.md]", "keys_only 1 [yarn.lock]"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("left out\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if read["files"] != 2.0 {
		t.Errorf("read %v files, want 2", read["files"])
	}
	if want := "none seen outside tests, examples and documentation in 2 files · 2 files could not be read · 4 files were read in part"; k["text"] != want {
		t.Errorf("text %q, want %q", k["text"], want)
	}
	files["src/a.ts"] = "export const password = 'planted-7';\n"
	if k = kindRows(t, overviewOf(t, files), "passwords"); k["text"] != "in 1 file · 2 files could not be read" {
		t.Errorf("text %q", k["text"])
	}
	files["compose.yml"] = "services:\n  a:\n    image: x\n    ports: [\"80:80\"]\n"
	files["compose.x.yml"] = "services: [\n"
	if k = kindRows(t, overviewOf(t, files), "ports"); k["text"] != "in 1 Compose file · 1 Compose file could not be read" {
		t.Errorf("text %q", k["text"])
	}
}

// TestSecurityCountsAreRows: every number of the answer and of the file is that
// of the rows it stands for (row SV-2), also where every text asks to be
// replaced.
func TestSecurityCountsAreRows(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		count float64
		text  string
	}{
		{"one text to replace", map[string]string{".env": "A_PASSWORD=changethis\n"}, 1, "in 1 file · it is a text to replace"},
		{"only texts to replace", map[string]string{".env": "SECRET_KEY=changethis\nA_PASSWORD=changethis\nB_PASSWORD=changethis\n"}, 3, "in 1 file · all 3 are texts to replace"},
		{"both", map[string]string{".env": "A_PASSWORD=changethis\nB_PASSWORD=planted-1x\n", "Dockerfile": "FROM x\nENV C_PASSWORD=planted-2x\n", "examples/.env": "D_PASSWORD=changethis\n", "src/a.test.ts": "login({ password: 'planted-3' });\n"}, 3, "in 2 files · 1 of 3 is a text to replace"},
	} {
		read, write := sqliteStores(t)
		root := t.TempDir()
		writeFiles(t, root, c.files)
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		var body map[string]any
		if err := json.Unmarshal(get(t, opt, http.MethodGet, securityPath+"?tests=true", nil).Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		k := kindRows(t, body, "passwords")
		if k["count"] != c.count || k["text"] != c.text {
			t.Errorf("%s: %v %q, want %v %q", c.name, k["count"], k["text"], c.count, c.text)
		}
		groups, inCount, toReplace, files := map[string]float64{}, 0.0, 0.0, map[string]bool{}
		for _, r := range objects(k["rows"]) {
			groups[r["group"].(string)]++
			if counted(r["group"].(string)) {
				inCount++
				files[r["file"].(string)] = true
				if r["to_replace"] == true {
					toReplace++
				}
			}
		}
		if said, _ := k["to_replace"].(float64); inCount != k["count"] || toReplace != said || float64(len(files)) != k["in_files"] {
			t.Errorf("%s: %v rows, %v to replace, in %d files; said %v, %v, %v", c.name, inCount, toReplace, len(files), k["count"], said, k["in_files"])
		}
		all := 0.0
		for g, n := range k["groups"].(map[string]any) {
			if all += n.(float64); n != groups[g] {
				t.Errorf("%s: %s says %v, %v rows", c.name, g, n, groups[g])
			}
		}
		if rows := exportedBook(t, opt, `{"workbook":"security","format":"json","tests":true}`)["passwords"]; float64(len(rows)) != all {
			t.Errorf("%s: %d rows in the file, %v in the groups", c.name, len(rows), all)
		}
	}
}

// TestSecurityMarks checks that a text to be replaced and a key meant to be
// public are part of the count, named beside it and listed last (row SV-2).
func TestSecurityMarks(t *testing.T) {
	anon := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." + "eyJpc3MiOiJzdXBhYmFzZSIsInJvbGUiOiJhbm9uIn0." + strings.Repeat("Zq7Rk2Vx9Tb4", 4)
	body := overviewOf(t, map[string]string{
		"compose.a.yml": "services:\n  a:\n    environment:\n      A_PASSWORD: replace-me\n      B_PASSWORD: changeme\n",
		"compose.b.yml": "services:\n  a:\n    environment:\n      C_PASSWORD: replace-me\n      D_PASSWORD: planted-1\n",
		"src/a.ts":      "export const anonKey = '" + anon + "';\n",
	})
	k := kindRows(t, body, "passwords")
	if k["count"] != 5.0 || k["to_replace"] != 3.0 || k["public_by_design"] != 1.0 || k["text"] != "in 3 files · 3 of 5 are texts to replace · 1 of 5 is a key that is public by design" {
		t.Errorf("count %v, to replace %v, public %v, text %q", k["count"], k["to_replace"], k["public_by_design"], k["text"])
	}
	var names []string
	for _, r := range objects(k["rows"]) {
		names = append(names, r["name"].(string))
	}
	if got := strings.Join(names, " "); got != "D_PASSWORD A_PASSWORD B_PASSWORD C_PASSWORD anonKey" {
		t.Errorf("rows %s", got)
	}
	var titles []string
	for _, e := range objects(body["first"]) {
		titles = append(titles, e["title"].(string))
	}
	if got := strings.Join(titles, "\n"); got != "compose.b.yml may hold 1 password or token\ncompose.a.yml holds 2 texts to replace" {
		t.Errorf("first\n%s", got)
	}
}

// TestSecurityFirstMore checks that the number of causes left out of the first
// list is said (row SV-5).
func TestSecurityFirstMore(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 5; i++ {
		files[fmt.Sprintf("d%d/compose.yml", i)] = fmt.Sprintf("services:\n  db:\n    image: postgres:18\n    environment:\n      A_PASSWORD: planted-%d\n    ports: [\"543%d:5432\"]\n", i, i)
	}
	body := overviewOf(t, files)
	// Five files with passwords and five databases: two and four are shown.
	if n := len(objects(body["first"])); n != 6 || body["first_more"] != 4.0 {
		t.Errorf("%d entries and %v more, want 6 and 4", n, body["first_more"])
	}
}

// TestSecurityConfigError checks that a graphvein.yaml that does not load
// stops nothing, and that its error quotes nothing of the file.
func TestSecurityConfigError(t *testing.T) {
	body := overviewOf(t, map[string]string{"compose.yml": "services:\n  a:\n    environment:\n      A_PASSWORD: planted-1\n"})
	if _, ok := body["config_error"]; ok {
		t.Error("an error without a file")
	}
	root := t.TempDir()
	for name, text := range map[string]string{"src/a.ts": "export const password = 'planted-1';\n"} {
		if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read, write := sqliteStores(t)
	indexRoot(t, root, write)
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte("version: 1\ntests: *planted\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := get(t, testOptions(root, read), http.MethodGet, securityPath, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if text, _ := body["config_error"].(string); !strings.Contains(text, "graphvein.yaml") || strings.Contains(rec.Body.String(), "planted") {
		t.Errorf("config_error %q", text)
	}
	if kindRows(t, body, "passwords")["count"] != 1.0 {
		t.Error("the passwords are not answered")
	}
}

// TestSecurityExport checks row SV-7: the rows as tables that are read without
// the page.
func TestSecurityExport(t *testing.T) {
	read, write := sqliteStores(t)
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"compose.yml":   "services:\n  \"=db\":\n    image: postgres:18\n    environment:\n      A_PASSWORD: ${A_PASSWORD:-planted-1}\n    ports: [\"5432:5432\"]\n",
		"src/a.test.ts": "login({ password: 'planted-2' });\n",
	})
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	book := exportedBook(t, opt, `{"workbook":"security","format":"json"}`)
	want := map[string]any{"what": "fixed value", "name": "A_PASSWORD", "stands_in": "deployment file", "file": "compose.yml", "line": 5.0, "used_when_not_set": "A_PASSWORD",
		"remarks": "The value is used when the variable is not set.", "confidence": 0.9, "assumptions": "A1"}
	if rows := book["passwords"]; len(rows) != 1 || !reflect.DeepEqual(rows[0], want) {
		t.Errorf("passwords %v", rows)
	}
	if rows := exportedBook(t, opt, `{"workbook":"security","format":"json","tests":true}`)["passwords"]; len(rows) != 2 {
		t.Errorf("with tests: %v", rows)
	}
	if rows := book["ports"]; len(rows) != 1 || rows[0]["service"] != "=db" || rows[0]["opened_on"] != "every address of the machine" {
		t.Errorf("ports %v", rows)
	}
	if text := askExport(t, opt, `{"workbook":"security","format":"csv","sheet":"ports"}`).Body.String(); !strings.Contains(text, "\n'=db,") {
		t.Errorf("a cell can run as a formula: %s", text)
	}
}
