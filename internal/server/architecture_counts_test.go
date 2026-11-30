package server

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestArchitectureWrapperCountsByKind checks the per-kind split of a
// component's wrapper calls (T096 B): the client calls plus the client
// wrapper calls of the components add up to the endpoints answer's
// calls.total for HTTP in production scope, and the IPC ones to the Tauri
// total, which is what the Overview and the map say next to each other.
func TestArchitectureWrapperCountsByKind(t *testing.T) {
	call := func(kind, name, status string, extra map[string]any) contract.Node {
		attrs := map[string]any{"status": status}
		for k, v := range extra {
			attrs[k] = v
		}
		return contract.Node{Type: "node", Kind: kind, Identity: kind + ":web/a.ts#" + name, Name: name, File: "web/a.ts", Attributes: attrs}
	}
	clients := []contract.Node{
		call("client_call", "linked", "linked", nil),
		call("client_call", "dynamic", "dynamic", nil),
		call("client_call", "wrap1", "wrapper", nil),
		call("client_call", "wrap2", "wrapper", nil),
		call("client_call", "test", "wrapper", map[string]any{"scope": "test"}),
	}
	ipc := []contract.Node{
		call("ipc_call", "invoke", "linked", nil),
		call("ipc_call", "wrap", "wrapper", nil),
	}
	c := &archComponent{Directory: "web", State: componentRead}
	m := &archModel{
		components:  map[string]*archComponent{"web": c},
		fileOf:      map[string]string{"web/a.ts": "web"},
		nodesByKind: map[string][]contract.Node{"client_call": clients, "ipc_call": ipc},
	}
	m.kinds(c, nil)
	want := archCounts{ClientCalls: 2, IPCCalls: 1, WrapperCalls: 3, ClientWrapperCalls: 2, IPCWrapperCalls: 1}
	if c.Counts != want {
		t.Fatalf("counts = %+v, want %+v", c.Counts, want)
	}
	roots := newRootFinder(map[string]string{"web/a.ts": "h"})
	if got := countCoverage(nil, clients, nil, scopeProduction, nil, roots).Calls.Total; got != c.Counts.ClientCalls+c.Counts.ClientWrapperCalls {
		t.Errorf("HTTP calls.total = %d, want client_calls + client_wrapper_calls = %d", got, c.Counts.ClientCalls+c.Counts.ClientWrapperCalls)
	}
	if got := countCoverage(nil, ipc, nil, scopeProduction, nil, roots).Calls.Total; got != c.Counts.IPCCalls+c.Counts.IPCWrapperCalls {
		t.Errorf("Tauri calls.total = %d, want ipc_calls + ipc_wrapper_calls = %d", got, c.Counts.IPCCalls+c.Counts.IPCWrapperCalls)
	}
}
