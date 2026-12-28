package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// release writes the archives of every system, as scripts/release packs
// them, with a small text in the program's place.
func release(t *testing.T, version string, extra string) string {
	t.Helper()
	dir := t.TempDir()
	when := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	var sums strings.Builder
	for _, s := range systems {
		base := fmt.Sprintf("graphvein-%s-%s-%s", version, s.goos, s.goarch)
		names := []string{s.program(), "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES", "README.md"}
		if extra != "" {
			names = append(names, extra)
		}
		var b bytes.Buffer
		name := base + ".tar.gz"
		if s.goos == "windows" {
			name = base + ".zip"
			zw := zip.NewWriter(&b)
			for _, n := range names {
				w, err := zw.CreateHeader(&zip.FileHeader{Name: base + "/" + n, Modified: when})
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(w, "%s of %s", n, s.target())
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
		} else {
			gz := gzip.NewWriter(&b)
			tw := tar.NewWriter(gz)
			for _, n := range names {
				text := fmt.Sprintf("%s of %s", n, s.target())
				if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: base + "/" + n, Size: int64(len(text)), ModTime: when}); err != nil {
					t.Fatal(err)
				}
				fmt.Fprint(tw, text)
			}
			if err := errors.Join(tw.Close(), gz.Close()); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(b.Bytes()), name)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

type packed struct {
	files map[string]string
	modes map[string]int64
}

func unpack(t *testing.T, path string) packed {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	p := packed{map[string]string{}, map[string]int64{}}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return p
		}
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(h.Name, "package/")
		p.files[name], p.modes[name] = string(text), h.Mode
	}
}

// TestMake checks the seven packages: the program and the notices are the
// archive's bytes, each package names its system, and graphvein depends on
// exactly these versions and is published last.
func TestMake(t *testing.T) {
	archives, out := release(t, "v1.2.3-rc.1", ""), t.TempDir()
	names, err := Make("v1.2.3-rc.1", archives, out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 7 || names[6] != "graphvein-1.2.3-rc.1.tgz" || names[5] != "graphvein-win32-arm64-1.2.3-rc.1.tgz" {
		t.Fatalf("packages: %v", names)
	}
	optional := map[string]string{}
	for i, s := range systems {
		p := unpack(t, filepath.Join(out, names[i]))
		for _, n := range []string{s.program(), "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES"} {
			if want := n + " of " + s.target(); p.files[n] != want {
				t.Errorf("%s: %s is %q, want %q", names[i], n, p.files[n], want)
			}
		}
		if p.modes[s.program()] != 0o755 || len(p.files) != 6 {
			t.Errorf("%s: mode %o, files %d", names[i], p.modes[s.program()], len(p.files))
		}
		var m struct {
			Name, Version string
			OS, CPU       []string
			Scripts, Bin  any
			Repository    struct{ URL string }
		}
		if err := json.Unmarshal([]byte(p.files["package.json"]), &m); err != nil {
			t.Fatal(err)
		}
		if m.Name != s.name() || m.Version != "1.2.3-rc.1" || !slices.Equal(m.OS, []string{s.os}) || !slices.Equal(m.CPU, []string{s.cpu}) || m.Scripts != nil || m.Bin != nil || m.Repository.URL != repository {
			t.Errorf("%s: package.json %+v", names[i], m)
		}
		optional[m.Name] = m.Version
	}
	p := unpack(t, filepath.Join(out, names[6]))
	var m struct {
		Name                 string
		Scripts              any
		Dependencies         any
		Bin                  map[string]string
		OptionalDependencies map[string]string
	}
	if err := json.Unmarshal([]byte(p.files["package.json"]), &m); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(m.OptionalDependencies) != fmt.Sprint(optional) || m.Scripts != nil || m.Dependencies != nil {
		t.Errorf("graphvein: %+v", m)
	}
	if start := p.files[m.Bin["graphvein"]]; !strings.HasPrefix(start, "#!/usr/bin/env node\n") {
		t.Errorf("launcher: %.40q", start)
	}
	if p.files["LICENSE"] == "" || p.files["NOTICE"] == "" || p.files["README.md"] == "" {
		t.Error("graphvein lacks its licence, notice or readme")
	}
	// The same archives give the same packages.
	again := t.TempDir()
	if _, err := Make("v1.2.3-rc.1", archives, again, nil); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		a, _ := os.ReadFile(filepath.Join(out, n))
		b, _ := os.ReadFile(filepath.Join(again, n))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between two runs", n)
		}
	}
}

func TestMakeRefuses(t *testing.T) {
	good := release(t, "v1.0.0", "")
	changed := release(t, "v1.0.0", "")
	if err := os.WriteFile(filepath.Join(changed, "graphvein-v1.0.0-linux-amd64.tar.gz"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, version, archives string
		targets                 []string
	}{
		{"version", "1.0.0", good, nil},
		{"missing archives", "v1.0.1", good, nil},
		{"changed archive", "v1.0.0", changed, nil},
		{"unknown target", "v1.0.0", good, []string{"plan9/amd64"}},
		{"a file that is not the release's", "v1.0.0", release(t, "v1.0.0", "package.json"), nil},
	} {
		if names, err := Make(c.version, c.archives, t.TempDir(), c.targets); err == nil {
			t.Errorf("%s: made %v", c.name, names)
		}
	}
}

// TestSystems keeps the packages in step with the release targets.
func TestSystems(t *testing.T) {
	out, err := exec.Command("go", "run", "../release", "-list").Output()
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, s := range systems {
		have = append(have, s.target())
	}
	if want := strings.Fields(string(out)); !slices.Equal(have, want) {
		t.Errorf("npm packages for %v, release targets %v", have, want)
	}
}
