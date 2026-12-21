package python

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// auditedKeywords classifies every keyword of the audited SQLAlchemy
// constructors (testdata/sqlalchemy-audit, written by
// scripts/oracle/sqlalchemy_audit.py from SQLAlchemy 2.0.59 and 2.1.10) by
// what the model payload keeps: "value" (the reduced value) or "name" (the
// keyword name, value kind other). A keyword a new release adds fails the
// test until it is classified here, and the classification must match
// keepKeyword (ADR 0110, payload version 3).
var auditedKeywords = map[string]map[string]string{
	"mapped_column": classify("init repr default default_factory compare kw_only hash nullable primary_key deferred deferred_group deferred_raiseload use_existing_column name type_ autoincrement doc key index unique info onupdate insert_default server_default server_onupdate active_history quote system comment sort_order dataclass_metadata", ""),
	"Column": classify("name type_ default insert_default index unique nullable onupdate primary_key server_default server_onupdate key",
		"autoincrement doc info quote system comment insert_sentinel"),
	"relationship":         classify("argument secondary uselist collection_class primaryjoin secondaryjoin back_populates order_by backref overlaps post_update cascade viewonly init repr default default_factory compare kw_only hash lazy passive_deletes passive_updates active_history enable_typechecks foreign_keys remote_side join_depth comparator_factory single_parent innerjoin distinct_target_key load_on_pending query_class info omit_join sync_backref dataclass_metadata", ""),
	"ForeignKey":           classify("column use_alter name onupdate ondelete deferrable initially link_to_name match info comment", ""),
	"Table":                classify("name metadata schema quote quote_schema autoload_with autoload_replace keep_existing extend_existing resolve_fks include_columns implicit_returning comment info listeners prefixes", ""),
	"Index":                classify("unique", "name quote info"),
	"UniqueConstraint":     classify("name deferrable initially info", ""),
	"CheckConstraint":      classify("sqltext name deferrable initially table info", ""),
	"ForeignKeyConstraint": classify("columns refcolumns name onupdate ondelete deferrable initially use_alter link_to_name match table info comment", ""),
	"PrimaryKeyConstraint": classify("name deferrable initially info", ""),
	"Enum":                 classify("create_constraint create_type inherit_schema length metadata name native_enum omit_aliases quote schema sort_key_function validate_strings values_callable", ""),
	"String":               classify("length collation collation_schema", ""),
	"Numeric":              classify("precision scale decimal_return_scale asdecimal", ""),
	"DateTime":             classify("timezone", ""),
	"MetaData":             classify("schema quote_schema naming_convention info", ""),
}

// classify maps space-separated keyword lists to their payload class.
func classify(kept, named string) map[string]string {
	out := map[string]string{}
	for _, k := range strings.Fields(kept) {
		out[k] = "value"
	}
	for _, k := range strings.Fields(named) {
		out[k] = "name"
	}
	return out
}

func TestSQLAlchemyAudit(t *testing.T) {
	paths, err := filepath.Glob("testdata/sqlalchemy-audit/sqlalchemy-*.json")
	if err != nil || len(paths) != 2 {
		t.Fatalf("audit files: %v %v", paths, err)
	}
	audited := map[string]map[string]bool{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var audit struct {
			Constructors map[string][]struct{ Name, Kind string } `json:"constructors"`
		}
		if err := json.Unmarshal(data, &audit); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for ctor, params := range audit.Constructors {
			if audited[ctor] == nil {
				audited[ctor] = map[string]bool{}
			}
			for _, param := range params {
				if strings.HasPrefix(param.Name, "_") || param.Kind != "keyword" && param.Kind != "positional_or_keyword" {
					continue
				}
				audited[ctor][param.Name] = true
			}
		}
	}
	for ctor, names := range audited {
		classes, ok := auditedKeywords[ctor]
		if !ok {
			t.Errorf("audited constructor %s has no classification", ctor)
			continue
		}
		var missing, extra []string
		for name := range names {
			if _, ok := classes[name]; !ok {
				missing = append(missing, name)
			}
		}
		for name, class := range classes {
			if !names[name] {
				extra = append(extra, name)
			}
			if got := keepKeyword(ctor, name); got != (class == "value") {
				t.Errorf("%s(%s=): keepKeyword %v, classified %s", ctor, name, got, class)
			}
		}
		sort.Strings(missing)
		sort.Strings(extra)
		if len(missing) > 0 {
			t.Errorf("%s: audited keywords not classified: %v", ctor, missing)
		}
		if len(extra) > 0 {
			t.Errorf("%s: classified keywords not in the audit: %v", ctor, extra)
		}
	}
	for ctor := range auditedKeywords {
		if audited[ctor] == nil {
			t.Errorf("classification for %s, which no audit lists", ctor)
		}
	}
}
