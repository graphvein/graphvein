package storeloc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/portable"
	"github.com/graphvein/graphvein/internal/workspace"
)

func writePage(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{p, p + workspace.LockSuffix} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(p string) string {
	data, _ := os.ReadFile(p)
	return string(data)
}

// TestPagePath: the page file stands beside the index of every origin, and
// two members of a project never share one.
func TestPagePath(t *testing.T) {
	f := newFixture(t)
	path := func(scope Scope, member string) string {
		t.Helper()
		p, err := f.r.PagePath(f.resolve(t, scope), member)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	perUser := filepath.Join(f.data, "graphvein", "stores", Key(f.folder))
	if got := path(Scope{}, ""); got != filepath.Join(perUser, PageFile) {
		t.Error(got)
	}
	if got := path(Scope{}, "web"); got != filepath.Join(perUser, "overview-page.web.json") {
		t.Error(got)
	}
	if a, b := path(Scope{}, "my web"), path(Scope{}, "my-web"); a == b || !strings.HasPrefix(filepath.Base(a), "overview-page.my-web-") {
		t.Error(a, b)
	}
	f.env[EnvSQLitePath] = filepath.Join(f.data, "x.db")
	if got := path(Scope{CommandLine: true}, ""); got != f.env[EnvSQLitePath]+"."+PageFile {
		t.Error(got)
	}
	f.env[EnvPostgres] = "postgres://x"
	loc := f.resolve(t, Scope{})
	if got := path(Scope{}, ""); got != filepath.Join(perUser, PageFile) {
		t.Error(got)
	}
	if err := f.r.PreparePage(loc); err != nil {
		t.Fatal(err)
	}
	if owner, err := readOwner(perUser); err != nil || owner != f.folder {
		t.Errorf("%q %v", owner, err)
	}
	delete(f.env, EnvPostgres)
	newStore(t, filepath.Join(f.folder, InFolderDir, StoreFile))
	if got := path(Scope{}, ""); got != filepath.Join(perUser, PageFile) {
		t.Errorf("a page inside the repository is read: %s", got)
	}
	// Two names that differ in case only are one file on Windows and macOS.
	if a, b := path(Scope{}, "Shop"), path(Scope{}, "shop"); strings.EqualFold(a, b) {
		t.Error(a, b)
	}
	if got := f.resolve(t, Scope{}).PageLeftAside(); got != "" {
		t.Error(got)
	}
	shipped := filepath.Join(f.folder, InFolderDir, PageFile)
	writePage(t, shipped, "shipped")
	if got := f.resolve(t, Scope{}).PageLeftAside(); got != shipped {
		t.Error(got)
	}
	// Another folder for new indexes: a page that was written is still found.
	writePage(t, filepath.Join(perUser, PageFile), "page")
	if err := f.r.SetDefaultDir(filepath.Join(t.TempDir(), "other")); err != nil {
		t.Fatal(err)
	}
	if got := path(Scope{}, ""); got != filepath.Join(perUser, PageFile) {
		t.Error(got)
	}
}

// TestMoveTakesThePage: a move takes every page file along, leaves nothing
// behind and never overwrites one.
func TestMoveTakesThePage(t *testing.T) {
	f := newFixture(t)
	old := filepath.Join(f.data, "graphvein", "stores", Key(f.folder))
	if err := f.resolve(t, Scope{}).Prepare(); err != nil {
		t.Fatal(err)
	}
	newStore(t, filepath.Join(old, StoreFile))
	writePage(t, filepath.Join(old, PageFile), "page")
	writePage(t, filepath.Join(old, "overview-page.web.json"), "member")
	writePage(t, filepath.Join(old, PageFile+".unreadable"), "damaged")
	list, err := f.r.List(f.folder)
	if err != nil || len(list) != 1 || !list[0].Page {
		t.Errorf("list: %+v %v", list, err)
	}
	dest := filepath.Join(t.TempDir(), "dest")
	to := filepath.Join(dest, Key(f.folder))
	writePage(t, filepath.Join(to, PageFile), "other")
	var refused *RefusalError
	if _, err := f.r.PlanMove(f.folder, dest, nil); !errors.As(err, &refused) || refused.Code != "page_exists" {
		t.Errorf("%v", err)
	}
	if err := os.RemoveAll(to); err != nil {
		t.Fatal(err)
	}
	plan, err := f.r.PlanMove(f.folder, dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	to = filepath.Dir(plan.To)
	// A page that appears after the check stops the move, which changes
	// nothing.
	writePage(t, filepath.Join(to, "overview-page.web.json"), "other")
	if _, err := f.r.Move(context.Background(), plan, MoveOptions{}); err == nil {
		t.Fatal("a page was overwritten")
	}
	if readFile(filepath.Join(old, PageFile)) != "page" || !fileExists(filepath.Join(old, StoreFile)) || fileExists(plan.To) || fileExists(filepath.Join(to, PageFile)) || readFile(filepath.Join(to, "overview-page.web.json")) != "other" {
		t.Error("the failed move changed something")
	}
	if err := os.RemoveAll(to); err != nil {
		t.Fatal(err)
	}
	res, err := f.r.Move(context.Background(), plan, MoveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Deleted, PageFile) || !slices.Contains(res.Deleted, "overview-page.web.json") {
		t.Errorf("deleted %v", res.Deleted)
	}
	if readFile(filepath.Join(to, PageFile)) != "page" || readFile(filepath.Join(to, "overview-page.web.json")) != "member" || readFile(filepath.Join(to, PageFile+".unreadable")) != "damaged" {
		t.Error("the pages did not move")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		names, _ := os.ReadDir(old)
		t.Errorf("left behind: %v", names)
	}
}

// TestMoveOutOfTheRepository: the page of an index inside the repository is
// in the per-user folder already. A file inside the repository is not taken.
func TestMoveOutOfTheRepository(t *testing.T) {
	for _, chosen := range []bool{false, true} {
		f := newFixture(t)
		inside := filepath.Join(f.folder, InFolderDir)
		newStore(t, filepath.Join(inside, StoreFile))
		writePage(t, filepath.Join(inside, PageFile), "shipped")
		home := filepath.Join(f.data, "graphvein", "stores", Key(f.folder))
		if err := f.r.PreparePage(f.resolve(t, Scope{})); err != nil {
			t.Fatal(err)
		}
		writePage(t, filepath.Join(home, PageFile), "page")
		dest := ""
		if chosen {
			dest = filepath.Join(t.TempDir(), "dest")
		}
		plan, err := f.r.PlanMove(f.folder, dest, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.r.Move(context.Background(), plan, MoveOptions{}); err != nil {
			t.Fatal(err)
		}
		if readFile(filepath.Join(filepath.Dir(plan.To), PageFile)) != "page" || readFile(filepath.Join(inside, PageFile)) != "shipped" {
			t.Error("the wrong page moved")
		}
		if _, err := os.Stat(home); chosen != os.IsNotExist(err) {
			t.Errorf("chosen %v: %v", chosen, err)
		}
	}
}

// TestRemoveOnlyCopied: a page made after the copy stays (F-17).
func TestRemoveOnlyCopied(t *testing.T) {
	dir := t.TempDir()
	writePage(t, filepath.Join(dir, PageFile), "copied")
	names := pageFiles(dir)
	writePage(t, filepath.Join(dir, "overview-page.late.json"), "late")
	removePages(dir, names, func() {})
	if got := pageFiles(dir); len(got) != 1 || got[0] != "overview-page.late.json" || !fileExists(filepath.Join(dir, "overview-page.late.json"+workspace.LockSuffix)) {
		t.Errorf("%v", got)
	}
}

// TestPortableTakesThePage: on and off again.
func TestPortableTakesThePage(t *testing.T) {
	f := newPortableFixture(t)
	perUser := filepath.Join(f.data, "graphvein", "stores", Key(f.a))
	writePage(t, filepath.Join(perUser, PageFile), "page")
	// A second repository holds its own index: only its page is here.
	own := filepath.Join(f.usb, "src", "own")
	newStore(t, filepath.Join(own, InFolderDir, StoreFile))
	ownPage := func(r *Resolver) string {
		t.Helper()
		loc, err := r.Resolve(own, Scope{})
		if err != nil {
			t.Fatal(err)
		}
		p, err := r.PagePath(loc, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	loc, err := f.r.Resolve(own, Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.r.PreparePage(loc); err != nil {
		t.Fatal(err)
	}
	writePage(t, ownPage(f.r), "own")
	on, err := f.r.PlanPortable(true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.r.SwitchPortable(context.Background(), on, MoveOptions{})
	if err != nil || len(res.Remaining) > 0 {
		t.Fatal(err, res.Remaining)
	}
	dir := filepath.Join(f.prog, portable.DirName)
	there := filepath.Join(filepath.Dir(on.Moves[0].To), PageFile)
	if readFile(there) != "page" {
		t.Error("the page did not move to the portable folder")
	}
	if _, err := os.Stat(perUser); !os.IsNotExist(err) {
		names, _ := os.ReadDir(perUser)
		t.Errorf("left behind: %v", names)
	}
	p := f.portableResolver(dir)
	if got := ownPage(p); !strings.HasPrefix(got, dir) || readFile(got) != "own" {
		t.Errorf("the page without an index did not move: %s", got)
	}
	off, err := p.PlanPortable(false)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := p.SwitchPortable(context.Background(), off, MoveOptions{}); err != nil || len(res.Remaining) > 0 {
		t.Fatal(err, res.Remaining)
	}
	if readFile(filepath.Join(perUser, PageFile)) != "page" {
		t.Error("the page did not move back")
	}
	if got := ownPage(f.r); !strings.HasPrefix(got, f.data) || readFile(got) != "own" {
		t.Errorf("the page without an index did not move back: %s", got)
	}
}
