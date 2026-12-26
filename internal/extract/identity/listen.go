package identity

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"go.yaml.in/yaml/v3"
)

// KindListener is the node kind of one port a program of the repository
// listens on (reading rows LP of docs/extract/service-identity.md): the
// local host rows SI-14 and SI-15 read them. Level 3, additive.
const KindListener = "service_listener"

// Listener sources (the attribute source).
const (
	ListenCode    = "code"
	ListenCommand = "command"
	ListenExpose  = "dockerfile_expose"
	ListenDotenv  = "dotenv"
)

// ListenerNode is one service_listener node: port p, the folder of the
// program that listens (its routes are the folder's; "" when the program's
// folder is not known), the source kind and a short description of the
// evidence ("uvicorn --port in Procfile").
func ListenerNode(file string, line int, port, folder, source, detail string) contract.Node {
	qualified := fmt.Sprintf("listen %s %s:%d", port, source, line)
	attrs := map[string]any{"port": port, "folder": nil, "source": source, "detail": detail, "line": line}
	if folder != "" {
		attrs["folder"] = folder
	}
	span := contract.Span{StartLine: line, EndLine: line}
	data, _ := json.Marshal(attrs)
	return contract.Node{Type: "node", Kind: KindListener, Level: 3, Identity: facts.ID(KindListener, file, qualified), Name: "listen " + port,
		QualifiedName: qualified, File: file, Span: &span, ContentHash: contract.ContentHash(data), Attributes: attrs}
}

// CodeListener is ListenerNode for a listen call in code. env is the
// variable whose literal default the port is ("" for a port written alone):
// where something sets it, the default is not the port.
func CodeListener(file string, line int, port, folder, env, detail string) contract.Node {
	n := ListenerNode(file, line, port, folder, ListenCode, detail)
	if env != "" {
		n.Attributes["default_of"] = env
		data, _ := json.Marshal(n.Attributes)
		n.ContentHash = contract.ContentHash(data)
	}
	return n
}

// ProgramListener is CodeListener for JavaScript and Go: its identity is the
// file and the port, so a listener that only moves in its file is the same.
func ProgramListener(file string, line int, port, folder, env, detail string) contract.Node {
	n := CodeListener(file, line, port, folder, env, detail)
	delete(n.Attributes, "line")
	data, _ := json.Marshal(n.Attributes)
	n.QualifiedName = "listen " + port + " " + ListenCode
	n.Identity, n.ContentHash = facts.ID(KindListener, file, n.QualifiedName), contract.ContentHash(data)
	return n
}

// listenerNodes reads the listen ports of configuration (rows LP-2 to
// LP-5): command lines in Procfiles, package.json scripts, systemd
// units, pm2 JSON and YAML configurations and Dockerfile CMD and
// ENTRYPOINT; Dockerfile EXPOSE; a committed `.env` PORT.
func listenerNodes(sources map[string][]byte) []contract.Node {
	var out []contract.Node
	var paths []string
	for p := range sources {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		src := sources[p]
		base := path.Base(p)
		dir := path.Dir(p)
		switch {
		case base == "Procfile":
			for i, line := range strings.Split(string(src), "\n") {
				_, cmd, ok := strings.Cut(line, ":")
				if !ok || strings.HasPrefix(strings.TrimSpace(line), "#") {
					continue
				}
				out = append(out, commandListeners(p, i+1, dir, cmd, "Procfile", sources)...)
			}
		case base == "package.json":
			var pkg struct {
				Scripts map[string]string `json:"scripts"`
			}
			if json.Unmarshal(src, &pkg) != nil {
				continue
			}
			names := make([]string, 0, len(pkg.Scripts))
			for n := range pkg.Scripts {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				out = append(out, commandListeners(p, lineOf(src, `"`+n+`"`), dir, pkg.Scripts[n], "package.json script "+n, sources)...)
			}
		case strings.HasSuffix(base, ".service"):
			for i, line := range strings.Split(string(src), "\n") {
				if cmd, ok := strings.CutPrefix(strings.TrimSpace(line), "ExecStart="); ok {
					out = append(out, commandListeners(p, i+1, dir, strings.TrimLeft(cmd, "-@+!:"), "systemd ExecStart", sources)...)
				}
			}
		case pm2Config(base):
			out = append(out, pm2Listeners(p, dir, src, sources)...)
		case deploy.DockerfileName(p):
			// The final stage is the image that runs.
			stages, err := deploy.DockerfileEnv(src)
			if err != nil || len(stages) == 0 {
				continue
			}
			final := stages[len(stages)-1]
			for _, e := range final.Expose {
				if isPort(e.Text) {
					tag("LP-3")
					out = append(out, ListenerNode(p, e.Line, e.Text, dir, ListenExpose, "EXPOSE in "+p))
				}
			}
			for _, c := range final.Commands {
				out = append(out, commandListeners(p, c.Line, dir, execForm(c.Text), "Dockerfile", sources)...)
			}
		case base == ".env":
			entries, err := parseDotenv(src)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.key == "PORT" && isPort(e.raw) {
					tag("LP-5")
					out = append(out, ListenerNode(p, e.line, e.raw, dir, ListenDotenv, "PORT in "+p))
				}
			}
		}
	}
	return out
}

func lineOf(src []byte, needle string) int {
	i := strings.Index(string(src), needle)
	if i < 0 {
		return 1
	}
	return strings.Count(string(src[:i]), "\n") + 1
}

func isPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0 && n < 65536 && strconv.Itoa(n) == s
}

func pm2Config(base string) bool {
	switch base {
	case "ecosystem.json", "ecosystem.config.json", "pm2.json", "ecosystem.yml", "ecosystem.yaml", "ecosystem.config.yml", "ecosystem.config.yaml", "pm2.yml", "pm2.yaml":
		return true
	}
	return false
}

// pm2Listeners reads the apps of a pm2 JSON or YAML configuration: the
// script with its args, cwd and env.PORT.
func pm2Listeners(p, dir string, src []byte, sources map[string][]byte) []contract.Node {
	var cfg struct {
		Apps []struct {
			Script      string         `json:"script" yaml:"script"`
			Args        any            `json:"args" yaml:"args"`
			Cwd         string         `json:"cwd" yaml:"cwd"`
			Interpreter string         `json:"interpreter" yaml:"interpreter"`
			Env         map[string]any `json:"env" yaml:"env"`
		} `json:"apps" yaml:"apps"`
	}
	if strings.HasSuffix(p, ".json") {
		if json.Unmarshal(src, &cfg) != nil {
			return nil
		}
	} else if yaml.Unmarshal(src, &cfg) != nil {
		return nil
	}
	var out []contract.Node
	for _, app := range cfg.Apps {
		at := dir
		if app.Cwd != "" && !strings.HasPrefix(app.Cwd, "/") {
			at = path.Clean(path.Join(dir, app.Cwd))
		}
		args := ""
		switch a := app.Args.(type) {
		case string:
			args = a
		case []any:
			for _, x := range a {
				args += " " + fmt.Sprint(x)
			}
		}
		cmd := strings.TrimSpace(app.Interpreter + " " + app.Script + " " + args)
		if port, ok := app.Env["PORT"]; ok {
			cmd = "PORT=" + fmt.Sprint(port) + " " + cmd
		}
		out = append(out, commandListeners(p, lineOf(src, app.Script), at, cmd, "pm2 app "+app.Script, sources)...)
	}
	return out
}

// execForm turns a Dockerfile JSON exec form into a command line.
func execForm(s string) string {
	s = strings.TrimSpace(s)
	var list []string
	if strings.HasPrefix(s, "[") && json.Unmarshal([]byte(s), &list) == nil {
		return strings.Join(list, " ")
	}
	return s
}

// servers are the programs a command line is read for (row LP-2), with
// the port each listens on when the command gives none.
var servers = map[string]string{"uvicorn": "8000", "gunicorn": "8000", "hypercorn": "8000", "flask": "5000", "fastapi": "8000",
	"next": "3000", "vite": "5173", "http-server": "8080", "serve": "3000", "granian": "8000", "daphne": "8000"}

// commandListeners reads the listen port of one command line (row LP-2):
// a known server program (after env prefixes, `python -m`, npx and the
// like) with `--port N`, `--port=N`, `-p N`, `--bind`/`-b host:N`, a
// `PORT=N` prefix, or the program's own default. The folder is the
// folder of the module an ASGI or WSGI target names (`pkg.main:app`,
// resolved from dir or --app-dir), else dir.
func commandListeners(file string, line int, dir, cmd, what string, sources map[string][]byte) []contract.Node {
	var out []contract.Node
	for _, part := range splitCommands(cmd) {
		tokens := strings.Fields(part)
		envPort := ""
		for len(tokens) > 0 && strings.Contains(tokens[0], "=") && !strings.HasPrefix(tokens[0], "-") {
			k, v, _ := strings.Cut(tokens[0], "=")
			if k == "PORT" {
				envPort = v
			}
			tokens = tokens[1:]
		}
		for len(tokens) > 0 {
			t := path.Base(tokens[0])
			if t == "npx" || t == "exec" || t == "poetry" && len(tokens) > 1 && tokens[1] == "run" || t == "uv" && len(tokens) > 1 && tokens[1] == "run" || t == "pipenv" && len(tokens) > 1 && tokens[1] == "run" {
				if t == "npx" || t == "exec" {
					tokens = tokens[1:]
				} else {
					tokens = tokens[2:]
				}
				continue
			}
			if (strings.HasPrefix(t, "python") || t == "py") && len(tokens) > 2 && tokens[1] == "-m" {
				tokens = tokens[2:]
				continue
			}
			break
		}
		if len(tokens) == 0 {
			continue
		}
		program := path.Base(tokens[0])
		def, known := servers[program]
		if !known {
			continue
		}
		port, appDir, target := "", "", ""
		for i := 1; i < len(tokens); i++ {
			t := tokens[i]
			next := ""
			if i+1 < len(tokens) {
				next = tokens[i+1]
			}
			switch {
			case t == "--port" || t == "-p" && program != "uvicorn":
				port = next
				i++
			case strings.HasPrefix(t, "--port="):
				port = strings.TrimPrefix(t, "--port=")
			case t == "--bind" || t == "-b":
				if _, p, ok := strings.Cut(next, ":"); ok {
					port = p
				}
				i++
			case strings.HasPrefix(t, "--bind="):
				if _, p, ok := strings.Cut(strings.TrimPrefix(t, "--bind="), ":"); ok {
					port = p
				}
			case t == "--app-dir":
				appDir = next
				i++
			case t == "--app" || t == "-A":
				target = next
				i++
			case t == "--host" || t == "-h" || t == "--workers" || t == "-w" || t == "--worker-class" || t == "-k":
				i++
			case !strings.HasPrefix(t, "-") && target == "" && strings.Contains(t, ":"):
				target = t
			case !strings.HasPrefix(t, "-") && target == "" && (program == "fastapi") && strings.HasSuffix(t, ".py"):
				target = strings.TrimSuffix(t, ".py")
			}
		}
		if port == "" {
			port = envPort
		}
		if strings.HasPrefix(port, "${PORT:-") && strings.HasSuffix(port, "}") {
			port = strings.TrimSuffix(strings.TrimPrefix(port, "${PORT:-"), "}")
		}
		if port == "" {
			port = def
		}
		if !isPort(port) {
			tag("LP-U")
			continue
		}
		folder := dir
		if target != "" {
			module, _, _ := strings.Cut(target, ":")
			base := dir
			if appDir != "" && !strings.HasPrefix(appDir, "/") {
				base = path.Clean(path.Join(dir, appDir))
			}
			folder = moduleFolder(base, module, sources)
		}
		tag("LP-2")
		out = append(out, ListenerNode(file, line, port, folder, ListenCommand, program+" in "+what))
	}
	return out
}

func splitCommands(cmd string) []string {
	var out []string
	for _, a := range strings.Split(cmd, "&&") {
		for _, b := range strings.Split(a, ";") {
			out = append(out, b)
		}
	}
	return out
}

// moduleFolder is the folder of the source module a dotted name names
// from base ("" when no such module is retained).
func moduleFolder(base, module string, sources map[string][]byte) string {
	rel := strings.ReplaceAll(module, ".", "/")
	for _, cand := range []string{rel + ".py", rel + "/__init__.py"} {
		p := path.Clean(path.Join(base, cand))
		if _, ok := sources[p]; ok {
			return path.Dir(p)
		}
	}
	return ""
}
