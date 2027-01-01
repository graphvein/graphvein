package index_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// fixtureLines indexes a fixture and returns its records of the given
// kinds and its diagnostics of the given codes, one line each.
func fixtureLines(t *testing.T, fixture string, kinds, codes []string) []string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/"+fixture)); err != nil {
		t.Fatal(err)
	}
	restoreInert(t, root)
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	out := snapshotLines(snapshot, kinds, codes)
	golden.Check(t, "../../testdata/fixtures/"+fixture+".golden.json", out)
	return out
}

// restoreInert gives files stored under an inert name (openapi.yaml.fixture)
// their real one.
func restoreInert(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(file string, _ os.DirEntry, err error) error {
		if live, inert := strings.CutSuffix(file, ".fixture"); err == nil && inert {
			return os.Rename(file, live)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func snapshotLines(snapshot store.Snapshot, kinds, codes []string) []string {
	out := []string{}
	for _, n := range snapshot.Nodes {
		if slices.Contains(kinds, n.Kind) {
			out = append(out, n.Identity)
		}
	}
	for _, e := range snapshot.Edges {
		if slices.Contains(kinds, e.Kind) {
			out = append(out, fmt.Sprintf("%s: %s -> %s", e.Kind, e.Source, e.Target))
		}
	}
	for _, d := range snapshot.Diagnostics {
		if slices.Contains(codes, d.Code) {
			out = append(out, fmt.Sprintf("%s: %s: %s", d.Code, d.File, d.Message))
		}
	}
	return out
}

func wantLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestRegistrationsNotRead indexes the entry-registrations fixture (row
// EF-19): each file with registrations no record holds gets one notice.
func TestRegistrationsNotRead(t *testing.T) {
	got := fixtureLines(t, "entry-registrations", []string{"cli_command", "mcp_tool"}, []string{"entry_registrations_unread"})
	const code = "entry_registrations_unread: "
	wantLines(t, got, []string{
		"cli_command:py/shop/plain.py#CLI",
		"cli_command:py/shop/plain.py#CLI%20one",
		"cli_command:py/shop/plain.py#CLI%20two",
		"cli_command:rsapp/src/main.rs#Action.CLI%20add",
		"cli_command:rsapp/src/main.rs#Cli.CLI",
		"cli_command:ts/bin/shop.js#CLI",
		"cli_command:ts/bin/shop.js#CLI%20add",
		"cli_command:ts/bin/shop.js#CLI%20rm",
		code + "go/cmd/tool/main.go: 2 commands registered with cobra in this file are not read: Graphvein could not read their names or the program they belong to",
		code + "py/shop/cli.py: 5 commands registered with click in this file are not read: a command group in it uses a class of its own (DefaultGroup), which Graphvein does not read",
		code + "py/shop/injected.py: 1 tool registered with fastmcp in this file is not read: Graphvein found no program that loads this file",
		code + "py/shop/lowlevel.py: Tools registered with the MCP Python SDK in this file are not read: the code that answers with the list of tools is written by hand",
		code + "py/shop/tools.py: 2 tools registered with fastmcp in this file are not read: Graphvein found no program that loads this file",
		code + "py/shop/web.py: 3 commands registered with Flask in this file are not read: Graphvein found no program that loads this file",
		code + "rs/src/lib.rs: 9 commands registered with clap in this file are not read: Graphvein could not read their names or the program they belong to",
		code + "ts/src/commands.ts: 3 commands registered with commander in this file are not read: Graphvein could not read their names or the program they belong to",
		code + "ts/src/folder.cjs: Commands registered with yargs in this file are not read: Graphvein does not read the folder commandDir loads",
		code + "ts/src/handler.ts: Tools registered with the MCP TypeScript SDK in this file are not read: the code that answers with the list of tools is written by hand",
		code + "ts/src/required.cjs: 2 commands registered with commander in this file are not read: Graphvein could not read their names or the program they belong to",
		code + "ts/src/typed.ts: 1 tool registered with the MCP TypeScript SDK in this file is not read: Graphvein could not read its name or the MCP server it belongs to",
	})
}

// TestRevisionModels indexes the alembic-revision-models fixture (row
// SA-R1): the models of a revision file are no tables of the schema.
func TestRevisionModels(t *testing.T) {
	got := fixtureLines(t, "alembic-revision-models", []string{"table", "reads_table"}, []string{"schema_model_in_revision"})
	wantLines(t, got, []string{
		"table:app/models.py#Order",
		"table:app/models.py#User",
		"table:migrations/versions/helpers.py#Audit",
		"table:split/other/s2.py#KeptOutside",
		"reads_table: function:split/other/s2.py#upgrade -> table:split/other/s2.py#KeptOutside",
		"schema_model_in_revision: migrations/versions/a1.py: This Alembic revision defines models for its own use, which are not shown as part of today's schema: OldUser, old_links",
		"schema_model_in_revision: packaged/src/shop/migrations/versions/p1.py: This Alembic revision defines models for its own use, which are not shown as part of today's schema: OldItem",
		"schema_model_in_revision: settings/db/versions/t1.py: This Alembic revision defines models for its own use, which are not shown as part of today's schema: OldNote",
		"schema_model_in_revision: settings/more/t2.py: This Alembic revision defines models for its own use, which are not shown as part of today's schema: OldTag",
		"schema_model_in_revision: split/teams/a/s1.py: This Alembic revision defines models for its own use, which are not shown as part of today's schema: OldTeam",
	})
}

// TestLoneAnyOperation indexes the openapi-lone-any fixture (row OA-R1).
func TestLoneAnyOperation(t *testing.T) {
	got := fixtureLines(t, "openapi-lone-any", []string{"documents_route"}, []string{"openapi_coverage"})
	wantLines(t, got, []string{
		"documents_route: api_operation:docs/shop.json#GET%20%2Fmetrics -> route:server.js#ANY%20%2Fmetrics",
		"documents_route: api_operation:docs/shop.json#GET%20%2Forders -> route:server.js#GET%20%2Forders",
		"openapi_coverage: docs/shop.json: OpenAPI coverage: 2 operations; linked=2, ambiguous=0, unmatched=0, test_only=0, unresolved=0",
		"openapi_coverage: engine/openapi.json: OpenAPI coverage: 3 operations; linked=0, ambiguous=0, unmatched=3, test_only=0, unresolved=0",
		"openapi_coverage: partner/openapi.json: OpenAPI coverage: 2 operations; linked=0, ambiguous=0, unmatched=1, test_only=1, unresolved=0",
	})
}

// TestDescriptionsOfServerPackages indexes the openapi-server-packages fixture
// (row OA-R2): a server's routes in packages that its manifest names.
func TestDescriptionsOfServerPackages(t *testing.T) {
	got := fixtureLines(t, "openapi-server-packages", []string{"documents_route"}, []string{"openapi_coverage"})
	wantLines(t, got, []string{
		"documents_route: api_operation:apps/api/openapi.yaml#GET%20%2Ft212p%2Fhealth -> route:apps/api/index.ts#GET%20%2Ft212p%2Fhealth",
		"documents_route: api_operation:apps/api/openapi.yaml#GET%20%2Ft212p%2Fusers%2Flist -> route:packages/users/index.ts#GET%20%2Flist",
		"documents_route: api_operation:apps/api/openapi.yaml#GET%20%2Ft212p%2Fusers%2Forders%2Fopen -> route:packages/orders/index.ts#GET%20%2Fopen",
		"documents_route: api_operation:apps/stock/openapi.yaml#GET%20%2Ft212p%2Fstock%2Fhealth -> route:apps/stock/index.js#GET%20%2Ft212p%2Fstock%2Fhealth",
		"documents_route: api_operation:spring/app/openapi.yaml#GET%20%2Ft212p%2Fcarts -> route:spring/web/src/main/java/t212p/CartController.java#GET%20%2Ft212p%2Fcarts",
		"documents_route: api_operation:spring/app/openapi.yaml#GET%20%2Ft212p%2Fcarts%2Fhealth -> route:spring/app/src/main/java/t212p/App.java#GET%20%2Ft212p%2Fcarts%2Fhealth",
		"openapi_coverage: apps/api/openapi.yaml: OpenAPI coverage: 3 operations; linked=3, ambiguous=0, unmatched=0, test_only=0, unresolved=0",
		"openapi_coverage: apps/stock/openapi.yaml: OpenAPI coverage: 2 operations; linked=1, ambiguous=0, unmatched=1, test_only=0, unresolved=0",
		"openapi_coverage: spring/app/openapi.yaml: OpenAPI coverage: 2 operations; linked=2, ambiguous=0, unmatched=0, test_only=0, unresolved=0",
	})
}

// TestDescriptionsOfSeveralServers indexes the openapi-several-servers
// fixture (row OA-R2).
func TestDescriptionsOfSeveralServers(t *testing.T) {
	got := fixtureLines(t, "openapi-several-servers", []string{"documents_route"}, []string{"openapi_coverage"})
	const users, invoices = "route:gateway/server.js#GET%20%2Ft212s%2Fusers", "route:gateway/server.js#GET%20%2Ft212s%2Finvoices"
	wantLines(t, got, []string{
		"documents_route: api_operation:docs/openapi.yaml#GET%20%2Ft212s%2Finvoices -> " + invoices,
		"documents_route: api_operation:docs/openapi.yaml#GET%20%2Ft212s%2Fusers -> " + users,
		"documents_route: api_operation:shop/api/openapi.yaml#GET%20%2Ft212s%2Forders -> route:shop/server.js#GET%20%2Ft212s%2Forders",
		"documents_route: api_operation:web/openapi.yaml#GET%20%2Ft212s%2Fusers -> " + users,
		"openapi_coverage: billing/api-spec/openapi.yaml: OpenAPI coverage: 1 operation; linked=0, ambiguous=0, unmatched=1, test_only=0, unresolved=0",
		"openapi_coverage: docs/openapi.yaml: OpenAPI coverage: 2 operations; linked=2, ambiguous=0, unmatched=0, test_only=0, unresolved=0",
		"openapi_coverage: shop/api/openapi.yaml: OpenAPI coverage: 2 operations; linked=1, ambiguous=0, unmatched=1, test_only=0, unresolved=0",
		"openapi_coverage: user/apispec/openapi.yaml: OpenAPI coverage: 1 operation; linked=0, ambiguous=0, unmatched=1, test_only=0, unresolved=0",
		"openapi_coverage: web/openapi.yaml: OpenAPI coverage: 1 operation; linked=1, ambiguous=0, unmatched=0, test_only=0, unresolved=0",
	})
}
