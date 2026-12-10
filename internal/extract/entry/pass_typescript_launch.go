package entry

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file finds the files the repository itself runs as the entry of a
// Node process outside the package.json `bin` field (toolchain row
// GTS-50, extended by unit TF2 for the losses of unit TC on gemini-cli):
// a package script running the file with node, tsx, ts-node or
// babel-node (guarded or not), a literal child process of the repository
// running `node <file>` (`execSync("node scripts/x.js")`,
// `spawn("node", ["scripts/x.js"])`, `fork("scripts/x.js")`), and a step
// of a GitHub Actions workflow whose `run` text runs `node <file>`. Each
// such file is a program of its own (GTS-4..GTS-6): what it registers
// when it runs as the entry is claimed for it. Only literal paths that
// name exactly one repository file are read; a node option before the
// file (a preload, a loader) leaves the run unread.

// tsNodeRun matches `node <file>` in a command text: node, then a path
// to a JavaScript or TypeScript file, at the start of a command or after
// a separator or `$(`.
var tsNodeRun = regexp.MustCompile("(?:^|[\\s;&|(`])node\\s+([A-Za-z0-9_./@-]+\\.(?:js|mjs|cjs|ts|mts|cts))(?:\\s|$|[;&|)`\"'])")

// launchedFiles returns the repository files the repository runs as a
// process entry (computed once).
func (p *tsPass) launchedFiles() map[string]bool {
	if p.launched != nil {
		return p.launched
	}
	p.launched = map[string]bool{}
	for _, file := range p.order {
		if p.scriptRuns(file) {
			p.launched[file] = true
		}
	}
	for _, file := range p.order {
		for _, t := range p.childProcessRuns(file) {
			p.launched[t] = true
		}
	}
	for _, t := range p.workflowRuns() {
		p.launched[t] = true
	}
	return p.launched
}

// resolveLaunch resolves a literal script path the way a process started
// from the package directory or the repository root would: exactly one
// existing repository file with an entry payload, or "".
func (p *tsPass) resolveLaunch(fromDir, rel string) string {
	var hits []string
	for _, base := range []string{fromDir, "."} {
		c := path.Clean(path.Join(base, rel))
		if _, ok := p.files[c]; ok && !tsContains(hits, c) {
			hits = append(hits, c)
		}
	}
	if len(hits) != 1 {
		return ""
	}
	return hits[0]
}

// childProcessRuns returns the files a literal child process of file runs
// with node (the child_process module's exec, execSync, spawn,
// spawnSync, execFile, execFileSync and fork).
func (p *tsPass) childProcessRuns(file string) []string {
	f := p.files[file]
	usesCP := false
	for _, m := range f.e.Modules {
		if m.Source == "child_process" || m.Source == "node:child_process" {
			usesCP = true
		}
	}
	if !usesCP {
		return nil
	}
	dir, _ := p.packageDir(file)
	var out []string
	for i := range f.e.Funcs {
		for _, c := range f.e.Funcs[i].Calls {
			callee := c.Call.Object
			name := ""
			switch {
			case callee != nil && callee.Kind == facts.TSIdent:
				name = callee.Name
			case callee != nil && callee.Kind == facts.TSMember:
				name = callee.Name
			}
			args := c.Call.Args
			lit := func(k int) (string, bool) {
				if k < len(args) && args[k].Kind == facts.TSString {
					return args[k].Value, true
				}
				return "", false
			}
			rel := ""
			switch name {
			case "exec", "execSync":
				if s, ok := lit(0); ok {
					if m := tsNodeRun.FindStringSubmatch(" " + s + " "); m != nil && strings.HasPrefix(strings.TrimSpace(s), "node ") {
						rel = m[1]
					}
				}
			case "spawn", "spawnSync", "execFile", "execFileSync":
				if s, ok := lit(0); ok && s == "node" && len(args) > 1 && args[1].Kind == facts.TSArray && len(args[1].Args) > 0 &&
					args[1].Args[0].Kind == facts.TSString && !strings.HasPrefix(args[1].Args[0].Value, "-") {
					rel = args[1].Args[0].Value
				}
			case "fork":
				if s, ok := lit(0); ok {
					rel = s
				}
			}
			if rel == "" {
				continue
			}
			if t := p.resolveLaunch(dir, rel); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// workflowRuns returns the files the `run` steps of the repository's
// GitHub Actions workflows run with node (the step's or the job's
// working directory, else the repository root).
func (p *tsPass) workflowRuns() []string {
	var names []string
	for src := range p.in.Sources {
		if strings.HasPrefix(src, ".github/workflows/") && (strings.HasSuffix(src, ".yml") || strings.HasSuffix(src, ".yaml")) {
			names = append(names, src)
		}
	}
	sort.Strings(names)
	var out []string
	for _, src := range names {
		var wf struct {
			Defaults struct {
				Run struct {
					WorkingDirectory string `yaml:"working-directory"`
				} `yaml:"run"`
			} `yaml:"defaults"`
			Jobs map[string]struct {
				Defaults struct {
					Run struct {
						WorkingDirectory string `yaml:"working-directory"`
					} `yaml:"run"`
				} `yaml:"defaults"`
				Steps []struct {
					Run              string `yaml:"run"`
					WorkingDirectory string `yaml:"working-directory"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if yaml.Unmarshal(p.in.Sources[src], &wf) != nil {
			continue
		}
		for _, job := range wf.Jobs {
			for _, step := range job.Steps {
				dir := step.WorkingDirectory
				if dir == "" {
					dir = job.Defaults.Run.WorkingDirectory
				}
				if dir == "" {
					dir = wf.Defaults.Run.WorkingDirectory
				}
				if strings.ContainsAny(dir, "${}") {
					continue
				}
				if dir == "" {
					dir = "."
				}
				for _, m := range tsNodeRun.FindAllStringSubmatch(step.Run, -1) {
					c := path.Clean(path.Join(dir, m[1]))
					if _, ok := p.files[c]; ok {
						out = append(out, c)
					}
				}
			}
		}
	}
	return out
}
