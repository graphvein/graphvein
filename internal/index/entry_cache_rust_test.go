package index_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEntryCacheReindexRust checks the Rust pass's view of the entry
// point cache (docs/contract/claims/entry-rust.md, section "Re-index
// cache"): an unchanged re-index replays it; changing one input of each
// class it reads (a Rust source, the manifest, the lockfile, a cargo
// configuration, a toolchain file) runs it and gives the snapshot of a
// first index of the changed repository; a file it reads only the path of
// runs nothing. (The TypeScript pass reads the bytes of files of no
// language and every path, so a new file or a lockfile edit runs it too;
// the Python pass reads every path and directory, so a new file runs it,
// and a Python source edit runs it alone.)
func TestEntryCacheReindexRust(t *testing.T) {
	fixture := "../../testdata/fixtures/entry-rs-round0/revers-a1"
	lock, err := os.ReadFile(filepath.Join(fixture, "Cargo.lock"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(fixture, "Cargo.toml"))
	if err != nil {
		t.Fatal(err)
	}
	main, err := os.ReadFile(filepath.Join(fixture, "src/main.rs"))
	if err != nil {
		t.Fatal(err)
	}
	repo := map[string]string{
		"Cargo.toml": string(manifest), "Cargo.lock": string(lock), "src/main.rs": string(main),
		"src/util.rs": "pub fn helper() {}\n", "app.py": "def main():\n    return 1\n", "README.md": "# tool\n",
	}
	root := t.TempDir()
	writeRepo(t, root, repo)
	s := &passRecorder{Store: open(t)}
	opt := options(t)
	first, _, _ := emit(t, root, s, opt)
	if got := s.take(); !strings.Contains(strings.Join(got, ","), "rust") {
		t.Fatalf("a first index ran %v", got)
	}
	if n := len(entryRecords(first)); n < 3 {
		t.Fatalf("the fixture claims %d entry records", n)
	}
	if _, _, _ = emit(t, root, s, opt); len(s.take()) != 0 {
		t.Fatal("an unchanged re-index ran a pass")
	}
	cases := []struct {
		name, file, text, want string
	}{
		{"rust payload", "src/main.rs", strings.Replace(string(main), "BazQux", "BazQuux", -1), "rust"},
		{"rust lite file", "src/util.rs", "pub fn helper() { let _x = 1; }\n", "rust"},
		{"manifest", "Cargo.toml", strings.Replace(string(manifest), `version = "0.1.0"`, `version = "0.1.1"`, 1), "rust"},
		{"lockfile", "Cargo.lock", strings.Replace(string(lock), `name = "clap_derive"
version = "4.6.9"`, `name = "clap_derive"
version = "4.6.10"`, 1), "rust,typescript"},
		{"cargo configuration", ".cargo/config.toml", "[env]\nFOO = \"1\"\n", "python,rust,typescript"},
		{"toolchain file", "rust-toolchain.toml", "[toolchain]\nchannel = \"stable\"\n", "python,rust,typescript"},
		{"python source", "app.py", "def main():\n    return 2\n", "python"},
		{"markdown", "README.md", "# tool, renamed\n", ""},
	}
	files := map[string]string{}
	for k, v := range repo {
		files[k] = v
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files[c.file] = c.text
			writeRepo(t, root, map[string]string{c.file: c.text})
			got, _, _ := emit(t, root, s, opt)
			if ran := strings.Join(s.take(), ","); ran != c.want {
				t.Fatalf("ran %q, want %q", ran, c.want)
			}
			fresh := t.TempDir()
			writeRepo(t, fresh, files)
			want, _, _ := emit(t, fresh, open(t), opt)
			if !bytes.Equal(got, want) {
				t.Fatalf("the re-index differs from a first index:\n%s\n----\n%s", strings.Join(entryRecords(got), "\n"), strings.Join(entryRecords(want), "\n"))
			}
		})
	}
}
