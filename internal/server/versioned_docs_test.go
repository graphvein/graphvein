package server

import (
	"reflect"
	"strings"
	"testing"
)

// TestVersionedDocsAssumed checks the caller reason of a call in a
// versioned documentation copy (T096 D, row VD-L1):
// versioned_docs_assumed, naming the copy, on a linked call and on a
// call of another status with a stored link, never on a call without a
// link.
func TestVersionedDocsAssumed(t *testing.T) {
	copyAttr := map[string]any{"layout": "docusaurus", "folder": "docs/versioned_docs/version-1.9.0", "version": "1.9.0"}
	linked := callReasons(httpTransport, clientCall(map[string]any{"status": "linked", "versioned_docs": copyAttr}), true)
	if got := codes(linked); !reflect.DeepEqual(got, [][2]string{{"versioned_docs_assumed", "versioned_docs"}}) || !strings.Contains(linked[0].Text, "docs/versioned_docs/version-1.9.0 for version 1.9.0") {
		t.Errorf("linked: %v %v", got, linked)
	}
	ambiguous := codes(callReasons(httpTransport, clientCall(map[string]any{"status": "ambiguous", "versioned_docs": copyAttr, "paths": []any{entry(nil, "dynamic")}}), true))
	if len(ambiguous) < 2 || ambiguous[len(ambiguous)-1] != [2]string{"versioned_docs_assumed", "versioned_docs"} {
		t.Errorf("a stored link on another status: %v", ambiguous)
	}
	unlinked := codes(callReasons(httpTransport, clientCall(map[string]any{"status": "dynamic", "versioned_docs": copyAttr, "paths": []any{entry(nil, "dynamic")}}), false))
	for _, c := range unlinked {
		if c[0] == "versioned_docs_assumed" {
			t.Errorf("a call without a link: %v", unlinked)
		}
	}
}
