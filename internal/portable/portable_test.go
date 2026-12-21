package portable

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStoredWindowsDriveLetters(t *testing.T) {
	base := `E:\graphvein-0.5.0\graphvein-data`
	cases := []struct{ p, want string }{
		{`E:\repos\shop`, `..\..\repos\shop`},
		{`e:\Repos\shop`, `..\..\Repos\shop`},                      // drive letter in another case is the same drive
		{`E:\graphvein-0.5.0\graphvein-data\stores`, `stores`},     // inside
		{`E:\GRAPHVEIN-0.5.0\graphvein-data\stores\x`, `stores\x`}, // components compared without case
		{`E:\graphvein-0.5.0\graphvein-data`, `.`},
		{`D:\indexes\big-repo`, `D:\indexes\big-repo`}, // another drive stays absolute
		{`\\server\share\repo`, `\\server\share\repo`}, // a network share stays absolute
		{`\\?\E:\repos\shop`, `\\?\E:\repos\shop`},     // long-path prefix is not rewritten
		{`E:/repos/shop`, `..\..\repos\shop`},          // forward slashes
		{`relative\path`, `relative\path`},             // no volume: kept
	}
	for _, c := range cases {
		if got := storedFor("windows", base, c.p, func() bool { t.Fatal("device test on Windows"); return false }); got != c.want {
			t.Errorf("storedFor(%q) = %q, want %q", c.p, got, c.want)
		}
	}
	share := `\\nas\usb\graphvein\graphvein-data`
	if got := storedFor("windows", share, `\\NAS\usb\repos\x`, nil); got != `..\..\repos\x` {
		t.Errorf("same UNC share: %q", got)
	}
	if got := storedFor("windows", share, `\\nas\other\x`, nil); got != `\\nas\other\x` {
		t.Errorf("other UNC share: %q", got)
	}
}

func TestStoredUnix(t *testing.T) {
	base := "/media/usb/graphvein/graphvein-data"
	same := func() bool { return true }
	other := func() bool { return false }
	if got := storedFor("linux", base, "/media/usb/repos/shop", same); got != "../../repos/shop" {
		t.Errorf("same device: %q", got)
	}
	if got := storedFor("linux", base, "/media/usb/repos/shop", other); got != "/media/usb/repos/shop" {
		t.Errorf("other device: %q", got)
	}
	// Names differ in case: another folder on a case-sensitive system.
	if got := storedFor("darwin", base, "/media/USB/x", same); got != "../../../USB/x" {
		t.Errorf("case kept: %q", got)
	}
}

func TestLoadJoinsRelative(t *testing.T) {
	base := filepath.Join(t.TempDir(), DirName)
	rel := filepath.Join("..", "repos", "shop")
	if got, want := Load(base, rel), filepath.Join(filepath.Dir(base), "repos", "shop"); got != want {
		t.Errorf("Load = %q, want %q", got, want)
	}
	abs := filepath.Join(t.TempDir(), "x")
	if Load(base, abs) != abs || Load("", rel) != rel {
		t.Error("absolute paths and files outside a data folder are kept")
	}
}

func TestStoredRoundTripsOnThisSystem(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "prog", DirName)
	folder := filepath.Join(root, "repos", "shop")
	stored := Stored(base, folder)
	if filepath.IsAbs(stored) {
		t.Fatalf("a folder on the data folder's volume is stored absolute: %q", stored)
	}
	if got := Load(base, stored); got != folder {
		t.Errorf("round trip: %q, want %q", got, folder)
	}
}

func TestBase(t *testing.T) {
	if Base(filepath.Join("x", DirName)) == "" || Base(filepath.Join("x", "graphvein")) != "" || Base("") != "" {
		t.Error("Base names only a graphvein-data folder")
	}
}

func TestDetect(t *testing.T) {
	// Resolve the temporary folder as Detect does (macOS /var is a link to
	// /private/var; Windows may give an 8.3 short name).
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "graphvein")
	if err := os.WriteFile(exe, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	defer SetExecutableForTest(exe)()
	st, err := Detect()
	if err != nil || st.On || st.Dir != filepath.Join(dir, DirName) {
		t.Fatalf("no data folder: %+v %v", st, err)
	}
	if err := os.Mkdir(st.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if st, err = Detect(); err != nil || !st.On {
		t.Fatalf("data folder: %+v %v", st, err)
	}
}

func TestDetectFollowsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	real := t.TempDir()
	exe := filepath.Join(real, "graphvein")
	os.WriteFile(exe, nil, 0o700)
	os.Mkdir(filepath.Join(real, DirName), 0o700)
	bin := t.TempDir()
	link := filepath.Join(bin, "graphvein")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	defer SetExecutableForTest(link)()
	st, err := Detect()
	resolved, _ := filepath.EvalSymlinks(real)
	if err != nil || !st.On || st.Dir != filepath.Join(resolved, DirName) {
		t.Fatalf("link: %+v %v", st, err)
	}
}

func TestDetectRefusesUnusable(t *testing.T) {
	dir := t.TempDir()
	defer SetExecutableForTest(filepath.Join(dir, "graphvein"))()
	if err := os.WriteFile(filepath.Join(dir, DirName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var unusable *UnusableError
	if _, err := Detect(); !errors.As(err, &unusable) {
		t.Fatalf("a file named graphvein-data: %v", err)
	}
	os.Remove(filepath.Join(dir, DirName))
	if err := os.Mkdir(filepath.Join(dir, DirName), 0o700); err != nil {
		t.Fatal(err)
	}
	old := writeProbe
	writeProbe = func(string) error { return errors.New("read-only file system") }
	defer func() { writeProbe = old }()
	if _, err := Detect(); !errors.As(err, &unusable) || !strings.Contains(err.Error(), "cannot be written") {
		t.Fatalf("a read-only data folder: %v", err)
	}
}
