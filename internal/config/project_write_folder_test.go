package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteConfigFileRefusals: a write that fails says what the user can do
// and never names the temporary file or its folder.
func TestWriteConfigFileRefusals(t *testing.T) {
	const denied = "Graphvein isn't allowed to write to the folder of graphvein.yaml. Change the folder's permissions, then save again."
	check := func(err error, code, want string) {
		t.Helper()
		var ne *NotEditableError
		if !errors.As(err, &ne) || ne.Code != code || !strings.HasPrefix(ne.Message, want) || strings.Contains(ne.Message, ".tmp") || strings.Contains(ne.Message, string(filepath.Separator)) {
			t.Errorf("%v, want %s %s", err, code, want)
		}
	}
	// As the write in a read-only folder fails, whoever runs the test.
	check(notWritten("/r/graphvein.yaml", &fs.PathError{Op: "open", Path: "/r/.graphvein-project-1.tmp", Err: fs.ErrPermission}), "read_only_folder", denied)
	dir := t.TempDir()
	check(WriteConfigFile(filepath.Join(dir, "gone", "graphvein.yaml"), nil), "not_saved", "graphvein.yaml couldn't be saved: ")
	if os.Geteuid() > 0 {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		check(WriteConfigFile(filepath.Join(dir, "graphvein.yaml"), nil), "read_only_folder", denied)
	}
}
