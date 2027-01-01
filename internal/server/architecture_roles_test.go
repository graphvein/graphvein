package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

// The repositories of the role rows (ADR 0156). They are written here and not
// under testdata/fixtures, because manifests of apps and Compose files there
// would become components of this repository's own index. Every component is
// named after the row it is for.

const roleExpress = "const express = require('express');\nconst app = express();\napp.get('/%s', (req, res) => res.send('ok'));\nmodule.exports = app;\n"

func express(route string) string { return strings.Replace(roleExpress, "%s", route, 1) }

// rolesRepository holds one component per role row.
var rolesRepository = map[string]string{
	// CR-T5: the top folder of a workspace.
	"package.json":        `{"name":"roles","private":true,"scripts":{"start":"pnpm --filter page dev"},"devDependencies":{"knip":"1"}}`,
	"pnpm-workspace.yaml": "packages: ['**']\n",
	"release.js":          "console.log('release');\n",
	// CR-U1.
	"unread/package.json": `{"name":`, "unread/a.js": "export const a = 1;\n",
	// CR-T1 to CR-T4.
	"checks/package.json": `{"name":"checks"}`, "checks/a.test.js": "test('a', () => {});\n",
	"examples/shop/package.json": `{"name":"shop-example","scripts":{"dev":"next dev"},"dependencies":{"next":"15","react-dom":"19"}}`, "examples/shop/a.js": "export const a = 1;\n",
	"tools/release/package.json": `{"name":"release-tool","bin":{"release":"r.js"}}`, "tools/release/r.js": "console.log(1);\n",
	"packages/eslint-config/package.json": `{"name":"@x/eslint-config","main":"i.js"}`, "packages/eslint-config/i.js": "module.exports = {};\n",
	// CR-A1, with the page beside its Tauri program.
	"desk/package.json": `{"name":"desk","main":"m.js","scripts":{"start":"API_TOKEN=abc123def456 electron ."},"devDependencies":{"electron":"37"}}`, "desk/m.js": "console.log(1);\n",
	"tauri/Cargo.toml": "[package]\nname = \"tauri-core\"\nversion = \"0.1.0\"\n", "tauri/tauri.conf.json": "{}", "tauri/src/main.rs": "fn main() {}\n",
	// CR-A6: an app that handles Electron messages, without a start.
	"messages/package.json": `{"name":"messages","private":true,"main":"m.js","devDependencies":{"electron":"45"}}`, "messages/m.js": "const { ipcMain } = require(\"electron\");\nipcMain.handle(\"save\", () => 1);\n",
	// CR-A2 and CR-N1.
	"phone/package.json": `{"name":"phone","scripts":{"start":"expo start"},"dependencies":{"expo":"54","react-native":"0.82"}}`, "phone/App.js": "export default 1;\n",
	"phone/modules/camera/package.json": `{"name":"camera","main":"i.js"}`, "phone/modules/camera/i.js": "export const a = 1;\n",
	// A library whose scripts only start its example is no app.
	"packages/native-view/package.json": `{"name":"native-view","main":"i.js","scripts":{"android":"yarn example android"},"peerDependencies":{"react-native":"*"}}`, "packages/native-view/i.js": "export const a = 1;\n",
	// CR-A3, CR-A4, CR-A5.
	"site/package.json": `{"name":"site","scripts":{"dev":"astro dev"},"dependencies":{"astro":"6"}}`, "site/a.js": "export const a = 1;\n",
	"page/package.json": `{"name":"page","scripts":{"dev":"next dev"},"dependencies":{"next":"15","react-dom":"19","ui-kit":"workspace:*"}}`, "page/a.js": "export const a = 1;\n",
	"single/package.json": `{"name":"single","dependencies":{"react-dom":"19"}}`, "single/index.html": "<div id=root></div>", "single/a.js": "export const a = 1;\n",
	// A component library with a page to try it out is a package.
	"packages/ui-kit/package.json": `{"name":"ui-kit","main":"i.js","scripts":{"dev":"vite"},"dependencies":{"react-dom":"19"}}`, "packages/ui-kit/index.html": "<div></div>", "packages/ui-kit/i.js": "export const a = 1;\n",
	// CR-W1 (both forms), CR-I1.
	"edge/package.json": `{"name":"edge"}`, "edge/wrangler.toml": "name = \"edge\"\nmain = \"w.js\"\n", "edge/w.js": "export default {};\n",
	"cloud/package.json": `{"name":"cloud","scripts":{"deploy":"alchemy deploy"},"devDependencies":{"@cloudflare/workers-types":"4"}}`, "cloud/w.js": "export default {};\n",
	"keys/package.json": `{"name":"keys","scripts":{"deploy":"alchemy deploy --stage prod"}}`, "keys/alchemy.run.js": "export default {};\n",
	// CR-W2.
	"worker/package.json": `{"name":"worker","scripts":{"start":"node w.js"},"dependencies":{"bullmq":"5"}}`, "worker/w.js": "console.log(1);\n",
	// CR-P1: routes in a library; CR-S1: the same routes in a program.
	"packages/health/package.json": `{"name":"health","main":"i.js","dependencies":{"express":"5"}}`, "packages/health/i.js": express("health"),
	"api/package.json": `{"name":"api","scripts":{"start":"node s.js"},"dependencies":{"express":"5"}}`, "api/s.js": express("orders"),
	// CL-2: a package that calls the server itself.
	"packages/client/package.json": `{"name":"client","main":"i.js"}`, "packages/client/i.js": "export const orders = () => fetch('/orders');\n",
	// CR-S2 by a library that answers requests and that nothing reads.
	"fiber/go.mod": "module example.org/fiber\n\nrequire github.com/gofiber/fiber/v2 v2.52.5\n", "fiber/main.go": "package main\n\nimport \"github.com/gofiber/fiber/v2\"\n\nfunc main() { fiber.New().Get(\"/x\", nil) }\n",
	// CR-P2 by a stored link alone; CR-S4: an Angular command without a page is
	// no web app.
	"shapes/package.json": `{"name":"shapes"}`, "shapes/s.js": "export function area() { return 1; }\n",
	"drawing/package.json": `{"name":"drawing","main":"d.js"}`, "drawing/d.js": "import { area } from '../shapes/s';\nexport function draw() { return area(); }\n",
	"ngspace/package.json": `{"name":"ngspace","scripts":{"start":"ng serve"},"dependencies":{"@angular/core":"21"},"devDependencies":{"@angular/cli":"21"}}`, "ngspace/a.js": "export const a = 1;\n",
	// CR-P2: a library that shows itself in a page for those who work on it.
	"packages/form/package.json": `{"name":"form","version":"7.1.0","exports":"./i.js","scripts":{"dev":"vite"},"devDependencies":{"react-dom":"19"}}`, "packages/form/index.html": "<div></div>", "packages/form/i.js": "export const a = 1;\n",
	// CR-T6: a module that only pins tools.
	"pins/go.mod": "module example.org/pins\n", "pins/readme.md": "# Pins\n",
	// CR-C1.
	"cli/go.mod": "module example.org/cli\n", "cli/main.go": "package main\n\nfunc main() {}\n",
	// CR-P2: by its manifest, and by its folder.
	"text/go.mod": "module example.org/text\n", "text/t.go": "package text\n",
	"packages/icons/package.json": `{"name":"icons"}`, "packages/icons/i.js": "export const a = 1;\n",
	// CR-UD: a manifest that says nothing.
	"attic/package.json": `{"name":"attic"}`, "attic/a.js": "fetch('/attic');\n",
}

// rolesContainers are the rows read from containers: a Compose file builds
// folders that hold no manifest.
var rolesContainers = map[string]string{
	// CR-S2, CR-S3, CR-W3, CR-S4, CR-D1 and CR-D2: from containers.
	"listen/Dockerfile": "FROM python:3.14\nEXPOSE 8080\n", "listen/a.py": "a = 1\n",
	"pages/Dockerfile": "FROM php:8.4-apache\n", "pages/a.php": "<?php\n",
	"dispatch/Dockerfile": "FROM golang:1.27\n", "dispatch/a.sh": "true\n",
	"nightly/Dockerfile": "FROM golang:1.27\n", "nightly/a.sh": "true\n",
	"store/Dockerfile": "FROM postgres:18\n", "store/init.sql": "select 1;\n",
	"compose.yaml": `services:
  listen: {build: ./listen, depends_on: [store, redis]}
  pages: {build: ./pages, depends_on: [store]}
  dispatch: {build: ./dispatch, depends_on: [rabbitmq]}
  nightly: {build: ./nightly, depends_on: [listen]}
  store: {build: ./store}
  redis: {image: "redis:8"}
  rabbitmq: {image: "rabbitmq:4-management"}
  proxy: {image: "traefik:v3"}
  mail: {image: "axllent/mailpit"}
`,
	"listen/compose.yaml": "services:\n  redis: {image: \"redis:7\"}\n",
}

// rolesInfra is CR-I2: a repository that only starts images.
var rolesInfra = map[string]string{
	"compose.yaml": "services:\n  db: {image: \"postgres:18\"}\n  redis: {image: redis}\n  queue: {image: \"rabbitmq:4\"}\n",
	"start.sh":     "docker compose up\n",
}

// rolesFolders is CL-F: one program whose folders call each other, one of
// them split because most calls run through it.
var rolesFolders = map[string]string{
	"go.mod":                  "module example.org/one\n",
	"main.go":                 "package main\n\nimport \"example.org/one/routers/web\"\n\nfunc main() { web.Serve() }\n",
	"routers/web/web.go":      "package web\n\nimport (\n\t\"example.org/one/routers/api\"\n\t\"example.org/one/services/orders\"\n)\n\nfunc Serve() { orders.Load(); orders.Save(); api.Serve() }\n",
	"routers/api/api.go":      "package api\n\nimport \"example.org/one/services/orders\"\n\nfunc Serve() { orders.Load() }\n",
	"services/orders/o.go":    "package orders\n\nimport (\n\t\"example.org/one/models\"\n\t\"example.org/one/services/mail\"\n)\n\nfunc Load() { models.Get() }\nfunc Save() { mail.Send() }\n",
	"services/mail/m.go":      "package mail\n\nfunc Send() {}\n",
	"models/m.go":             "package models\n\nfunc Get() {}\n",
	"tests/t.go":              "package tests\n\nfunc T() {}\n",
	"docs/readme.md":          "# One\n",
	"models/m_test.go":        "package models\n\nimport \"testing\"\n\nfunc TestGet(t *testing.T) { Get() }\n",
	"services/orders/doc.txt": "orders\n",
}

func writeRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeRoleFiles(t, root, files)
	return root
}

func writeRoleFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// rolesOnly keeps what this golden is about: roles, layers, services,
// declared dependencies, folders and the joins of a project.
func rolesOnly(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatal(err)
	}
	components := func(list any) []any {
		var out []any
		for _, c := range list.([]any) {
			m := c.(map[string]any)
			keep := map[string]any{}
			for _, k := range []string{"id", "repository", "name", "role", "layer", "start", "gateway", "functions", "subfolders", "between"} {
				if x, ok := m[k]; ok {
					keep[k] = x
				}
			}
			out = append(out, keep)
		}
		return out
	}
	links := func(list any) []any {
		out := []any{}
		for _, l := range list.([]any) {
			m := l.(map[string]any)
			keep := map[string]any{}
			for _, k := range []string{"id", "row", "count", "back_count", "weakest", "assumptions", "repository"} {
				if x, ok := m[k]; ok {
					keep[k] = x
				}
			}
			out = append(out, keep)
		}
		return out
	}
	out := map[string]any{"components": components(v["components"]), "services": v["services"], "declared": v["declared"], "links": links(v["links"]), "not_proven": v["not_proven"]}
	if f, ok := v["folders"].(map[string]any); ok {
		out["folders"] = map[string]any{"component": f["component"], "components": components(f["components"]), "links": links(f["links"])}
	}
	for _, k := range []string{"repositories", "prefix", "project_name"} {
		if x, ok := v[k]; ok {
			out[k] = x
		}
	}
	if list, ok := out["repositories"].([]any); ok {
		for _, r := range list {
			delete(r.(map[string]any), "index")
		}
	}
	return out
}

// rolesProject are three repositories of one project: a web app, a server
// and the repository that starts their database; the fourth has no checkout.
var rolesProject = map[string]string{
	"graphvein-project.yaml": "version: 1\nname: shop\nmembers:\n  - repository: shop-web\n    path: web\n    consumes:\n      - repository: shop-api\n  - repository: shop-api\n    path: api\n  - repository: shop-kit\n    path: kit\n  - repository: shop-infra\n    path: infra\n  - repository: shop-old\n",
	"web/package.json":       `{"name":"web","scripts":{"dev":"next dev"},"dependencies":{"next":"15","@shop/kit":"1"}}`,
	"web/a.ts":               "import { b } from '@shop/kit';\nexport function load() {\n  return fetch(`${import.meta.env.VITE_API}/t0156/orders`);\n}\nb();\n",
	"api/package.json":       `{"name":"api","scripts":{"start":"node s.js"},"dependencies":{"express":"5"}}`,
	"api/s.js":               "const express = require('express');\nconst app = express();\napp.get('/t0156/orders', (req, res) => res.send('ok'));\napp.listen(3000);\n",
	"api/Dockerfile":         "FROM node:26\nEXPOSE 3000\n",
	"api/compose.yaml":       "services:\n  api: {build: ., depends_on: [db, redis, storage]}\n",
	"api/compose.own.yaml":   "services:\n  redis: {image: redis}\n",
	"kit/package.json":       `{"name":"@shop/kit","main":"i.js"}`,
	"kit/i.js":               "export const b = () => 1;\n",
	"infra/compose.yaml":     "services:\n  db: {image: \"postgres:18\"}\n  redis: {image: redis}\n",
}

func rolesBodies(t *testing.T, tags map[string]bool, check bool) map[string]map[string]any {
	var mu sync.Mutex
	bodies := map[string]map[string]any{}
	archTag = func(row string) {
		mu.Lock()
		tags[row] = true
		mu.Unlock()
	}
	t.Cleanup(func() { archTag = nil })
	backends(t, func(t *testing.T, w, s store.Store) {
		got := map[string]any{}
		for _, c := range []struct {
			name  string
			files map[string]string
		}{{"roles", rolesRepository}, {"roles-containers", rolesContainers}, {"roles-infra", rolesInfra}, {"roles-folders", rolesFolders}} {
			root := writeRepository(t, c.files)
			indexRepository(t, root, w, c.name)
			opt := testOptions(root, s)
			opt.Repository = c.name
			rec := get(t, opt, http.MethodGet, "/api/v0/architecture", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", c.name, rec.Code, rec.Body.String())
			}
			got[c.name] = rolesOnly(t, rec.Body.Bytes())
			if c.name == "roles-folders" {
				// A folder opens as a component does.
				rec := get(t, opt, http.MethodGet, "/api/v0/architecture/component?id="+url.QueryEscape("routers/web"), nil)
				if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "routers/web/web.go") {
					t.Errorf("folder answer: %d %s", rec.Code, rec.Body.String())
				}
			}
		}
		root := writeRepository(t, rolesProject)
		project, err := config.LoadProject(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range []string{"web", "api", "kit", "infra"} {
			indexRepository(t, filepath.Join(root, m), w, "shop-"+m)
		}
		if _, _, err := projectlink.Run(t.Context(), w, project, projectlink.ManifestHash(project)); err != nil {
			t.Fatal(err)
		}
		rec := get(t, projectOptions(project, s), http.MethodGet, projectArchitecturePath, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("project: status %d %s", rec.Code, rec.Body.String())
		}
		got["project"] = rolesOnly(t, rec.Body.Bytes())
		if check {
			golden.Check(t, filepath.Join("testdata", "architecture-roles.golden.json"), got)
		}
		mu.Lock()
		bodies[filepath.Base(t.Name())] = got
		mu.Unlock()
	})
	return bodies
}

// TestArchitectureRoles checks the roles, layers, declared dependencies,
// folders and the whole project (ADR 0156) on both backends.
func TestArchitectureRoles(t *testing.T) {
	bodies := rolesBodies(t, map[string]bool{}, true)
	if bodies["sqlite"] != nil && bodies["postgres"] != nil && !reflect.DeepEqual(bodies["sqlite"], bodies["postgres"]) {
		t.Error("SQLite and Postgres bodies differ")
	}
	for name, b := range bodies {
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "abc123def456") {
			t.Errorf("%s: a value a start script sets is in the answer", name)
		}
	}
}

// TestRoleContract keeps the rows CR, CL and PW of the contract and the code
// in the same order, and the fixtures reach every one.
func TestRoleContract(t *testing.T) {
	if got := contractSection(t, "Claim contract: roles"); !reflect.DeepEqual(got, rowIDs(roleRows)) {
		t.Errorf("contract rows %v\ncode rows %v", got, rowIDs(roleRows))
	}
	data, err := os.ReadFile("../../docs/contract/claims/architecture-graph.md")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(data), "| Role | A fact only when |\n|---|---|\n")
	list, _, _ = strings.Cut(list, "\n\n")
	var proofs []string
	for _, p := range roleProofs {
		proofs = append(proofs, "| "+roleLabels[p.role]+" | "+p.text+" |")
	}
	if got := strings.Split(list, "\n"); !reflect.DeepEqual(got, proofs) {
		t.Errorf("proofs of the contract %q\nof the code %q", got, proofs)
	}
	if got := contractSection(t, "Claim contract: layers"); !reflect.DeepEqual(got, rowIDs(layerRows)) {
		t.Errorf("contract rows %v\ncode rows %v", got, rowIDs(layerRows))
	}
	if got := contractSection(t, "Claim contract: a whole project"); !reflect.DeepEqual(got, rowIDs(projectWholeRows)) {
		t.Errorf("contract rows %v\ncode rows %v", got, rowIDs(projectWholeRows))
	}
	tags := map[string]bool{}
	rolesBodies(t, tags, false)
	olderRoles(t, func(*testing.T, map[string]string) {})
	archBodies(t, tags, false)
	checkReached(t, roleRows, tags)
	checkReached(t, layerRows, tags)
	checkReached(t, projectWholeRows, tags)
	for _, r := range roleLabels {
		if r == "" {
			t.Error("a role without a word")
		}
	}
}
