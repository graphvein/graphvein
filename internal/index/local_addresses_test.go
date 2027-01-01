package index_test

import (
	"slices"
	"testing"
)

// TestLocalAddresses indexes the client-local-addresses fixture (row NR-1).
func TestLocalAddresses(t *testing.T) {
	got := fixtureLines(t, "client-local-addresses", []string{"client_call", "calls_route"}, nil)
	const either, path = "client_call:calls.ts#either.GET%20saved%3F%27%2Ft212l%27%3Apixel", "client_call:calls.ts#path.GET%20%27%2Fdata%3Ax%2Ft212l%27"
	if want := []string{either, path, "calls_route: " + either + " -> route:server.ts#GET%20%2F%3Aname"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
