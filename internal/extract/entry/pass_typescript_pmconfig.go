package entry

import (
	"bufio"
	"bytes"
	"encoding/json"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

// This file reads the package managers' configuration files that can
// change which code of a library is installed without the declaring
// package.json showing it (toolchain rows GTS-24 and GTS-27, extended by
// unit TF2 after review RT A7): pnpm 10 reads `overrides`,
// `patchedDependencies` and `packageExtensions` from `pnpm-workspace.yaml`
// (as from the root package.json's `pnpm` field, which tsParseManifest
// reads); Yarn Berry reads `packageExtensions`, `npmRegistryServer` and
// `npmScopes` from `.yarnrc.yml`; npm and pnpm read `registry` and
// `@scope:registry` from `.npmrc`; Bun reads `registry` and scopes from
// `bunfig.toml`. A setting naming the library (a patch included), a
// registry other than the public npm registry for it, or a file the pass
// cannot parse makes the library's version unknown: its programs and
// servers are not claimed (the setting is visible in the repository, so
// no assumption covers it). Settings that do not change the installed
// code (`packages`, `catalog`, `onlyBuiltDependencies` and the other build
// allowlists, peer and deprecation rules, `nodeLinker`) are not read.

// tsDefaultRegistries are the hosts of the public npm registry.
var tsDefaultRegistries = []string{"registry.npmjs.org", "registry.yarnpkg.com", "registry.npmjs.com"}

// managerConfig returns why a package manager configuration file in
// directory d changes the library lib, or "".
func (p *tsPass) managerConfig(d, lib string) string {
	file := func(name string) ([]byte, bool) {
		f := path.Join(d, name)
		if d == "." || d == "" {
			f = name
		}
		src, ok := p.in.Sources[f]
		return src, ok
	}
	// Closed list 3c: hooks and patch files that may touch any library
	// (a pnpm readPackage hook, a Yarn 1 rc file), and Bun's top-level
	// patchedDependencies (review TV A17).
	for _, name := range []string{".pnpmfile.cjs", ".pnpmfile.mjs", ".yarnrc"} {
		if _, ok := file(name); ok {
			return name + " may change the installed " + lib
		}
	}
	if src, ok := file("package.json"); ok {
		var m map[string]any
		if json.Unmarshal(src, &m) == nil && tsSelectorsName(m["patchedDependencies"], lib) {
			return "package.json patchedDependencies names " + lib
		}
	}
	if src, ok := file("pnpm-workspace.yaml"); ok {
		var cfg map[string]any
		if yaml.Unmarshal(src, &cfg) != nil {
			return "pnpm-workspace.yaml is not read"
		}
		for _, key := range []string{"overrides", "patchedDependencies", "packageExtensions"} {
			if tsSelectorsName(cfg[key], lib) {
				return "pnpm-workspace.yaml " + key + " names " + lib
			}
		}
	}
	if src, ok := file(".yarnrc.yml"); ok {
		var cfg map[string]any
		if yaml.Unmarshal(src, &cfg) != nil {
			return ".yarnrc.yml is not read"
		}
		if tsSelectorsName(cfg["packageExtensions"], lib) {
			return ".yarnrc.yml packageExtensions names " + lib
		}
		if s, ok := cfg["npmRegistryServer"].(string); ok && !tsDefaultRegistry(s) {
			return ".yarnrc.yml npmRegistryServer is not the npm registry"
		}
		if scopes, ok := cfg["npmScopes"].(map[string]any); ok && strings.HasPrefix(lib, "@") {
			scope := strings.TrimPrefix(strings.SplitN(lib, "/", 2)[0], "@")
			if _, ok := scopes[scope]; ok {
				return ".yarnrc.yml npmScopes sets the registry of " + lib
			}
		}
	}
	if src, ok := file(".npmrc"); ok {
		if why := tsRegistryLines(src, lib, "="); why != "" {
			return ".npmrc " + why
		}
	}
	if src, ok := file("bunfig.toml"); ok {
		if why := tsRegistryLines(src, lib, "="); why != "" {
			return "bunfig.toml " + why
		}
	}
	return ""
}

// tsSelectorsName reports a map of package selectors ("name",
// "name@range", "parent>name", "**/name") with a key naming lib.
func tsSelectorsName(v any, lib string) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	for k, sub := range m {
		for _, part := range strings.Split(k, ">") {
			name := strings.TrimPrefix(strings.TrimSpace(part), "**/")
			if at := strings.LastIndex(name, "@"); at > 0 {
				name = name[:at]
			}
			if name == lib {
				return true
			}
		}
		if tsSelectorsName(sub, lib) {
			return true
		}
	}
	return false
}

// tsDefaultRegistry reports a registry URL of the public npm registry.
func tsDefaultRegistry(u string) bool {
	u = strings.Trim(strings.TrimSpace(u), `"'`)
	for _, h := range tsDefaultRegistries {
		if strings.Contains(u, "://"+h) {
			return true
		}
	}
	return false
}

// tsRegistryLines reads `registry` and `@scope:registry` settings (npmrc
// `key=value` lines, bunfig `registry = "..."` lines and inline tables):
// a registry other than the public npm one for every package, or for the
// library's scope.
func tsRegistryLines(src []byte, lib, sep string) string {
	scope := ""
	if strings.HasPrefix(lib, "@") {
		scope = strings.SplitN(lib, "/", 2)[0]
	}
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' || line[0] == '[' {
			continue
		}
		key, val, ok := strings.Cut(line, sep)
		if !ok {
			continue
		}
		key = strings.Trim(strings.TrimSpace(key), `"'`)
		switch {
		case key == "registry" || key == "url" && strings.Contains(val, "://"):
			if !tsDefaultRegistry(val) {
				return "sets a registry other than the npm registry"
			}
		case scope != "" && (key == scope+":registry" || key == scope || key == `"`+scope+`"`):
			if !tsDefaultRegistry(val) {
				return "sets the registry of " + scope
			}
		}
	}
	return ""
}
