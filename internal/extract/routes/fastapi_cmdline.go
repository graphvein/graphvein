package routes

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/shellcmd"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// This file reads row FS-4 of docs/extract/routes.md ("Application
// factory starts", T092 Revision 4): ASGI server command lines in
// committed files that start a module-level factory. Every reading here
// is listed under "Command lines" in that section; the option tables are
// uvicorn 0.54.0's click parameters and gunicorn 27.0.1's argparse
// actions.

// cmdWord and command are the shell reading's word and simple command
// (package shellcmd, shared with the deploy reader's compose file names).
type (
	cmdWord = shellcmd.Word
	command = shellcmd.Command
)

var (
	splitWords       = shellcmd.SplitWords
	shellCommands    = shellcmd.Commands
	makefileCommands = shellcmd.MakefileCommands
)

// uvicornOptions maps each long option of uvicorn 0.54.0's click command
// to whether it takes a value (false: a flag).
var uvicornOptions = map[string]bool{
	"--host": true, "--port": true, "--uds": true, "--fd": true, "--reload": false,
	"--reload-dir": true, "--reload-include": true, "--reload-exclude": true, "--reload-delay": true,
	"--workers": true, "--loop": true, "--http": true, "--http2": false, "--ws": true,
	"--ws-max-size": true, "--ws-max-queue": true, "--ws-ping-interval": true, "--ws-ping-timeout": true,
	"--ws-per-message-deflate": true, "--lifespan": true, "--interface": true, "--env-file": true,
	"--log-config": true, "--log-level": true, "--access-log": false, "--no-access-log": false,
	"--use-colors": false, "--no-use-colors": false, "--proxy-headers": false, "--no-proxy-headers": false,
	"--server-header": false, "--no-server-header": false, "--date-header": false, "--no-date-header": false,
	"--forwarded-allow-ips": true, "--root-path": true, "--limit-concurrency": true, "--backlog": true,
	"--limit-max-requests": true, "--limit-max-requests-jitter": true, "--timeout-keep-alive": true,
	"--timeout-graceful-shutdown": true, "--timeout-worker-healthcheck": true, "--ssl-keyfile": true,
	"--ssl-certfile": true, "--ssl-keyfile-password": true, "--ssl-version": true, "--ssl-cert-reqs": true,
	"--ssl-ca-certs": true, "--ssl-ciphers": true, "--header": true, "--app-dir": true,
	"--h11-max-incomplete-event-size": true, "--reset-contextvars": false, "--factory": false,
}

// gunicornOptions maps each option string of gunicorn 27.0.1's argparse
// parser that FS-4 accepts to whether it takes a value. The options that
// exit, load other configuration or change the search path
// (gunicornRefused) and `--proxy-protocol` (an optional value) are not
// listed.
var gunicornOptions = map[string]bool{
	"-b": true, "--bind": true, "--backlog": true, "-w": true, "--workers": true, "-k": true,
	"--worker-class": true, "--threads": true, "--worker-connections": true, "--max-requests": true,
	"--max-requests-jitter": true, "-t": true, "--timeout": true, "--graceful-timeout": true,
	"--keep-alive": true, "--limit-request-line": true, "--limit-request-fields": true,
	"--limit-request-field_size": true, "--reload": false, "--reload-engine": true,
	"--reload-extra-file": true, "--spew": false, "--preload": false, "--no-sendfile": false,
	"--reuse-port": false, "--chdir": true, "-D": false, "--daemon": false, "-e": true, "--env": true,
	"-p": true, "--pid": true, "--worker-tmp-dir": true, "-u": true, "--user": true, "-g": true,
	"--group": true, "-m": true, "--umask": true, "--initgroups": false, "--forwarded-allow-ips": true,
	"--access-logfile": true, "--disable-redirect-access-to-syslog": false, "--access-logformat": true,
	"--error-logfile": true, "--log-file": true, "--log-level": true, "--capture-output": false,
	"--logger-class": true, "--log-config": true, "--log-config-json": true, "--log-syslog-to": true,
	"--log-syslog": false, "--log-syslog-prefix": true, "--log-syslog-facility": true,
	"-R": false, "--enable-stdio-inheritance": false, "--statsd-host": true, "--dogstatsd-tags": true,
	"--statsd-prefix": true, "--enable-backlog-metric": false, "-n": true, "--name": true,
	"--proxy-allow-from": true, "--protocol": true, "--uwsgi-allow-from": true, "--keyfile": true,
	"--certfile": true, "--ssl-version": true, "--cert-reqs": true, "--ca-certs": true,
	"--suppress-ragged-eofs": false, "--do-handshake-on-connect": false, "--ciphers": true,
	"--http-protocols": true, "--http2-cleartext": true, "--http2-max-concurrent-streams": true,
	"--http2-initial-window-size": true, "--http2-max-frame-size": true, "--http2-max-header-list-size": true,
	"--paste-global": true, "--permit-obsolete-folding": false, "--strip-header-spaces": false,
	"--permit-unconventional-http-method": false, "--permit-unconventional-http-version": false,
	"--casefold-http-method": false, "--forwarder-headers": true, "--header-map": true,
	"--asgi-loop": true, "--asgi-lifespan": true, "--asgi-disconnect-grace-period": true,
	"--websocket-max-message-size": true, "--http-parser": true, "--root-path": true,
	"--dirty-app": true, "--dirty-workers": true, "--dirty-timeout": true, "--dirty-threads": true,
	"--dirty-graceful-timeout": true, "--control-socket": true, "--control-socket-mode": true,
	"--no-control-socket": false,
}

// gunicornRefused are gunicorn options that exit, read another
// configuration or change the search path: a command naming one is no
// FS-4 start.
var gunicornRefused = map[string]string{
	"-h": "FS-4/option", "--help": "FS-4/option", "-v": "FS-4/option", "--version": "FS-4/option",
	"--print-config": "FS-4/option", "--check-config": "FS-4/option", "--proxy-protocol": "FS-4/option",
	"--pythonpath": "FS-4/config", "-c": "FS-4/config", "--config": "FS-4/config",
	"--paste": "FS-4/config", "--paster": "FS-4/config",
}

// gunicornCall is gunicorn's call form `module:F()` with no arguments.
var gunicornCall = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*):([A-Za-z_][A-Za-z0-9_]*)\(\)$`)

// pythonProgram matches the interpreter names FS-4 reads (`-m` form).
var pythonProgram = regexp.MustCompile(`^python(3(\.[0-9]+)?)?$`)

// assignment matches a shell `NAME=value` word.
var assignment = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=`)

// runners are the closed `<tool> run` prefixes.
var runners = map[string]bool{"uv": true, "poetry": true, "pipenv": true, "pdm": true, "rye": true}

// commandStarts returns the functions FS-4 starts.
func (r *fastapiResolver) commandStarts(sources map[string][]byte) []startBody {
	var out []startBody
	files := make([]string, 0, len(sources))
	for file := range sources {
		files = append(files, file)
	}
	sort.Strings(files)
	named := deploy.NamedComposeFiles(sources)
	for _, file := range files {
		src := sources[file]
		if !bytes.Contains(src, []byte("uvicorn")) && !bytes.Contains(src, []byte("gunicorn")) && !bytes.Contains(src, []byte("fastapi")) {
			continue
		}
		for _, c := range commandsOf(file, src, named[file]) {
			if target, scope, ok := r.commandStart(c, sources); ok {
				out = append(out, startBody{target, scope})
			}
		}
	}
	return out
}

// commandsOf reads the commands of one command source (the "Command
// sources" reading); a file of no listed kind holds none. named reports a
// compose file a command names with -f (row DC-S1, T096).
func commandsOf(file string, src []byte, named bool) []command {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	dir := path.Dir(file)
	bases := []string{dir, "."}
	base := path.Base(file)
	switch {
	case deploy.DockerfileName(file):
		return dockerfileCommands(file, text)
	case deploy.ComposeFile(file) || named:
		return composeCommands(file, text)
	case base == "Procfile" || strings.HasPrefix(base, "Procfile."):
		var out []command
		for _, line := range strings.Split(text, "\n") {
			if name, cmd, ok := strings.Cut(line, ":"); ok && name != "" && !strings.ContainsAny(name, " \t#") {
				out = append(out, shellCommands(file, bases, cmd)...)
			}
		}
		return out
	case base == "Makefile" || base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk"):
		return makefileCommands(file, bases, text)
	case base == "package.json":
		var doc struct {
			Scripts map[string]any `json:"scripts"`
		}
		if json.Unmarshal(src, &doc) != nil {
			return nil
		}
		var out []command
		names := make([]string, 0, len(doc.Scripts))
		for name := range doc.Scripts {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if s, ok := doc.Scripts[name].(string); ok {
				out = append(out, shellCommands(file, bases, s)...)
			}
		}
		return out
	case base == "pyproject.toml":
		var out []command
		for _, s := range python.CommandTasks(text) {
			out = append(out, shellCommands(file, bases, s)...)
		}
		return out
	case strings.HasSuffix(base, ".sh"):
		return shellCommands(file, bases, text)
	}
	return nil
}

// dockerfileCommands reads CMD, ENTRYPOINT and RUN per stage, with the
// stage's WORKDIR mapped back through its literal COPY lines.
func dockerfileCommands(file, text string) []command {
	type stage struct {
		workdir     string
		lost        bool
		entrypoint  bool
		copies      [][2]string
		instruction []dockerInstruction
	}
	var stages []*stage
	named := map[string]*stage{}
	var cur *stage
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(strings.ToLower(line), "# escape=") {
			return nil
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
			i++
			next := strings.TrimSpace(lines[i])
			if strings.HasPrefix(next, "#") {
				continue
			}
			line = strings.TrimSuffix(line, "\\") + " " + next
		}
		keyword, rest, _ := strings.Cut(line, " ")
		keyword = strings.ToUpper(keyword)
		rest = strings.TrimSpace(rest)
		if keyword == "FROM" {
			s := &stage{workdir: "/"}
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				if base := named[strings.ToLower(fields[0])]; base != nil {
					*s = *base
					s.copies = append([][2]string(nil), base.copies...)
					s.instruction = nil
				}
			}
			if len(fields) == 3 && strings.EqualFold(fields[1], "AS") {
				named[strings.ToLower(fields[2])] = s
			}
			stages = append(stages, s)
			cur = s
			continue
		}
		if cur == nil {
			continue
		}
		switch keyword {
		case "WORKDIR":
			switch {
			case strings.ContainsAny(rest, "$\"'"):
				cur.lost = true
			case path.IsAbs(rest):
				cur.workdir = path.Clean(rest)
			default:
				cur.workdir = path.Join(cur.workdir, rest)
			}
		case "COPY":
			if src, dest, ok := literalCopy(rest); ok {
				if !path.IsAbs(dest) {
					dest = path.Join(cur.workdir, dest)
				}
				cur.copies = append(cur.copies, [2]string{src, path.Clean(dest)})
			}
		case "ENTRYPOINT":
			cur.entrypoint = true
			fallthrough
		case "CMD", "RUN":
			cur.instruction = append(cur.instruction, dockerInstruction{keyword: keyword, rest: rest, workdir: cur.workdir, lost: cur.lost, copies: append([][2]string(nil), cur.copies...)})
		}
	}
	dir := path.Dir(file)
	var out []command
	for _, s := range stages {
		for _, in := range s.instruction {
			bases := []string{dir, "."}
			copies := in.copies
			if in.keyword != "RUN" {
				copies = s.copies
			}
			if !in.lost {
				bases = append(bases, mappedDirs(dir, in.workdir, copies)...)
			}
			position := !(in.keyword == "CMD" && s.entrypoint)
			var cmds []command
			if strings.HasPrefix(in.rest, "[") {
				var words []string
				if json.Unmarshal([]byte(in.rest), &words) == nil {
					var ws []cmdWord
					for _, w := range words {
						ws = append(ws, cmdWord{Text: w, Expands: strings.Contains(w, "$")})
					}
					cmds = []command{{File: file, Bases: bases, Words: ws, Position: true}}
				}
			}
			if cmds == nil {
				if in.keyword == "RUN" && strings.HasPrefix(in.rest, "--") {
					continue
				}
				cmds = shellCommands(file, bases, in.rest)
			}
			for j := range cmds {
				cmds[j].Position = cmds[j].Position && position
				if in.lost {
					cmds[j].Lost = true
				}
			}
			out = append(out, cmds...)
		}
	}
	return out
}

// dockerInstruction is one CMD, ENTRYPOINT or RUN with the stage state at
// that line.
type dockerInstruction struct {
	keyword, rest, workdir string
	lost                   bool
	copies                 [][2]string
}

// literalCopy reads `COPY [--chown=..|--chmod=..|--link] <src> <dest>`
// with one literal source; `--from` and other flags are not read.
func literalCopy(rest string) (string, string, bool) {
	words, ok := splitWords(rest, false)
	if !ok {
		return "", "", false
	}
	var args []string
	for _, w := range words {
		if w.Expands || strings.ContainsAny(w.Text, "*?[") {
			return "", "", false
		}
		if strings.HasPrefix(w.Text, "--") {
			if strings.HasPrefix(w.Text, "--chown=") || strings.HasPrefix(w.Text, "--chmod=") || w.Text == "--link" {
				continue
			}
			return "", "", false
		}
		args = append(args, w.Text)
	}
	if len(args) != 2 {
		return "", "", false
	}
	return args[0], args[1], true
}

// mappedDirs maps the absolute directory workdir back to repository
// directories through copies (source, absolute destination), with the
// build context the file's directory or the repository root.
func mappedDirs(dir, workdir string, copies [][2]string) []string {
	var out []string
	for _, c := range copies {
		src, dest := c[0], c[1]
		rel := ""
		switch {
		case workdir == dest:
		case dest == "/" || strings.HasPrefix(workdir, dest+"/"):
			rel = strings.TrimPrefix(strings.TrimPrefix(workdir, dest), "/")
		default:
			continue
		}
		for _, ctx := range []string{dir, "."} {
			d := path.Join(ctx, src, rel)
			if !strings.HasPrefix(d, "..") {
				out = append(out, d)
			}
		}
	}
	return out
}

// composeCommands reads each service's `entrypoint:` and `command:`.
func composeCommands(file, text string) []command {
	var doc struct {
		Services map[string]struct {
			Entrypoint yaml.Node `yaml:"entrypoint"`
			Command    yaml.Node `yaml:"command"`
			WorkingDir string    `yaml:"working_dir"`
			Volumes    []any     `yaml:"volumes"`
		} `yaml:"services"`
	}
	if yaml.Unmarshal([]byte(text), &doc) != nil {
		return nil
	}
	dir := path.Dir(file)
	names := make([]string, 0, len(doc.Services))
	for name := range doc.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []command
	for _, name := range names {
		s := doc.Services[name]
		var words []cmdWord
		ok := true
		for _, n := range []*yaml.Node{&s.Entrypoint, &s.Command} {
			w, good := composeWords(n)
			ok = ok && good
			words = append(words, w...)
		}
		if !ok || len(words) == 0 {
			continue
		}
		bases := []string{dir, "."}
		if path.IsAbs(s.WorkingDir) && !strings.Contains(s.WorkingDir, "$") {
			var copies [][2]string
			for _, v := range s.Volumes {
				spec, _ := v.(string)
				parts := strings.Split(spec, ":")
				if len(parts) < 2 || !strings.HasPrefix(parts[0], ".") || !path.IsAbs(parts[1]) || strings.Contains(spec, "$") {
					continue
				}
				copies = append(copies, [2]string{parts[0], path.Clean(parts[1])})
			}
			for _, d := range mappedDirs(dir, path.Clean(s.WorkingDir), copies) {
				// A bind volume's host path is relative to the compose file.
				if d == dir || strings.HasPrefix(d, dir+"/") || dir == "." {
					bases = append(bases, d)
				}
			}
		}
		out = append(out, command{File: file, Bases: bases, Words: words, Position: true})
	}
	return out
}

// composeWords reads a compose `entrypoint:` or `command:` value: a list
// of strings, or a string split into words without a shell.
func composeWords(n *yaml.Node) ([]cmdWord, bool) {
	switch n.Kind {
	case 0:
		return nil, true
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return nil, true
		}
		w, ok := splitWords(n.Value, false)
		for i := range w {
			w[i].Expands = w[i].Expands || strings.Contains(w[i].Text, "$")
		}
		return w, ok
	case yaml.SequenceNode:
		var out []cmdWord
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return nil, false
			}
			out = append(out, cmdWord{Text: c.Value, Expands: strings.Contains(c.Value, "$")})
		}
		return out, true
	}
	return nil, false
}

// commandStart reads one command as row FS-4: the closed prefixes, the
// program, its options and the app, and resolves the started function.
func (r *fastapiResolver) commandStart(c command, sources map[string][]byte) (string, int, bool) {
	w := c.Words
	i := 0
	for i < len(w) {
		t := w[i]
		if m := assignment.FindStringSubmatch(t.Text); m != nil {
			switch name := m[1]; {
			case name == "PYTHONPATH" || name == "PYTHONHOME" || name == "GUNICORN_CMD_ARGS" || strings.HasPrefix(name, "UVICORN_"):
				if mentionsServer(w[i:]) {
					fsTag("FS-4/environment")
				}
				return "", 0, false
			}
			i++
			continue
		}
		if t.Expands {
			break
		}
		if t.Text == "exec" || t.Text == "env" {
			i++
			continue
		}
		if runners[t.Text] && i+1 < len(w) && w[i+1].Text == "run" && !w[i+1].Expands {
			i += 2
			continue
		}
		break
	}
	if i >= len(w) {
		return "", 0, false
	}
	program := w[i]
	args := w[i+1:]
	name := path.Base(program.Text)
	server := ""
	switch {
	case program.Expands:
		if mentionsServer(w[i:]) {
			fsTag("FS-4/substitution")
		}
		return "", 0, false
	case name == "uvicorn" || name == "gunicorn":
		server = name
	case pythonProgram.MatchString(name) && len(args) >= 2 && args[0].Text == "-m" && (args[1].Text == "uvicorn" || args[1].Text == "gunicorn"):
		server, args = args[1].Text, args[2:]
	case name == "fastapi" && len(args) > 0 && (args[0].Text == "run" || args[0].Text == "dev"):
		fsTag("FS-4/fastapi-cli")
		return "", 0, false
	case (name == "sh" || name == "bash") && len(args) == 2 && args[0].Text == "-c" && c.Nested < 2:
		for _, inner := range shellCommands(c.File, c.Bases, args[1].Text) {
			inner.Position = inner.Position && c.Position
			inner.Nested = c.Nested + 1
			if !c.Lost && !inner.Lost {
				inner.Cwd = path.Join(c.Cwd, inner.Cwd)
			}
			inner.Lost = inner.Lost || c.Lost
			if target, scope, ok := r.commandStart(inner, sources); ok {
				return target, scope, true
			}
		}
		return "", 0, false
	default:
		return "", 0, false
	}
	if !c.Position {
		fsTag("FS-4/position")
		return "", 0, false
	}
	if c.Lost {
		fsTag("FS-4/substitution")
		return "", 0, false
	}
	if server == "uvicorn" {
		return r.uvicornCommand(c, args)
	}
	return r.gunicornCommand(c, args, sources)
}

// mentionsServer reports a uvicorn or gunicorn word among w (so that
// refusals are reported only for server commands).
func mentionsServer(w []cmdWord) bool {
	for _, x := range w {
		if strings.Contains(x.Text, "uvicorn") || strings.Contains(x.Text, "gunicorn") {
			return true
		}
	}
	return false
}

// workingDirs are the candidate working directories of c.
func workingDirs(c command, sub string) []string {
	var out []string
	for _, b := range c.Bases {
		d := path.Join(b, c.Cwd, sub)
		if !strings.HasPrefix(d, "..") {
			out = append(out, d)
		}
	}
	return out
}

// uvicornCommand reads uvicorn's click command line.
func (r *fastapiResolver) uvicornCommand(c command, args []cmdWord) (string, int, bool) {
	var positional []cmdWord
	factory, appDir, hasAppDir, ended := false, "", false, false
	for j := 0; j < len(args); j++ {
		a := args[j]
		if a.Expands {
			fsTag("FS-4/substitution")
			return "", 0, false
		}
		switch {
		case ended || a.Text == "-" || !strings.HasPrefix(a.Text, "-"):
			positional = append(positional, a)
			continue
		case a.Text == "--":
			ended = true
			continue
		case !strings.HasPrefix(a.Text, "--"):
			fsTag("FS-4/option")
			return "", 0, false
		}
		name, value, hasValue := strings.Cut(a.Text, "=")
		takes, known := uvicornOptions[name]
		if !known || !takes && hasValue {
			fsTag("FS-4/option")
			return "", 0, false
		}
		if !takes {
			factory = factory || name == "--factory"
			continue
		}
		if !hasValue {
			j++
			if j >= len(args) {
				fsTag("FS-4/option")
				return "", 0, false
			}
			if args[j].Expands {
				fsTag("FS-4/substitution")
				return "", 0, false
			}
			value = args[j].Text
		}
		if name == "--app-dir" {
			appDir, hasAppDir = value, true
		}
	}
	if len(positional) != 1 {
		fsTag("FS-4/option")
		return "", 0, false
	}
	if !factory {
		fsTag("FS-4/no-factory")
		return "", 0, false
	}
	m := uvicornImport.FindStringSubmatch(positional[0].Text)
	if m == nil {
		fsTag("FS-4/import-string")
		return "", 0, false
	}
	if hasAppDir && path.IsAbs(appDir) {
		fsTag("FS-4/module")
		return "", 0, false
	}
	return r.commandTarget(workingDirs(c, appDir), m[1], m[2])
}

// gunicornCommand reads gunicorn's argparse command line.
func (r *fastapiResolver) gunicornCommand(c command, args []cmdWord, sources map[string][]byte) (string, int, bool) {
	var positional []cmdWord
	worker, chdir, ended := "", "", false
	for j := 0; j < len(args); j++ {
		a := args[j]
		if a.Expands {
			fsTag("FS-4/substitution")
			return "", 0, false
		}
		if ended || a.Text == "-" || !strings.HasPrefix(a.Text, "-") {
			positional = append(positional, a)
			continue
		}
		if a.Text == "--" {
			ended = true
			continue
		}
		name, value, hasValue := a.Text, "", false
		if strings.HasPrefix(a.Text, "--") {
			name, value, hasValue = strings.Cut(a.Text, "=")
		}
		if tag, refused := gunicornRefused[name]; refused {
			fsTag(tag)
			return "", 0, false
		}
		takes, known := gunicornOptions[name]
		if !known || !takes && hasValue {
			fsTag("FS-4/option")
			return "", 0, false
		}
		if !takes {
			continue
		}
		if !hasValue {
			j++
			if j >= len(args) || strings.HasPrefix(args[j].Text, "-") {
				fsTag("FS-4/option")
				return "", 0, false
			}
			if args[j].Expands {
				fsTag("FS-4/substitution")
				return "", 0, false
			}
			value = args[j].Text
		}
		switch name {
		case "-k", "--worker-class":
			worker = value
		case "--chdir":
			chdir = value
		case "-e", "--env":
			if strings.HasPrefix(value, "PYTHONPATH=") || strings.HasPrefix(value, "PYTHONHOME=") {
				fsTag("FS-4/environment")
				return "", 0, false
			}
		}
	}
	if len(positional) != 1 {
		fsTag("FS-4/option")
		return "", 0, false
	}
	if worker != "uvicorn.workers.UvicornWorker" {
		fsTag("FS-4/worker")
		return "", 0, false
	}
	for _, d := range workingDirs(c, "") {
		if _, ok := sources[path.Join(d, "gunicorn.conf.py")]; ok {
			fsTag("FS-4/config")
			return "", 0, false
		}
	}
	m := gunicornCall.FindStringSubmatch(positional[0].Text)
	if m == nil {
		if uvicornImport.MatchString(positional[0].Text) {
			fsTag("FS-4/no-factory")
		} else {
			fsTag("FS-4/import-string")
		}
		return "", 0, false
	}
	if path.IsAbs(chdir) {
		fsTag("FS-4/module")
		return "", 0, false
	}
	return r.commandTarget(workingDirs(c, chdir), m[1], m[2])
}

// commandTarget resolves `module:F` under dirs (the "Candidate roots"
// reading) to a startable F that needs no argument.
func (r *fastapiResolver) commandTarget(dirs []string, module, attr string) (string, int, bool) {
	file, ok := r.modules.CommandModule(dirs, module)
	if !ok || r.files[file].Python == nil {
		fsTag("FS-4/module")
		return "", 0, false
	}
	target, scope, start, function := r.startable(r.modules.Callable(file, 0, attr))
	if !function || start == nil {
		fsTag("FS-4/not-startable")
		return "", 0, false
	}
	if _, valid := python.BindHelperArguments(start.Parameters, facts.RouteExpr{Kind: "call"}); !valid {
		fsTag("FS-4/needs-argument")
		return "", 0, false
	}
	fsTag("FS-4/start")
	return target, scope, true
}
