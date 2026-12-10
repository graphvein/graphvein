package entry

import (
	"bufio"
	"bytes"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Closed list 3d of the startup shapes (claim file entry-typescript.md,
// section "Startup shapes"): a program is read in one format and one
// import order only when every way the repository starts its entry (the
// package scripts, the bin's `#!` line, the run steps of GitHub Actions
// workflows, Dockerfiles and Procfiles) uses the same runner, with only
// the listed flags and no environment that changes compilation, module
// loading or NODE_OPTIONS, and no preload of a repository file.
// Otherwise its order- and format-dependent claims refuse; a repository
// preload (`node -r ./x`, `--import`, NODE_OPTIONS, an `.npmrc`
// `node-options` line) runs repository code before the program that may
// write the arguments: dispatch is unproven and every claim rests on
// EA-3.

// tsNodeFlagsListed are the node options that change neither the module
// format, the loading order nor the arguments.
var tsNodeFlagsListed = map[string]bool{
	"--enable-source-maps": true, "--no-warnings": true, "--no-deprecation": true, "--trace-warnings": true,
	"--trace-uncaught": true, "--inspect": true, "--inspect-brk": true, "--stack-trace-limit": true,
	"--max-old-space-size": true, "--unhandled-rejections": true, "--trace-deprecation": true,
}

// tsLaunch is what the ways of starting an entry show.
type tsLaunch struct {
	runners map[string]bool
	unread  bool
	preload bool
	why     string
	// ways are the ways the rows read (runner and options): what the
	// program is read as under EA-7 when the others are not read or
	// several runners start it (launchReading).
	ways []tsRun
}

// launchOf collects the runners of every way the repository starts the
// entry.
func (p *tsPass) launchOf(entry string) tsLaunch {
	l := tsLaunch{runners: map[string]bool{}}
	note := func(r tsRun, unread bool, why string) {
		runner := r.runner
		if runner == "ts-node-esm" {
			runner = "ts-node"
		}
		if runner != "" && !unread && !tsReadRunners[r.runner] {
			// babel-node (its compilation follows a Babel configuration
			// the rows do not read, present or possible), Bun, Deno or any
			// other interpreter: a runner whose effect on the code's
			// meaning the rows do not read (closed list 3d, EA-7).
			unread = true
			why = "a runner the rows do not read (" + runner + ")"
		}
		if runner == "" || unread {
			l.unread = true
			if l.why == "" {
				l.why = why
			}
		} else {
			l.ways = append(l.ways, r)
		}
		if runner != "" {
			l.runners[runner] = true
		}
	}
	runs := p.runsOf(entry)
	dir, _ := p.packageDir(entry)
	npmPreload := p.npmrcPreload(dir)
	for _, r := range runs {
		tsNode := r.runner == "ts-node" || r.runner == "ts-node-esm"
		note(r, r.unread && !(tsNode && len(r.require) > 0 && !r.repoPreload), "a script with an option or environment the rows do not read")
		if r.repoPreload || npmPreload {
			l.preload = true
		}
	}
	// The bin's #! line, when a package's bin names the entry itself.
	if p.binOf(entry) && !p.mappedEntry[entry] {
		if runner, unread, ok := p.shebangRunner(entry); ok {
			note(tsRun{runner: runner}, unread, "the #! line")
		}
	}
	if why := p.anyFileRun(dir); why != "" {
		// A package script that runs whatever file it is given with a
		// runner the rows do not read (`"script": "babel-node $1"`) may
		// start this program too.
		note(tsRun{}, true, why)
	}
	for _, w := range p.otherLaunches(entry) {
		note(tsRun{runner: w.runner}, w.unread, "a workflow, Dockerfile or Procfile command")
		if w.preload {
			l.preload = true
		}
	}
	if len(l.runners) > 1 && l.why == "" {
		var rs []string
		for r := range l.runners {
			rs = append(rs, r)
		}
		sort.Strings(rs)
		l.why = "runners " + strings.Join(rs, ", ")
	}
	return l
}

// anyFileRun reports a script of the package in dir that runs a file it
// is given (a shell parameter: `$1`, `$@`, `${1}`) with a runner, option
// or environment the rows do not read (`"script": "babel-node
// --extensions .js,.ts $1"`): any program of the package may be started
// that way (closed list 3d, EA-7).
func (p *tsPass) anyFileRun(dir string) string {
	mf := path.Join(dir, "package.json")
	if dir == "." || dir == "" {
		mf = "package.json"
	}
	m, ok := p.manifest(mf)
	if !ok {
		return ""
	}
	var names []string
	for k := range m.scripts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		cmds, ok := tsShellCommands(m.scripts[name])
		if !ok {
			continue
		}
		for _, words := range cmds {
			tool, args := tsCommandTool(words)
			r, file, ok := tsRunOf(tool, args)
			if !ok || !strings.HasPrefix(strings.Trim(file, `"'`), "$") {
				continue
			}
			tsApplyEnv(&r, tsCommandEnv(words))
			if r.unread || !tsReadRunners[r.runner] {
				return "the script " + name + " runs a file it is given with " + tool
			}
		}
	}
	return ""
}

// tsReadRunners are the runners whose reading of a program the rows
// read: node, tsx and ts-node in ES module mode run a file in the
// standing reading (GTS-45), ts-node in CommonJS mode as GTS-22 and
// GTS-44 read it (cjsModeOf). babel-node (its compilation follows a
// Babel configuration the rows do not read), Bun and Deno are not read.
var tsReadRunners = map[string]bool{"node": true, "tsx": true, "ts-node": true, "ts-node-esm": true}

// launchReading decides how a program is read when the ways the
// repository starts it are not all read or name several runners (closed
// list 3d, under EA-7): the reading of the ways the rows read, which
// must agree with each other and with the format of the build its bin
// runs (builtMode): every read way ts-node in CommonJS mode (and a
// CommonJS build, if any) gives that mode; every read way in the
// standing reading (or none read), with no CommonJS build, the standing
// reading. Read ways that disagree, a configuration ts-node would refuse
// or a build of unproven format decide nothing: what a read runner or
// build proves stays, and the program is not claimed where the orders
// differ (orderUnproven).
func (p *tsPass) launchReading(entry string, l tsLaunch) (tsCJSMode, bool) {
	cur := p.prog.mode
	if cur.unproven || cur.refused {
		return cur, false
	}
	var tsNode []tsRun
	standing := p.mappedEntry[entry] && !cur.cjs
	cjs := p.mappedEntry[entry] && cur.cjs
	for _, r := range l.ways {
		if r.runner == "ts-node" {
			tsNode = append(tsNode, r)
			continue
		}
		standing = true
	}
	mode := tsCJSMode{}
	if p.mappedEntry[entry] {
		mode = cur
	}
	if len(tsNode) > 0 {
		m := p.cjsModeOf(entry, tsNode)
		switch {
		case m.refused:
			return m, false
		case m.cjs:
			cjs = true
			if !p.mappedEntry[entry] {
				mode = m
			}
		default:
			standing = true
		}
	}
	if cjs && standing {
		return cur, false
	}
	return mode, true
}

// binOf reports an entry a package.json bin names directly.
func (p *tsPass) binOf(entry string) bool {
	for _, src := range p.manifestFiles() {
		m, _ := p.manifest(src)
		for _, target := range m.bin {
			if path.Clean(path.Join(path.Dir(src), target)) == entry {
				return true
			}
		}
	}
	return false
}

// shebangRunner reads the runner of a file's `#!` line: the tool after
// /usr/bin/env (and -S), or the interpreter's base name.
func (p *tsPass) shebangRunner(file string) (string, bool, bool) {
	src := p.in.Sources[file]
	if !bytes.HasPrefix(src, []byte("#!")) {
		return "", false, false
	}
	line, _, _ := bytes.Cut(src[2:], []byte("\n"))
	words := strings.Fields(strings.TrimSpace(string(line)))
	if len(words) == 0 {
		return "", true, true
	}
	if path.Base(words[0]) == "env" {
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
	} else {
		words[0] = path.Base(words[0])
	}
	tool, args := tsCommandTool(words)
	return tool, !tsFlagsListed(tool, args), true
}

// tsFlagsListed reports a runner invocation with only listed options.
func tsFlagsListed(tool string, args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, _, _ := strings.Cut(a, "=")
		if tool == "node" && tsNodeFlagsListed[name] {
			continue
		}
		if (tool == "ts-node" || tool == "ts-node-esm") && tsNodeFlagsRead[name] {
			continue
		}
		return false
	}
	return true
}

// tsLaunchWay is one command outside the package scripts that runs the
// entry.
type tsLaunchWay struct {
	runner          string
	unread, preload bool
}

// tsRunnerWord finds a runner before a path in a command line.
var tsRunnerWord = regexp.MustCompile(`(?:^|[\s;&|(\["'])(node|tsx|ts-node|ts-node-esm|bun|deno|babel-node)((?:\s+-[^\s"',\]]*(?:\s+\./[^\s"',\]]*)?)*)[\s"',]+(?:\./)?([A-Za-z0-9_./@-]+\.(?:js|mjs|cjs|ts|mts|cts|tsx))`)

// otherLaunches returns the commands of workflow run steps, Dockerfiles
// and Procfiles that name the entry's path (from the repository root or
// its package directory).
func (p *tsPass) otherLaunches(entry string) []tsLaunchWay {
	dir, _ := p.packageDir(entry)
	var out []tsLaunchWay
	for src, data := range p.in.Sources {
		base := path.Base(src)
		if !(strings.HasPrefix(src, ".github/workflows/") && (strings.HasSuffix(src, ".yml") || strings.HasSuffix(src, ".yaml")) ||
			base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile") || base == "Procfile") {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1<<16), 1<<22)
		for sc.Scan() {
			for _, m := range tsRunnerWord.FindAllStringSubmatch(sc.Text(), -1) {
				target := path.Clean(m[3])
				if target != entry && path.Clean(path.Join(dir, target)) != entry && path.Clean(path.Join(path.Dir(src), target)) != entry {
					continue
				}
				flags := strings.Fields(m[2])
				w := tsLaunchWay{runner: m[1], unread: !tsFlagsListed(m[1], flags)}
				for i, f := range flags {
					if (f == "-r" || f == "--require" || f == "--import") && i+1 < len(flags) || strings.HasPrefix(f, "--require=") || strings.HasPrefix(f, "--import=") {
						w.preload = true
					}
				}
				out = append(out, w)
			}
		}
	}
	return out
}

// npmrcPreload reports an `.npmrc` (the package's or the repository
// root's) whose node-options preload code (npm passes it to every
// script's node).
func (p *tsPass) npmrcPreload(dir string) bool {
	for _, d := range []string{dir, "."} {
		f := path.Join(d, ".npmrc")
		if d == "." || d == "" {
			f = ".npmrc"
		}
		src, ok := p.in.Sources[f]
		if !ok {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(src))
		for sc.Scan() {
			key, val, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
			if ok && strings.TrimSpace(key) == "node-options" && tsOptionsPreload(val) {
				return true
			}
		}
	}
	return false
}

// tsOptionsPreload reports a NODE_OPTIONS value that preloads a module.
func tsOptionsPreload(v string) bool {
	for _, w := range strings.Fields(strings.Trim(v, `"'`)) {
		name, _, _ := strings.Cut(w, "=")
		switch name {
		case "-r", "--require", "--import", "--loader", "--experimental-loader":
			return true
		}
	}
	return false
}

// tsRepoPreload reports a preload naming a file (relative or absolute
// path, or a file extension) rather than a package.
func tsRepoPreload(v string) bool {
	return strings.HasPrefix(v, ".") || strings.HasPrefix(v, "/") || path.Ext(v) != "" && !strings.Contains(v, "/register")
}

// formatDependent reports a program whose reading depends on the module
// format: a TypeScript file of it that imports a read library or a
// repository CommonJS module by a default or namespace import (the
// interop a compiler applies decides the value), or uses `import x =
// require()`.
func (p *tsPass) formatDependent() bool {
	for file := range p.prog.mods {
		f := p.files[file]
		if f == nil {
			continue
		}
		if ext := path.Ext(file); ext != ".ts" && ext != ".tsx" && ext != ".mts" && ext != ".cts" {
			continue
		}
		for _, m := range f.e.Modules {
			if m.TypeOnly || m.Func > 1 {
				continue
			}
			if m.Kind == "import_equals" {
				return true
			}
			if m.Namespace != "" {
				return true
			}
			for _, n := range m.Names {
				if !n.TypeOnly && n.Name == "default" {
					return true
				}
			}
		}
	}
	return false
}
