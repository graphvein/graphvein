package typescript

import (
	"path"
	"strings"
)

// DeclarationSource finds the source of a declaration file that an import
// names and the repository does not hold, because a build writes it (row
// TR-C10 of docs/extract/trpc.md): module is a relative path or a path in a
// workspace package, a TypeScript configuration of the repository writes
// declarations into a folder above it, and exactly one file of that
// configuration's program has the rest of the path. output is the missing
// file's path without an extension. The answer is an assumption, never a
// resolution: no import edge reads it.
func (r *ModuleResolver) DeclarationSource(file, module string) (source, output string) {
	if v := r.Resolve(file, module); v.File != "" || v.Package() {
		return "", ""
	}
	switch {
	case strings.HasPrefix(module, "./") || strings.HasPrefix(module, "../"):
		output = path.Join(path.Dir(file), module)
	default:
		name := packageName(module)
		dir, ok := r.LinkedPackageDir(file, name)
		if !ok || name == module {
			return "", ""
		}
		output = path.Join(dir, strings.TrimPrefix(module, name+"/"))
	}
	output = removeFileExtension(output)
	for _, cfg := range r.inventory {
		base := path.Base(cfg)
		if !strings.HasPrefix(base, "tsconfig") || !strings.HasSuffix(base, ".json") || !within(path.Dir(cfg), output) {
			continue
		}
		c := r.tsConfigAt(cfg)
		if c.unread != "" || c.options.noEmit || c.options.outFile != "" || !c.options.declaration && !c.options.composite {
			continue
		}
		o := c.options
		out := o.declarationDir
		if out == "" {
			out = o.outDir
		}
		if out == "" || !within(out, output) || out == output {
			continue
		}
		rel := relPath(out, output)
		for _, f := range sortedKeys(r.programFilesOf(c)) {
			if hasAnySuffix(f, declarationExtensions) || strings.HasSuffix(f, ".json") || within(out, f) {
				continue
			}
			stem := removeFileExtension(f)
			if o.rootDir != "" && stem != path.Join(o.rootDir, rel) || stem != rel && !strings.HasSuffix(stem, "/"+rel) {
				continue
			}
			if source != "" && source != f {
				return "", ""
			}
			source = f
		}
	}
	if source == "" {
		return "", ""
	}
	return source, output
}
