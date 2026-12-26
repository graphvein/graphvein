package index_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
)

// caseFiles writes a case of the service-address-cases fixture beside its
// base files and gives what the index must say.
func caseFiles(t *testing.T, file string) (root string, want []string) {
	t.Helper()
	root = t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(filepath.Dir(file), "base"))); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	name, text := "", map[string]string{}
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if at, ok := strings.CutPrefix(strings.TrimSpace(line), "-- "); ok && strings.HasSuffix(at, " --") {
			name = strings.TrimSuffix(at, " --")
			text[name] = ""
		} else if name != "" {
			text[name] += line
		} else if line = strings.TrimSpace(line); line != "" && line[0] != '#' {
			want = append(want, line)
		}
	}
	for name, s := range text {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, want
}

// TestServiceAddressCases: who an address reaches (row SI-D5: the caller's
// Compose project, its namespace, the ports a file states, localhost) and
// when a code default is used at all.
func TestServiceAddressCases(t *testing.T) {
	list, _ := filepath.Glob("../../testdata/fixtures/service-address-cases/*.case")
	if len(list) < 60 {
		t.Fatalf("%d cases", len(list))
	}
	for _, file := range list {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".case"), func(t *testing.T) {
			root, want := caseFiles(t, file)
			s := open(t)
			emit(t, root, s, options(t))
			snapshot, err := s.Dump(context.Background(), "fixture")
			if err != nil {
				t.Fatal(err)
			}
			calls, diagnostics := map[string]contract.Node{}, []string{}
			for _, n := range snapshot.Nodes {
				if n.Kind == "client_call" {
					calls[fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)] = n
				}
			}
			to, confidence := map[string]string{}, map[string]float64{}
			for _, e := range snapshot.Edges {
				if e.Kind == "calls_route" {
					to[e.Source], confidence[e.Source] = e.Target, e.Confidence
				}
			}
			for _, d := range snapshot.Diagnostics {
				if d.Code == identity.AddressNotUsedCode {
					diagnostics = append(diagnostics, d.Message)
				}
			}
			reported := 0
			for _, line := range want {
				kind, rest, _ := strings.Cut(line, " ")
				if kind == "diagnostic" {
					reported++
					if !strings.Contains(strings.Join(diagnostics, "\n"), rest) {
						t.Errorf("no diagnostic %q in %q", rest, diagnostics)
					}
					continue
				}
				at, rest, _ := strings.Cut(rest, " ")
				n, ok := calls[at]
				if !ok {
					t.Errorf("no call at %s", at)
					continue
				}
				si, _ := n.Attributes["service_identity"].(map[string]any)
				route, external := to[n.Identity], fmt.Sprint(n.Attributes["external_host"])
				got := fmt.Sprintf("%s: route %q, external %v, %v", at, route, external, si)
				switch kind {
				case "link":
					folder, text, _ := strings.Cut(rest, " ")
					// Checked is only a call that spells the address and
					// rests on nothing else.
					band := 0.3
					if ids, _ := si["assumes"].([]any); si["row"] == "SI-D5" && len(ids) == 1 {
						band = 0.6
					}
					if confidence[n.Identity] != band {
						t.Errorf("%s: confidence %v, want %v", at, confidence[n.Identity], band)
					}
					if !strings.HasPrefix(route, "route:"+folder+"/") && !strings.Contains(route, folder+"/") || !strings.Contains(fmt.Sprint(si["assumption_texts"]), text) {
						t.Errorf("want %q, got %s", line, got)
					}
				case "none":
					if route != "" || external != "<nil>" || rest != "" && si["reason"] != rest {
						t.Errorf("want %q, got %s", line, got)
					}
				case "external":
					if external != rest {
						t.Errorf("want %q, got %s", line, got)
					}
				default:
					t.Errorf("unknown line %q", line)
				}
			}
			for _, d := range diagnostics {
				if reported == 0 && !strings.HasSuffix(d, "links no call: no call goes to it.") && !strings.Contains(d, "links no call: no route of ") {
					t.Errorf("diagnostic: %q", d)
				}
			}
		})
	}
}
