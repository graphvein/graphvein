package sqlalchemy

import (
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models/modeltest"
)

const (
	docsPath        = "../../../../docs/extract/schema-sqlalchemy.md"
	contractFixture = "../../../../testdata/fixtures/sqlalchemy-contract"
)

// docsRowOrder returns the row ids of the docs "## Claim contract" table
// in document order.
func docsRowOrder(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(docsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n## Claim contract\n")
	if start < 0 {
		t.Fatal("no Claim contract section")
	}
	section := text[start+1:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var ids []string
	inTable := false
	for _, line := range strings.Split(section, "\n") {
		switch {
		case strings.HasPrefix(line, "| id |"):
			inTable = true
		case inTable && strings.HasPrefix(line, "|---"):
		case inTable && strings.HasPrefix(line, "| "):
			ids = append(ids, strings.TrimSpace(strings.Split(line, "|")[1]))
		case inTable:
			inTable = false
		}
		if len(ids) > 0 && !inTable {
			break
		}
	}
	return ids
}

// TestSQLAlchemyClaimContract keeps the code and the docs table 1:1: the
// same rows in the same order, and linking the oracle fixture and the
// contract fixture (with a migration set for SA-L3) reaches every row
// that has a claim branch.
func TestSQLAlchemyClaimContract(t *testing.T) {
	docs := docsRowOrder(t)
	var code []string
	branches := map[string]string{}
	for _, r := range contractRows {
		code = append(code, r.ID)
		branches[r.ID] = r.Branch
	}
	if strings.Join(docs, ",") != strings.Join(code, ",") {
		t.Errorf("docs rows %v\ncode rows %v", docs, code)
	}
	tags := modeltest.NewTags()
	claimTag = tags.Tag
	defer func() { claimTag = nil }()
	for _, dir := range []string{fixtureDir, contractFixture} {
		src := dirSources(t, dir)
		if _, ok := src["requirements.txt"]; !ok {
			src["requirements.txt"] = "SQLAlchemy==2.0.59\nFlask-SQLAlchemy==3.1.1\nFlask-Login==0.6.3\nSQLAlchemy-Utils==0.42.1\n"
		}
		files, raw := parseSources(t, src)
		migration := contract.Node{Type: "node", Identity: "table:migrations/0001_init.sql#public.overlap", Kind: "table", Name: "overlap", Attributes: map[string]any{"set": "migrations", "state": "complete"}}
		Link(Input{Python: files, Resolver: newResolver(files, raw), Sources: raw, Migrations: []contract.Node{migration}})
	}
	modeltest.CheckTags(t, tags, branches, nil)
}
