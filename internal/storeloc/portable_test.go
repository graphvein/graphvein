package storeloc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/portable"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/workspace"
)

// portableFixture is a program folder (prog, with the executable Detect
// looks beside), the per-user configuration and data folders, and two
// indexed folders: a's index in the per-user stores folder, b's in a
// folder the user chose. Everything lives under usb, so renaming usb
// plays a USB drive that gets another letter.
type portableFixture struct {
	usb, prog, data, cfg string
	env                  map[string]string
	r                    *Resolver
	a, b, chosen         string
}

func newPortableFixture(t *testing.T) *portableFixture {
	t.Helper()
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	f := &portableFixture{usb: filepath.Join(root, "usb"), env: map[string]string{}}
	f.prog = filepath.Join(f.usb, "graphvein-0.5.0")
	f.data = filepath.Join(root, "home", "data")
	cfg := filepath.Join(root, "home", "config")
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("AppData", cfg)
	t.Setenv("HOME", filepath.Join(root, "home"))
	userCfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	f.cfg = filepath.Join(userCfg, "graphvein")
	for _, d := range []string{f.prog, filepath.Join(f.usb, "src", "a"), filepath.Join(f.usb, "src", "b")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(portable.SetExecutableForTest(filepath.Join(f.prog, "graphvein")))
	f.r = &Resolver{Getenv: func(k string) string { return f.env[k] }, StoresFile: filepath.Join(f.cfg, StoresFileName), DataDir: f.data}
	f.a, f.b = filepath.Join(f.usb, "src", "a"), filepath.Join(f.usb, "src", "b")
	f.chosen = filepath.Join(f.usb, "chosen")
	loc, err := f.r.Resolve(f.a, Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if err := loc.Prepare(); err != nil {
		t.Fatal(err)
	}
	newStore(t, loc.Path)
	bStore := filepath.Join(f.chosen, Key(f.b))
	if err := f.r.Assign(f.b, bStore); err != nil {
		t.Fatal(err)
	}
	newStore(t, filepath.Join(bStore, StoreFile))
	reg := workspace.Open(filepath.Join(f.cfg, workspace.FileName))
	for _, p := range []string{f.a, f.b} {
		if _, _, err := reg.Add(workspace.Entry{Kind: workspace.KindRepository, Name: filepath.Base(p), Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// portableResolver is the resolver a portable copy at dir builds.
func (f *portableFixture) portableResolver(dir string) *Resolver {
	return &Resolver{Getenv: f.r.Getenv, StoresFile: filepath.Join(dir, StoresFileName), DataDir: f.data, Portable: dir}
}

func TestPortableStoresDirOrder(t *testing.T) {
	f := newFixture(t)
	f.r.Portable = filepath.Join(t.TempDir(), portable.DirName)
	dir, src, err := f.r.StoresDir()
	if err != nil || src != DirPortable || dir != filepath.Join(f.r.Portable, StoresDirName) {
		t.Fatalf("portable: %s %s %v", dir, src, err)
	}
	chosen := filepath.Join(t.TempDir(), "chosen")
	if err := f.r.SetDefaultDir(chosen); err != nil {
		t.Fatal(err)
	}
	if dir, src, _ = f.r.StoresDir(); src != DirStoresFile || dir != chosen {
		t.Fatalf("default_dir over portable: %s %s", dir, src)
	}
	f.env[EnvStoreDir] = t.TempDir()
	if _, src, _ = f.r.StoresDir(); src != DirEnv {
		t.Fatalf("GRAPHVEIN_STORE_DIR over both: %s", src)
	}
	// GRAPHVEIN_SQLITE_PATH and GRAPHVEIN_POSTGRES_URL keep their steps.
	f.env[EnvSQLitePath] = filepath.Join(t.TempDir(), "x.db")
	if loc := f.resolve(t, Scope{CommandLine: true}); loc.Origin != OriginEnvFile {
		t.Fatalf("sqlite path: %s", loc.Origin)
	}
	f.env[EnvPostgres] = "postgres://x"
	if loc := f.resolve(t, Scope{CommandLine: true}); loc.Origin != OriginPostgres {
		t.Fatalf("postgres: %s", loc.Origin)
	}
}

func TestDefaultRefusesUnusableDataFolder(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(portable.SetExecutableForTest(filepath.Join(dir, "graphvein")))
	t.Setenv(workspace.EnvFile, "")
	if err := os.WriteFile(filepath.Join(dir, portable.DirName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var unusable *portable.UnusableError
	if _, err := Default(); !errors.As(err, &unusable) {
		t.Fatalf("Default with an unusable graphvein-data: %v", err)
	}
	os.Remove(filepath.Join(dir, portable.DirName))
	os.Mkdir(filepath.Join(dir, portable.DirName), 0o700)
	r, err := Default()
	if err != nil || r.Portable != filepath.Join(dir, portable.DirName) || r.StoresFile != filepath.Join(dir, portable.DirName, StoresFileName) {
		t.Fatalf("Default in a portable copy: %+v %v", r, err)
	}
}

func refusalCode(err error) string {
	var rf *RefusalError
	if errors.As(err, &rf) {
		return rf.Code
	}
	return ""
}

func TestPortableRefusals(t *testing.T) {
	f := newPortableFixture(t)
	if _, err := f.r.PlanPortable(false); refusalCode(err) != "unchanged" {
		t.Fatalf("off when not portable: %v", err)
	}
	restore := portable.SetExecutableForTest(filepath.Join(t.TempDir(), "node_modules", "@graphvein", "linux-x64", "graphvein"))
	if _, err := f.r.PlanPortable(true); refusalCode(err) != "portable_unusable" || !strings.Contains(err.Error(), "npm") {
		t.Fatalf("installed with npm: %v", err)
	}
	restore()
	f.env[workspace.EnvFile] = "x"
	if _, err := f.r.PlanPortable(true); refusalCode(err) != "set_by_environment" {
		t.Fatalf("GRAPHVEIN_WORKSPACE_FILE: %v", err)
	}
	delete(f.env, workspace.EnvFile)
	f.env[EnvStoreDir] = "x"
	if _, err := f.r.PlanPortable(true); refusalCode(err) != "set_by_environment" {
		t.Fatalf("GRAPHVEIN_STORE_DIR: %v", err)
	}
	delete(f.env, EnvStoreDir)
	f.env[EnvPostgres] = "postgres://x"
	if _, err := f.r.PlanPortable(true); refusalCode(err) != "team_mode" {
		t.Fatalf("team mode: %v", err)
	}
	delete(f.env, EnvPostgres)
	if err := os.WriteFile(filepath.Join(f.prog, portable.DirName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.PlanPortable(true); refusalCode(err) != "portable_unusable" {
		t.Fatalf("a file named graphvein-data: %v", err)
	}
}

func TestPortableSwitchFailuresChangeNothing(t *testing.T) {
	f := newPortableFixture(t)
	aLoc, _ := f.r.Resolve(f.a, Scope{})
	regBefore, _ := os.ReadFile(filepath.Join(f.cfg, workspace.FileName))
	storesBefore, _ := os.ReadFile(f.r.StoresFile)
	plan, err := f.r.PlanPortable(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Moves) != 1 || len(plan.Stays) != 1 || plan.Entries != 2 || plan.Relative != 2 || plan.Bytes <= 0 {
		t.Fatalf("plan %+v", plan)
	}
	if plan.Moves[0].Folder != f.a || plan.Stays[0].Folder != f.b {
		t.Fatalf("moves %+v stays %+v", plan.Moves, plan.Stays)
	}
	data := filepath.Join(f.prog, portable.DirName)
	for _, step := range []string{"copied", "written", "commit"} {
		switchHook = func(s string) error {
			if s == step {
				return errors.New("injected at " + s)
			}
			return nil
		}
		_, err := f.r.SwitchPortable(context.Background(), plan, MoveOptions{})
		switchHook = nil
		if err == nil || !strings.Contains(err.Error(), "injected") {
			t.Fatalf("%s: %v", step, err)
		}
		for _, p := range []string{data, data + ".partial"} {
			if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s: %s left behind", step, p)
			}
		}
		if !fileExists(aLoc.Path) {
			t.Fatalf("%s: the original index was removed", step)
		}
		reg, _ := os.ReadFile(filepath.Join(f.cfg, workspace.FileName))
		stores, _ := os.ReadFile(f.r.StoresFile)
		if string(reg) != string(regBefore) || string(stores) != string(storesBefore) {
			t.Fatalf("%s: the per-user files changed", step)
		}
	}
}

func TestPortableSwitchOnAndOff(t *testing.T) {
	f := newPortableFixture(t)
	ctx := context.Background()
	aLoc, _ := f.r.Resolve(f.a, Scope{})
	want, err := sqlite.ReadCounts(ctx, aLoc.Path)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := f.r.PlanPortable(true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.r.SwitchPortable(ctx, plan, MoveOptions{})
	if err != nil || len(res.Remaining) != 0 {
		t.Fatalf("switch on: %+v %v", res, err)
	}
	data := filepath.Join(f.prog, portable.DirName)
	if st, err := portable.Detect(); err != nil || !st.On || st.Dir != data {
		t.Fatalf("portable after the switch: %+v %v", st, err)
	}
	for _, p := range []string{aLoc.Path, filepath.Join(f.cfg, workspace.FileName), f.r.StoresFile} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s was not removed", p)
		}
	}
	reg, _ := os.ReadFile(filepath.Join(data, workspace.FileName))
	stores, _ := os.ReadFile(filepath.Join(data, StoresFileName))
	if strings.Contains(string(reg), f.usb) || strings.Contains(string(stores), f.usb) {
		t.Fatalf("same-volume paths are written absolute:\n%s\n%s", reg, stores)
	}

	// Rename the drive: everything is found again through relative paths.
	moved := f.usb + "2"
	if err := os.Rename(f.usb, moved); err != nil {
		t.Fatal(err)
	}
	data = filepath.Join(moved, "graphvein-0.5.0", portable.DirName)
	t.Cleanup(portable.SetExecutableForTest(filepath.Join(moved, "graphvein-0.5.0", "graphvein")))
	r := f.portableResolver(data)
	a, b := filepath.Join(moved, "src", "a"), filepath.Join(moved, "src", "b")
	la, err := r.Resolve(a, Scope{})
	if err != nil || !la.Exists || la.Origin != OriginDefault || !strings.HasPrefix(la.Path, data) {
		t.Fatalf("a after the drive moved: %+v %v", la, err)
	}
	if got, err := sqlite.ReadCounts(ctx, la.Path); err != nil || !want.Equal(got) {
		t.Fatalf("a's copy: %v", err)
	}
	lb, err := r.Resolve(b, Scope{})
	if err != nil || !lb.Exists || lb.Origin != OriginMapped || !strings.HasPrefix(lb.Path, filepath.Join(moved, "chosen")) {
		t.Fatalf("b stays in its chosen folder: %+v %v", lb, err)
	}
	entries, err := workspace.Open(filepath.Join(data, workspace.FileName)).Entries()
	if err != nil || len(entries) != 2 || (entries[0].Path != a && entries[1].Path != a) {
		t.Fatalf("registry after the drive moved: %+v %v", entries, err)
	}

	// And back: graphvein-data goes last, the per-user files are absolute.
	off, err := r.PlanPortable(false)
	if err != nil {
		t.Fatal(err)
	}
	switchHook = func(s string) error {
		if s == "commit" {
			return errors.New("injected")
		}
		return nil
	}
	if _, err := r.SwitchPortable(ctx, off, MoveOptions{}); err == nil {
		t.Fatal("injected failure ignored")
	}
	switchHook = nil
	if !fileExists(la.Path) || fileExists(filepath.Join(f.cfg, workspace.FileName)) || fileExists(off.Moves[0].To) {
		t.Fatal("a failed switch back changed something")
	}
	if _, err := r.SwitchPortable(ctx, off, MoveOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(data); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("graphvein-data is still there")
	}
	back := &Resolver{Getenv: f.r.Getenv, StoresFile: f.r.StoresFile, DataDir: f.data}
	if l, err := back.Resolve(a, Scope{}); err != nil || !l.Exists || l.Origin != OriginDefault || !strings.HasPrefix(l.Path, f.data) {
		t.Fatalf("a per-user again: %+v %v", l, err)
	}
	reg, _ = os.ReadFile(filepath.Join(f.cfg, workspace.FileName))
	if !strings.Contains(string(reg), a) {
		t.Fatalf("per-user registry is not absolute:\n%s", reg)
	}
}

func TestPortableOffRefusesExistingPerUserFiles(t *testing.T) {
	f := newPortableFixture(t)
	plan, err := f.r.PlanPortable(true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.SwitchPortable(context.Background(), plan, MoveOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.cfg, workspace.FileName), []byte("version: 1\nentries: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := f.portableResolver(filepath.Join(f.prog, portable.DirName))
	if _, err := r.PlanPortable(false); refusalCode(err) != "per_user_exists" {
		t.Fatalf("per-user registry exists: %v", err)
	}
}
