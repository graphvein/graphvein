package index_test

import "testing"

// TestPrismaPackagesIndexed indexes the table-access-prisma-packages fixture:
// `web` declares the client without a schema, and no notice says that one is
// missing, because its calls are read (row CT-R4). `api` also calls models on
// values that are no client: its notice stays.
func TestPrismaPackagesIndexed(t *testing.T) {
	got := fixtureLines(t, "table-access-prisma-packages", []string{"reads_table", "writes_table"}, []string{"schema_model_not_proven"})
	if len(got) != 24 {
		t.Errorf("%d lines, want 24: %q", len(got), got)
	}
}
