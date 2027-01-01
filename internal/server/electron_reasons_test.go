package server

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestChannelReasons checks the sentences that name a place.
func TestChannelReasons(t *testing.T) {
	for _, c := range []struct {
		status string
		attrs  map[string]any
		want   string
	}{
		{"not_let_through", map[string]any{"preload": "src/preload.ts", "condition_at": "src/preload.ts:12"}, "The preload script doesn't let this channel through (src/preload.ts:12)"},
		{"not_let_through", map[string]any{"preload": "src/preload.ts", "condition_at": "src/transport.ts:27"}, "A condition on the way doesn't let this channel through (src/transport.ts:27)"},
		{"bridge_unread", map[string]any{"preload": "src/preload.ts", "condition_at": "src/preload.ts:12"}, "The preload script has a condition for this channel that Graphvein did not read (src/preload.ts:12)"},
		{"bridge_unread", map[string]any{"condition_at": "src/transport.ts:27"}, "A condition on the way may not let this channel through (src/transport.ts:27)"},
		{"bridge_unread", map[string]any{"preload": "src/preload.ts"}, "Graphvein did not read which message this function of the preload script sends"},
		{"handler_unread", map[string]any{"direction": "to_window", "unread_at": "src/main.ts:3"}, "A listener may be added at src/main.ts:3, which Graphvein can't follow"},
		{"handler_unread", map[string]any{"unread_at": "src/bus.ts:12"}, "A handler may be registered at src/bus.ts:12, which Graphvein can't follow"},
		{"unmatched", map[string]any{"direction": "to_window"}, "Graphvein found no listener for this channel"},
		{"unmatched", map[string]any{}, "Graphvein found no handler for this channel"},
		{"ambiguous", map[string]any{"direction": "to_window", "method": "send", "candidates": []any{"ipc_command:a.ts#x", "ipc_command:a.ts#y"}}, "This app has several listeners for this channel in one file, and only one of them is added"},
		{"ambiguous", map[string]any{"direction": "to_window", "method": "send", "candidates": []any{"ipc_command:a.ts#x", "ipc_command:b.ts#y"}}, "Several files of this app listen to this channel"},
	} {
		got := channelReasons(contract.Node{Attributes: c.attrs}, c.status)
		if len(got) != 1 || got[0].Text != c.want {
			t.Errorf("%s: %+v, want %q", c.status, got, c.want)
		}
	}
}
