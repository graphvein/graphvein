package storeloc

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/graphvein/graphvein/internal/workspace"
)

// PageFile is the overview page of the user's agent, beside the index (ADR
// 0132): it is kept when an index is made again and moves with it.
const PageFile = "overview-page.json"

// PagePath is the page file of a repository whose index is at loc. member is
// the repository's name in a project store, which holds one file per member,
// and "" otherwise. In team mode, and with an index inside the
// repository, the page is in the repository's per-user folder on this machine: a
// page that comes with a repository was not checked here. Nothing is created:
// PreparePage makes the folder.
func (r *Resolver) PagePath(loc Location, member string) (string, error) {
	name := PageFile
	if member != "" {
		key := safeName(member)
		if key != member || strings.ToLower(key) != key {
			// Windows and macOS take Shop and shop for one file.
			// Two names that only differ in other characters stay apart.
			sum := Key(member)
			key += sum[strings.LastIndexByte(sum, '-'):]
		}
		name = "overview-page." + key + ".json"
	}
	switch {
	case loc.apart():
		home, err := r.pageHome(loc)
		if err != nil {
			return "", err
		}
		return filepath.Join(home.Dir(), name), nil
	case loc.Origin == OriginEnvFile:
		return loc.Path + "." + name, nil
	}
	return filepath.Join(loc.Dir(), name), nil
}

// PreparePage makes the folder of the page file ready.
func (r *Resolver) PreparePage(loc Location) error {
	if loc.apart() {
		home, err := r.pageHome(loc)
		if err != nil {
			return err
		}
		return home.Prepare()
	}
	return loc.Prepare()
}

// apart reports whether the page is kept away from the index.
func (l Location) apart() bool { return l.Origin == OriginPostgres || l.Inside() }

// PageLeftAside is a page file inside the indexed folder, "" without one. No
// Graphvein on this machine keeps a page there, so it is not read.
func (l Location) PageLeftAside() string {
	dirs := []string{filepath.Join(l.Folder, InFolderDir)}
	if l.Inside() {
		dirs = append(dirs, l.Dir())
	}
	for _, dir := range dirs {
		if names := pageFiles(dir); len(names) > 0 {
			return filepath.Join(dir, names[0])
		}
	}
	return ""
}

// pageHome is the per-user store folder of a folder whose page is kept apart
// from its index. A page written before the folder for new indexes changed is
// found where it is.
func (r *Resolver) pageHome(loc Location) (Location, error) {
	dir, source, err := r.StoresDir()
	if err != nil {
		return Location{}, err
	}
	for _, d := range r.storeDirs() {
		if at := filepath.Join(d, KeyIn(d, loc.Folder)); len(pageFiles(at)) > 0 && checkOwner(at, loc.Folder) == nil {
			dir = d
			break
		}
	}
	return Location{Folder: loc.Folder, Origin: OriginDefault, Path: filepath.Join(dir, KeyIn(dir, loc.Folder), StoreFile), StoresDir: dir, DirSource: source}, nil
}

// pageFiles are the page files in a store folder, with those set aside
// because they could not be read; lock files are not among them.
func pageFiles(dir string) []string {
	names, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, n := range names {
		if n.Type().IsRegular() && strings.HasPrefix(n.Name(), "overview-page.") && !strings.HasSuffix(n.Name(), workspace.LockSuffix) && strings.Contains(n.Name(), ".json") {
			out = append(out, n.Name())
		}
	}
	return out
}

// HasPage reports whether a page file is kept for the index at l.
func (r *Resolver) HasPage(l Location) bool {
	if l.apart() {
		home, err := r.pageHome(l)
		return err == nil && len(pageFiles(home.Dir())) > 0
	}
	if l.Origin == OriginEnvFile {
		return fileExists(l.Path + "." + PageFile)
	}
	return l.Path != "" && len(pageFiles(l.Dir())) > 0
}

// pageBytes is the size of the page files in a store folder.
func pageBytes(dir string) int64 {
	var n int64
	for _, name := range pageFiles(dir) {
		n += fileSize(filepath.Join(dir, name))
	}
	return n
}

// storeDirs are the folders that hold store folders: the one for new indexes
// first, then those it may have been before.
func (r *Resolver) storeDirs() []string {
	f, err := r.readStores()
	if err != nil {
		return nil
	}
	var dirs []string
	if dir, _, err := r.storesDir(f); err == nil {
		dirs = append(dirs, dir)
	}
	if f.DefaultDir != "" {
		dirs = append(dirs, f.DefaultDir)
	}
	if r.Portable != "" {
		dirs = append(dirs, filepath.Join(r.Portable, StoresDirName))
	}
	if r.DataDir != "" {
		dirs = append(dirs, filepath.Join(r.DataDir, "graphvein", "stores"))
	}
	return dirs
}

// pagesDir is the folder that keeps the page files of an index.
func (r *Resolver) pagesDir(l Location) (string, error) {
	if !l.apart() {
		return l.Dir(), nil
	}
	home, err := r.pageHome(l)
	return home.Dir(), err
}

// lockPages takes the locks of the page files in a store folder, so that no
// agent's answer is stored at the old place while they move.
func lockPages(dir string, names []string) (release func(), err error) {
	var unlocks []func() error
	release = func() {
		for _, u := range unlocks {
			u()
		}
		unlocks = nil
	}
	for _, name := range names {
		unlock, err := workspace.LockFile(name, filepath.Join(dir, name)+workspace.LockSuffix)
		if err != nil {
			release()
			return nil, err
		}
		unlocks = append(unlocks, unlock)
	}
	return release, nil
}

// copyPages copies the page files of a store folder to another and checks the
// copies. created lists what it wrote, also when it fails. A page file that
// is already at the destination is never overwritten.
func copyPages(from, to string, names []string) (created []string, err error) {
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(from, name))
		if err != nil {
			return created, fmt.Errorf("reading the overview page: %w", err)
		}
		dest := filepath.Join(to, name)
		if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			return created, fmt.Errorf("%s already exists; Graphvein never overwrites an overview page", dest)
		}
		if err := workspace.WriteFileAtomic(dest, data); err != nil {
			return created, fmt.Errorf("copying the overview page: %w", err)
		}
		created = append(created, dest)
		got, err := os.ReadFile(dest)
		if err != nil || !bytes.Equal(got, data) {
			return created, fmt.Errorf("the copy of %s differs from the original; the original is kept", filepath.Join(from, name))
		}
	}
	return created, nil
}

// removePages deletes the named page files, the ones that were copied, with their lock files
// and returns the names it deleted and the paths it could not.
func removePages(dir string, names []string, release func()) (deleted, remaining []string) {
	for _, name := range names {
		p := filepath.Join(dir, name)
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			remaining = append(remaining, p)
			continue
		}
		deleted = append(deleted, name)
	}
	release()
	// The lock file of a page that was set aside or removed goes too: the
	// folder is left empty.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if fileExists(filepath.Join(dir, strings.TrimSuffix(e.Name(), workspace.LockSuffix))) {
			continue
		}
		if strings.HasPrefix(e.Name(), "overview-page.") && strings.HasSuffix(e.Name(), workspace.LockSuffix) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return deleted, remaining
}
