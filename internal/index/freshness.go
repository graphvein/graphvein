package index

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// Freshness includes added, modified and deleted files, using the same ignore rules.
func Freshness(ctx context.Context, root, repo string, s store.Store) ([]string, error) {
	changed, _, err := FreshnessWithHashes(ctx, root, repo, s)
	return changed, err
}

// FreshnessWithHashes also returns the stored hash of every indexed file, which
// IDE presentation compares with current source. Indexed hashes come from file
// records, including external snapshots without file nodes, and are read from
// the files table's hash column rather than by decoding the whole graph.
func FreshnessWithHashes(ctx context.Context, root, repo string, s store.Store) ([]string, map[string]string, error) {
	return NewFileCheck().Changed(ctx, root, repo, s)
}

// racy is how close to its reading a change of a file may be to go unseen: the
// file system may give both the same time. FAT counts in steps of 2 s.
const racy = 2 * time.Second

// FileCheck compares the files of one checkout with an index, for a program
// that does it again and again. It remembers the hash of every file it read,
// for as long as it lives, and reads a file again when its size or one of its
// times differs, or was too recent when it was read (Git's index works the
// same way). It never knows a file it hasn't read itself, so the first check
// compares every content.
type FileCheck struct {
	// slot holds the running check: checks of one folder wait for each other
	// instead of reading the same files side by side.
	slot chan struct{}
	// Busy, when set, says that something more urgent reads the disk; then one
	// file is read at a time.
	Busy func() bool

	mu    sync.Mutex
	known map[string]knownFile
	now   *CheckProgress
}

// NewFileCheck returns a check that knows no file yet.
func NewFileCheck() *FileCheck {
	return &FileCheck{slot: make(chan struct{}, 1), known: map[string]knownFile{}}
}

// CheckProgress is a running check.
type CheckProgress struct {
	Started time.Time
	// Run is the index run the files are compared with, "" for none.
	Run string
	// Checked of Total files are compared; Total is 0 until the names are read.
	Checked, Total int
	// Changed are the changed files found so far, in no order.
	Changed []string
	old     map[string]string
}

// Progress is the running check; ok is false when none runs.
func (c *FileCheck) Progress() (p CheckProgress, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now == nil {
		return CheckProgress{}, false
	}
	p = *c.now
	p.Changed = slices.Clone(p.Changed)
	return p, true
}

// stamp is what a file's folder says of its content.
type stamp struct {
	size     int64
	modified time.Time
	// change identifies the file's last change of any kind where the system
	// tells (changeOf).
	change changeID
}

type knownFile struct {
	stamp
	// hash is "" for a file that is left out for its content.
	hash string
}

func stampOf(info fs.FileInfo) stamp {
	return stamp{info.Size(), info.ModTime(), changeOf(info)}
}

func (s stamp) equal(o stamp) bool {
	return s.size == o.size && s.modified.Equal(o.modified) && s.change == o.change
}

// Changed returns the sorted paths of the files that are new, changed or gone
// since the last run of repo, and the stored hashes. It waits for a check that
// is running. Files read before ctx ends stay known.
func (c *FileCheck) Changed(ctx context.Context, root, repo string, s store.Store) ([]string, map[string]string, error) {
	select {
	case c.slot <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	defer func() { <-c.slot }()
	c.mu.Lock()
	c.now = &CheckProgress{Started: time.Now()}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.now = nil
		c.mu.Unlock()
	}()

	names, diagnostics, err := scan.Names(ctx, root)
	if err != nil {
		return nil, nil, err
	}
	// Only a walk failure makes the scan incomplete; an entry the walk
	// deliberately skips (scan.DeliberateSkip: a symlink, an image, a FIFO,
	// a non-UTF-8 file) is not indexed either, so it cannot be stale.
	for _, d := range diagnostics {
		if !scan.DeliberateSkip(d.Code) {
			return nil, nil, fmt.Errorf("freshness scan incomplete: %s", d.Message)
		}
	}
	hashes, err := c.hashes(ctx, repo, names, s)
	if err != nil {
		return nil, nil, err
	}
	// Read after the files: a run that was committed meanwhile is the one they
	// are compared with.
	old, err := s.FileHashes(ctx, repo)
	if err != nil {
		return nil, nil, err
	}
	changed := []string{}
	for p, hash := range hashes {
		if old[p] != hash {
			changed = append(changed, p)
		}
	}
	for p := range old {
		if _, ok := hashes[p]; !ok {
			changed = append(changed, p)
		}
	}
	sort.Strings(changed)
	if i, found := slices.BinarySearch(changed, config.File); found {
		// Row ST-51: a service named in graphvein.yaml changes no fact.
		runs, err := s.Runs(ctx, repo)
		if err != nil {
			return nil, nil, err
		}
		if run := store.LatestRun(runs); run != nil && config.OnlyServicesChanged(run.Settings, root) {
			changed = slices.Delete(changed, i, i+1)
		}
	}
	return changed, old, nil
}

// hashes gives the content hash of every file of names, without those that are
// left out for their content or gone meanwhile.
func (c *FileCheck) hashes(ctx context.Context, repo string, names []scan.Name, s store.Store) (map[string]string, error) {
	out := make(map[string]string, len(names))
	var unread []scan.Name
	c.mu.Lock()
	known := len(c.known)
	c.mu.Unlock()
	if known == 0 {
		unread = names
	} else {
		stamps := make([]*stamp, len(names))
		c.each(ctx, len(names), func(i int) {
			if info, err := names[i].Stat(); err == nil {
				st := stampOf(info)
				stamps[i] = &st
			}
		})
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		for i, n := range names {
			f, ok := c.known[n.Path]
			if !ok || stamps[i] == nil || !f.equal(*stamps[i]) {
				unread = append(unread, n)
				continue
			}
			if f.hash != "" {
				out[n.Path] = f.hash
			}
		}
		c.mu.Unlock()
	}
	if len(unread) > 0 {
		var err error
		if unread, err = c.begin(ctx, repo, names, unread, out, s); err != nil {
			return nil, err
		}
	}
	failed := make([]error, len(unread))
	c.each(ctx, len(unread), func(i int) {
		n := unread[i]
		hash, st, err := read(n)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.now.Checked++
		switch {
		case errors.Is(err, fs.ErrNotExist):
			delete(c.known, n.Path)
		case err != nil:
			failed[i] = err
		default:
			if hash != "" {
				out[n.Path] = hash
			}
			if st == nil {
				delete(c.known, n.Path)
			} else {
				c.known[n.Path] = knownFile{*st, hash}
			}
		}
		if err == nil && c.now.old[n.Path] != hash && n.Path != config.File {
			c.now.Changed = append(c.now.Changed, n.Path)
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, err := range failed {
		if err != nil {
			return nil, fmt.Errorf("freshness scan incomplete: %w", err)
		}
	}
	if known > 0 {
		listed := make(map[string]bool, len(names))
		for _, n := range names {
			listed[n.Path] = true
		}
		c.mu.Lock()
		for p := range c.known {
			if !listed[p] {
				delete(c.known, p)
			}
		}
		c.mu.Unlock()
	}
	return out, nil
}

// sortFrom is how many files a check has to read before it is worth knowing
// their sizes in the index, which takes a decoding of every file record.
const sortFrom = 500

// begin fills the progress of a check that has files to read, and returns them
// with those first that most likely changed: files the index doesn't have, and
// files of another size than in the index. The size alone proves nothing, since
// a checkout may turn line ends into others.
func (c *FileCheck) begin(ctx context.Context, repo string, names, unread []scan.Name, hashes map[string]string, s store.Store) ([]scan.Name, error) {
	runs, err := s.Runs(ctx, repo)
	if err != nil {
		return nil, err
	}
	old, err := s.FileHashes(ctx, repo)
	if err != nil {
		return nil, err
	}
	size := map[string]int64{}
	if len(unread) > sortFrom {
		files, err := s.Files(ctx, repo)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			size[f.Path] = f.Size
		}
	}
	changed := []string{}
	for p, hash := range hashes {
		if old[p] != hash && p != config.File {
			changed = append(changed, p)
		}
	}
	gone := maps.Clone(old)
	for _, n := range names {
		delete(gone, n.Path)
	}
	for p := range gone {
		if p != config.File {
			changed = append(changed, p)
		}
	}
	likely, rest := make([]scan.Name, 0, len(unread)), []scan.Name{}
	for _, n := range unread {
		if was, ok := size[n.Path]; !ok || n.Size >= 0 && n.Size != was {
			likely = append(likely, n)
		} else {
			rest = append(rest, n)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now.old, c.now.Changed = old, changed
	c.now.Checked, c.now.Total = len(names)-len(unread), len(names)
	if run := store.LatestRun(runs); run != nil {
		c.now.Run = run.ID
	}
	return append(likely, rest...), nil
}

// contentHash is scan.Name.ContentHash; tests watch and stop it.
var contentHash = scan.Name.ContentHash

// read gives the hash of a file and its stamp, which is nil when the file
// changed so shortly before that a further change could leave it the same.
func read(n scan.Name) (string, *stamp, error) {
	recent := time.Now().Add(-racy)
	info, err := n.Stat()
	if err != nil {
		return "", nil, err
	}
	hash, err := contentHash(n)
	if err != nil {
		return "", nil, err
	}
	st := stampOf(info)
	if st.modified.After(recent) || st.change.after(recent) {
		return hash, nil, nil
	}
	return hash, &st, nil
}

// each calls do for 0 to n-1 on scan.Readers goroutines, on one while Busy,
// until ctx ends.
func (c *FileCheck) each(ctx context.Context, n int, do func(int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for reader := range min(scan.Readers, n) {
		wg.Go(func() {
			for ctx.Err() == nil {
				if reader > 0 && c.Busy != nil && c.Busy() && int(next.Load()) < n {
					time.Sleep(5 * time.Millisecond)
					continue
				}
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				do(i)
			}
		})
	}
	wg.Wait()
}
