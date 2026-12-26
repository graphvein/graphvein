package clients

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Next.js public env values (rows NE-1 to NE-D of docs/extract/clients.md,
// "Next.js public env values (T125 NE)"; ADR 0112, which supersedes
// ADR 0100): `next build` replaces every static member read
// `process.env.NEXT_PUBLIC_X` of the code it compiles with the value the
// build process environment holds, which `@next/env` loads from the app
// root's `.env.production.local`, `.env.local`, `.env.production` and
// `.env` (the first file defining the key wins; a key the real
// environment already has is never replaced). Read at link time only.

// NextPublicEnvRows are the rows of the claim contract in table order;
// NE-D is the single default branch and comes last. Every branch reports
// its row through nextEnvTag (TestNEContract keeps code, table and
// fixture 1:1).
var NextPublicEnvRows = []string{"NE-1", "NE-2", "NE-3", "NE-R1", "NE-R2", "NE-R3", "NE-R4", "NE-R5", "NE-R6", "NE-D"}

var nextEnvTagHook func(row string)

// SetNextEnvTagHook installs (or, with nil, removes) the hook every Next.js
// public env branch reports its row to. Tests only.
func SetNextEnvTagHook(hook func(row string)) { nextEnvTagHook = hook }

func nextEnvTag(row string) {
	if nextEnvTagHook != nil {
		nextEnvTagHook(row)
	}
}

// Assumption ids of a call whose path holds an inlined value: NE-V1 for
// a committed file (rows NE-1, NE-2), NE-V2 for a local, ignored file
// (row NE-3, the approved local-env wording).
const (
	AssumeNextEnvBuild = "NE-V1"
	AssumeNextEnvLocal = "NE-V2"
)

// Confidence caps of a link through an inlined value, by the evidence
// band of the assumption it rests on (T104 tiers). NE-V1 is "checked":
// 40 of 40 adjudicated owncast links were right, a Wilson
// 95% lower bound of 0.91, capped at 0.9. NE-V2 has no adjudicated
// sample: "not yet checked on real code", 0.3.
const (
	nextEnvBuildConfidence = 0.9
	nextEnvLocalConfidence = 0.3
)

// nextEnvFiles is the order `@next/env` reads at `next build` (mode
// production); local marks the files a repository ignores by convention.
var nextEnvFiles = []struct {
	name  string
	local bool
}{{".env.production.local", true}, {".env.local", true}, {".env.production", false}, {".env", false}}

// nextEnvValue is one key's definition in an env file of an app root.
type nextEnvValue struct {
	value, file string
	line        int
	local       bool
	// refused names the refusal row of a definition that is no value
	// (NE-R2 outside the grammar or defined twice, NE-R5 secret-looking).
	refused string
}

// nextApp is one Next.js app root with its env table.
type nextApp struct {
	dir string
	// values maps a NEXT_PUBLIC_ key to its winning definition.
	values map[string]nextEnvValue
	// overridden names the keys a build place of the repository names
	// (row NE-R1), refusedAll the file for which the whole app is refused
	// and refusedRow its row (NE-R1 a config or build script, NE-R2 an
	// env file).
	overridden map[string]string
	refusedAll string
	refusedRow string
}

// refuse refuses the whole app for file under row (the first reason
// stays).
func (a *nextApp) refuse(file, row string) {
	if a.refusedAll == "" {
		a.refusedAll, a.refusedRow = file, row
	}
}

// nextEnvState is the link pass's Next.js env table.
type nextEnvState struct {
	apps []*nextApp
	// built maps a file Next.js compiles (row NE-R4) to its app.
	built map[string]*nextApp
}

var (
	nextEnvLine   = regexp.MustCompile(`^(export[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	nextEnvValid  = regexp.MustCompile(`^[A-Za-z0-9\-._~:/?&=%+@,;!*()\[\]]+$`)
	nextBuildRun  = regexp.MustCompile(`(^|[^.\w/-])next\s+build\b|(^|[^.\w/-])(npm|pnpm|yarn)(\s+run)?(\s+-{1,2}[A-Za-z-]+)*\s+build\b`)
	nextConfigEnv = regexp.MustCompile(`(^|[^.\w$])env\s*:|\.env\s*=[^=]|[{,]\s*env\s*[,}]|['"]env['"]\s*:`)
)

// parseNextEnv reads one env file by the NE grammar (row NE-R2): blank
// lines and lines starting with `#` are skipped; every other line must be
// `KEY=V` (optional `export `). It returns the NEXT_PUBLIC_ keys only; a
// key outside the grammar, defined twice or secret-looking is a refused
// definition. ok is false when a line is outside the line grammar (the
// file is then unread as a whole).
func parseNextEnv(src []byte, file string, local bool) (map[string]nextEnvValue, bool) {
	out := map[string]nextEnvValue{}
	for i, raw := range strings.Split(string(src), "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		m := nextEnvLine.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		key, v := m[2], m[3]
		if !strings.HasPrefix(key, "NEXT_PUBLIC_") {
			continue
		}
		def := nextEnvValue{file: file, line: i + 1, local: local}
		switch {
		case secretclass.SecretLookingKey(key) || secretclass.KeyTextSecret(key):
			// Row NE-R5: the value is never read.
			def.refused = "NE-R5"
		case func() bool { _, seen := out[key]; return seen }():
			def.refused = "NE-R2"
		default:
			if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
				v = v[1 : len(v)-1]
			}
			if !nextEnvValid.MatchString(v) {
				def.refused = "NE-R2"
			} else if _, withheld := secretclass.ClassifyValue(key, v); withheld {
				def.refused = "NE-R5"
			} else {
				def.value = v
			}
		}
		out[key] = def
	}
	return out, true
}

// readWorkingEnv reads an env file of the working tree that the scan did
// not keep (an ignored `.env.local`, an uncommitted `.env.production`, a
// symlink the scan does not follow). present is false when nothing of
// that name exists (or there is no working tree); ok is true for a
// regular file of at most 1 MiB of valid UTF-8, whose NEXT_PUBLIC_ values
// only are kept. Anything else present (a symlink, a directory, an
// unreadable or oversized file: Next.js may still read it) refuses the
// app (row NE-R2).
func readWorkingEnv(root, p string) (src []byte, present, ok bool) {
	if root == "" {
		return nil, false, false
	}
	full := filepath.Join(root, filepath.FromSlash(p))
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, false
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, true, false
	}
	raw, err := os.ReadFile(full)
	if err != nil || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, true, false
	}
	return bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), true, true
}

func joinDir(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

// buildPlace reports whether a repository file may set the build's
// environment (row NE-R1): a Dockerfile, a CI workflow or pipeline file,
// a hosting configuration, a package.json (its scripts),
// or a shell script or Makefile that runs a production build.
func buildPlace(p string, src []byte) bool {
	base := path.Base(p)
	switch {
	case strings.HasPrefix(base, "Dockerfile") || strings.HasSuffix(base, ".Dockerfile") || strings.HasSuffix(base, ".dockerfile"):
		return true
	case strings.HasPrefix(p, ".github/workflows/") || base == ".gitlab-ci.yml" || strings.HasPrefix(p, ".circleci/") || base == "azure-pipelines.yml" || base == "bitbucket-pipelines.yml" || base == "Jenkinsfile":
		return true
	case base == "vercel.json" || base == "netlify.toml" || base == "amplify.yml" || base == "app.yaml" || base == "fly.toml" || base == "render.yaml":
		return true
	case base == "package.json":
		return true
	case strings.HasSuffix(base, ".sh") || base == "Makefile" || base == "makefile" || base == "GNUmakefile" || base == "Earthfile":
		// Comment lines name no command (owncast's dev script mentions
		// "the .next build cache" and runs `next dev`).
		for _, line := range strings.Split(string(src), "\n") {
			if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "#") && nextBuildRun.MatchString(line) {
				return true
			}
		}
		return false
	}
	return false
}

// setupNextEnv builds the env table of every Next.js app root.
func (r *resolver) setupNextEnv(sources map[string][]byte, root string, rules testscope.Rules) {
	st := &nextEnvState{built: map[string]*nextApp{}}
	r.nextEnv = st
	dirs := routes.NextProjectDirs(sources)
	if len(dirs) == 0 {
		return
	}
	// Row NE-R1: NEXT_PUBLIC_ names a build place mentions.
	named := map[string]string{}
	namePattern := regexp.MustCompile(`NEXT_PUBLIC_[A-Za-z0-9_]+`)
	var places []string
	for p := range sources {
		places = append(places, p)
	}
	sort.Strings(places)
	for _, p := range places {
		if !buildPlace(p, sources[p]) {
			continue
		}
		for _, n := range namePattern.FindAllString(string(sources[p]), -1) {
			if _, ok := named[n]; !ok {
				named[n] = p
			}
		}
	}
	for _, dir := range dirs {
		app := &nextApp{dir: dir, values: map[string]nextEnvValue{}, overridden: map[string]string{}}
		for n, p := range named {
			app.overridden[n] = p
		}
		for _, name := range []string{"next.config.js", "next.config.mjs", "next.config.cjs", "next.config.ts", "next.config.mts"} {
			cfg := joinDir(dir, name)
			src, ok := sources[cfg]
			if !ok {
				if _, present, _ := readWorkingEnv(root, cfg); present {
					// Row NE-R1: a config the scan did not keep is not read.
					app.refuse(cfg, "NE-R1")
				}
				continue
			}
			if nextConfigEnv.Match(src) {
				// Row NE-R1: an `env` key of the config may define any
				// value; it is not evaluated.
				app.refuse(cfg, "NE-R1")
			}
			if why := readNextConfig(string(src), r.nextConfigPackage(cfg)); why != "" {
				// Row NE-R1: a config outside the read forms may define
				// `env` entries or change process.env (cuc-A1).
				app.refuse(cfg, "NE-R1")
			}
			// Row NE-R1: the app's own config naming a key may set it.
			for _, n := range namePattern.FindAllString(string(src), -1) {
				app.overridden[n] = joinDir(dir, name)
			}
		}
		if src, ok := sources[joinDir(dir, "package.json")]; ok && (bytes.Contains(src, []byte("NODE_ENV")) || bytes.Contains(src, []byte("experimental-build-mode"))) {
			// Row NE-R1: the build may run in mode test or leave the
			// values for a later step.
			app.refuse(joinDir(dir, "package.json"), "NE-R1")
		}
		for _, f := range nextEnvFiles {
			p := joinDir(dir, f.name)
			src, committed := sources[p]
			local := f.local
			if !committed {
				// Row NE-3: a file of the working tree the scan did not
				// keep (ignored or not followed) is read as a local file
				// (cuc-B1); row NE-R2: one that is no regular file refuses
				// the app (cuc-A2).
				read, present, ok := readWorkingEnv(root, p)
				if !present {
					continue
				}
				if !ok {
					app.refuse(p, "NE-R2")
					continue
				}
				src, local = read, true
			}
			defs, ok := parseNextEnv(src, p, local)
			if !ok {
				// Row NE-R2: a file outside the grammar may define any key.
				app.refuse(p, "NE-R2")
				continue
			}
			for key, def := range defs {
				if _, earlier := app.values[key]; !earlier {
					app.values[key] = def
				}
			}
		}
		st.apps = append(st.apps, app)
	}
	r.markNextBuilt(st, rules)
}

// nextConfigPackage reports, for a specifier of the config at cfg,
// whether it names an npm package and no repository file (row NE-R1's
// config forms): the TypeScript resolver's external or declared package,
// never a file it resolves.
func (r *resolver) nextConfigPackage(cfg string) func(spec string) bool {
	return func(spec string) bool {
		if r.modules == nil {
			return false
		}
		res := r.modules.Resolve(cfg, spec)
		return res.File == "" && res.Package()
	}
}

// markNextBuilt marks the files each app's `next build` compiles (row
// NE-R4): the script files reached by resolved static imports from its
// page, app route, middleware and instrumentation modules, inside the app
// root (a file of a deeper app root belongs to that app). Tests and
// next.config itself are never built.
func (r *resolver) markNextBuilt(st *nextEnvState, rules testscope.Rules) {
	owner := func(file string) *nextApp {
		var best *nextApp
		for _, a := range st.apps {
			if a.dir != "." && !strings.HasPrefix(file, a.dir+"/") {
				continue
			}
			if best == nil || best.dir == "." || len(a.dir) > len(best.dir) {
				best = a
			}
		}
		return best
	}
	entry := func(a *nextApp, file string) bool {
		rel := file
		if a.dir != "." {
			rel = strings.TrimPrefix(file, a.dir+"/")
		}
		for _, d := range []string{"pages/", "src/pages/", "app/", "src/app/"} {
			if strings.HasPrefix(rel, d) {
				return true
			}
		}
		name := strings.TrimSuffix(rel, path.Ext(rel))
		return name == "middleware" || name == "src/middleware" || name == "instrumentation" || name == "src/instrumentation" || name == "proxy" || name == "src/proxy"
	}
	var queue []string
	for _, file := range facts.Paths(r.files) {
		if a := owner(file); a != nil && entry(a, file) && testscope.Classify(file, rules) != testscope.Test {
			st.built[file] = a
			queue = append(queue, file)
		}
	}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		a := st.built[file]
		for _, imp := range r.files[file].Imports {
			if r.modules == nil {
				break
			}
			res := r.modules.Resolve(file, imp.Module)
			next := res.File
			if next == "" || res.External {
				continue
			}
			if _, done := st.built[next]; done {
				continue
			}
			if _, indexed := r.files[next]; !indexed || owner(next) != a || testscope.Classify(next, rules) == testscope.Test || strings.HasPrefix(path.Base(next), "next.config.") {
				continue
			}
			st.built[next] = a
			queue = append(queue, next)
		}
	}
}

// nextEnvRead applies the rows to an environment member read in file:
// the inlined value (a path) with its reference, or false (the existing
// rules: the read stays an environment member).
func (ev *evaluation) nextEnvRead(file string, e expr) (urlValue, bool) {
	st := ev.r.nextEnv
	if st == nil || len(st.apps) == 0 || e.Kind != "member_expression" || e.Object == nil || !strings.HasPrefix(e.Name, "NEXT_PUBLIC_") {
		return urlValue{}, false
	}
	process := e.Object.Kind == "member_expression" && e.Object.Name == "env" && e.Object.Object != nil && e.Object.Object.Kind == "identifier" && e.Object.Object.Name == "process"
	if !process {
		return urlValue{}, false
	}
	if e.Operator() == "?." || e.Object.Operator() == "?." {
		// Row NE-R3: Next.js inlines only the static member.
		nextEnvTag("NE-R3")
		return urlValue{}, false
	}
	if b, _, ok, _ := ev.binding(evaluationContext{file: file}, "process"); ok && (b.Module != "" || b.Evaluation != nil) {
		// A module binding named process is not the global.
		nextEnvTag("NE-R3")
		return urlValue{}, false
	}
	a, built := st.built[file]
	if !built {
		nextEnvTag("NE-R4")
		return urlValue{}, false
	}
	if a.refusedAll != "" {
		nextEnvTag(a.refusedRow)
		return urlValue{}, false
	}
	if _, named := a.overridden[e.Name]; named {
		nextEnvTag("NE-R1")
		return urlValue{}, false
	}
	def, ok := a.values[e.Name]
	if !ok {
		nextEnvTag("NE-D")
		return urlValue{}, false
	}
	if def.refused != "" {
		nextEnvTag(def.refused)
		return urlValue{}, false
	}
	if !strings.HasPrefix(def.value, "/") || strings.HasPrefix(def.value, "//") {
		// Row NE-R6: an origin (or any value that is no absolute path)
		// stays an environment member: only host-and-port placement can
		// prove the server an origin names.
		nextEnvTag("NE-R6")
		return urlValue{}, false
	}
	switch {
	case def.local:
		nextEnvTag("NE-3")
	case path.Base(def.file) == ".env.production":
		nextEnvTag("NE-1")
	default:
		nextEnvTag("NE-2")
	}
	ev.evaluated = true
	tier := "build"
	if def.local {
		tier = "local"
	}
	ref := fmt.Sprintf("%s:%d:%s:%s:%s", def.file, def.line, e.Name, tier, def.value)
	return urlValue{kind: "string", text: def.value, pieces: []piece{{literal: true, text: def.value, nextEnv: ref}}}, true
}

// nextEnvUses collects the inlined values the evaluated alternatives of
// a call hold, sorted, each once.
func nextEnvUses(values valueSet) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		for _, p := range v.pieces {
			if p.nextEnv != "" && !seen[p.nextEnv] {
				seen[p.nextEnv] = true
				out = append(out, p.nextEnv)
			}
		}
	}
	sort.Strings(out)
	return out
}

// nextEnvAttributes records the inlined values on a call (attribute
// next_public_env: one entry per value with file, line, key and tier) and
// its assumption ids.
func nextEnvAttributes(attrs map[string]any, uses []string) {
	if len(uses) == 0 {
		return
	}
	var list []map[string]any
	for _, u := range uses {
		parts := strings.SplitN(u, ":", 5)
		if len(parts) != 5 {
			continue
		}
		var line int
		fmt.Sscan(parts[1], &line)
		list = append(list, map[string]any{"file": parts[0], "line": line, "key": parts[2], "value": parts[4], "tier": parts[3]})
	}
	attrs["next_public_env"] = list
}

// nextEnvAssumes adds the NE assumption ids after every other the matcher
// stored.
func nextEnvAssumes(attrs map[string]any) {
	ids := map[string]bool{}
	for _, e := range objectList(attrs["next_public_env"]) {
		if e["tier"] == "local" {
			ids[AssumeNextEnvLocal] = true
		} else {
			ids[AssumeNextEnvBuild] = true
		}
	}
	if len(ids) == 0 {
		return
	}
	assumes, _ := attrs["assumes"].([]string)
	assumes = append([]string(nil), assumes...)
	for _, id := range []string{AssumeNextEnvBuild, AssumeNextEnvLocal} {
		if ids[id] {
			assumes = append(assumes, id)
		}
	}
	attrs["assumes"] = assumes
}

// capNextEnvEdges lowers the confidence of the links of a call whose
// path holds an inlined value to the band of the weakest assumption it
// names: 0.9 when every value is a committed file's (NE-V1, checked),
// 0.3 when one is a local file's (NE-V2, not yet checked on real code).
func capNextEnvEdges(attrs map[string]any, edges []contract.Edge) {
	if _, ok := attrs["next_public_env"]; !ok {
		return
	}
	limit := nextEnvBuildConfidence
	for _, e := range objectList(attrs["next_public_env"]) {
		if e["tier"] == "local" {
			limit = nextEnvLocalConfidence
		}
	}
	for i := range edges {
		if edges[i].Confidence > limit {
			edges[i].Confidence = limit
		}
	}
}

// NextPublicEnvTexts are the shown texts of a call's NE assumptions, one
// per inlined value.
func NextPublicEnvTexts(attrs map[string]any) []LinkAssumption {
	var out []LinkAssumption
	for _, e := range objectList(attrs["next_public_env"]) {
		file, _ := e["file"].(string)
		key, _ := e["key"].(string)
		line := fmt.Sprint(e["line"])
		if e["tier"] == "local" {
			out = append(out, LinkAssumption{ID: AssumeNextEnvLocal, Text: fmt.Sprintf("the value of %s in your local %s (line %s) applies where the Next.js app is built", key, file, line)})
			continue
		}
		out = append(out, LinkAssumption{ID: AssumeNextEnvBuild, Text: fmt.Sprintf("the build that produced the deployed app ran without %s set in its environment (and no next.config plugin defines it), so Next.js inlined the value %s gives it (line %s)", key, file, line)})
	}
	return out
}
