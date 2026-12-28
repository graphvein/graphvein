package changes

import (
	"encoding/json"
	"reflect"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// A function of the migrations stands where its current body is written (row
// SB-F1), so a migration that replaces it gives it another place and with it
// another identity. It is the same function: joinReplaced compares both under
// the identity of the head, and the records that only follow the new identity
// are no change (row C24).
func joinReplaced(set store.ChangeSet) store.ChangeSet {
	type function struct{ set, name, created string }
	before, after := map[function][]int{}, map[function][]int{}
	for i, rc := range set.Changes {
		if rc.Record != store.RecordNode || (rc.Before == nil) == (rc.After == nil) {
			continue
		}
		to, raw := before, rc.Before
		if raw == nil {
			to, raw = after, rc.After
		}
		var n contract.Node
		if json.Unmarshal(raw, &n) != nil || n.Kind != "db_function" {
			continue
		}
		dir, _ := n.Attributes["set"].(string)
		// An index without the attribute has the creation as the place.
		created := n.File
		if at, ok := n.Attributes["created"].(map[string]any); ok {
			created, _ = at["file"].(string)
		}
		f := function{dir, n.QualifiedName, created}
		to[f] = append(to[f], i)
	}
	same := map[string]string{}
	for f, old := range before {
		if now := after[f]; len(old) == 1 && len(now) == 1 {
			same[set.Changes[old[0]].Key] = set.Changes[now[0]].Key
		}
	}
	if len(same) == 0 {
		return set
	}
	type key struct{ record, key string }
	at := map[key]int{}
	var list []store.RecordChange
	for _, rc := range set.Changes {
		rc = renamed(rc, same)
		k := key{rc.Record, rc.Key}
		i, ok := at[k]
		if !ok {
			at[k] = len(list)
			list = append(list, rc)
			continue
		}
		if list[i].Before == nil {
			list[i].Before = rc.Before
		}
		if list[i].After == nil {
			list[i].After = rc.After
		}
	}
	out := set
	out.Changes = nil
	for _, rc := range list {
		if rc.Before == nil || rc.After == nil || !equalJSON(rc.Before, rc.After) {
			out.Changes = append(out.Changes, rc)
		}
	}
	return out
}

// renamed gives a record of the base the identities of the head.
func renamed(rc store.RecordChange, same map[string]string) store.RecordChange {
	if rc.Before == nil {
		return rc
	}
	switch rc.Record {
	case store.RecordNode:
		if to, ok := same[rc.Key]; ok {
			rc.Key, rc.Before = to, withFields(rc.Before, map[string]string{"identity": to})
		}
	case store.RecordEdge:
		kind, source, target, err := store.ParseEdgeKey(rc.Key)
		if err != nil {
			return rc
		}
		s, bySource := same[source]
		t, byTarget := same[target]
		if !bySource && !byTarget {
			return rc
		}
		fields := map[string]string{}
		if bySource {
			source, fields["source"] = s, s
		}
		if byTarget {
			target, fields["target"] = t, t
		}
		rc.Key, rc.Before = store.EdgeKey(kind, source, target), withFields(rc.Before, fields)
	}
	return rc
}

func withFields(raw json.RawMessage, fields map[string]string) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	for k, v := range fields {
		m[k], _ = json.Marshal(v)
	}
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

func equalJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
