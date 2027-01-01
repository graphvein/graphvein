// Package outside reads what an index run reads beside its scan: files that
// an ignore rule or a default name leaves out but that decide a fact (a local
// env file, a cargo configuration, vendor/modules.txt), and whether a path
// exists. Every such read of a run goes through this package, which notes it,
// so that the next run can tell whether anything it would read has changed
// (ADR 0149, part 3). A test (internal/index) keeps other reads out of the
// passes.
//
// Paths are relative to the root and use slashes.
package outside

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

// The ways of reading.
const (
	opLstat = "lstat"
	opStat  = "stat"
	opFile  = "file"
	opDir   = "dir"
)

// Probe is one read.
type Probe struct {
	Op   string `json:"op"`
	Path string `json:"path"`
}

// File is the probe of ReadFile.
func File(p string) Probe { return Probe{opFile, p} }

// Recorder notes the reads of one run.
type Recorder struct {
	root string
	mu   sync.Mutex
	seen map[Probe]string
}

var (
	mu     sync.RWMutex
	active = map[string][]*Recorder{}
)

// Record notes every read below root until Stop. Runs of the same root side
// by side note each other's reads too, which only makes them read more.
func Record(root string) *Recorder {
	r := &Recorder{root: filepath.Clean(root), seen: map[Probe]string{}}
	mu.Lock()
	defer mu.Unlock()
	active[r.root] = append(active[r.root], r)
	return r
}

// Stop ends the recording. It may be called more than once.
func (r *Recorder) Stop() {
	mu.Lock()
	defer mu.Unlock()
	rest := slices.DeleteFunc(slices.Clone(active[r.root]), func(x *Recorder) bool { return x == r })
	if len(rest) == 0 {
		delete(active, r.root)
		return
	}
	active[r.root] = rest
}

// Probes are the noted reads in a fixed order, with the digest of what they
// gave.
func (r *Recorder) Probes() ([]Probe, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	probes := make([]Probe, 0, len(r.seen))
	for p := range r.seen {
		probes = append(probes, p)
	}
	sort.Slice(probes, func(i, j int) bool {
		if probes[i].Path != probes[j].Path {
			return probes[i].Path < probes[j].Path
		}
		return probes[i].Op < probes[j].Op
	})
	return probes, digest(probes, func(p Probe) string { return r.seen[p] })
}

// Digest reads every probe again and returns the digest of what they give
// now: that of Probes while nothing has changed.
func Digest(root string, probes []Probe) string {
	return digest(probes, func(p Probe) string { return read(root, p) })
}

func digest(probes []Probe, sum func(Probe) string) string {
	h := sha256.New()
	for _, p := range probes {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00", p.Op, p.Path, sum(p))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func read(root string, p Probe) string {
	full := place(root, p.Path)
	switch p.Op {
	case opLstat:
		return infoSum(os.Lstat(full))
	case opStat:
		return infoSum(os.Stat(full))
	case opFile:
		return fileSum(os.ReadFile(full))
	case opDir:
		return dirSum(os.ReadDir(full))
	}
	return "unknown"
}

func place(root, p string) string { return filepath.Join(root, filepath.FromSlash(p)) }

func note(root, op, p, sum string) {
	mu.RLock()
	defer mu.RUnlock()
	for _, r := range active[filepath.Clean(root)] {
		r.mu.Lock()
		at := Probe{op, p}
		if old, ok := r.seen[at]; ok && old != sum {
			// It changed during the run: no later read gives both.
			sum = "changed"
		}
		r.seen[at] = sum
		r.mu.Unlock()
	}
}

func failed(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "absent"
	}
	return "failed"
}

func infoSum(info fs.FileInfo, err error) string {
	switch {
	case err != nil:
		return failed(err)
	case info.Mode().IsRegular():
		return fmt.Sprintf("file %d", info.Size())
	}
	// The size of a folder changes with its entries.
	return info.Mode().Type().String()
}

func fileSum(data []byte, err error) string {
	if err != nil {
		return failed(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func dirSum(entries []fs.DirEntry, err error) string {
	if err != nil {
		return failed(err)
	}
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Name() + "\x00" + e.Type().String() + "\x00")
	}
	return fileSum([]byte(b.String()), nil)
}

// Lstat is os.Lstat of p below root.
func Lstat(root, p string) (fs.FileInfo, error) {
	info, err := os.Lstat(place(root, p))
	note(root, opLstat, p, infoSum(info, err))
	return info, err
}

// Stat is os.Stat of p below root.
func Stat(root, p string) (fs.FileInfo, error) {
	info, err := os.Stat(place(root, p))
	note(root, opStat, p, infoSum(info, err))
	return info, err
}

// ReadFile is os.ReadFile of p below root.
func ReadFile(root, p string) ([]byte, error) {
	data, err := os.ReadFile(place(root, p))
	note(root, opFile, p, fileSum(data, err))
	return data, err
}

// ReadDir is os.ReadDir of p below root.
func ReadDir(root, p string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(place(root, p))
	note(root, opDir, p, dirSum(entries, err))
	return entries, err
}
