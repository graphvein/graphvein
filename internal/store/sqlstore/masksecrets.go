package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/secretmask"
	"github.com/graphvein/graphvein/internal/store"
)

// maskStoredSecrets is schema version 7 (ADR 0122): it removes the
// credentials an earlier version stored from every row of every
// repository, by the rules an index run applies. A node keeps its place in
// the journal and in the pins under its masked identity, so a comparison
// across the upgrade shows no change for it. The fact cache is emptied:
// the next run parses every file once.
func maskStoredSecrets(ctx context.Context, tx *sql.Tx, dialect string) error {
	clear := "DELETE FROM fact_cache"
	if dialect == "postgres" {
		// TRUNCATE gives the table a new file; the old one goes at commit.
		clear = "TRUNCATE fact_cache"
	}
	if _, err := tx.ExecContext(ctx, clear); err != nil {
		return fmt.Errorf("clearing the fact cache: %w", err)
	}
	var repositories []string
	if err := eachRow(ctx, tx, "SELECT repository FROM repositories ORDER BY repository", nil, 1, func(v []sql.NullString) error {
		repositories = append(repositories, v[0].String)
		return nil
	}); err != nil {
		return err
	}
	masks := map[string]*secretmask.Records{}
	for _, repo := range repositories {
		m, err := maskRepository(ctx, tx, repo)
		if err != nil {
			return fmt.Errorf("masking the index of %s: %w", repo, err)
		}
		masks[repo] = m
	}
	if err := maskProjects(ctx, tx, masks); err != nil {
		return fmt.Errorf("masking project links: %w", err)
	}
	return nil
}

// eachRow reads columns text columns of every row q returns.
func eachRow(ctx context.Context, tx *sql.Tx, q string, args []any, columns int, use func([]sql.NullString) error) error {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		v := make([]sql.NullString, columns)
		dest := make([]any, columns)
		for i := range v {
			dest[i] = &v[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		if err := use(v); err != nil {
			return err
		}
	}
	return rows.Err()
}

// change is one statement to run after the rows it was read from are
// closed.
type change struct {
	query string
	args  []any
}

func apply(ctx context.Context, tx *sql.Tx, changes []change) error {
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, c.query, c.args...); err != nil {
			return err
		}
	}
	return nil
}

func maskRepository(ctx context.Context, tx *sql.Tx, repo string) (*secretmask.Records, error) {
	var nodes []contract.Node
	known := map[string]bool{}
	add := func(data string) error {
		var n contract.Node
		if err := decodeStored(data, &n); err != nil {
			return err
		}
		if !known[n.Identity] {
			known[n.Identity] = true
			nodes = append(nodes, n)
		}
		return nil
	}
	if err := eachRow(ctx, tx, "SELECT payload FROM nodes WHERE repository=$1 ORDER BY identity", []any{repo}, 1, func(v []sql.NullString) error { return add(v[0].String) }); err != nil {
		return nil, err
	}
	// Nodes only the journal or a pin still holds take identities too.
	for _, table := range []string{"change_entries", "change_pin_entries"} {
		if err := eachRow(ctx, tx, "SELECT before FROM "+table+" WHERE repository=$1 AND record=$2 AND before IS NOT NULL ORDER BY key", []any{repo, store.RecordNode}, 1, func(v []sql.NullString) error { return add(v[0].String) }); err != nil {
			return nil, err
		}
	}
	m := secretmask.NewRecords(nodes)
	nodes = nil
	line := func(data string) string { return string(m.Line([]byte(data))) }

	// Nodes: a renamed one is inserted beside the old row, the edges move
	// to it, and the old rows go last.
	var writes, removed []change
	if err := eachRow(ctx, tx, "SELECT identity,payload FROM nodes WHERE repository=$1", []any{repo}, 2, func(v []sql.NullString) error {
		id, data := v[0].String, v[1].String
		to, masked := m.Identity(id), data
		if to != id {
			var n contract.Node
			if err := decodeStored(data, &n); err != nil {
				return err
			}
			var err error
			if masked, err = payload(m.Node(n)); err != nil {
				return err
			}
		}
		masked = line(masked)
		if masked == data && to == id {
			return nil
		}
		name, qualified := nameColumns(repo, to, masked)
		if to == id {
			writes = append(writes, change{"UPDATE nodes SET payload=$1,name=$2,qualified_name=$3 WHERE repository=$4 AND identity=$5", []any{masked, name, qualified, repo, id}})
			return nil
		}
		writes = append(writes, change{"INSERT INTO nodes(repository,identity,file,kind,level,content_hash,payload,name,qualified_name) SELECT repository,$1,file,kind,level,content_hash,$2,$3,$4 FROM nodes WHERE repository=$5 AND identity=$6", []any{to, masked, name, qualified, repo, id}})
		removed = append(removed, change{"DELETE FROM nodes WHERE repository=$1 AND identity=$2", []any{repo, id}})
		return nil
	}); err != nil {
		return nil, err
	}
	if err := apply(ctx, tx, writes); err != nil {
		return nil, fmt.Errorf("nodes: %w", err)
	}
	writes = nil
	if err := eachRow(ctx, tx, "SELECT kind,source,target,payload FROM edges WHERE repository=$1", []any{repo}, 4, func(v []sql.NullString) error {
		kind, source, target, data := v[0].String, v[1].String, v[2].String, v[3].String
		masked, s, t := line(data), m.Identity(source), m.Identity(target)
		if masked != data || s != source || t != target {
			writes = append(writes, change{"UPDATE edges SET source=$1,target=$2,payload=$3 WHERE repository=$4 AND kind=$5 AND source=$6 AND target=$7", []any{s, t, masked, repo, kind, source, target}})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := apply(ctx, tx, append(writes, removed...)); err != nil {
		return nil, fmt.Errorf("edges: %w", err)
	}

	// The journal and the pins: keys as well as payloads.
	key := func(record, k string) (string, error) {
		switch record {
		case store.RecordNode:
			return m.Identity(k), nil
		case store.RecordEdge:
			kind, source, target, err := store.ParseEdgeKey(k)
			if err != nil {
				return "", err
			}
			return store.EdgeKey(kind, m.Identity(source), m.Identity(target)), nil
		}
		return k, nil
	}
	for _, t := range []struct{ table, group string }{{"change_entries", "seq"}, {"change_pin_entries", "pin"}} {
		writes = nil
		if err := eachRow(ctx, tx, "SELECT CAST("+t.group+" AS TEXT),record,key,before FROM "+t.table+" WHERE repository=$1", []any{repo}, 4, func(v []sql.NullString) error {
			to, err := key(v[1].String, v[2].String)
			if err != nil {
				return err
			}
			before := any(nil)
			masked := v[3].String
			if v[3].Valid {
				if v[1].String == store.RecordNode && to != v[2].String {
					var n contract.Node
					if err := decodeStored(masked, &n); err != nil {
						return err
					}
					if masked, err = payload(m.Node(n)); err != nil {
						return err
					}
				}
				masked = line(masked)
				before = masked
			}
			if to != v[2].String || masked != v[3].String {
				writes = append(writes, change{"UPDATE " + t.table + " SET key=$1,before=$2 WHERE repository=$3 AND CAST(" + t.group + " AS TEXT)=$4 AND record=$5 AND key=$6", []any{to, before, repo, v[0].String, v[1].String, v[2].String}})
			}
			return nil
		}); err != nil {
			return nil, err
		}
		if err := apply(ctx, tx, writes); err != nil {
			return nil, fmt.Errorf("%s: %w", t.table, err)
		}
	}
	// Every other text of the repository.
	for _, t := range []struct{ table, id, column string }{
		{"files", "path", "payload"}, {"diagnostics", "ordinal", "payload"}, {"index_runs", "id", "payload"}, {"index_runs", "id", "settings"},
		{"change_runs", "seq", "payload"}, {"change_pins", "id", "payload"}, {"ref_snapshots", "namespace", "payload"},
	} {
		if err := maskColumn(ctx, tx, t.table, t.column, "repository", t.id, repo, line); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// maskColumn masks one JSON column of the rows whose owner column is owner.
func maskColumn(ctx context.Context, tx *sql.Tx, table, column, ownerColumn, id, owner string, line func(string) string) error {
	var writes []change
	if err := eachRow(ctx, tx, "SELECT CAST("+id+" AS TEXT),"+column+" FROM "+table+" WHERE "+ownerColumn+"=$1 AND "+column+" IS NOT NULL", []any{owner}, 2, func(v []sql.NullString) error {
		if !json.Valid([]byte(v[1].String)) {
			return nil
		}
		if masked := line(v[1].String); masked != v[1].String {
			writes = append(writes, change{"UPDATE " + table + " SET " + column + "=$1 WHERE " + ownerColumn + "=$2 AND CAST(" + id + " AS TEXT)=$3", []any{masked, owner, v[0].String}})
		}
		return nil
	}); err != nil {
		return fmt.Errorf("reading %s: %w", table, err)
	}
	if err := apply(ctx, tx, writes); err != nil {
		return fmt.Errorf("masking %s: %w", table, err)
	}
	return nil
}

func maskProjects(ctx context.Context, tx *sql.Tx, masks map[string]*secretmask.Records) error {
	none := secretmask.NewRecords(nil)
	of := func(repo string) *secretmask.Records {
		if m := masks[repo]; m != nil {
			return m
		}
		return none
	}
	var projects []string
	if err := eachRow(ctx, tx, "SELECT project FROM projects", nil, 1, func(v []sql.NullString) error {
		projects = append(projects, v[0].String)
		return nil
	}); err != nil {
		return err
	}
	line := func(data string) string { return string(none.Line([]byte(data))) }
	for _, p := range projects {
		for _, t := range []struct{ table, id string }{{"projects", "project"}, {"project_members", "repository"}, {"project_link_runs", "seq"}} {
			if err := maskColumn(ctx, tx, t.table, "payload", "project", t.id, p, line); err != nil {
				return err
			}
		}
	}
	var writes []change
	if err := eachRow(ctx, tx, "SELECT project,kind,source_repository,source_identity,target_repository,target_identity,payload FROM project_links", nil, 7, func(v []sql.NullString) error {
		s, t := of(v[2].String), of(v[4].String)
		source, target, masked := s.Identity(v[3].String), t.Identity(v[5].String), string(t.Line(s.Line([]byte(v[6].String))))
		if source != v[3].String || target != v[5].String || masked != v[6].String {
			writes = append(writes, change{"UPDATE project_links SET source_identity=$1,target_identity=$2,payload=$3 WHERE project=$4 AND kind=$5 AND source_repository=$6 AND source_identity=$7 AND target_repository=$8 AND target_identity=$9",
				[]any{source, target, masked, v[0].String, v[1].String, v[2].String, v[3].String, v[4].String, v[5].String}})
		}
		return nil
	}); err != nil {
		return err
	}
	if err := eachRow(ctx, tx, "SELECT project,CAST(ordinal AS TEXT),source_repository,source_identity,payload FROM project_outcomes", nil, 5, func(v []sql.NullString) error {
		s := of(v[2].String)
		source, masked := s.Identity(v[3].String), string(s.Line([]byte(v[4].String)))
		if source != v[3].String || masked != v[4].String {
			writes = append(writes, change{"UPDATE project_outcomes SET source_identity=$1,payload=$2 WHERE project=$3 AND CAST(ordinal AS TEXT)=$4", []any{source, masked, v[0].String, v[1].String}})
		}
		return nil
	}); err != nil {
		return err
	}
	return apply(ctx, tx, writes)
}
