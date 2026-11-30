package python

import (
	"path"
	"strings"
)

// CommandModule resolves the dotted module name a command line names
// (row FS-4 of docs/extract/routes.md, T092 Revision 4). Each directory of
// dirs and each package root of the resolver is searched alone with the
// PathFinder reading of the import rows; the result is the one scanned
// module file found. A command's real search path is only partly known
// (its working directory and the installed packages), so any second
// distinct file, a shadowed entry or a standard-library, built-in,
// platform or meta-path top-level name refuses: ok is false. Namespace
// portions name no module (a factory is an attribute of a file).
func (r *ModuleResolver) CommandModule(dirs []string, name string) (string, bool) {
	parts := strings.Split(name, ".")
	top := parts[0]
	if interpreterSet[top] || metaPathSet[top] || stdlibSet[top] || platformSet[top] {
		return "", false
	}
	entries := map[string]bool{}
	var order []string
	for _, d := range append(append([]string(nil), dirs...), r.roots...) {
		d = path.Clean(d)
		if !entries[d] {
			entries[d] = true
			order = append(order, d)
		}
	}
	found := ""
	for _, d := range order {
		f := r.find([]string{d}, parts)
		if f.shadow {
			return "", false
		}
		if f.target.file == "" {
			continue
		}
		if _, scanned := r.files[f.target.file]; !scanned {
			continue
		}
		if found != "" && found != f.target.file {
			return "", false
		}
		found = f.target.file
	}
	return found, found != ""
}

// CommandTasks returns the command strings of a pyproject.toml's task
// runner tables (row FS-4): every string value, or string `cmd` or `shell`
// key of a table value, of a `[tool.<name>.scripts]` or
// `[tool.<name>.tasks]` table, sorted by tool and task name. A document
// the TOML reader cannot read gives none.
func CommandTasks(source string) []string {
	doc, err := parseTOML(source)
	if err != nil {
		return nil
	}
	tool, _ := doc["tool"].(map[string]any)
	var out []string
	for _, name := range sortedKeys(tool) {
		t, _ := tool[name].(map[string]any)
		for _, table := range []string{"scripts", "tasks"} {
			tasks, _ := t[table].(map[string]any)
			for _, task := range sortedKeys(tasks) {
				switch v := tasks[task].(type) {
				case string:
					out = append(out, v)
				case map[string]any:
					for _, key := range []string{"cmd", "shell"} {
						if s, ok := v[key].(string); ok {
							out = append(out, s)
						}
					}
				}
			}
		}
	}
	return out
}
