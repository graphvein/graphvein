package storeloc

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/portable"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/workspace"
)

// PortableFiles are the places of one data folder: the registry, the
// stores.yaml beside it and the stores folder new indexes go to.
type PortableFiles struct {
	Registry   string
	StoresFile string
	StoresDir  string
}

// IndexMove is one index a portable switch copies: the store of Folder
// (empty when its folder.txt names none) from From to To (index.db
// files) with its overview page, Size bytes of index.db, -wal and the page.
type IndexMove struct {
	Folder string
	From   string
	To     string
	Size   int64
}

// pages is the store folder that keeps the page files of the move.
func (m IndexMove) pages() string {
	if filepath.Base(m.From) == StoreFile {
		return filepath.Dir(m.From)
	}
	return m.From
}

// PortablePlan is a checked switch of portable mode (ADR 0093 revision
// 1): what PlanPortable showed and SwitchPortable does. A caller that
// asks the user first binds it (the CLI's prompt, the server's confirm
// value), and SwitchPortable refuses a plan that no longer holds.
type PortablePlan struct {
	// On is true to make this copy portable, false to stop.
	On bool
	// FromDir and ToDir are the data folders, as the preview names them:
	// the graphvein-data folder beside the program, or Graphvein's
	// per-user data folder.
	FromDir string
	ToDir   string
	From    PortableFiles
	To      PortableFiles
	// Entries is the number of workspace entries the registry lists.
	Entries int
	// Relative is how many of them are written relative to the
	// graphvein-data folder (switching on), on Volume.
	Relative int
	Volume   string
	// Moves are the indexes in the current stores folder, copied to the
	// new one; Stays the indexes in folders the user chose, which stay
	// where they are.
	Moves []IndexMove
	Stays []Store
	// Pages are the store folders that keep an overview page and no index:
	// the index is inside its repository. To is the new store folder.
	Pages []IndexMove
	// Bytes is what the moves need; Free the space left where they go,
	// -1 when it cannot be read.
	Bytes int64
	Free  int64
}

// PortableResult says what SwitchPortable did.
type PortableResult struct {
	// Moved lists the indexes now at their new place.
	Moved []IndexMove
	// Remaining lists old files or folders that could not be deleted
	// after the switch (on Windows, files another process holds open).
	Remaining []string
}

// switchHook lets tests fail a switch at a named step ("copied",
// "written", "commit"); nil in the binary.
var switchHook func(step string) error

func hook(step string) error {
	if switchHook == nil {
		return nil
	}
	return switchHook(step)
}

// PlanPortable checks a switch of portable mode: on makes this copy
// portable (a graphvein-data folder beside the program), off goes back to
// the per-user folders. Nothing is written. Refusals are *RefusalError
// with the codes team_mode, set_by_environment, unchanged,
// no_platform_folder, per_user_exists, index_exists, no_space and
// CheckDestination's.
func (r *Resolver) PlanPortable(on bool) (PortablePlan, error) {
	if r.getenv(EnvPostgres) != "" {
		return PortablePlan{}, refuse("team_mode", "every index is in the Postgres database from %s (team mode); portable mode is not used", EnvPostgres)
	}
	for _, env := range []string{workspace.EnvFile, EnvStoreDir} {
		if r.getenv(env) != "" {
			return PortablePlan{}, refuse("set_by_environment", "%s is set in the environment and decides where Graphvein keeps its files; unset it to switch portable mode", env)
		}
	}
	st, err := portable.Detect()
	if err != nil {
		return PortablePlan{}, refuse("portable_unusable", "%v", err)
	}
	if st.On == on {
		if on {
			return PortablePlan{}, refuse("unchanged", "this copy is portable already: its data folder is %s", st.Dir)
		}
		return PortablePlan{}, refuse("unchanged", "this copy is not portable: there is no %s beside the program", st.Dir)
	}
	if on && strings.Contains(filepath.ToSlash(st.Dir), "/node_modules/") {
		return PortablePlan{}, refuse("portable_unusable", "this Graphvein was installed with npm, and an update deletes everything in its folder; use the archive of a release for a portable copy")
	}
	if r.DataDir == "" {
		return PortablePlan{}, refuse("no_platform_folder", "no per-user data folder is known on this system")
	}
	perUserReg, err := workspace.PerUserPath()
	if err != nil {
		return PortablePlan{}, refuse("no_platform_folder", "%v", err)
	}
	perUser := PortableFiles{Registry: perUserReg, StoresFile: filepath.Join(filepath.Dir(perUserReg), StoresFileName), StoresDir: filepath.Join(r.DataDir, "graphvein", "stores")}
	if on && r.StoresFile != "" {
		// The files this resolver uses: the per-user ones, as no
		// variable moves them (checked above).
		perUser.StoresFile = r.StoresFile
		perUser.Registry = filepath.Join(filepath.Dir(r.StoresFile), workspace.FileName)
	}
	data := PortableFiles{Registry: filepath.Join(st.Dir, workspace.FileName), StoresFile: filepath.Join(st.Dir, StoresFileName), StoresDir: filepath.Join(st.Dir, StoresDirName)}
	plan := PortablePlan{On: on, Free: -1}
	if on {
		plan.From, plan.To = perUser, data
		plan.FromDir, plan.ToDir = filepath.Join(r.DataDir, "graphvein"), st.Dir
		parent := filepath.Dir(st.Dir)
		if networkPath(parent) {
			return PortablePlan{}, refuse("network_path", "the program's folder %s is on a network share; SQLite's WAL needs a local disk", parent)
		}
		if err := checkWritable(parent); err != nil {
			return PortablePlan{}, err
		}
		plan.Volume = filepath.VolumeName(st.Dir)
	} else {
		plan.From, plan.To = data, perUser
		plan.FromDir, plan.ToDir = st.Dir, filepath.Join(r.DataDir, "graphvein")
		for _, p := range []string{perUser.Registry, perUser.StoresFile} {
			if info, err := os.Stat(p); err == nil && info.Size() > 0 {
				return PortablePlan{}, refuse("per_user_exists", "%s exists already; Graphvein does not merge two lists. Move it away (or delete it) and switch again", p)
			}
		}
	}
	from := &Resolver{Getenv: r.Getenv, StoresFile: plan.From.StoresFile}
	f, err := from.readStores()
	if err != nil {
		return PortablePlan{}, err
	}
	entries, err := workspace.Open(plan.From.Registry).Entries()
	if err != nil {
		return PortablePlan{}, err
	}
	plan.Entries = len(entries)
	if on {
		for _, e := range entries {
			if !filepath.IsAbs(portable.Stored(st.Dir, e.Path)) {
				plan.Relative++
			}
		}
	}
	names, err := os.ReadDir(plan.From.StoresDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return PortablePlan{}, fmt.Errorf("reading %s: %w", plan.From.StoresDir, err)
	}
	for _, n := range names {
		storeDir := filepath.Join(plan.From.StoresDir, n.Name())
		index := filepath.Join(storeDir, StoreFile)
		if !n.IsDir() {
			continue
		}
		if !fileExists(index) {
			owner, err := readOwner(storeDir)
			if size := pageBytes(storeDir); err == nil && owner != "" && size > 0 {
				m := IndexMove{Folder: owner, From: storeDir, To: filepath.Join(plan.To.StoresDir, KeyIn(plan.To.StoresDir, owner)), Size: size}
				if len(pageFiles(m.To)) > 0 {
					return PortablePlan{}, refuse("page_exists", "%s holds an overview page already; Graphvein never overwrites one", m.To)
				}
				plan.Pages = append(plan.Pages, m)
				plan.Bytes += size
			}
			continue
		}
		owner, err := readOwner(storeDir)
		if err != nil {
			return PortablePlan{}, err
		}
		key := n.Name()
		if owner != "" {
			key = KeyIn(plan.To.StoresDir, owner)
		}
		m := IndexMove{Folder: owner, From: index, To: filepath.Join(plan.To.StoresDir, key, StoreFile), Size: fileSize(index) + fileSize(index+"-wal") + pageBytes(storeDir)}
		if _, err := os.Stat(filepath.Dir(m.To)); err == nil {
			return PortablePlan{}, refuse("index_exists", "%s exists already; Graphvein never overwrites an index", filepath.Dir(m.To))
		}
		plan.Moves = append(plan.Moves, m)
		plan.Bytes += m.Size
	}
	for _, e := range f.Entries {
		if SamePath(e.Store, plan.From.StoresDir) || InsidePath(e.Store, plan.From.StoresDir) {
			continue
		}
		p := filepath.Join(e.Store, StoreFile)
		if fileExists(p) {
			plan.Stays = append(plan.Stays, Store{Location: Location{Folder: e.Path, Origin: OriginMapped, Path: p, Exists: true}, Size: sqlite.Size(p)})
		}
	}
	if free, ok := freeBytes(existingDir(plan.To.StoresDir)); ok {
		plan.Free = free
		if plan.Bytes > 0 && free < plan.Bytes {
			return plan, refuse("no_space", "%s has %d bytes free; the indexes need %d", existingDir(plan.To.StoresDir), free, plan.Bytes)
		}
	}
	return plan, nil
}

// existingDir is p or its nearest parent that exists.
func existingDir(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

// Same reports whether two plans name the same switch: the same
// direction, folders and index files.
func (p PortablePlan) Same(o PortablePlan) bool {
	if p.On != o.On || p.FromDir != o.FromDir || p.ToDir != o.ToDir || p.From != o.From || p.To != o.To || len(p.Moves) != len(o.Moves) || !slices.Equal(p.Pages, o.Pages) {
		return false
	}
	for i := range p.Moves {
		if p.Moves[i].From != o.Moves[i].From || p.Moves[i].To != o.Moves[i].To {
			return false
		}
	}
	return true
}

// SwitchPortable switches portable mode as plan says. Under the
// registry's and stores.yaml's locks and every moved index's lock it
// copies each index with VACUUM INTO, checks the copy (same run ids, same
// row counts), writes the registry and stores.yaml at the new place
// (same-volume paths relative inside graphvein-data, absolute outside),
// and only then switches: on, the new graphvein-data is built as
// graphvein-data.partial and renamed into place; off, graphvein-data is
// renamed away, which turns portable mode off, and deleted last. A
// failure before the switch removes what was written and nothing else:
// the old data stays as it was. After the switch the old copies are
// deleted; what cannot be is returned in Remaining. The caller must have
// closed its own connections to the moved stores.
func (r *Resolver) SwitchPortable(ctx context.Context, plan PortablePlan, opt MoveOptions) (PortableResult, error) {
	again, err := r.PlanPortable(plan.On)
	if err != nil {
		return PortableResult{}, err
	}
	if !again.Same(plan) {
		return PortableResult{}, errors.New("the data folders or the indexes changed since the switch was checked; check it again")
	}
	var unlocks []func()
	release := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
		unlocks = nil
	}
	defer release()
	for _, p := range []struct{ what, path string }{{workspace.FileName, plan.From.Registry}, {StoresFileName, plan.From.StoresFile}} {
		if _, err := os.Stat(filepath.Dir(p.path)); err != nil {
			continue // nothing there to protect
		}
		unlock, err := workspace.LockFile(p.what, p.path+workspace.LockSuffix)
		if err != nil {
			return PortableResult{}, err
		}
		unlocks = append(unlocks, func() { unlock() })
	}
	for _, m := range plan.Moves {
		locker := sqlite.IndexLocker(m.From)
		lease, err := locker.Acquire(ctx, opt.Wait)
		if errors.Is(err, store.ErrIndexLocked) {
			locker.Close()
			return PortableResult{}, fmt.Errorf("%w of %s (%s); try again when it ends", ErrLocked, m.Folder, sqlite.LockPath(m.From))
		}
		if err != nil {
			locker.Close()
			return PortableResult{}, fmt.Errorf("taking the index lock (%s): %w", sqlite.LockPath(m.From), err)
		}
		unlocks = append(unlocks, func() { lease.Release(); locker.Close() })
	}
	names := map[string][]string{} // the page files of each old store folder
	for _, m := range slices.Concat(plan.Moves, plan.Pages) {
		dir := m.pages()
		names[dir] = pageFiles(dir)
		unlockPages, err := lockPages(dir, names[dir])
		if err != nil {
			return PortableResult{}, err
		}
		unlocks = append(unlocks, unlockPages)
	}
	// Where the new files are written before the switch: on, inside
	// graphvein-data.partial; off, at their final places.
	stage := ""
	if plan.On {
		stage = plan.ToDir + ".partial"
	}
	at := func(final string) string {
		if stage == "" {
			return final
		}
		rel, err := filepath.Rel(plan.ToDir, final)
		if err != nil {
			return final
		}
		return filepath.Join(stage, rel)
	}
	var created []string // off: what to remove again on failure, in order
	mkdir := func(dir string) error {
		var missing []string
		for p := dir; ; p = filepath.Dir(p) {
			if _, err := os.Stat(p); err == nil || filepath.Dir(p) == p {
				break
			}
			missing = append(missing, p)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
		for i := len(missing) - 1; i >= 0; i-- {
			created = append(created, missing[i])
		}
		return nil
	}
	write := func(path string, data []byte) error {
		if err := mkdir(filepath.Dir(path)); err != nil {
			return err
		}
		if err := workspace.WriteFileAtomic(path, data); err != nil {
			return err
		}
		created = append(created, path)
		return nil
	}
	undo := func() {
		if stage != "" {
			os.RemoveAll(stage)
			return
		}
		for i := len(created) - 1; i >= 0; i-- {
			os.Remove(created[i])
		}
	}
	fail := func(err error) (PortableResult, error) {
		undo()
		return PortableResult{}, err
	}
	if stage != "" {
		os.RemoveAll(stage) // left by a switch that was killed; never data
		if err := os.Mkdir(stage, 0o700); err != nil {
			return PortableResult{}, fmt.Errorf("creating %s: %w", stage, err)
		}
	}
	for _, m := range plan.Moves {
		dir := filepath.Dir(at(m.To))
		if err := mkdir(dir); err != nil {
			return fail(err)
		}
		if m.Folder != "" {
			owner := filepath.Join(dir, FolderFile)
			if err := os.WriteFile(owner, []byte(portable.Stored(ownerBase(filepath.Dir(m.To)), m.Folder)+"\n"), 0o600); err != nil {
				return fail(fmt.Errorf("writing %s: %w", owner, err))
			}
			created = append(created, owner)
		}
		tmp := at(m.To) + ".moving"
		if err := sqlite.CopyInto(ctx, m.From, tmp); err != nil {
			os.Remove(tmp)
			return fail(err)
		}
		created = append(created, tmp)
		want, err := sqlite.ReadCounts(ctx, m.From)
		if err != nil {
			return fail(err)
		}
		got, err := sqlite.ReadCounts(ctx, tmp)
		if err != nil {
			return fail(err)
		}
		if !want.Equal(got) {
			return fail(fmt.Errorf("the copy of %s differs from the original (run ids or row counts); nothing was changed", m.From))
		}
		if err := os.Chmod(tmp, 0o600); err != nil && runtime.GOOS != "windows" {
			return fail(fmt.Errorf("restricting %s: %w", tmp, err))
		}
		if err := os.Rename(tmp, at(m.To)); err != nil {
			return fail(fmt.Errorf("putting the copy in place at %s: %w", at(m.To), err))
		}
		created = append(created, at(m.To))
		pages, err := copyPages(m.pages(), dir, names[m.pages()])
		created = append(created, pages...)
		if err != nil {
			return fail(err)
		}
	}
	for _, m := range plan.Pages {
		dir := at(m.To)
		if err := mkdir(dir); err != nil {
			return fail(err)
		}
		if owner := filepath.Join(dir, FolderFile); !fileExists(owner) {
			if err := os.WriteFile(owner, []byte(portable.Stored(ownerBase(m.To), m.Folder)+"\n"), 0o600); err != nil {
				return fail(fmt.Errorf("writing %s: %w", owner, err))
			}
			created = append(created, owner)
		}
		pages, err := copyPages(m.From, dir, names[m.From])
		created = append(created, pages...)
		if err != nil {
			return fail(err)
		}
	}
	if err := hook("copied"); err != nil {
		return fail(err)
	}
	// stores.yaml at the new place: moved stores that had an entry point
	// at their new folder; an entry naming a store's default place is
	// dropped (entries list exceptions only).
	from := &Resolver{Getenv: r.Getenv, StoresFile: plan.From.StoresFile}
	f, err := from.readStores()
	if err != nil {
		return fail(err)
	}
	kept := f.Entries[:0:0]
	for _, e := range f.Entries {
		for _, m := range plan.Moves {
			if SamePath(e.Store, filepath.Dir(m.From)) {
				e.Store = filepath.Dir(m.To)
			}
		}
		if f.DefaultDir == "" && SamePath(e.Store, filepath.Join(plan.To.StoresDir, KeyIn(plan.To.StoresDir, e.Path))) {
			continue
		}
		kept = append(kept, e)
	}
	f.Entries = kept
	if fileExists(plan.From.StoresFile) || f.DefaultDir != "" || len(f.Entries) > 0 {
		data, err := encodeStores(portable.Base(filepath.Dir(plan.To.StoresFile)), f)
		if err != nil {
			return fail(err)
		}
		if err := write(at(plan.To.StoresFile), data); err != nil {
			return fail(err)
		}
	}
	if fileExists(plan.From.Registry) {
		entries, err := workspace.Open(plan.From.Registry).Entries()
		if err != nil {
			return fail(err)
		}
		data, err := workspace.Encode(portable.Base(filepath.Dir(plan.To.Registry)), entries)
		if err != nil {
			return fail(err)
		}
		if err := write(at(plan.To.Registry), data); err != nil {
			return fail(err)
		}
	}
	if err := hook("written"); err != nil {
		return fail(err)
	}
	res := PortableResult{Moved: plan.Moves}
	if plan.On {
		if err := hook("commit"); err != nil {
			return fail(err)
		}
		if err := os.Rename(stage, plan.ToDir); err != nil {
			return fail(fmt.Errorf("putting %s in place: %w", plan.ToDir, err))
		}
		// Portable from here on: delete the per-user copies.
		var old []string
		for _, m := range plan.Moves {
			// The parse cache isn't taken along: the next run that has
			// something to do parses every file once.
			old = append(old, sqlite.Files(m.From)...)
		}
		release()
		for _, m := range plan.Moves {
			old = append(old, sqlite.LockPath(m.From), filepath.Join(filepath.Dir(m.From), FolderFile))
		}
		old = append(old, plan.From.Registry, plan.From.StoresFile, plan.From.Registry+workspace.LockSuffix, plan.From.StoresFile+workspace.LockSuffix)
		for _, p := range old {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				res.Remaining = append(res.Remaining, p)
			}
		}
		for _, m := range plan.Moves {
			_, left := removePages(m.pages(), names[m.pages()], func() {})
			res.Remaining = append(res.Remaining, left...)
			os.Remove(sqlite.LockPath(m.From) + "-journal")
			os.Remove(filepath.Dir(m.From)) // only when empty
		}
		for _, m := range plan.Pages {
			_, left := removePages(m.From, names[m.From], func() {})
			res.Remaining = append(res.Remaining, left...)
			removeEmptyStoreDir(Location{Origin: OriginDefault, Path: filepath.Join(m.From, StoreFile)})
		}
		return res, nil
	}
	// Off: the lock files are inside graphvein-data, which Windows cannot
	// rename while they are open.
	release()
	if err := hook("commit"); err != nil {
		return fail(err)
	}
	gone := plan.FromDir + ".removing"
	os.RemoveAll(gone)
	if err := os.Rename(plan.FromDir, gone); err != nil {
		return fail(fmt.Errorf("removing %s: %w; nothing was changed", plan.FromDir, err))
	}
	if err := os.RemoveAll(gone); err != nil {
		res.Remaining = append(res.Remaining, gone)
	}
	return res, nil
}

// PortableCommand is the CLI command of a switch.
func PortableCommand(on bool) string {
	if on {
		return "graphvein store portable on"
	}
	return "graphvein store portable off"
}
