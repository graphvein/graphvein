package index

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// checkStore is an index that holds files only.
type checkStore struct {
	store.Store
	run   string
	files []contract.File
}

func (s *checkStore) Runs(context.Context, string) ([]store.Run, error) {
	return []store.Run{{ID: s.run, FinishedAt: "2026-11-03T14:32:05Z"}}, nil
}

func (s *checkStore) Files(context.Context, string) ([]contract.File, error) { return s.files, nil }

func (s *checkStore) FileHashes(context.Context, string) (map[string]string, error) {
	out := map[string]string{}
	for _, f := range s.files {
		out[f.Path] = f.ContentHash
	}
	return out, nil
}

// checkedTree is a folder with an index of it, its files a minute old. reads
// gives the files read since it was last called, in order.
func checkedTree(t *testing.T, files map[string]string) (root string, s *checkStore, reads func() []string) {
	t.Helper()
	root = t.TempDir()
	for p, text := range files {
		writeOld(t, filepath.Join(root, p), text)
	}
	scanned, err := scan.Walk(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	s = &checkStore{run: "first"}
	for _, f := range scanned.Files {
		s.files = append(s.files, f.Record)
	}
	var mu sync.Mutex
	var seen []string
	contentHash = func(n scan.Name) (string, error) {
		mu.Lock()
		seen = append(seen, n.Path)
		mu.Unlock()
		return n.ContentHash()
	}
	t.Cleanup(func() { contentHash = scan.Name.ContentHash })
	return root, s, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := seen
		seen = nil
		slices.Sort(out)
		return out
	}
}

func writeOld(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

// settle makes the known files old enough to be trusted, as time does.
func (c *FileCheck) settle(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		n := scan.Name{Path: p, Full: filepath.Join(root, p)}
		info, err := n.Stat()
		if err != nil {
			t.Fatal(err)
		}
		hash, err := n.ContentHash()
		if err != nil {
			t.Fatal(err)
		}
		c.known[p] = knownFile{stampOf(info), hash}
	}
}

func mustChanged(t *testing.T, c *FileCheck, root string, s store.Store, want ...string) {
	t.Helper()
	got, _, err := c.Changed(context.Background(), root, "r", s)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("changed %v (%v), want %v", got, err, want)
	}
}

// TestFileCheckRemembers: a file is read again only when its folder tells of
// a change, or when the last change was too close to its reading.
func TestFileCheckRemembers(t *testing.T) {
	root, s, reads := checkedTree(t, map[string]string{"a.go": "package a\n", "b.go": "package b\n", "c.go": "package c\n", "logo.png": "\x00\x01"})
	c := NewFileCheck()
	mustChanged(t, c, root, s)
	if got := reads(); len(got) != 4 {
		t.Fatalf("the first check read %v", got)
	}
	all := []string{"a.go", "b.go", "c.go", "logo.png"}
	c.settle(t, root, all...)
	mustChanged(t, c, root, s)
	if got := reads(); len(got) != 0 {
		t.Fatalf("nothing changed, but %v were read", got)
	}
	// Another content of the same size, at a time of now.
	if err := os.WriteFile(filepath.Join(root, "b.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustChanged(t, c, root, s, "b.go")
	if got := reads(); !slices.Equal(got, []string{"b.go"}) {
		t.Fatalf("read %v", got)
	}
	// Changed so shortly ago that a further change could look the same.
	mustChanged(t, c, root, s, "b.go")
	if got := reads(); !slices.Equal(got, []string{"b.go"}) {
		t.Fatalf("a file changed a moment ago: read %v", got)
	}
	writeOld(t, filepath.Join(root, "b.go"), "package b\n")
	c.settle(t, root, all...)
	mustChanged(t, c, root, s)
	reads()
	// Same size, and the old time set back.
	if changeOf(mustStat(t, root, "c.go")) != (changeID{}) {
		at := mustStat(t, root, "c.go").ModTime()
		if err := os.WriteFile(filepath.Join(root, "c.go"), []byte("package y\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(root, "c.go"), at, at); err != nil {
			t.Fatal(err)
		}
		mustChanged(t, c, root, s, "c.go")
		writeOld(t, filepath.Join(root, "c.go"), "package c\n")
	}
	// Gone and new files; a gone one is forgotten.
	if err := os.Remove(filepath.Join(root, "a.go")); err != nil {
		t.Fatal(err)
	}
	writeOld(t, filepath.Join(root, "d.go"), "package d\n")
	mustChanged(t, c, root, s, "a.go", "d.go")
	if _, ok := c.known["a.go"]; ok {
		t.Error("a file that is gone is still known")
	}
}

func mustStat(t *testing.T, root, p string) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(filepath.Join(root, p))
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// TestFileCheckGoesOn: a check that was stopped keeps what it read, says while
// it runs what it has found, and starts with the files that most likely
// changed.
func TestFileCheckGoesOn(t *testing.T) {
	files := map[string]string{}
	for i := range 2 * sortFrom {
		files[strings.Repeat("f", 1+i/26/26)+string(rune('a'+i/26%26))+string(rune('a'+i%26))+".go"] = "package f\n"
	}
	files["zz.go"] = "package z\n"
	files["crlf.go"] = "package c\r\n"
	root, s, _ := checkedTree(t, files)
	// The checkout has the line ends of another system than the index had.
	writeOld(t, filepath.Join(root, "crlf.go"), "package c\n")
	writeOld(t, filepath.Join(root, "zz.go"), "package longer\n")
	writeOld(t, filepath.Join(root, "zznew.go"), "package n\n")
	s.files = append(s.files, contract.File{Path: "gone.go", ContentHash: "h"})

	ctx, stop := context.WithCancel(context.Background())
	c := NewFileCheck()
	var mu sync.Mutex
	var order []string
	gate := make(chan struct{})
	contentHash = func(n scan.Name) (string, error) {
		mu.Lock()
		order = append(order, n.Path)
		// zz.go is among the first, but its worker may be slow to begin.
		late := len(order) > 200 && n.Path != "zz.go"
		mu.Unlock()
		if late {
			<-gate
		}
		return n.ContentHash()
	}
	done := make(chan error)
	go func() {
		_, _, err := c.Changed(ctx, root, "r", s)
		done <- err
	}()
	var p CheckProgress
	for deadline := time.Now().Add(20 * time.Second); p.Checked < 200 || !slices.Contains(p.Changed, "zz.go"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("progress %+v", p)
		}
		p, _ = c.Progress()
	}
	slices.Sort(p.Changed)
	if p.Total != len(files)+1 || p.Run != "first" || !reflect.DeepEqual(p.Changed, []string{"gone.go", "zz.go", "zznew.go"}) {
		t.Fatalf("after 200 files: %d of %d, run %q, changed %v", p.Checked, p.Total, p.Run, p.Changed)
	}
	stop()
	close(gate)
	if err := <-done; err != context.Canceled {
		t.Fatalf("a stopped check: %v", err)
	}
	if _, ok := c.Progress(); ok {
		t.Error("a stopped check still runs")
	}
	kept := len(c.known)
	if kept == 0 && changeOf(mustStat(t, root, "zz.go")) == (changeID{}) {
		t.Fatal("a stopped check kept nothing")
	}
	// Where the system tells of every change, these files are too new to be
	// kept; make them old.
	c.settle(t, root, order[:200]...)
	mu.Lock()
	order = nil
	mu.Unlock()
	mustChanged(t, c, root, s, "gone.go", "zz.go", "zznew.go")
	if len(order) > len(files)+1-200 {
		t.Errorf("the next check read %d of %d files again", len(order), len(files)+1)
	}
}

// TestFileCheckReadsTheRunMeanwhile: files compared while an index run commits
// are held against that run.
func TestFileCheckReadsTheRunMeanwhile(t *testing.T) {
	root, s, _ := checkedTree(t, map[string]string{"a.go": "package a\n"})
	writeOld(t, filepath.Join(root, "a.go"), "package b\n")
	read := contentHash
	contentHash = func(n scan.Name) (string, error) {
		h, err := read(n)
		s.run, s.files[0].ContentHash = "second", h
		return h, err
	}
	mustChanged(t, NewFileCheck(), root, s)
}

// TestFileCheckAgreesWithTheRun: names and hashes are those of the scan.
func TestFileCheckAgreesWithTheRun(t *testing.T) {
	root, s, _ := checkedTree(t, map[string]string{"a.go": "a\r\nb\rc\n", ".gitignore": "x.go\n", "x.go": "x", "latin.txt": "caf\xe9", "nul.rs": "// \x00\n", "nul.go": "// \x00\n"})
	mustChanged(t, NewFileCheck(), root, s)
	var paths []string
	for _, f := range s.files {
		paths = append(paths, f.Path)
	}
	if !bytes.Equal([]byte(strings.Join(paths, " ")), []byte(".gitignore a.go nul.rs")) {
		t.Fatalf("the scan read %v", paths)
	}
}

// TestFileCheckLeavesTheDisk: while something more urgent reads, files are read
// one at a time, and all of them in the end.
func TestFileCheckLeavesTheDisk(t *testing.T) {
	files := map[string]string{}
	for i := range 60 {
		files[string(rune('a'+i%26))+string(rune('a'+i/26))+".go"] = "package a\n"
	}
	root, s, _ := checkedTree(t, files)
	c := NewFileCheck()
	var read, open, most atomic.Int64
	c.Busy = func() bool { return read.Load() < 30 }
	contentHash = func(n scan.Name) (string, error) {
		now := open.Add(1)
		defer open.Add(-1)
		if read.Add(1) < 30 {
			most.Store(max(most.Load(), now))
		}
		time.Sleep(time.Millisecond)
		return n.ContentHash()
	}
	mustChanged(t, c, root, s)
	if read.Load() != 60 || most.Load() != 1 {
		t.Fatalf("%d files read, %d at once while busy", read.Load(), most.Load())
	}
}
