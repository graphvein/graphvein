package server

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file reads the commands of a manifest (ADR 0156): what a script runs,
// and which of it starts a program. A command starts one only in an accepted
// shape: a runtime with a file, a framework's own command, or a program the
// component installs. Everything else is no start.

// command is one program a script runs, with the words after it.
type command struct {
	program string
	args    []string
}

// scriptsOf are the stored scripts of a manifest.
func scriptsOf(attributes map[string]any) map[string]string {
	out := map[string]string{}
	m, _ := attributes["commands"].(map[string]any)
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// shellCommands splits a command line into its commands and their words; a
// quoted text is one word.
func shellCommands(text string) [][]string {
	var out [][]string
	var words []string
	var word strings.Builder
	in := false
	var quote rune
	end := func() {
		if in {
			words = append(words, word.String())
		}
		word.Reset()
		in = false
	}
	next := func() {
		end()
		if len(words) > 0 {
			out = append(out, words)
		}
		words = nil
	}
	escaped := false
	for _, r := range text {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped, in = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ' || r == '\t' || r == '\n':
			end()
		case r == '&' || r == '|' || r == ';' || r == '(' || r == ')':
			next()
		default:
			word.WriteRune(r)
			in = true
		}
	}
	next()
	return out
}

var (
	// launchers start the program that follows them.
	launchers = map[string]bool{"npx": true, "bunx": true, "pnpx": true, "exec": true, "dlx": true, "dotenv": true, "dotenvx": true, "env-cmd": true, "doppler": true, "infisical": true, "run": true, "uv": true, "poetry": true, "pdm": true, "pipenv": true, "rye": true, "cross-env": true, "cross-env-shell": true, "env": true, "time": true}
	// scriptRunners run a script of a manifest.
	scriptRunners = map[string]bool{"npm": true, "pnpm": true, "yarn": true, "bun": true}
	// elsewhere are the words that point a script runner at another package.
	elsewhere = regexp.MustCompile(`^(--filter|-F|--workspace|-w|--workspaces|-ws|--recursive|-r|--cwd|-C|--prefix|--dir|workspace|workspaces|foreach)(=|$)`)
	assigned  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	codeFile  = regexp.MustCompile(`\.(?:[cm]?[jt]sx?|py|rb|php|jar)$`)
)

// commandsOf are the programs a script runs, through launchers, shells and
// the scripts of the same manifest it names.
func commandsOf(scripts map[string]string, text string) []command {
	return commandsIn(scripts, text, 0)
}

func commandsIn(scripts map[string]string, text string, depth int) []command {
	if depth > 5 {
		return nil
	}
	named := func(name string) []command {
		var out []command
		prefix, wild := strings.CutSuffix(name, "*")
		for _, k := range slices.Sorted(keys(scripts)) {
			if k == name || wild && prefix != "" && strings.HasPrefix(k, prefix) {
				out = append(out, commandsIn(scripts, scripts[k], depth+1)...)
			}
		}
		return out
	}
	var out []command
	for _, words := range shellCommands(text) {
		for len(words) > 0 {
			program := path.Base(words[0])
			switch {
			case assigned.MatchString(words[0]):
				words = words[1:]
				continue
			case (program == "sh" || program == "bash") && len(words) > 2 && words[1] == "-c":
				out = append(out, commandsIn(scripts, words[2], depth+1)...)
				words = nil
				continue
			case program == "concurrently" || program == "conc":
				for _, w := range words[1:] {
					if name, ok := strings.CutPrefix(w, "npm:"); ok {
						out = append(out, named(name)...)
					} else if strings.Contains(w, " ") {
						out = append(out, commandsIn(scripts, w, depth+1)...)
					}
				}
				words = nil
				continue
			case program == "npm-run-all" || program == "npm-run-all2" || program == "run-p" || program == "run-s":
				for _, w := range words[1:] {
					out = append(out, named(w)...)
				}
				words = nil
				continue
			case scriptRunners[program] && !(program == "bun" && slices.ContainsFunc(words[1:], codeFile.MatchString)):
				rest := words[1:]
				if slices.ContainsFunc(rest, elsewhere.MatchString) {
					words = nil
					continue
				}
				for len(rest) > 0 && (rest[0] == "run" || rest[0] == "run-script" || strings.HasPrefix(rest[0], "-")) {
					rest = rest[1:]
				}
				if len(rest) > 0 {
					if _, ok := scripts[rest[0]]; ok {
						out = append(out, named(rest[0])...)
						rest = nil
					}
				}
				// "yarn next dev" runs a program and not a script; "yarn example
				// android" may be a script of another package.
				if words = rest; len(words) > 0 && words[0] != "exec" && words[0] != "dlx" && !startShape(words[0]) && !strings.HasPrefix(words[0], "electron") {
					words = nil
				}
				continue
			case launchers[program] && len(words) > 1:
				words = words[1:]
				// What a launcher is given stands before "--", or is a flag
				// with its value.
				if i := slices.Index(words, "--"); i >= 0 {
					words = words[i+1:]
					continue
				}
				for len(words) > 1 && strings.HasPrefix(words[0], "-") {
					if strings.Contains(words[0], "=") || words[0] == "-y" || words[0] == "--yes" {
						words = words[1:]
					} else {
						words = words[min(2, len(words)-1):]
					}
				}
				continue
			}
			handed := false
			for i, w := range words[1:] {
				value, inline := "", false
				for _, flag := range []string{"--exec", "-x", "--onSuccess", "--on-success"} {
					if v, ok := strings.CutPrefix(w, flag+"="); ok {
						value, inline = v, true
					} else if w == flag && i+2 < len(words) {
						value = words[i+2]
					}
				}
				// "nodemon --exec ts-node src/index.ts" goes on without quotes.
				if value != "" && !inline && !strings.Contains(value, " ") {
					value = strings.Join(words[i+2:], " ")
				}
				if value != "" {
					// The program stands for what it runs.
					out = append(out, commandsIn(scripts, value, depth+1)...)
					handed = true
				}
			}
			if !handed {
				out = append(out, command{program: program, args: words[1:]})
			}
			words = nil
		}
	}
	return out
}

func keys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// runtimes run the file they are given.
var runtimes = map[string]bool{"node": true, "nodemon": true, "tsx": true, "ts-node": true, "ts-node-dev": true, "tsnd": true, "babel-node": true, "bun": true, "deno": true, "python": true, "python3": true, "pm2": true, "pm2-runtime": true, "forever": true, "ruby": true, "php": true, "java": true}

// valueFlags of a runtime take the next word.
var valueFlags = map[string]bool{"-r": true, "--require": true, "--import": true, "--loader": true, "--experimental-loader": true, "--env-file": true, "--env-file-if-exists": true, "--watch-path": true, "--watch": false, "-w": false, "--ignore": true, "-i": true, "--ext": true, "-e": true, "--project": true, "-P": true, "--tsconfig": true, "--name": true, "--max-old-space-size": true, "--delay": true, "--exec": true, "-x": true}

// toolFile is a script that builds, checks or writes code.
var toolFile = regexp.MustCompile(`(^|/)(scripts?|tools?|tooling|node_modules)/|(^|/)(build|watch|bundle|compile|codegen|generate|lint|test|release|clean|esbuild|rollup|webpack)([-_.][^/]*)?$`)

// startFile is the file a runtime runs, "" when it runs none.
func startFile(x command) string {
	if !runtimes[x.program] {
		return ""
	}
	if slices.Contains(x.args, "--test") {
		return ""
	}
	for i := 0; i < len(x.args); i++ {
		a := x.args[i]
		switch {
		case valueFlags[a]:
			i++
		case x.program == "nodemon" && (a == "--watch" || a == "-w"):
			i++
		case strings.HasPrefix(a, "-"):
			if (x.program == "java" || x.program == "php") && (a == "-jar" || a == "-S") {
				continue
			}
			if a == "-m" || a == "-e" || a == "-c" || a == "-p" {
				return ""
			}
		case a == "watch" || a == "run" || a == "serve" || a == "start" || a == "dev":
		case toolFile.MatchString(strings.TrimPrefix(a, "./")):
			return ""
		default:
			return a
		}
	}
	if x.program == "nodemon" {
		return "."
	}
	return ""
}

// commandShapes are the programs that start an app, a site or a server by
// themselves. A list names the first word that starts; nil takes any but a
// build.
var commandShapes = map[string][]string{
	"next": {"dev", "start"}, "nuxt": {"dev", "start", "preview", ""}, "nuxi": {"dev", "preview"}, "remix": {"dev", "vite:dev"}, "react-router": {"dev"}, "vinxi": {"dev", "start"}, "ng": {"serve", "s"}, "react-scripts": {"start"},
	"vue-cli-service": {"serve"}, "quasar": {"dev"}, "ember": {"serve", "server", "s"}, "umi": {"dev"}, "vite": {"dev", "serve", "preview", ""}, "vp": {"dev", "preview"}, "webpack-dev-server": nil, "webpack": {"serve"}, "parcel": {"serve", ""}, "rsbuild": {"dev", "preview", ""},
	"astro": {"dev", "preview"}, "docusaurus": {"start", "serve"}, "vitepress": {"dev", "serve", "preview", ""}, "vuepress": {"dev"}, "gatsby": {"develop", "serve"}, "hexo": {"server", "s"}, "blume": {"dev", "preview"}, "mintlify": {"dev"}, "mint": {"dev"}, "docsify": {"serve"}, "mkdocs": {"serve"},
	"expo": {"start", "run:ios", "run:android"}, "react-native": {"start", "run-ios", "run-android"}, "electron": nil, "electron-vite": {"dev", "preview", ""}, "electron-forge": {"start"},
	"nest": {"start"}, "uvicorn": nil, "gunicorn": nil, "hypercorn": nil, "daphne": nil, "granian": nil, "flask": {"run", "--app"}, "fastapi": {"dev", "run"}, "fastify": {"start"}, "strapi": {"develop", "start", "dev"}, "medusa": {"develop", "start"}, "directus": {"start"}, "keystone": {"dev", "start"},
	"serve": nil, "http-server": nil, "live-server": nil, "sirv": nil, "wrangler": {"dev"}, "alchemy": {"dev"},
}

// siteCommands are those of the generators of row CR-A3.
var siteCommands = map[string]bool{"astro": true, "docusaurus": true, "vitepress": true, "vuepress": true, "gatsby": true, "hexo": true, "blume": true, "mintlify": true, "mint": true, "docsify": true, "mkdocs": true, "eleventy": true}

// pageCommands serve the pages of a folder.
var pageCommands = map[string]bool{"vite": true, "vp": true, "webpack-dev-server": true, "webpack": true, "parcel": true, "rsbuild": true, "serve": true, "http-server": true, "live-server": true, "sirv": true}

// serverCommands start a server and nothing else.
var serverCommands = map[string]bool{"nest": true, "uvicorn": true, "gunicorn": true, "hypercorn": true, "daphne": true, "granian": true, "flask": true, "fastapi": true, "fastify": true, "strapi": true, "medusa": true, "directus": true, "keystone": true}

// starts reports a command in an accepted shape. bins are the programs the
// component installs.
func starts(x command, bins []string) bool {
	if startFile(x) != "" || slices.Contains(bins, x.program) {
		return true
	}
	if (x.program == "python" || x.program == "python3") && len(x.args) > 1 && x.args[0] == "-m" {
		return serverCommands[x.args[1]]
	}
	if x.program == "eleventy" {
		return slices.Contains(x.args, "--serve")
	}
	if x.program == "go" || x.program == "cargo" || x.program == "dotnet" {
		return len(x.args) > 0 && (x.args[0] == "run" || x.args[0] == "watch")
	}
	first, known := commandShapes[x.program]
	if !known {
		return false
	}
	if first == nil {
		return !slices.Contains(x.args, "build") && !slices.Contains(x.args, "--version")
	}
	word := ""
	for _, a := range x.args {
		if a == "build" || a == "--watch" && x.program == "vite" {
			return false
		}
		if word == "" && (!strings.HasPrefix(a, "-") || slices.Contains(first, a)) {
			word = a
		}
	}
	if slices.Contains(first, word) {
		return true
	}
	// "vite --port 3000", "parcel src/index.html", "next -p 3000": without a
	// word of its own.
	return slices.Contains(first, "") && (word == "" || strings.Contains(word, ".") || strings.Contains(word, "/") || isNumber(word))
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

// startNames are the scripts that start a component, the first one first.
var startNames = []string{"start", "start:prod", "serve", "dev", "develop"}

// startOf is the command that starts a component: the first of its scripts
// start, start:prod, serve, dev and develop that starts a program, with the
// programs it starts.
func startOf(c *archComponent) (*archStart, []command) {
	for _, n := range c.packages {
		scripts, bins := scriptsOf(n.Attributes), stringList(n.Attributes["bins"])
		for _, name := range startNames {
			var run []command
			for _, x := range commandsOf(scripts, scripts[name]) {
				if starts(x, bins) {
					run = append(run, x)
				}
			}
			if len(run) > 0 {
				return &archStart{Command: scripts[name], File: n.File}, run
			}
		}
	}
	return nil, nil
}

// scriptProgram is the first of the named scripts that runs a program ok
// accepts.
func scriptProgram(c *archComponent, names []string, ok func(command) bool) (string, string) {
	for _, n := range c.packages {
		scripts := scriptsOf(n.Attributes)
		for _, name := range names {
			if slices.ContainsFunc(commandsOf(scripts, scripts[name]), ok) {
				return scripts[name], n.File
			}
		}
	}
	return "", ""
}

// sameProgram compares a manifest's main with a file: "dist/index.js" is
// built from "src/index.ts".
func sameProgram(a, b string) bool { return a != "" && programKey(a) == programKey(b) }

var builtFolder = regexp.MustCompile(`^(dist|build|out|lib|src|umd|cjs|esm|es)/`)

func programKey(f string) string {
	f = path.Clean(f)
	if f == "." {
		f = "index"
	}
	f = strings.TrimSuffix(f, path.Ext(f))
	f = builtFolder.ReplaceAllString(f, "")
	return strings.TrimSuffix(f, "/index")
}

// npmRange reports whether a range written for a dependency means the package
// of the same name in the repository: a protocol of the workspace, any
// version, or a range that version meets.
func npmRange(r, version string) bool {
	r = strings.TrimSpace(r)
	for _, p := range []string{"workspace:", "file:", "link:", "portal:"} {
		if strings.HasPrefix(r, p) {
			return true
		}
	}
	if r == "" || r == "*" || r == "x" || r == "latest" {
		return true
	}
	v, ok := npmVersion(version)
	if !ok {
		return false
	}
	for _, part := range strings.Split(r, "||") {
		if meets(v, strings.TrimSpace(part)) {
			return true
		}
	}
	return false
}

type npmVer struct {
	n     [3]int
	parts int
	pre   string
}

func npmVersion(s string) (npmVer, bool) {
	var v npmVer
	s, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(s), "v"), "+")
	s, v.pre, _ = strings.Cut(s, "-")
	for i, p := range strings.Split(s, ".") {
		if p == "x" || p == "X" || p == "*" {
			break
		}
		n, err := strconv.Atoi(p)
		if err != nil || i > 2 {
			return v, false
		}
		v.n[i] = n
		v.parts++
	}
	return v, v.parts > 0
}

func (a npmVer) compare(b npmVer) int {
	if c := slices.Compare(a.n[:], b.n[:]); c != 0 || a.pre == b.pre {
		return c
	}
	if a.pre == "" || b.pre != "" && a.pre > b.pre {
		return 1
	}
	return -1
}

var comparator = regexp.MustCompile(`^(\^|~|>=|<=|>|<|=)?\s*(.+)$`)

// meets reads the comparators of one alternative; a form it does not know
// meets nothing.
func meets(v npmVer, r string) bool {
	if low, high, ok := strings.Cut(r, " - "); ok {
		return meets(v, ">="+low) && meets(v, "<="+high)
	}
	r = regexp.MustCompile(`([<>=~^])\s+`).ReplaceAllString(r, "$1")
	fields := strings.Fields(r)
	for _, f := range fields {
		m := comparator.FindStringSubmatch(f)
		want, ok := npmVersion(m[2])
		if !ok {
			return false
		}
		low, high := want, want
		high.pre = ""
		// bump is the first version past a range fixed up to a place.
		bump := func(place int) {
			high.n[place]++
			for i := place + 1; i < 3; i++ {
				high.n[i] = 0
			}
		}
		c := v.compare(low)
		switch m[1] {
		case ">=":
			ok = c >= 0
		case ">":
			ok = c > 0
		case "<":
			ok = c < 0
		case "<=":
			if want.parts < 3 {
				bump(want.parts - 1)
				ok = v.compare(high) < 0
			} else {
				ok = c <= 0
			}
		case "^":
			place := 0
			for place < want.parts-1 && want.n[place] == 0 {
				place++
			}
			bump(place)
			ok = c >= 0 && v.compare(high) < 0
		case "~":
			bump(min(want.parts-1, 1))
			ok = c >= 0 && v.compare(high) < 0
		default:
			if want.parts == 3 {
				ok = c == 0
			} else {
				bump(want.parts - 1)
				ok = c >= 0 && v.compare(high) < 0
			}
		}
		if !ok {
			return false
		}
	}
	return len(fields) > 0
}
