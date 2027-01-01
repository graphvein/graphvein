package server

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

// roleCase is one repository of its own and what one component of it is.
type roleCase struct {
	name     string
	files    map[string]string
	id       string // the component, "." when empty
	role     string
	row      string
	inferred bool
	says     string // part of the evidence
	never    string // text the evidence must not have
}

const (
	loneExpress = "const express = require('express');\nconst app = express();\napp.get('/orders', (req, res) => res.send('ok'));\napp.listen(process.env.PORT);\n"
	goGRPC      = "package main\n\nimport \"google.golang.org/grpc\"\n\nfunc main() {\n\ts := grpc.NewServer()\n\tpb.RegisterAdServer(s, nil)\n}\n"
	goRoutes    = "package web\n\nimport \"net/http\"\n\nfunc Mux() http.Handler {\n\tm := http.NewServeMux()\n\tm.HandleFunc(\"GET /orders\", list)\n\treturn m\n}\n\nfunc list(w http.ResponseWriter, r *http.Request) {}\n"
	goMain      = "package main\n\nfunc main() {}\n"
	springBoot  = "package shop;\n\nimport org.springframework.boot.SpringApplication;\n\n@SpringBootApplication\npublic class App {\n  public static void main(String[] args) { SpringApplication.run(App.class, args); }\n}\n"
)

func pom(name, dependency string) string {
	group, artifact, _ := strings.Cut(dependency, ":")
	return "<project><modelVersion>4.0.0</modelVersion><groupId>shop</groupId><artifactId>" + name + "</artifactId><version>1</version><dependencies><dependency><groupId>" + group + "</groupId><artifactId>" + artifact + "</artifactId></dependency></dependencies></project>"
}

// roleCases are the wrong roles the review of ADR 0156 found, one repository
// each, with the shapes beside them that must not change.
var roleCases = []roleCase{
	{name: "mock-server-of-the-scripts", files: map[string]string{"package.json": `{"name":"a","private":true,"workspaces":["scripts"],"scripts":{"start:mock":"node scripts/mock-update-server.js"}}`, "scripts/package.json": `{"name":"scripts","dependencies":{"express":"5"}}`, "scripts/mock-update-server.js": loneExpress}, id: "scripts", role: roleTooling, row: "CR-T3", inferred: true},
	{name: "server-of-the-scripts", files: map[string]string{"package.json": `{"name":"a","private":true,"workspaces":["scripts"]}`, "scripts/package.json": `{"name":"scripts","dependencies":{"express":"5"}}`, "scripts/update-server.js": loneExpress}, id: "scripts", role: roleServer, row: "CR-S1", inferred: true},
	{name: "mock-server-that-is-the-program", files: map[string]string{"package.json": `{"name":"a","scripts":{"start":"node mock-server.js"},"dependencies":{"express":"5"}}`, "mock-server.js": loneExpress}, role: roleServer, row: "CR-S1"},
	{name: "a1-main-without-start", files: map[string]string{"package.json": `{"name":"a","version":"1.0.0","main":"index.js","dependencies":{"express":"5"}}`, "index.js": loneExpress}, role: roleServer, row: "CR-S1", inferred: true, says: "Creates a server (index.js)"},
	{name: "a1-chain", files: map[string]string{"package.json": `{"name":"a","version":"1.0.0","main":"dist/index.js","scripts":{"start":"npm run build && npm run server","build":"tsc","server":"node dist/index.js"},"dependencies":{"express":"5"}}`, "src/index.ts": loneExpress}, role: roleServer, row: "CR-S1", says: "Starts with npm run build && npm run server"},
	{name: "a1-concurrently", files: map[string]string{"package.json": `{"name":"a","main":"index.js","scripts":{"start":"concurrently \"tsc -w\" \"nodemon index.js\""},"dependencies":{"express":"5"}}`, "index.js": loneExpress}, role: roleServer, row: "CR-S1", says: "Starts with concurrently"},
	{name: "a1-bun", files: map[string]string{"package.json": `{"name":"a","module":"src/index.ts","private":true,"scripts":{"start":"bun src/index.ts"},"dependencies":{"express":"5"}}`, "src/index.ts": loneExpress}, role: roleServer, row: "CR-S1"},
	{name: "a2-docs-beside-server", files: map[string]string{"package.json": `{"name":"a","scripts":{"start":"node server.js","docs":"vitepress dev docs"},"dependencies":{"express":"5"},"devDependencies":{"vitepress":"2"}}`, "server.js": loneExpress}, role: roleServer, row: "CR-S1"},
	{name: "a2-site", files: map[string]string{"package.json": `{"name":"a","private":true,"scripts":{"dev":"vitepress dev docs"},"devDependencies":{"vitepress":"2"}}`, "docs/index.md": "# A\n"}, role: roleWebsite, row: "CR-A3", says: "Starts with vitepress dev docs"},
	{name: "a3-library-with-docs", files: map[string]string{"package.json": `{"name":"a","version":"2.0.0","main":"dist/index.js","scripts":{"build":"tsup","dev":"vitepress dev docs"},"devDependencies":{"vitepress":"2","tsup":"8"}}`, "src/index.ts": "export const a = 1;\n"}, role: rolePackage, row: "CR-P2", inferred: true},
	{name: "a4-database-beside-job", files: map[string]string{"package.json": `{"name":"a","scripts":{"start":"node i.js"}}`, "i.js": "console.log(1);\n", "Dockerfile": "FROM node:26\n", "Dockerfile.db": "FROM postgres:18\n"}, role: roleService, row: "CR-S4", inferred: true, says: "Starts with node i.js"},
	{name: "a5-server-in-mobile-app", files: map[string]string{"mobile/package.json": `{"name":"m","scripts":{"start":"expo start"},"dependencies":{"expo":"54"}}`, "mobile/App.js": "export default 1;\n", "mobile/server/package.json": `{"name":"s","scripts":{"start":"node s.js"},"dependencies":{"express":"5"}}`, "mobile/server/s.js": loneExpress}, id: "mobile/server", role: roleServer, row: "CR-S1"},
	{name: "a6-component-library", files: map[string]string{"package.json": `{"name":"kit","version":"1.2.0","main":"dist/i.js","module":"dist/i.mjs","scripts":{"dev":"vite"},"peerDependencies":{"react-dom":"19"}}`, "index.html": "<div id=root></div>", "src/i.ts": "export const a = 1;\n"}, role: rolePackage, row: "CR-P2", inferred: true},
	{name: "a7-go-library", files: map[string]string{"go.mod": "module example.org/lib\n", "lib.go": "package lib\n", "_examples/basic/main.go": goMain, "examples/hello/main.go": goMain, "internal/gen/main.go": goMain}, role: rolePackage, row: "CR-P2", inferred: true, never: "main.go"},
	{name: "a8-go-routes", files: map[string]string{"go.mod": "module example.org/web\n\ngo 1.27\n", "web.go": goRoutes}, role: rolePackage, row: "CR-P1", inferred: true, says: "Registers 1 route"},
	{name: "a8-python-routes", files: map[string]string{"pyproject.toml": "[project]\nname = \"kit\"\nversion = \"1\"\ndependencies = [\"fastapi\"]\n\n[build-system]\nrequires = [\"hatchling\"]\n", "kit/__init__.py": "", "kit/r.py": "from fastapi import APIRouter\n\nrouter = APIRouter()\n\n\n@router.get(\"/orders\")\ndef orders():\n    return []\n"}, role: rolePackage, row: "CR-P1", inferred: true},
	{name: "a8-python-app", files: map[string]string{"pyproject.toml": "[project]\nname = \"api\"\nversion = \"1\"\ndependencies = [\"fastapi\"]\n\n[build-system]\nrequires = [\"hatchling\"]\n", "api/__init__.py": "", "api/r.py": "from fastapi import FastAPI\n\napp = FastAPI()\n\n\n@app.get(\"/orders\")\ndef orders():\n    return []\n"}, role: roleServer, row: "CR-S1", inferred: true},
	{name: "a9-library-with-dev-server", files: map[string]string{"package.json": `{"name":"a","version":"1.0.0","main":"index.js","scripts":{"start":"node dev-server.js"},"devDependencies":{"express":"5"}}`, "index.js": "module.exports = 1;\n", "dev-server.js": loneExpress}, role: rolePackage, row: "CR-P1", inferred: true},
	{name: "a10-program-at-the-top", files: map[string]string{"package.json": `{"name":"a","private":true,"workspaces":["packages/*"],"scripts":{"start":"node server/index.js"}}`, "server/index.js": "console.log(1);\n", "packages/b/package.json": `{"name":"b"}`, "packages/b/i.js": "export const a = 1;\n"}, role: roleService, row: "CR-S4", inferred: true, says: "Starts with node server/index.js"},
	{name: "a12-container", files: map[string]string{"go.mod": "module example.org/ad\n", "main.go": goMain, "Dockerfile": "FROM golang:1.27\n"}, role: roleService, row: "CR-S4", inferred: true},
	{name: "a12-grpc", files: map[string]string{"go.mod": "module example.org/ad\n\nrequire google.golang.org/grpc v1.80.0\n", "main.go": goGRPC, "Dockerfile": "FROM golang:1.27\n"}, role: roleServer, row: "CR-S1", says: "Answers gRPC calls (main.go)"},
	{name: "a12-spring", files: map[string]string{"pom.xml": pom("orders", "org.springframework.kafka:spring-kafka"), "src/main/java/shop/App.java": springBoot}, role: roleService, row: "CR-S4", inferred: true, says: "Spring Boot"},
	{name: "a12-spring-config", files: map[string]string{"pom.xml": pom("config", "org.springframework.cloud:spring-cloud-config-server"), "src/main/java/shop/App.java": springBoot}, role: roleServer, row: "CR-S2", inferred: true},
	{name: "a13-client-library", files: map[string]string{"Cargo.toml": "[package]\nname = \"tool\"\nversion = \"0.1.0\"\n\n[[bin]]\nname = \"tool\"\npath = \"src/main.rs\"\n\n[dependencies]\ntonic = \"0.14\"\naxum = \"0.8\"\n", "src/main.rs": "fn main() {}\n"}, role: roleCLI, row: "CR-C1", inferred: true, says: "Holds a program (src/main.rs)"},
	{name: "a14-library-at-the-top", files: map[string]string{"package.json": `{"name":"form","version":"7.0.0","main":"dist/index.js","module":"dist/index.mjs","types":"dist/index.d.ts","scripts":{"dev":"rollup -w"}}`, "pnpm-workspace.yaml": "packages: [app]\n", "src/index.ts": "export const a = 1;\n", "app/package.json": `{"name":"app","private":true}`, "app/a.js": "console.log(1);\n"}, role: rolePackage, row: "CR-P2", inferred: true},
	{name: "a15-services-without-manifest", files: map[string]string{"src/cart/Dockerfile": "FROM ruby:4\n", "src/cart/cart.rb": "puts 1\n", "src/mail/Dockerfile": "FROM ruby:4\n", "src/mail/mail.rb": "puts 1\n", "src/web/package.json": `{"name":"web"}`, "src/web/a.js": "console.log(1);\n"}, role: roleNotKnown, row: "CR-UD", says: "Holds code with a Dockerfile of its own in 2 folders: src/cart, src/mail"},
	{name: "a17-types-only", files: map[string]string{"packages/trpc/package.json": `{"name":"trpc","private":true,"main":"index.ts","scripts":{"dev":"tsrs -p tsconfig.json --watch"},"dependencies":{"express":"5"}}`, "packages/trpc/index.ts": express("orders"), "package.json": `{"name":"root","private":true,"workspaces":["packages/*"]}`}, id: "packages/trpc", role: rolePackage, row: "CR-P1", inferred: true, never: "tsrs"},
	{name: "b1-serve", files: map[string]string{"package.json": `{"name":"a","scripts":{"start":"serve public"}}`, "public/index.html": "<p>a</p>"}, role: roleWebApp, row: "CR-A5", inferred: true, says: "Starts with serve public"},
	{name: "b2-expose", files: map[string]string{"compose.yaml": "services:\n  api: {build: ./api, expose: [\"8080\"], depends_on: [q]}\n  q: {image: \"rabbitmq:4\"}\n", "api/a.sh": "true\n", "api/Dockerfile": "FROM alpine\n"}, id: "api", role: roleService, row: "CR-S4", inferred: true},
	{name: "b3-two-programs", files: map[string]string{"go.mod": "module example.org/two\n\ngo 1.27\n", "cmd/admin/main.go": goMain, "cmd/server/main.go": "package main\n\nimport \"net/http\"\n\nfunc main() {\n\tm := http.NewServeMux()\n\tm.HandleFunc(\"GET /orders\", list)\n\thttp.ListenAndServe(port, m)\n}\n\nfunc list(w http.ResponseWriter, r *http.Request) {}\n"}, role: roleServer, row: "CR-S1", inferred: true, says: "Holds 2 programs: cmd/admin, cmd/server"},
	{name: "routes-nothing-starts", files: map[string]string{"package.json": `{"name":"a","private":true,"dependencies":{"express":"5"}}`, "r.js": express("orders")}, role: roleServer, row: "CR-S1", inferred: true},
	{name: "npm-init-leftover", files: map[string]string{"package.json": `{"name":"a","version":"1.0.0","main":"index.js","scripts":{"start":"node server.js"},"dependencies":{"express":"5"}}`, "server.js": loneExpress}, role: roleServer, row: "CR-S1"},
	{name: "container-of-another-component", files: map[string]string{"Dockerfile": "FROM node:26\nEXPOSE 3000\n", "package.json": `{"name":"root","private":true,"workspaces":["apps/*"]}`, "apps/web/package.json": `{"name":"web"}`, "apps/web/a.js": "export const a = 1;\n"}, role: roleTooling, row: "CR-T5"},
	{name: "page-in-a-container", files: map[string]string{"package.json": `{"name":"web","private":true,"scripts":{"dev":"pnpm exec npm-run-all -p -l dev:*","dev:vite":"vite","dev:types":"graphql-codegen --watch"},"dependencies":{"vue":"3"}}`, "index.html": "<div id=app></div>", "Dockerfile": "FROM caddy\nEXPOSE 8080\n", "run.mjs": "const probe = net.createServer();\nprobe.listen(port);\n"}, role: roleWebApp, row: "CR-A5", inferred: true},
	{name: "command-and-library", files: map[string]string{"tool/Cargo.toml": "[package]\nname = \"tool\"\nversion = \"0.1.0\"\n\n[lib]\npath = \"src/lib.rs\"\n\n[[bin]]\nname = \"tool\"\npath = \"src/main.rs\"\n", "tool/src/main.rs": "fn main() {}\n", "tool/src/lib.rs": "pub fn a() {}\n", "app/Cargo.toml": "[package]\nname = \"app\"\nversion = \"0.1.0\"\n\n[dependencies]\ntool = { path = \"../tool\" }\n", "app/src/main.rs": "fn main() {}\n"}, id: "tool", role: roleCLI, row: "CR-C1", inferred: true},
	{name: "spring-meta-annotation", files: map[string]string{"pom.xml": pom("api", "org.springframework.boot:spring-boot-autoconfigure"), "src/main/java/a/Modulith.java": "package a;\n\n@SpringBootApplication\npublic @interface Modulith {}\n"}, role: rolePackage, row: "CR-P2", inferred: true},
	{name: "example-with-its-own-module", files: map[string]string{"go.mod": "module example.org/a\n", "a.go": "package a\n", "_examples/rest/go.mod": "module example.org/rest\n", "_examples/rest/main.go": "package main\n\nimport \"net/http\"\n\nfunc main() { http.ListenAndServe(\":3333\", nil) }\n"}, id: "_examples/rest", role: roleExample, row: "CR-T2", inferred: true},
	{name: "templates-of-a-server", files: map[string]string{"requirements.txt": "flask\n", "Dockerfile": "FROM python:3.14\n", "app/__init__.py": "from flask import Flask\n\napp = Flask(__name__)\n", "app/templates/index.html": "<p>{{ a }}</p>\n<script>fetch('/b')</script>\n"}, role: roleServer, row: "CR-S2", inferred: true},
	{name: "start-of-another-component", files: map[string]string{"package.json": `{"name":"root","private":true,"workspaces":["packages/*"],"scripts":{"start":"http-server packages/web/dist -p 3000"}}`, "packages/web/package.json": `{"name":"web"}`, "packages/web/a.js": "export const a = 1;\n"}, role: roleTooling, row: "CR-T5"},
	{name: "database-with-seeds", files: map[string]string{"compose.yaml": "services:\n  db: {build: ./mongo}\n", "mongo/Dockerfile": "FROM mongo:8\nCOPY *.js /docker-entrypoint-initdb.d/\n", "mongo/seed.js": "db.users.insertOne({});\n"}, id: "mongo", role: roleDatabase, row: "CR-D1"},
	{name: "angular-library-workspace", files: map[string]string{"package.json": `{"name":"lib","version":"1.0.0","scripts":{"start":"ng serve"},"dependencies":{"@angular/core":"21"},"devDependencies":{"@angular/cli":"21"}}`, "angular.json": "{}", "projects/kit/package.json": `{"name":"kit","exports":"./a.js"}`, "projects/kit/a.js": "export const a = 1;\n"}, role: roleTooling, row: "CR-T5", inferred: true},
	{name: "starter-without-code", files: map[string]string{"api/pom.xml": pom("api", "org.slf4j:slf4j-api"), "api/src/main/java/A.java": "class A {}\n", "starter/pom.xml": pom("starter", "org.slf4j:slf4j-api")}, id: "starter", role: rolePackage, row: "CR-P2", inferred: true, says: "Names 1 dependency for those who declare it (starter/pom.xml)"},
	{name: "tauri-without-its-program", files: map[string]string{"app/tauri.conf.json": "{}", "app/package.json": `{"name":"a"}`, "app/a.js": "export const a = 1;\n"}, id: "app", role: roleDesktop, row: "CR-A1", inferred: true},
	{name: "electron-messages-without-start", files: map[string]string{"package.json": `{"name":"a","private":true,"main":"m.js","devDependencies":{"electron":"45"}}`, "m.js": "const { ipcMain } = require(\"electron\");\nipcMain.handle(\"save\", () => 1);\n"}, role: roleDesktop, row: "CR-A6", inferred: true, says: "Handles Electron messages"},
	{name: "electron-with-its-file", files: map[string]string{"package.json": `{"name":"a","main":"main.js","scripts":{"start":"electron ."},"devDependencies":{"electron":"40"}}`, "main.js": "console.log(1);\n"}, role: roleDesktop, row: "CR-A1"},
	{name: "package-another-one-imports", files: map[string]string{"kit/package.json": `{"name":"kit","main":"i.js"}`, "kit/i.js": "export const a = () => 1;\n", "app/package.json": `{"name":"app","scripts":{"start":"node a.js"}}`, "app/a.js": "import { a } from '../kit/i';\na();\n"}, id: "kit", role: rolePackage, row: "CR-P2", says: "Its code is used by 1 component"},
	{name: "database-with-its-own-command", files: map[string]string{"compose.yaml": "services:\n  db: {build: ./pg}\n", "pg/Dockerfile": "FROM postgres:18\nCMD [\"backup\"]\n"}, id: "pg", role: roleService, row: "CR-S4", inferred: true},
	{name: "mkdocs", files: map[string]string{"docs/pyproject.toml": "[project]\nname = \"docs\"\nversion = \"1\"\ndependencies = [\"mkdocs-material\"]\n", "docs/mkdocs.yml": "site_name: a\n", "go.mod": "module example.org/a\n", "main.go": goMain}, id: "docs", role: roleWebsite, row: "CR-A3", inferred: true},
}

type roleAnswer struct {
	Components []struct {
		ID    string `json:"id"`
		Layer string `json:"layer"`
		Role  struct {
			ID          string   `json:"id"`
			Row         string   `json:"row"`
			Evidence    []string `json:"evidence"`
			Assumptions []struct {
				ID, Text string
			} `json:"assumptions"`
		} `json:"role"`
	} `json:"components"`
	Services []struct {
		ID, Name, Label string
	} `json:"services"`
	Declared []struct {
		Source, Target string
	} `json:"declared"`
}

func roleAnswerOf(t *testing.T, w, s store.Store, name string, files map[string]string) roleAnswer {
	t.Helper()
	root := writeRepository(t, files)
	indexRepository(t, root, w, name)
	opt := testOptions(root, s)
	opt.Repository = name
	return readRoleAnswer(t, opt)
}

func readRoleAnswer(t *testing.T, opt Options) roleAnswer {
	t.Helper()
	rec := get(t, opt, http.MethodGet, "/api/v0/architecture?scope=all", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var a roleAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// TestRoleCases checks every role the review found wrong.
func TestRoleCases(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		for _, c := range roleCases {
			t.Run(c.name, func(t *testing.T) {
				id := c.id
				if id == "" {
					id = "."
				}
				for _, got := range roleAnswerOf(t, w, s, "case-"+c.name, c.files).Components {
					if got.ID != id {
						continue
					}
					text := strings.Join(got.Role.Evidence, " | ")
					if got.Role.ID != c.role || got.Role.Row != c.row || (len(got.Role.Assumptions) > 0) != c.inferred {
						t.Errorf("%s (%s), inferred %v: %s; want %s (%s), inferred %v", got.Role.ID, got.Role.Row, len(got.Role.Assumptions) > 0, text, c.role, c.row, c.inferred)
					}
					if !strings.Contains(text, c.says) || c.never != "" && strings.Contains(text, c.never) {
						t.Errorf("evidence %q, want %q and not %q", text, c.says, c.never)
					}
					return
				}
				t.Errorf("no component %s", id)
			})
		}
	})
}

// TestOlderIndexRoles checks that an index without start commands leaves the
// role of a component open instead of resting it on what the index lacks
// (row CR-UO), and that what it holds still counts.
func TestOlderIndexRoles(t *testing.T) {
	want := map[string]string{".": "CR-A4 Depends on next (package.json)", "packages/api": "CR-UO " + indexAgain, "packages/kit": "CR-P2 Declared as a dependency by 1 component"}
	olderRoles(t, func(t *testing.T, got map[string]string) {
		for id, text := range want {
			if got[id] != text {
				t.Errorf("%s: %q, want %q", id, got[id], text)
			}
		}
	})
}

func olderRoles(t *testing.T, check func(*testing.T, map[string]string)) {
	files := map[string]string{
		"package.json":              `{"name":"app","private":true,"workspaces":["packages/*"],"scripts":{"start":"next start"},"dependencies":{"next":"16"}}`,
		"page.js":                   "export default 1;\n",
		"packages/api/a.js":         loneExpress,
		"packages/kit/a.js":         "export const a = 1;\n",
		"packages/api/package.json": `{"name":"api","version":"1.0.0","main":"a.js","dependencies":{"express":"5","kit":"1"}}`,
		"packages/kit/package.json": `{"name":"kit"}`,
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := writeRepository(t, files)
		indexRepository(t, root, w, "older")
		opt := testOptions(root, s)
		opt.Repository = "older"
		old := olderIndex{s}
		opt.Store = old
		got := map[string]string{}
		for _, c := range readRoleAnswer(t, opt).Components {
			got[c.ID] = c.Role.Row + " " + strings.Join(c.Role.Evidence, " | ")
		}
		check(t, got)
	})
}

// olderIndex reads a store as v0.4.4 wrote it: its version, and package nodes
// without what starts a component.
type olderIndex struct{ store.Store }

func (o olderIndex) Runs(ctx context.Context, repository string) ([]store.Run, error) {
	runs, err := o.Store.Runs(ctx, repository)
	for i := range runs {
		runs[i].Header.Indexer.Version = "extractors-72"
	}
	return runs, err
}

func (o olderIndex) Nodes(ctx context.Context, repository string, q store.Query) ([]contract.Node, error) {
	nodes, err := o.Store.Nodes(ctx, repository, q)
	if q.Kind == "package" {
		for i := range nodes {
			attrs := maps.Clone(nodes[i].Attributes)
			for _, k := range []string{"commands", "dev_dependencies", "entries", "code", "programs", "runs_as", "main", "version", "private", "ranges", "servers", "build", "spring_boot_app"} {
				delete(attrs, k)
			}
			nodes[i].Attributes = attrs
		}
	}
	return nodes, err
}

// TestComposeProjects checks the cards of services that share a name: one per
// project of Compose files, told apart by their image or folder.
func TestComposeProjects(t *testing.T) {
	apart := map[string]string{
		"a/compose.yaml": "services:\n  api: {build: ./api, depends_on: [redis]}\n  redis: {image: \"redis:8\"}\n", "a/api/a.py": "a = 1\n", "a/api/Dockerfile": "FROM python:3.14\n",
		"b/compose.yaml": "services:\n  web: {build: ./web, depends_on: [redis]}\n  redis: {image: \"redis:8\"}\n", "b/web/a.py": "a = 1\n", "b/web/Dockerfile": "FROM python:3.14\n",
	}
	joined := maps.Clone(apart)
	joined["compose.yaml"] = "include:\n  - a/compose.yaml\n  - path: b/compose.yaml\nservices:\n  mail: {image: \"axllent/mailpit\"}\n"
	backends(t, func(t *testing.T, w, s store.Store) {
		a := roleAnswerOf(t, w, s, "compose-apart", apart)
		if len(a.Services) != 2 || a.Services[0].Label != "redis · a" || a.Services[1].Label != "redis · b" {
			t.Errorf("services of two projects: %+v", a.Services)
		}
		if len(a.Declared) != 2 || a.Declared[0].Target == a.Declared[1].Target {
			t.Errorf("dependencies of two projects: %+v", a.Declared)
		}
		if b := roleAnswerOf(t, w, s, "compose-joined", joined); len(b.Services) != 1 {
			t.Errorf("services of one project: %+v", b.Services)
		}
	})
}

// TestDependencyRanges checks which package a written range means.
func TestDependencyRanges(t *testing.T) {
	for _, c := range []struct {
		r, version string
		want       bool
	}{
		{"workspace:*", "", true}, {"file:../kit", "", true}, {"*", "", true}, {"^1.87.0", "0.0.0", false}, {"^1.2.0", "1.9.4", true}, {"^1.2.0", "2.0.0", false},
		{"^0.2.1", "0.3.0", false}, {"^0.2.1", "0.2.9", true}, {"~1.2.3", "1.2.9", true}, {"~1.2.3", "1.3.0", false}, {"1", "1.4.0", true}, {"1.x", "2.0.0", false},
		{">=1.0.0 <2.0.0", "1.5.0", true}, {">= 1.0.0", "0.9.0", false}, {"1.0.0 - 1.4.0", "1.4.1", false}, {"^3 || ^4", "4.1.0", true}, {"^1.0.0", "", false}, {"npm:other@1", "1.0.0", false},
	} {
		if got := npmRange(c.r, c.version); got != c.want {
			t.Errorf("%q with version %q: %v", c.r, c.version, got)
		}
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		a := roleAnswerOf(t, w, s, "ranges", map[string]string{
			"package.json":      `{"name":"root","private":true,"workspaces":["p/*"],"devDependencies":{"oxlint":"^1.87.0"}}`,
			"p/ox/package.json": `{"name":"oxlint","version":"0.0.0","private":true}`, "p/ox/a.js": "export const a = 1;\n",
			"p/app/package.json": `{"name":"app","dependencies":{"oxlint":"workspace:*"}}`, "p/app/a.js": "export const a = 1;\n",
		})
		if len(a.Declared) != 1 || a.Declared[0].Source != "p/app" {
			t.Errorf("declared: %+v", a.Declared)
		}
	})
}

// TestStartShapes checks which commands start a program.
func TestStartShapes(t *testing.T) {
	scripts := map[string]string{"server": "node dist/index.js", "watch:a": "tsc -w", "watch:b": "node b.js", "build": "tsup"}
	for text, want := range map[string]string{
		"node server.js": "node", "node --import tsx src/index.ts": "node", "node .": "node", "tsx watch src/index.ts": "tsx", "bun run src/index.ts": "bun", "nodemon --watch src --exec ts-node src/index.ts": "ts-node",
		"npm run build && npm run server": "node", "yarn server": "node", "yarn next dev": "next", "pnpm exec vite --port 3000": "vite", "vite build": "", "vite build --watch": "", "tsc -w": "", "tsrs -p tsconfig.json --watch": "", "rollup -c -w": "",
		`concurrently "tsc -w" "nodemon index.js"`: "nodemon", "concurrently npm:watch:*": "node", "run-p watch:*": "node", "tsup --watch --onSuccess \"node dist/index.js\"": "node",
		"dotenv -e ../.env -- sh -c 'NEXT_MANUAL_SIG_HANDLE=true next start'": "next", "PORT=3 next start -p 3": "next", "pnpm --filter web dev": "", "turbo dev": "", "node scripts/build.js": "", "node --test": "", "vitepress dev docs": "vitepress",
		"serve public": "serve", "python -m uvicorn app:app": "python", "python manage.py runserver": "python", "docker compose up": "", "expo start --clear": "expo", "tool serve": "tool", "echo start && cd app": "",
	} {
		var got []string
		for _, x := range commandsOf(scripts, text) {
			if starts(x, []string{"tool"}) {
				got = append(got, x.program)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q starts %q, want %q", text, got, want)
		}
	}
}

// TestGoImportsOnce checks that one Go import counts once, whatever number of
// files the imported package has.
func TestGoImportsOnce(t *testing.T) {
	files := map[string]string{"go.mod": "module example.org/one\n", "web/w.go": "package web\n\nimport \"example.org/one/models\"\n\nvar A = models.F0\n", "main.go": goMain}
	for i := range 10 {
		n := string(rune('0' + i))
		files["models/m"+n+".go"] = "package models\n\nfunc F" + n + "() {}\n"
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := writeRepository(t, files)
		indexRepository(t, root, w, "imports-once")
		opt := testOptions(root, s)
		opt.Repository = "imports-once"
		var a struct {
			Folders struct {
				Links []struct {
					Source, Target string
					ByKind         map[string]int `json:"by_kind"`
				}
			}
		}
		if err := json.Unmarshal(get(t, opt, http.MethodGet, "/api/v0/architecture", nil).Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		if len(a.Folders.Links) != 1 || a.Folders.Links[0].ByKind["imports"] != 1 {
			t.Errorf("links: %+v", a.Folders.Links)
		}
	})
}

// TestProjectJoins checks two joins of a project the review found wrong: a
// dependency of one file is not told twice, and a private package is not the
// one of the registry.
func TestProjectJoins(t *testing.T) {
	files := map[string]string{
		"graphvein-project.yaml": "version: 1\nname: joins\nmembers:\n  - repository: j-api\n    path: api\n  - repository: j-kit\n    path: kit\n  - repository: j-infra\n    path: infra\n",
		"api/package.json":       `{"name":"api","scripts":{"start":"node s.js"},"dependencies":{"lodash":"4","@j/kit":"1"}}`, "api/s.js": loneExpress, "api/Dockerfile": "FROM node:26\n",
		"api/docker-compose.yml":      "services:\n  api: {build: ., depends_on: [redis]}\n  redis: {image: \"redis:8\"}\n",
		"api/docker-compose.base.yml": "services:\n  api: {build: ., depends_on: [db, redis]}\n",
		"kit/a/package.json":          `{"name":"lodash","private":true}`, "kit/a/i.js": "export const a = 1;\n",
		"kit/b/package.json": `{"name":"@j/kit","version":"1.0.0","main":"i.js"}`, "kit/b/i.js": "export const b = 1;\n",
		"infra/compose.yaml": "services:\n  db: {image: \"postgres:18\"}\n  redis: {image: redis}\n",
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := writeRepository(t, files)
		project, err := config.LoadProject(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range []string{"api", "kit", "infra"} {
			indexRepository(t, filepath.Join(root, m), w, "j-"+m)
		}
		if _, _, err := projectlink.Run(t.Context(), w, project, projectlink.ManifestHash(project)); err != nil {
			t.Fatal(err)
		}
		var a struct {
			Declared []struct {
				Source, Target string
				Texts          []string
			}
		}
		if err := json.Unmarshal(get(t, projectOptions(project, s), http.MethodGet, projectArchitecturePath, nil).Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, d := range a.Declared {
			got[d.Source+" > "+d.Target] = strings.Join(d.Texts, ", ")
		}
		want := map[string]string{
			"j-api:. > j-api:service:redis":   "depends_on in docker-compose.yml",
			"j-api:. > j-infra:service:redis": "depends_on in j-api/docker-compose.base.yml",
			"j-api:. > j-infra:service:db":    "depends_on in j-api/docker-compose.base.yml",
			"j-api:. > j-kit:b":               "@j/kit in j-api/package.json",
		}
		if !maps.Equal(got, want) {
			t.Errorf("declared %v\nwant %v", got, want)
		}
	})
}
