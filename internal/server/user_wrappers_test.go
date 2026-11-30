package server

import (
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
)

// TestSettingsClientWrappers checks that GET /api/v0/config lists the
// clients.wrappers declarations read-only (ADR 0097): valid ones with
// their rule and line, ignored ones with the reason, in file order; and
// that an edit changing only the declarations needs a re-index.
func TestSettingsClientWrappers(t *testing.T) {
	text := "version: 1\nclients:\n  wrappers:\n    - {module: web/api.ts, function: fetchData, url: 0, method: {argument: 1, property: method, default: GET}}\n    - {module: web/api.ts}\n"
	ss := newSettingsServer(t, text)
	doc := ss.get("")
	if len(doc.ClientWrappers) != 2 {
		t.Fatalf("client wrappers %+v", doc.ClientWrappers)
	}
	first, second := doc.ClientWrappers[0], doc.ClientWrappers[1]
	want := &config.ClientWrapper{Module: "web/api.ts", Function: "fetchData", URL: config.WrapperArgument{Argument: 0}, Method: config.WrapperMethod{Argument: &config.WrapperArgument{Argument: 1, Property: "method"}, Default: "GET"}}
	if first.Line != 4 || first.Problem != nil || !reflect.DeepEqual(first.Declaration, want) {
		t.Errorf("first %+v %+v", first, first.Declaration)
	}
	if second.Line != 5 || second.Declaration != nil || second.Problem == nil || !strings.Contains(*second.Problem, "missing function") {
		t.Errorf("second %+v", second)
	}
	if empty := newSettingsServer(t, "version: 1\n").get(""); empty.ClientWrappers == nil || len(empty.ClientWrappers) != 0 {
		t.Errorf("no declaration: %+v", empty.ClientWrappers)
	}
	if !config.WrappersChanged([]byte(text), []byte("version: 1\n")) || config.WrappersChanged([]byte(text), []byte("# c\n"+text)) {
		t.Error("WrappersChanged")
	}
}

// TestWrapperAssumed checks the caller reason of a call through a
// user-declared wrapper (row UD-L1): wrapper_assumed, naming the
// declaration, after the other reasons, whatever the status.
func TestWrapperAssumed(t *testing.T) {
	declared := map[string]any{"module": "web/api.ts", "function": "fetchData"}
	linked := callReasons(httpTransport, clientCall(map[string]any{"status": "linked", "declared_wrapper": declared}), true)
	if got := codes(linked); !reflect.DeepEqual(got, [][2]string{{"wrapper_assumed", "user_declared_wrapper"}}) || !strings.Contains(linked[0].Text, "fetchData (web/api.ts)") {
		t.Errorf("linked: %v %v", got, linked)
	}
	dynamic := codes(callReasons(httpTransport, clientCall(map[string]any{"status": "dynamic", "declared_wrapper": declared, "paths": []any{entry(nil, "dynamic")}}), false))
	if len(dynamic) < 2 || dynamic[len(dynamic)-1] != [2]string{"wrapper_assumed", "user_declared_wrapper"} {
		t.Errorf("dynamic: %v", dynamic)
	}
	if got := codes(callReasons(httpTransport, clientCall(map[string]any{"status": "linked"}), true)); len(got) != 0 {
		t.Errorf("an ordinary call: %v", got)
	}
}
