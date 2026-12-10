package entry

import (
	"slices"
	"testing"
)

// withFamilies runs f with an empty family registry and restores the
// previous one afterwards, so the test does not depend on which families
// this build merged.
func withFamilies(t *testing.T, f func()) {
	t.Helper()
	familyMu.Lock()
	saved := familyTransports
	familyTransports = map[string]map[string]bool{}
	familyMu.Unlock()
	savedRead := familyRead.Swap(nil)
	savedOverride := transportsRead.Swap(nil)
	defer func() {
		familyMu.Lock()
		familyTransports = saved
		familyMu.Unlock()
		familyRead.Store(savedRead)
		transportsRead.Store(savedOverride)
	}()
	f()
}

// TestMarkTransportRead checks the transport switch in both states: while
// no family registers, neither transport is read (the views answer not
// extracted); a family's MarkTransportRead turns its transports on, and
// SetTransportsRead overrides the registry in either direction and
// restores it.
func TestMarkTransportRead(t *testing.T) {
	withFamilies(t, func() {
		for _, tr := range []string{TransportCLI, TransportMCP} {
			if TransportRead(tr) {
				t.Errorf("%s read with no family registered", tr)
			}
			if got := TransportFamilies(tr); len(got) != 0 {
				t.Errorf("%s families %v with none registered", tr, got)
			}
		}
		restore := SetTransportsRead(TransportCLI)
		if !TransportRead(TransportCLI) || TransportRead(TransportMCP) {
			t.Error("SetTransportsRead(cli) did not mark exactly cli")
		}
		restore()
		if TransportRead(TransportCLI) {
			t.Error("restore left cli read")
		}

		MarkTransportRead("go", TransportCLI, TransportMCP)
		MarkTransportRead("rust", TransportCLI)
		if !TransportRead(TransportCLI) || !TransportRead(TransportMCP) {
			t.Error("registered transports not read")
		}
		if got := TransportFamilies(TransportCLI); !slices.Equal(got, []string{"go", "rust"}) {
			t.Errorf("cli families %v", got)
		}
		if got := TransportFamilies(TransportMCP); !slices.Equal(got, []string{"go"}) {
			t.Errorf("mcp families %v", got)
		}
		// A test can still hide a registered transport.
		restore = SetTransportsRead()
		if TransportRead(TransportCLI) || TransportRead(TransportMCP) {
			t.Error("SetTransportsRead() did not hide the registered transports")
		}
		restore()
		if !TransportRead(TransportCLI) {
			t.Error("restore did not return to the registry")
		}

		defer func() {
			if recover() == nil {
				t.Error("an unknown transport did not panic")
			}
		}()
		MarkTransportRead("go", "http")
	})
}

// TestTransportReadIn is the per-repository answer (rows EF-30, EF-36):
// with only Go merged, a repository with Go code reads both transports
// and names its other languages' families as not read; one with only
// TypeScript, Python or Rust code reads neither; the override decides
// alone.
func TestTransportReadIn(t *testing.T) {
	withFamilies(t, func() {
		MarkTransportRead("go", TransportCLI, TransportMCP)
		for _, tc := range []struct {
			langs  []string
			read   bool
			unread []string
		}{
			{[]string{"go"}, true, nil},
			{[]string{"go", "markdown", "yaml"}, true, nil},
			{[]string{"go", "tsx", "python"}, true, []string{"python", "typescript"}},
			{[]string{"go", "rust", "javascript"}, true, []string{"rust", "typescript"}},
			{[]string{"typescript"}, false, nil},
			{[]string{"python", "rust", "javascript"}, false, nil},
			{[]string{"java"}, false, nil},
			{nil, false, nil},
		} {
			langs := map[string]bool{}
			for _, l := range tc.langs {
				langs[l] = true
			}
			for _, tr := range []string{TransportCLI, TransportMCP} {
				read, unread := TransportReadIn(tr, langs)
				if read != tc.read || !slices.Equal(unread, tc.unread) {
					t.Errorf("%s in %v: read %v unread %v, want %v %v", tr, tc.langs, read, unread, tc.read, tc.unread)
				}
			}
		}
		restore := SetTransportsRead(TransportCLI)
		if read, unread := TransportReadIn(TransportCLI, map[string]bool{"python": true}); !read || unread != nil {
			t.Errorf("override: read %v unread %v", read, unread)
		}
		if read, _ := TransportReadIn(TransportMCP, map[string]bool{"go": true}); read {
			t.Error("override did not hide mcp")
		}
		restore()
	})
}

// TestGoFamilyMarked checks that the merged Go family declares both
// transports read (ADR 0103 Revision 4).
func TestGoFamilyMarked(t *testing.T) {
	for _, tr := range []string{TransportCLI, TransportMCP} {
		if got := TransportFamilies(tr); !slices.Contains(got, "go") {
			t.Errorf("%s families %v, want go among them", tr, got)
		}
	}
}
