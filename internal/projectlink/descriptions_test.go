package projectlink_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestDescriptionsOfOtherServers indexes four repositories (rows PL-L5 and
// PL-R17): a service's own description is never tied to the gateway that
// shares its methods and paths, while the description a web app generates its
// client from documents the server those calls reach.
func TestDescriptionsOfOtherServers(t *testing.T) {
	const dir = "../../testdata/fixtures/projectlink-descriptions"
	ctx := context.Background()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []string{"user/apispec/openapi.yaml", "web/openapi.yaml"} {
		if err := os.Rename(filepath.Join(root, spec+".fixture"), filepath.Join(root, spec)); err != nil {
			t.Fatal(err)
		}
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	project := config.Project{Name: "descriptions"}
	for _, name := range []string{"articles", "gateway", "user", "web"} {
		indexMember(t, s, filepath.Join(root, name), name)
		project.Members = append(project.Members, config.Member{Repository: name})
	}
	result, _, err := projectlink.Run(ctx, s, project, "sha256:descriptions")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, dir+".golden.json", view(result))
	rows, reasons := map[string]int{}, map[string]int{}
	for _, o := range result.Outcomes {
		if o.Kind != projectlink.KindDocumentsRoute {
			continue
		}
		rows[o.Row]++
		if o.Row == projectlink.RowSpecUnplaced {
			reasons[o.Source.Repository+" "+o.Reason[:strings.IndexAny(o.Reason, ",.")]]++
		}
		linked := o.Row == projectlink.RowDocumentsDefault
		if want := o.Source.Repository == "web" && strings.HasPrefix(o.Template, "/t212/articles"); linked != want || linked && o.Target.Repository != "articles" {
			t.Errorf("%s %s: row %s, target %v", o.Source.Repository, o.Template, o.Row, o.Target)
		}
	}
	if rows[projectlink.RowDocumentsDefault] != 2 || rows[projectlink.RowSpecUnplaced] != 4 || len(rows) != 2 {
		t.Errorf("rows %v", rows)
	}
	if reasons["user No call generated from this API description is linked to another repository"] != 3 || reasons["web The calls generated from this API description are linked to articles"] != 1 {
		t.Errorf("reasons %v", reasons)
	}
	descriptions := projectlink.UnplacedDescriptions(result.Set)
	golden.Check(t, dir+".descriptions.golden.json", descriptions)
}
