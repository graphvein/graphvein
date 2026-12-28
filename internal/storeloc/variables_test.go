package storeloc

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/workspace"
)

// TestVariables: only the variables that decide where the index is are named.
func TestVariables(t *testing.T) {
	base, folder := t.TempDir(), t.TempDir()
	names := []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", workspace.EnvFile, EnvStoreDir, EnvSQLitePath, EnvPostgres}
	t.Setenv("HOME", filepath.Join(base, "home"))
	config := filepath.Join(base, "config")
	stores := filepath.Join(config, "graphvein", StoresFileName)
	if err := os.MkdirAll(filepath.Dir(stores), 0o700); err != nil {
		t.Fatal(err)
	}
	xdg := func(name string) []string { // Linux's rule only
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			return nil
		}
		return []string{name}
	}
	write := func(path, text string) func() {
		return func() {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	defaultDir := write(stores, "version: 1\ndefault_dir: "+filepath.ToSlash(filepath.Join(base, "mine"))+"\n")
	for _, c := range []struct {
		name  string
		env   map[string]string
		first func()
		want  []string
	}{
		{name: "nothing set"},
		{name: "the data folder", env: map[string]string{"XDG_DATA_HOME": filepath.Join(base, "data")}, want: xdg("XDG_DATA_HOME")},
		{name: "a configuration folder without stores.yaml", env: map[string]string{"XDG_CONFIG_HOME": filepath.Join(base, "none")}},
		{name: "team mode wins", env: map[string]string{EnvPostgres: "postgres://a:b@c/d", EnvSQLitePath: "x.db"}, want: []string{EnvPostgres}},
		{name: "one file", env: map[string]string{EnvSQLitePath: "./x.db", "XDG_DATA_HOME": filepath.Join(base, "data")}, want: []string{EnvSQLitePath}},
		{name: "a stores folder", env: map[string]string{EnvStoreDir: filepath.Join(base, "s")}, want: []string{EnvStoreDir}},
		{name: "two that say the same", env: map[string]string{EnvStoreDir: filepath.Join(base, "data", "graphvein", "stores"), "XDG_DATA_HOME": filepath.Join(base, "data")}, want: []string{EnvStoreDir}},
		{name: "default_dir through the configuration folder", first: defaultDir, env: map[string]string{"XDG_CONFIG_HOME": config, "XDG_DATA_HOME": filepath.Join(base, "data")}, want: xdg("XDG_CONFIG_HOME")},
		{name: "default_dir through the registry", env: map[string]string{workspace.EnvFile: filepath.Join(filepath.Dir(stores), workspace.FileName)}, want: []string{workspace.EnvFile}},
		{name: "inside the folder", first: write(filepath.Join(folder, InFolderDir, StoreFile), "x"), env: map[string]string{"XDG_DATA_HOME": filepath.Join(base, "data")}},
	} {
		if c.first != nil {
			c.first()
		}
		for _, n := range names {
			t.Setenv(n, c.env[n])
		}
		if got := Variables(folder, os.Getenv); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
