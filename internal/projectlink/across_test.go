package projectlink_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/projectlink"
)

// acrossMembersCase is TestRowCases' case of row PL-L8 across members: a
// project-level Compose file builds the members front and back; front's
// stored call (unplaced in its own repository) names back's service
// through USERS_URL and links to back's route; a second member's call to
// a service built from a folder of no member stays PL-R14.
func acrossMembersCase(t *testing.T) bool {
	t.Helper()
	ok := false
	t.Run("server call placed on another member by the project's deployment files", func(t *testing.T) {
		dir := t.TempDir()
		files := map[string]string{
			"compose.yml":   "services:\n  front:\n    build: ./front\n    environment:\n      USERS_URL: http://back:8080\n      OLD_URL: http://old:8080\n  back:\n    build: ./back\n    expose:\n      - \"8080\"\n  old:\n    build: ./old\n    expose:\n      - \"8080\"\n",
			"front/main.go": "package main\n",
			"back/main.go":  "package main\n",
			"old/main.go":   "package main\n",
		}
		for p, text := range files {
			full := filepath.Join(dir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		project := config.Project{Name: "p", Dir: dir, Members: []config.Member{
			{Repository: "front", Path: filepath.Join(dir, "front"), Checkout: true},
			{Repository: "back", Path: filepath.Join(dir, "back"), Checkout: true},
		}}
		call := func(identity, env string) contract.Node {
			return callNode(identity, "GET", "/users", func(a, p map[string]any) {
				a["library"], a["language"], a["status"], p["status"] = "net/http", "go", "unplaced", "unplaced"
				a["base_env"], a["base_expression"] = env, `os.Getenv("`+env+`")`
				a["service_identity"] = map[string]any{"row": "SI-6", "reason": "env_value_not_found"}
				a["unplaced_reason"] = "env_value_not_found"
			})
		}
		front := member("front", at(call("c:users", "USERS_URL"), "main.go"), at(call("c:old", "OLD_URL"), "main.go"))
		back := member("back", at(routeNode("route:main.go#GET /users", "GET", "/users", ""), "main.go"))
		result := projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{front, back}, Deployment: projectlink.NewDeploymentLoader(project)})
		rows := map[string]string{}
		for _, o := range result.Outcomes {
			rows[o.Source.Identity] = o.Row
		}
		if rows["c:users"] != projectlink.RowAcrossMembers || rows["c:old"] != projectlink.RowServerUnplaced {
			t.Fatalf("rows %v", rows)
		}
		if len(result.Set.Links) != 1 {
			t.Fatalf("links %+v", result.Set.Links)
		}
		l := result.Set.Links[0]
		if l.Source.Identity != "c:users" || l.Target.Repository != "back" || l.Target.Identity != "route:main.go#GET /users" || l.Attributes["row"] != projectlink.RowAcrossMembers ||
			l.Provenance != "inferred" || l.Confidence != 0.3 || l.Source.Run == "" || l.Target.Run == "" {
			t.Fatalf("link %+v", l)
		}
		// Without the deployment, the same call never links by path alone.
		result = projectlink.Link(projectlink.Input{Project: "p", ManifestHash: "sha256:m", Members: []projectlink.Member{front, back}})
		if len(result.Set.Links) != 0 {
			t.Fatalf("without the deployment files: links %+v", result.Set.Links)
		}
		ok = true
	})
	return ok
}
