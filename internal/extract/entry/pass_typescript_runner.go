package entry

import (
	"path"
	"sort"
	"strings"
)

// This file reads the package scripts that run a program's entry file
// (toolchain rows GTS-44 and GTS-45 of the TypeScript toolchain audit) and
// the compiler options that decide, for a program run by ts-node, the
// module format and the interop of a default import of a CommonJS module
// (GTS-22): with them the pass reads the yargs 17.x singleton (row
// EYA-K3), which only a CommonJS load of `yargs` exports.

// scriptRuns reports a package script of the file's package that runs
// the file with a runner the rows read (ts-node, tsx, node, babel-node;
// GTS-44, GTS-45, GTS-50).
func (p *tsPass) scriptRuns(file string) bool {
	for _, r := range p.runsOf(file) {
		if r.runner != "" {
			return true
		}
	}
	return false
}

// tsBabelNodeFlagArgs are the @babel/node 7.28.0 options that take a
// value (`lib/program-setup.js`: `[value]` options; `--no-babelrc` takes
// none). babel-node runs the file as the main module (`_babel-node.js`:
// `Module.runMain()` after setting process.argv).
var tsBabelNodeFlagArgs = map[string]bool{
	"-r": true, "--require": true, "-o": true, "--only": true, "-i": true, "--ignore": true, "-x": true, "--extensions": true,
	"--config-file": true, "--env-name": true, "--root-mode": true, "-w": true, "--plugins": true, "-b": true, "--presets": true,
}

// tsShellCommands splits a package script into its commands (`&&`, `||`,
// `;`, `|`, `&`) and each command into words (single and double quotes
// kept together, the quotes removed). ok is false for a script whose
// words the split cannot know: command substitution (`$(..)`, backquotes),
// an unbalanced quote or an escape.
func tsShellCommands(script string) ([][]string, bool) {
	if strings.Contains(script, "$(") || strings.ContainsAny(script, "`\\\x00") {
		return nil, false
	}
	var cmds [][]string
	var cur []string
	var word strings.Builder
	inWord := false
	quote := byte(0)
	flush := func() {
		if inWord {
			cur = append(cur, word.String())
			word.Reset()
			inWord = false
		}
	}
	end := func() {
		flush()
		if len(cur) > 0 {
			cmds = append(cmds, cur)
		}
		cur = nil
	}
	for i := 0; i < len(script); i++ {
		c := script[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == ' ' || c == '\t' || c == '\n':
			flush()
		case c == '&' || c == '|' || c == ';':
			end()
			if i+1 < len(script) && (script[i+1] == '&' || script[i+1] == '|') {
				i++
			}
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	end()
	return cmds, true
}

// tsCommandTool strips what runs a package's tool from a command's words:
// environment assignments (`X=1`, `cross-env X=1`, `env X=1`) and the
// package managers' exec forms (`npx`, `pnpm exec`, `pnpm`, `yarn`,
// `bunx`); it returns the tool's name and its arguments.
func tsCommandTool(words []string) (string, []string) {
	i := 0
	for i < len(words) {
		w := words[i]
		switch {
		case w == "cross-env" || w == "env":
			i++
			continue
		case strings.Contains(w, "=") && !strings.HasPrefix(w, "-") && strings.IndexByte(w, '=') > 0 && tsEnvName(w[:strings.IndexByte(w, '=')]):
			i++
			continue
		case w == "npx" || w == "bunx" || w == "yarn" || w == "pnpm" || w == "exec" && i > 0 && words[i-1] == "pnpm":
			i++
			for i < len(words) && (words[i] == "--no-install" || words[i] == "-y" || words[i] == "--yes" || words[i] == "--silent" || words[i] == "-s") {
				i++
			}
			continue
		}
		break
	}
	if i >= len(words) {
		return "", nil
	}
	tool := words[i]
	if strings.HasPrefix(tool, "./node_modules/.bin/") || strings.HasPrefix(tool, "node_modules/.bin/") {
		tool = path.Base(tool)
	}
	return tool, words[i+1:]
}

// tsCommandEnv returns the environment assignments before a command's
// tool (`X=1 tool`, `cross-env X=1 tool`, `env X=1 tool`).
func tsCommandEnv(words []string) map[string]string {
	env := map[string]string{}
	for _, w := range words {
		if w == "cross-env" || w == "env" {
			continue
		}
		eq := strings.IndexByte(w, '=')
		if eq <= 0 || strings.HasPrefix(w, "-") || !tsEnvName(w[:eq]) {
			break
		}
		env[w[:eq]] = w[eq+1:]
	}
	return env
}

// tsNodeEnvRead are the ts-node 10.9.2 environment variables
// (dist/index.js DEFAULTS) that change nothing the rows read: as the
// options of tsNodeFlagsRead. TS_NODE_PROJECT is read as --project.
var tsNodeEnvRead = map[string]bool{"TS_NODE_TRANSPILE_ONLY": true, "TS_NODE_TYPE_CHECK": true, "TS_NODE_FILES": true,
	"TS_NODE_PRETTY": true, "TS_NODE_LOG_ERROR": true, "TS_NODE_IGNORE_DIAGNOSTICS": true, "TS_NODE_COMPILER_HOST": true,
	"TS_NODE_PREFER_TS_EXTS": true, "TS_NODE_SKIP_IGNORE": true, "TS_NODE_IGNORE": true, "TS_NODE_DEBUG": true,
	"TS_NODE_HISTORY": true, "TS_NODE_EXPERIMENTAL_REPL_AWAIT": true}

// tsNodeEnvInert are Node environment variables that change neither
// compilation nor module resolution (the program may read them: GTS-31).
var tsNodeEnvInert = map[string]bool{"NODE_ENV": true, "NODE_NO_WARNINGS": true, "NODE_DEBUG": true, "NODE_TLS_REJECT_UNAUTHORIZED": true,
	"NODE_EXTRA_CA_CERTS": true, "NODE_DISABLE_COLORS": true, "NODE_PENDING_DEPRECATION": false}

// tsApplyEnv reads the environment a script command sets for its runner
// (toolchain row GTS-44, extended by unit TF2 after review RT A8): ts-node
// reads TS_NODE_PROJECT as --project (an explicit --project wins) and the
// variables of tsNodeEnvRead change nothing the rows read; any other
// TS_NODE_ or TSX_ variable, NODE_OPTIONS, NODE_PATH and any other NODE_
// variable outside tsNodeEnvInert may change the compilation, the module
// resolution or preload code: the run is not read. Other variables are
// inputs of the program (GTS-31).
func tsApplyEnv(r *tsRun, env map[string]string) {
	for k, v := range env {
		switch {
		case k == "TS_NODE_PROJECT" && (r.runner == "ts-node" || r.runner == "ts-node-esm"):
			if r.project == "" {
				r.project = v
			}
		case tsNodeEnvRead[k] && (r.runner == "ts-node" || r.runner == "ts-node-esm"):
		case strings.HasPrefix(k, "TS_NODE_") || strings.HasPrefix(k, "TSX_") || strings.HasPrefix(k, "NODE_") && !tsNodeEnvInert[k]:
			r.unread = true
		}
	}
}

func tsEnvName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// tsRun is one script command that runs a program's entry file.
type tsRun struct {
	runner  string   // "ts-node", "ts-node-esm", "tsx", "node", or "" (a form the rows do not read)
	project string   // ts-node --project (or TS_NODE_PROJECT), tsx --tsconfig
	require []string // ts-node -r/--require preloads
	unread  bool     // a flag the rows do not read
	// repoPreload: a preload of a repository file (a -r, --require or
	// --import value that is a path, or NODE_OPTIONS doing so).
	repoPreload bool
}

// tsNodeFlagArgs are the ts-node 10.9.2 options that take a value
// (dist/bin.js parseArgv, the `arg` spec: String and [String] options and
// their aliases); every other option is Boolean or a count.
var tsNodeFlagArgs = map[string]string{
	"--eval": "eval", "-e": "eval", "--require": "require", "-r": "require", "--cwd": "cwd", "--dir": "cwd",
	"--compiler": "compiler", "-C": "compiler", "--compilerOptions": "compilerOptions", "--compiler-options": "compilerOptions",
	"-O": "compilerOptions", "--project": "project", "-P": "project", "--ignoreDiagnostics": "ignoreDiagnostics",
	"--ignore-diagnostics": "ignoreDiagnostics", "-D": "ignoreDiagnostics", "--ignore": "ignore", "-I": "ignore",
	"--transpiler": "transpiler", "--scopeDir": "scopeDir", "--scope-dir": "scopeDir",
	"--experimentalSpecifierResolution": "esr", "--experimental-specifier-resolution": "esr",
}

// tsNodeFlagsRead are the ts-node options that change nothing the rows
// read (type checking, diagnostics, the compiler host, the transpiler
// used for the same emit, file lookup).
var tsNodeFlagsRead = map[string]bool{
	"--transpileOnly": true, "--transpile-only": true, "-T": true, "--typeCheck": true, "--type-check": true,
	"--files": true, "--pretty": true, "--logError": true, "--log-error": true, "--compilerHost": true,
	"--compiler-host": true, "-H": true, "--ignoreDiagnostics": true, "--ignore-diagnostics": true, "-D": true,
	"--preferTsExts": true, "--prefer-ts-exts": true, "--scriptMode": true, "--script-mode": true, "-s": true,
	"--skipIgnore": true, "--skip-ignore": true, "--ignore": true, "-I": true,
}

// runsOf returns the script commands of the entry's package that run the
// entry file (GTS-44): the runner a command names and its options.
func (p *tsPass) runsOf(entry string) []tsRun {
	dir, ok := p.packageDir(entry)
	if !ok {
		return nil
	}
	mf := path.Join(dir, "package.json")
	if dir == "." {
		mf = "package.json"
	}
	m, _ := p.manifest(mf)
	var names []string
	for k := range m.scripts {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []tsRun
	rel := strings.TrimPrefix(entry, dir+"/")
	if dir == "." {
		rel = entry
	}
	for _, name := range names {
		script := m.scripts[name]
		cmds, ok := tsShellCommands(script)
		// `export X=v` in an earlier command of the script sets the
		// environment of the later ones (review TV A18).
		exported := map[string]string{}
		if !ok {
			if strings.Contains(script, path.Base(rel)) {
				// A script whose words are not known names the file: which
				// runner runs it is not known.
				out = append(out, tsRun{})
			}
			continue
		}
		for _, words := range cmds {
			if len(words) > 0 && words[0] == "export" {
				for _, w := range words[1:] {
					if k, v, ok := strings.Cut(w, "="); ok && tsEnvName(k) {
						exported[k] = v
					}
				}
				continue
			}
			tool, args := tsCommandTool(words)
			if r, file, ok := tsRunOf(tool, args); ok && tsSameScript(dir, file, entry) {
				env := map[string]string{}
				for k, v := range exported {
					env[k] = v
				}
				for k, v := range tsCommandEnv(words) {
					env[k] = v
				}
				tsApplyEnv(&r, env)
				if v, ok := env["NODE_OPTIONS"]; ok && tsOptionsPreload(v) {
					r.repoPreload = true
				}
				out = append(out, r)
			}
		}
	}
	return out
}

// tsSameScript reports a script path (relative to the package directory
// the script runs in) naming the entry file, with or without its
// extension (ts-node and Node's CommonJS loader add `.ts` and `.js`).
func tsSameScript(dir, file, entry string) bool {
	if file == "" {
		return false
	}
	t := path.Clean(path.Join(dir, file))
	return t == entry || t+path.Ext(entry) == entry
}

// tsRunOf reads one command that may run a file: its runner, options and
// the file. ok is false for a command that runs no file the rows name.
func tsRunOf(tool string, args []string) (tsRun, string, bool) {
	switch tool {
	case "ts-node", "ts-node-esm", "ts-node-script", "ts-node-transpile-only", "ts-node-cwd":
		r := tsRun{runner: "ts-node"}
		if tool == "ts-node-esm" {
			r.runner = "ts-node-esm"
		}
		if tool == "ts-node-cwd" {
			r.unread = true
		}
		for i := 0; i < len(args); i++ {
			a := args[i]
			if !strings.HasPrefix(a, "-") {
				return r, a, true
			}
			name, val, hasVal := strings.Cut(a, "=")
			if kind, ok := tsNodeFlagArgs[name]; ok {
				if !hasVal {
					if i+1 >= len(args) {
						return r, "", false
					}
					i++
					val = args[i]
				}
				switch kind {
				case "require":
					r.require = append(r.require, val)
					r.repoPreload = r.repoPreload || tsRepoPreload(val)
				case "project":
					r.project = val
				case "ignoreDiagnostics", "ignore":
				default:
					// -e (no file), --compilerOptions, --compiler, --cwd,
					// --transpiler, --scopeDir: not read.
					r.unread = true
				}
				continue
			}
			switch {
			case name == "--esm":
				r.runner = "ts-node-esm"
			case tsNodeFlagsRead[name]:
			default:
				r.unread = true
			}
		}
		return r, "", false
	case "babel-node":
		// Its compilation follows the repository's Babel configuration,
		// which the rows do not read: the standing reading (GTS-45).
		r := tsRun{runner: tool, unread: true}
		for i := 0; i < len(args); i++ {
			a := args[i]
			if !strings.HasPrefix(a, "-") {
				return r, a, true
			}
			name, _, hasVal := strings.Cut(a, "=")
			switch {
			case name == "--no-babelrc":
			case tsBabelNodeFlagArgs[name]:
				if !hasVal {
					i++
				}
			default:
				// -e/-p (no file) or a flag passed on to node: where the
				// file starts is not read.
				return tsRun{}, "", false
			}
		}
		return tsRun{}, "", false
	case "tsx", "node":
		r := tsRun{runner: tool}
		for i := 0; i < len(args); i++ {
			a := args[i]
			if !strings.HasPrefix(a, "-") {
				if tool == "tsx" && (a == "watch") {
					continue
				}
				return r, a, true
			}
			if tool == "tsx" && (a == "--tsconfig" || strings.HasPrefix(a, "--tsconfig=")) {
				// The configuration tsx compiles with (unit TF3): compared
				// with the ones the resolver reads (tsCompilationRead).
				if v, ok := strings.CutPrefix(a, "--tsconfig="); ok {
					r.project = v
				} else if i+1 < len(args) {
					i++
					r.project = args[i]
				}
				continue
			}
			name, val, hasVal := strings.Cut(a, "=")
			if tool == "node" && tsNodeFlagsListed[name] {
				continue
			}
			r.unread = true
			preload := name == "-r" || name == "--require" || name == "--import" || name == "--loader" || name == "--experimental-loader"
			if !hasVal && (preload || a == "--conditions" || a == "-C" || a == "--env-file") && i+1 < len(args) {
				i++
				val = args[i]
			}
			if preload && tsRepoPreload(val) {
				r.repoPreload = true
			}
		}
	}
	return tsRun{}, "", false
}

// tsCJSMode is what the scripts and options prove about a program's
// module format (GTS-22, GTS-44): cjs marks a program every script of
// its package runs with ts-node in CommonJS mode with esModuleInterop
// (the default import of a CommonJS module is its module.exports);
// preloaded marks a package preload (`-r <package>`) of those scripts.
type tsCJSMode struct {
	cjs, preloaded bool
	// refused: ts-node would compile the program to CommonJS with a
	// TypeScript release whose emit order the oracle did not confirm
	// (GTS-51): the program is not claimed.
	refused bool
	// built: the program runs tsc's CommonJS output of its sources
	// (GTS-46, GTS-51); unproven: the format of the output it runs is not
	// proven (orderUnproven).
	built, unproven bool
}

// cjsMode decides the module format of a program's entry (GTS-22, GTS-44,
// GTS-45): every script of the entry's package that runs the entry runs
// it with ts-node 10 (declared in the package chain), without --esm and
// without options the rows do not read, with one --project (or none), and
// preloads only packages; the tsconfig.json ts-node reads (the nearest
// above the entry, or the --project file; ts-node 10's script mode) and
// its relative `extends` chain are read, hold no "ts-node" section, set
// `module` to "commonjs" or leave it unset (ts-node's default, fixConfig)
// and `esModuleInterop` to true; the entry's package is not "type":
// "module" and the entry is no .mts or .mjs file. Anything else: the
// standing reading (Node runs the file; GTS-30).
func (p *tsPass) cjsMode(entry string) tsCJSMode {
	return p.cjsModeOf(entry, p.runsOf(entry))
}

// cjsModeOf is cjsMode over the given runs of the entry (launchReading
// reads the runs the rows read).
func (p *tsPass) cjsModeOf(entry string, runs []tsRun) tsCJSMode {
	if len(runs) == 0 || p.in.Modules == nil {
		return tsCJSMode{}
	}
	project := runs[0].project
	preloaded := false
	for _, r := range runs {
		if r.runner != "ts-node" || r.unread || r.project != project {
			return tsCJSMode{}
		}
		for _, x := range r.require {
			if strings.HasPrefix(x, ".") || strings.HasPrefix(x, "/") {
				// A preload of the repository: code the pass would have to
				// run first; not read.
				return tsCJSMode{}
			}
			preloaded = true
		}
	}
	if ext := path.Ext(entry); ext == ".mts" || ext == ".mjs" || ext == ".cts" || ext == ".cjs" {
		return tsCJSMode{}
	}
	dir, _ := p.packageDir(entry)
	mf := path.Join(dir, "package.json")
	if m, ok := p.manifest(mf); !ok || m.typ == "module" {
		return tsCJSMode{}
	}
	if !p.tsNodeTen(entry) {
		return tsCJSMode{}
	}
	// ts-node compiles the program: the configuration it reads (the
	// --project file, TS_NODE_PROJECT, else the tsconfig.json nearest
	// above the entry) is read exactly, its relative extends chain to
	// files of any name included, or the program is not claimed (unit
	// TF3: never the standing reading for a program ts-node compiles).
	flags := p.in.Modules.CompilerFlags(entry)
	if project != "" {
		flags = p.in.Modules.CompilerFlagsOf(tsProjectFile(dir, project))
	}
	if flags.Config == "" || path.Base(flags.Config) != "tsconfig.json" && project == "" || len(flags.Unresolved) > 0 || len(flags.Sections) > 0 ||
		flags.ExtendsArray {
		// Closed list 3f: one configuration with a string extends chain
		// and no paths or baseUrl (ts-node resolves as Node does).
		return tsCJSMode{refused: true}
	}
	if mod, set := flags.Strings["module"]; set && (mod == nil || !strings.EqualFold(*mod, "commonjs")) {
		return tsCJSMode{refused: true}
	}
	if v := flags.Values["esModuleInterop"]; v == nil || !*v {
		return tsCJSMode{refused: true}
	}
	if !p.typeScriptEmitVerified(entry) {
		return tsCJSMode{refused: true}
	}
	return tsCJSMode{cjs: true, preloaded: preloaded}
}

// typeScriptEmitVerified reports a typescript declaration for the entry
// (the nearest package.json declaring it) whose every release lies in the
// majors whose CommonJS emit ts-node 10.9.2 was run with by the oracle and
// writes each import's require where the import is (GTS-51): 3.x to 6.x
// (2.9.2 did not compile the probe's tsconfig; 7.0.2 has no compiler API
// ts-node can load).
func (p *tsPass) typeScriptEmitVerified(entry string) bool {
	return p.typeScriptWithin(entry, tsSemver{3, 0, 0}, tsSemver{7, 0, 0})
}

// tsNodeTen reports ts-node declared for the entry (the nearest
// package.json declaring it) with a range inside 10.x, the release line
// whose sources GTS-44 cites (10.9.2).
func (p *tsPass) tsNodeTen(entry string) bool {
	for d := path.Dir(entry); ; d = path.Dir(d) {
		mf := path.Join(d, "package.json")
		if d == "." {
			mf = "package.json"
		}
		if m, ok := p.manifest(mf); ok {
			if r, ok := m.deps["ts-node"]; ok {
				ivs, ok := tsRangeIntervals(r)
				if !ok {
					if v, ok2 := tsParseSemver(r); ok2 {
						return v[0] == 10
					}
					return false
				}
				for _, iv := range ivs {
					if iv.Lo.less(tsSemver{10, 0, 0}) || tsTen1.less(iv.Hi) || iv.HiInc && iv.Hi == tsTen1 {
						return false
					}
				}
				return true
			}
		}
		if d == "." || d == "/" || d == "" {
			return false
		}
	}
}

// tsTen1 is the first release after ts-node 10.x.
var tsTen1 = tsSemver{11, 0, 0}

// tsProjectFile is the configuration a --project or --tsconfig value
// names, relative to the package directory the script runs in (a
// directory names its tsconfig.json).
func tsProjectFile(dir, project string) string {
	cfg := path.Clean(path.Join(dir, project))
	if !strings.HasSuffix(cfg, ".json") {
		cfg = path.Join(cfg, "tsconfig.json")
	}
	return cfg
}

// compilationDiffers reports a program whose runner compiles every file
// of it with one configuration (ts-node: its --project file or the
// tsconfig.json nearest above the entry; tsx: its --tsconfig file or the
// tsconfig.json found from the package directory) that does not resolve
// an import of some TypeScript file of it as the options the resolver
// reads for that file do (SameResolution, per specifier). Such a program's module graph may not be the one the
// pass reads: it is not claimed (unit TF3: tsconfig files other than
// tsconfig.json read exactly or refused). The emit options ts-node's
// configuration sets are read by cjsMode from that configuration.
func (p *tsPass) compilationDiffers(entry string) string {
	if p.in.Modules == nil {
		return ""
	}
	dir, ok := p.packageDir(entry)
	if !ok {
		return ""
	}
	for _, r := range p.runsOf(entry) {
		cfg := ""
		switch {
		case r.runner == "ts-node" || r.runner == "ts-node-esm":
			if r.project != "" {
				cfg = tsProjectFile(dir, r.project)
			} else if flags := p.in.Modules.CompilerFlags(entry); path.Base(flags.Config) == "tsconfig.json" {
				cfg = flags.Config
			}
		case r.runner == "tsx":
			if r.project != "" {
				cfg = tsProjectFile(dir, r.project)
			} else {
				cfg = p.tsconfigFrom(dir)
			}
		default:
			continue
		}
		if cfg == "" {
			continue
		}
		if _, ok := p.in.Sources[cfg]; !ok {
			return "the configuration " + cfg + " is not in the repository"
		}
		if r.runner == "ts-node" || r.runner == "ts-node-esm" {
			// Closed list 3f: ts-node 10 reads one configuration with a
			// string extends chain and resolves as Node does (no paths,
			// no baseUrl).
			fl := p.in.Modules.CompilerFlagsOf(cfg)
			if fl.ExtendsArray {
				return "the configuration " + cfg + " has an extends array"
			}
			pathsHook := false
			for _, x := range r.require {
				// tsconfig-paths/register applies paths and baseUrl at run
				// time as tsc resolves them.
				pathsHook = pathsHook || x == "tsconfig-paths/register"
			}
			if fl.Paths && !pathsHook {
				// paths or baseUrl: refused when they resolve a bare
				// specifier of the program to a repository file (Node and
				// ts-node would look in node_modules).
				for f := range p.closureOf(entry) {
					for _, m := range p.files[f].e.Modules {
						if m.Source == "" || strings.HasPrefix(m.Source, ".") || strings.HasPrefix(m.Source, "/") {
							continue
						}
						if p.in.Modules.Resolve(f, m.Source).File != "" {
							return "the configuration " + cfg + " resolves " + m.Source + " through paths or baseUrl"
						}
					}
				}
			}
		}
		for f := range p.closureOf(entry) {
			if ext := path.Ext(f); ext != ".ts" && ext != ".tsx" && ext != ".mts" && ext != ".cts" || strings.HasSuffix(f, ".d.ts") {
				// JavaScript the runner does not type-compile.
				continue
			}
			for _, m := range p.files[f].e.Modules {
				if m.Source == "" {
					continue
				}
				if same, why := p.in.Modules.SameResolution(cfg, f, m.Source); !same {
					return f + ": " + why
				}
			}
		}
	}
	return ""
}
