package server

import (
	"slices"
	"strings"
	"testing"
)

// TestNameTwins: routes with one method and path in several files state their
// folder, or the file where two stand in one folder (row RS-21).
func TestNameTwins(t *testing.T) {
	row := func(method, path, file string) routeRow {
		return routeRow{Method: &method, Path: &path, File: file}
	}
	rows := []routeRow{row("GET", "/health", "apps/a/x.ts"), row("GET", "/health", "apps/b/y.ts"), row("POST", "/health", "apps/b/y.ts"), row("GET", "/one", "apps/a/x.ts"), row("GET", "/one", "apps/a/z.ts"), row("GET", "/twice", "apps/a/x.ts"), row("GET", "/twice", "apps/a/x.ts"), row("GET", "/two", "apps/a/b/x.ts"), row("GET", "/two", "apps/a/c/x.ts")}
	placeTwins(rows, twins(rows), func(file string) string { return strings.Join(strings.Split(file, "/")[:2], "/") })
	var got []string
	for _, r := range rows {
		got = append(got, r.Place)
	}
	if want := []string{"apps/a", "apps/b", "", "x.ts", "z.ts", "", "", "b/x.ts", "c/x.ts"}; !slices.Equal(got, want) {
		t.Errorf("places %q, want %q", got, want)
	}
}
