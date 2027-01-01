package testcode

import (
	"bytes"
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/deploy"
)

// Entry points (row TC-E): code that something else than an import loads. No
// import edge shows its use, so the rows that ask who imports a file (TC-2 and
// TC-4) leave it out.

var (
	scriptCode = regexp.MustCompile(`\.(?:[cm]?[jt]sx?|vue|svelte|astro)$`)
	// codeToken is a path of a code file in a command or a configuration.
	codeToken = regexp.MustCompile(`[\w@./\\-]*[\w-]+\.(?:[cm]?[jt]sx?|vue|svelte|astro|sh)\b`)
	// anyToken also takes a path without an extension: node src/server
	anyToken = regexp.MustCompile(`[\w@.-]*(?:/[\w@.-]+)+`)

	// nextPlace are the names that Next.js and its kind load by their place in
	// app/, whatever the folders between are called.
	nextPlace = regexp.MustCompile(`(?:^|/)app/(?:.*/)?(?:page|route|layout|template|default|loading|error|not-found|global-error|global-not-found|forbidden|unauthorized|sitemap|robots|manifest|icon|apple-icon|opengraph-image|twitter-image)\.[cm]?[jt]sx?$|(?:^|/)pages/api/.*\.[cm]?[jt]sx?$`)
	// plusPlace are the files of SvelteKit and Vike, which begin with "+".
	plusPlace = regexp.MustCompile(`(?:^|/)\+[\w.@-]+\.(?:[jt]sx?|svelte|vue)$`)
	// functionPlace are the folders whose files a host serves one by one.
	functionPlace = regexp.MustCompile(`(?:^|/)(?:netlify/(?:edge-)?functions|supabase/functions)/`)
	// servedFolder does the same below the folder of a package.json (Vercel,
	// Cloudflare Pages).
	servedFolder = regexp.MustCompile(`^(?:api|functions)/`)
	// placed are the folders that a framework of placeFrameworks loads, below
	// the folder of the package.json: Next.js, Nuxt, Gatsby and Astro pages,
	// Remix, React Router, TanStack Start and SolidStart routes, Expo's app,
	// Nuxt's and Nitro's server folders.
	placed = regexp.MustCompile(`^(?:src/|app/)?(?:pages|routes|layouts|middleware|plugins)/|^(?:src/)?app/|^(?:src/)?server/(?:api|routes|middleware|plugins|tasks)/|^(?:src/|app/)?(?:middleware|instrumentation|proxy|root|router|entry[.-]\w+|hooks(?:\.\w+)?)\.[cm]?[jt]sx?$`)

	placeFrameworks = regexp.MustCompile(`^(?:next|nuxt|nuxt3|gatsby|astro|vike|vite-plugin-ssr|umi|@umijs/max|expo|expo-router|react-router|nitropack|nitro|blitz|vinxi|@remix-run/.*|@react-router/.*|@tanstack/.*start.*|@tanstack/router-plugin|@sveltejs/kit|@solidjs/start|solid-start|@redwoodjs/.*|@analogjs/.*|@builder\.io/qwik-city|@qwik\.dev/router)$`)

	// testScript is the name of a script that runs the tests or checks the code.
	testScript = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:pre|post)?(?:tests?|e2e|spec|storybook|stories|playwright|cypress|vitest|jest|bench(?:mark)?|lint|eslint|typecheck|format|coverage)(?:$|[^a-z])`)
	testRunner = regexp.MustCompile(`(?:^|[\s/"'])(?:playwright|cypress|vitest|jest|mocha|ava|storybook|start-storybook|eslint|prettier)(?:$|[\s"'])`)
)

// entries finds the files that a place, a manifest, a command or a page names,
// and gives what those stand for that a program puts beside its folder: the
// folders that a Compose file builds or mounts, or a Dockerfile copies.
func (f *finder) entries() map[string]bool {
	shown := map[string]bool{}
	manifests := map[string]*manifest{}
	f.manifests = manifests
	for _, p := range f.files {
		if path.Base(p) == "package.json" {
			if m := readManifest(f.in.Sources[p]); m != nil {
				manifests[path.Dir(p)] = m
			}
		}
	}
	// inside is the suite whose own files name what they start: the scripts of
	// e2e/package.json that prepare its data are its tools.
	inside := false
	// own is the number of folders that a command is looked up in as it stands;
	// those behind them are a container's.
	own := 1 << 30
	add := func(dirs []string, token string) string {
		for i, d := range dirs {
			if i >= own && !strings.Contains(token, "/") && !codeEnd.MatchString(token) {
				// A word of a command is no file of every folder that a container
				// holds.
				break
			}
			if file := f.target(d, token); file != "" {
				if !inside {
					shown[file] = true
				}
				return file
			}
		}
		return ""
	}
	// commands adds the files that a command names, and those that a shell
	// script among them starts.
	commands := func(dirs []string, text string) {
		read := func(dirs []string, text string) (scripts []string) {
			for _, line := range strings.Split(text, "\n") {
				if testRunner.MatchString(line) {
					continue
				}
				for _, t := range append(codeToken.FindAllString(line, -1), anyToken.FindAllString(line, -1)...) {
					if file := add(dirs, t); strings.HasSuffix(file, ".sh") {
						scripts = append(scripts, file)
					}
				}
			}
			return scripts
		}
		for _, sh := range read(dirs, text) {
			read(append(slices.Clone(dirs), path.Dir(sh)), string(f.in.Sources[sh]))
		}
	}
	for dir, m := range manifests {
		inside = f.inSuite(path.Join(dir, "package.json"))
		for _, t := range m.targets {
			if !strings.Contains(t, "*") {
				add([]string{dir}, t)
			} else if re, ok := glob(strings.ReplaceAll(strings.TrimPrefix(t, "./"), "*", "**")); ok && !m.private {
				// A published package gives every file of the pattern away.
				for _, p := range f.files {
					if rel, in := strings.CutPrefix("/"+p, path.Join("/", dir)+"/"); (in || dir == ".") && scriptCode.MatchString(p) {
						if dir == "." {
							rel = p
						}
						if re.MatchString(rel) {
							shown[p] = true
						}
					}
				}
			}
		}
		for name, command := range m.scripts {
			if !testScript.MatchString(name) {
				commands([]string{dir}, command)
			}
		}
	}
	contexts := f.contexts()
	for _, p := range f.files {
		base, text := path.Base(p), string(f.in.Sources[p])
		switch {
		case f.named[p]:
		case scriptCode.MatchString(p) && f.placedIn(p, manifests):
			shown[p] = true
		}
		inside = f.inSuite(p)
		up := []string{path.Dir(p)}
		for d := path.Dir(p); d != "."; {
			d = path.Dir(d)
			up = append(up, d)
		}
		switch {
		case deploy.DockerfileName(p) || deploy.ComposeFile(p):
			var kept []string
			for _, line := range strings.Split(text, "\n") {
				if t := strings.TrimSpace(line); !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "COPY ") && !strings.HasPrefix(t, "ADD ") {
					kept = append(kept, line)
				}
			}
			own = len(up)
			commands(append(up, contexts...), strings.Join(kept, "\n"))
			own = 1 << 30
		case base == "Procfile" || base == "vercel.json" || base == "app.yaml" || base == "nodemon.json" || strings.HasPrefix(base, "ecosystem.config.") || strings.HasPrefix(base, "wrangler.") || strings.HasPrefix(base, "serverless.") || strings.HasPrefix(base, "fly.") && strings.HasSuffix(base, ".toml"):
			commands(up, text)
		case strings.HasSuffix(base, ".html"):
			for _, m := range pageScript.FindAllStringSubmatch(text, -1) {
				add(up, strings.TrimPrefix(m[1], "/"))
			}
		case vitestFile.MatchString(base) || bundlerFile.MatchString(base):
			for _, v := range literals(text) {
				if !v.regex && slices.ContainsFunc(v.path, func(k string) bool {
					return k == "entry" || k == "entries" || k == "input" || k == "entryPoints"
				}) {
					add(up, v.text)
				}
			}
		case base == "Makefile" || base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk") || base == "justfile":
			f.makefile(p, text, up, commands)
		}
	}
	return shown
}

var (
	pageScript  = regexp.MustCompile(`(?i)<script[^>]*\bsrc\s*=\s*["']([^"'?#]+)`)
	bundlerFile = regexp.MustCompile(`^(?:tsup|tsdown|webpack|rspack|rollup|rolldown|rsbuild|rslib|esbuild|unbuild|build)(?:[.-][\w-]+)*\.config\.[cm]?[jt]s$`)
)

// target is the source file that a path of a manifest or a command stands for:
// the file, the file without an extension or an index in the folder, and the
// source behind an output folder.
func (f *finder) target(dir, token string) string {
	token = strings.TrimPrefix(strings.ReplaceAll(token, `\`, "/"), "./")
	token = strings.TrimPrefix(token, "/")
	if token == "" || token == "." {
		return ""
	}
	tries := []string{token}
	parts := strings.Split(token, "/")
	for i, part := range parts[:len(parts)-1] {
		if part == "dist" || part == "build" || part == "lib" || part == "out" || part == "output" || part == ".output" {
			rest := parts[i+1:]
			if rest[0] == "esm" || rest[0] == "cjs" || rest[0] == "src" {
				if rest = rest[1:]; len(rest) == 0 {
					break
				}
			}
			before := parts[:i]
			tries = append(tries, path.Join(append(append(slices.Clone(before), "src"), rest...)...), path.Join(append(slices.Clone(before), rest...)...))
			break
		}
	}
	// A container's folder: /app/src/server.js
	for _, root := range []string{"app/", "usr/src/app/", "usr/app/", "srv/", "code/", "workspace/", "home/node/app/"} {
		if t, ok := strings.CutPrefix(token, root); ok {
			tries = append(tries, t)
		}
	}
	for _, t := range tries {
		full := path.Join(dir, t)
		if strings.HasPrefix(full, "..") {
			continue
		}
		if _, ok := f.in.Sources[full]; ok && (scriptCode.MatchString(full) || strings.HasSuffix(full, ".sh")) {
			return full
		}
		stem := codeEnd.ReplaceAllString(full, "")
		for _, s := range []string{stem, full, full + "/index"} {
			for _, ext := range []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"} {
				if _, ok := f.in.Sources[s+ext]; ok {
					return s + ext
				}
			}
		}
	}
	return ""
}

var codeEnd = regexp.MustCompile(`(?:\.d)?\.[cm]?[jt]sx?$`)

// placedIn reports a file that a framework loads by its place.
func (f *finder) placedIn(p string, manifests map[string]*manifest) bool {
	if nextPlace.MatchString(p) || plusPlace.MatchString(p) {
		return true
	}
	if functionPlace.MatchString(p) {
		return true
	}
	for d := path.Dir(p); ; d = path.Dir(d) {
		if m := manifests[d]; m != nil {
			rel := p
			if d != "." {
				rel = strings.TrimPrefix(p, d+"/")
			}
			if servedFolder.MatchString(rel) && !m.runs {
				return true
			}
			if placed.MatchString(rel) {
				for a := d; ; a = path.Dir(a) {
					if o := manifests[a]; o != nil && o.framework {
						return true
					}
					// A package of end-to-end tests has page objects in pages/:
					// the framework above it is none of its own.
					if a == "." || m.runs {
						return false
					}
				}
			}
			return false
		}
		if d == "." {
			return false
		}
	}
}

// contexts are the folders that become a container's own: what a Compose file
// builds or mounts, and what a Dockerfile copies.
func (f *finder) contexts() []string {
	found := map[string]bool{}
	for _, p := range f.files {
		var folders [][]byte
		text := f.in.Sources[p]
		switch {
		case deploy.ComposeFile(p):
			for _, m := range composeFolder.FindAllSubmatch(text, -1) {
				folders = append(folders, append(m[1], m[2]...))
			}
		case deploy.DockerfileName(p):
			for _, m := range copied.FindAllSubmatch(text, -1) {
				if words := bytes.Fields(m[1]); len(words) > 1 {
					folders = append(folders, words[:len(words)-1]...)
				}
			}
		}
		for _, folder := range folders {
			name := strings.Trim(string(folder), "\"'")
			for d := path.Dir(p); ; d = path.Dir(d) {
				if dir := path.Join(d, name); dir != "." && !strings.HasPrefix(dir, "..") && f.folder(dir) {
					found[dir] = true
				}
				if d == "." || deploy.ComposeFile(p) {
					break
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

var (
	composeFolder = regexp.MustCompile(`(?m)^\s*(?:build|context)\s*:\s*([\w./"'-]+)|^\s*-\s*["']?(\.{0,2}/?[\w./-]+):/`)
	copied        = regexp.MustCompile(`(?m)^\s*(?:COPY|ADD)\s+((?:--\S+\s+)*[^\n]+)$`)
	recipeOf      = regexp.MustCompile(`^([\w./ -]+?)\s*:`)
	enters        = regexp.MustCompile(`(?:\bcd\s+|\s-C\s*)([\w./-]+)`)
)

// folder reports a folder of the repository.
func (f *finder) folder(dir string) bool {
	i, _ := slices.BinarySearch(f.files, dir+"/")
	return i < len(f.files) && strings.HasPrefix(f.files[i], dir+"/")
}

// makefile reads the recipes of a Makefile, but for those that test or check.
func (f *finder) makefile(p, text string, up []string, commands func([]string, string)) {
	skip := false
	for _, line := range strings.Split(text, "\n") {
		if m := recipeOf.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, " ") {
			skip = testScript.MatchString(m[1])
		}
		if skip || strings.HasPrefix(line, "#") {
			continue
		}
		dirs := slices.Clone(up)
		for _, m := range enters.FindAllStringSubmatch(line, -1) {
			dirs = append(dirs, path.Join(path.Dir(p), m[1]))
		}
		commands(dirs, line)
	}
}

// production is the principle of the contract: a file that holds a route, starts
// a server or holds a command is no test code by any row, unless it uses the test
// runner itself or lies in the folder that a runner of end-to-end tests names as
// its tests and nothing starts it. A file that something else than an import
// loads is none either.
func (f *finder) production(p string) bool {
	return f.shown[p] || !f.inSuite(p) && f.works(p)
}

// works reports a file that holds a route, starts a server or holds a command, and
// doesn't use the test runner itself.
func (f *finder) works(p string) bool {
	v, ok := f.working[p]
	if !ok {
		v = holdsWork(p, f.in.Sources[p])
		f.working[p] = v
	}
	return v
}

// inSuite reports a file in the folder of a runner of end-to-end tests: the
// testDir of Playwright, or a folder called e2e that has the runner's
// configuration in it.
func (f *finder) inSuite(p string) bool {
	return f.suiteRuns(p) || slices.ContainsFunc(f.suitesNamed, func(dir string) bool { return strings.HasPrefix(p, dir+"/") })
}

// manifest is what the rows read of a package.json.
type manifest struct {
	// targets are the files it names as the package's own.
	targets []string
	scripts map[string]string
	// framework: it depends on one that loads files by their place; runs: on a
	// runner of end-to-end tests, and on no such framework.
	framework, runs bool
	private         bool
}

func readManifest(source []byte) *manifest {
	var raw map[string]any
	if json.Unmarshal(source, &raw) != nil {
		return nil
	}
	m := &manifest{scripts: map[string]string{}, private: raw["private"] == true}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			m.targets = append(m.targets, v)
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	for _, k := range []string{"main", "module", "browser", "source", "bin", "exports", "worker"} {
		walk(raw[k])
	}
	if s, ok := raw["scripts"].(map[string]any); ok {
		for name, v := range s {
			if text, ok := v.(string); ok {
				m.scripts[name] = text
			}
		}
	}
	for _, k := range []string{"dependencies", "devDependencies", "peerDependencies"} {
		deps, _ := raw[k].(map[string]any)
		for name := range deps {
			m.framework = m.framework || placeFrameworks.MatchString(name)
			m.runs = m.runs || name == "@playwright/test" || name == "playwright" || name == "cypress"
		}
	}
	m.runs = m.runs && !m.framework
	return m
}
