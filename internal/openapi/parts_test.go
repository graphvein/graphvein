package openapi

import (
	"archive/zip"
	"bytes"
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/routeservice"
)

func TestFileNames(t *testing.T) {
	known := func(key string) routeservice.Owner { return routeservice.Owner{Key: key, Known: true} }
	folder := func(dir string) routeservice.Owner { return routeservice.Owner{Key: "folder:" + dir, Folder: dir} }
	got := FileNames([]routeservice.Owner{known("cart"), known("Cart"), known("api@apps/a"), known("api-apps-a"), known("con"), known("nul.x"), known("..."), known("cart.folder"),
		folder("cart"), folder("."), folder("apps/web"), folder("apps-web"), folder("été")}, FormatYAML)
	want := []string{"cart.yaml", "Cart-2.yaml", "api-apps-a.yaml", "api-apps-a-2.yaml", "_con.yaml", "_nul.x.yaml", "service.yaml", "cart.folder.yaml",
		"cart.folder-2.yaml", "root.folder.yaml", "apps-web.folder.yaml", "apps-web.folder-2.yaml", "t.folder.yaml"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestZipHoldsOnlyTheFiles(t *testing.T) {
	files := []File{{"a.json", []byte("{}\n")}, {"b.json", []byte("[]\n")}}
	one, err := Zip(files)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := Zip(files)
	if !bytes.Equal(one, two) {
		t.Error("two archives of the same files differ")
	}
	z, err := zip.NewReader(bytes.NewReader(one), int64(len(one)))
	if err != nil || len(z.File) != 2 || z.File[0].Name != "a.json" || z.File[1].Name != "b.json" {
		t.Errorf("%v %+v", err, z)
	}
}

// TestPartOfASharedHop: a hop is ambiguous in a part exactly when it is in
// the repository, and a part lists only the values of its own routes.
func TestPartKeepsRepositoryFacts(t *testing.T) {
	route := func(file, pattern string) contract.Node {
		return contract.Node{Kind: "route", Identity: "route:" + file + "#" + pattern, File: file, ContentHash: "h" + file, Attributes: map[string]any{
			"method": "GET", "framework": "express", "pattern": pattern, "paths": []any{}}}
	}
	compose := func(name string) contract.Node {
		return contract.Node{Kind: "compose_identity", File: "compose.yaml", Attributes: map[string]any{"service": name, "folder": name, "folder_rule": "context"}}
	}
	in := Input{Repository: "r", Routes: []contract.Node{route("a/x.js", "/one"), route("b/x.js", "/one")},
		Services:   routeservice.New([]contract.Node{compose("a"), compose("b")}, nil, nil),
		PathValues: []config.PathValue{{Key: "route:a/x.js#/one", Value: "/a/one"}, {Key: "route:b/x.js#/one", Value: "/b/one"}, {Key: "route:gone.js#/x", Value: "/x"}}}
	parts := Parts(in)
	if len(parts) != 2 {
		t.Fatalf("parts %+v", parts)
	}
	doc := GeneratePart(in, parts[0].Owner)
	if len(doc.Paths) != 1 || doc.Paths["/a/one"] == nil || len(doc.X.UserValues) != 1 || doc.X.UserValues[0].Status != UserValueUsed || doc.X.Counts.Routes != 1 {
		t.Errorf("a's document: paths %v values %+v counts %+v", doc.Paths, doc.X.UserValues, doc.X.Counts)
	}
	if whole := Generate(in); len(whole.Paths) != 2 || whole.X.Service != nil || whole.X.Group != GroupRepository {
		t.Errorf("the repository's document changed: %+v", whole.X)
	}
	in.Routes = in.Routes[:1]
	if Parts(in) != nil {
		t.Error("one service is not split")
	}
}

func TestServiceServers(t *testing.T) {
	u := func(s string) config.BaseURL { b, _ := config.ParseBaseURL(s); return b }
	own := []config.Environment{{Name: "one", Label: "local", BaseURL: u("http://h:1")},
		{Name: "each", Label: "local", BaseURLs: []config.ServiceBaseURL{{Service: "a", BaseURL: u("http://h:2")}}}}
	urls := func(list []Server) (out []string) {
		for _, s := range list {
			out = append(out, s.URL)
		}
		return out
	}
	if got := urls(Servers(nil, own, "r")); !reflect.DeepEqual(got, []string{"http://h:1"}) {
		t.Errorf("repository: %v", got)
	}
	if got := urls(ServiceServers(nil, own, "r", "a")); !reflect.DeepEqual(got, []string{"http://h:1", "http://h:2"}) {
		t.Errorf("a: %v", got)
	}
	if got := urls(ServiceServers(nil, own, "r", "b")); !reflect.DeepEqual(got, []string{"http://h:1"}) {
		t.Errorf("b: %v", got)
	}
}
