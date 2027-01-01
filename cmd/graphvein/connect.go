package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/connect"
	"github.com/graphvein/graphvein/internal/storeloc"
)

const connectUsage = "usage: graphvein connect [claude-code|codex|opencode|t3-code|antigravity|vscode|vscode-insiders|cline|kilo-code] [path] [--project DIR] [--print] [--remove]"

// connectSystem and connectAsks are variables so tests run the command on a
// described computer, with and without a terminal.
var (
	connectSystem = connect.ThisSystem
	// connectAsks is true when someone sees the change and can answer.
	connectAsks = func() bool {
		info, err := os.Stdout.Stat()
		return err == nil && info.Mode()&os.ModeCharDevice != 0 && stdinIsTerminal()
	}
)

// connectCommand is graphvein connect (ADR 0129): it shows what a coding
// agent needs to start graphvein mcp for a repository or project, and makes
// the change only after a yes in the terminal.
func connectCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("connect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	projectArg := flags.String("project", "", "connect a project: its manifest (graphvein-project.yaml) or the manifest's directory")
	printOnly := flags.Bool("print", false, "show the change and never ask")
	remove := flags.Bool("remove", false, "take the connection out again")
	var positional []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return 2
		}
		if args = flags.Args(); len(args) > 0 {
			positional = append(positional, args[0])
			args = args[1:]
		}
	}
	var agent *connect.Agent
	if len(positional) > 0 {
		if a, ok := connect.Find(positional[0]); ok {
			agent, positional = &a, positional[1:]
		} else if info, err := os.Stat(positional[0]); err != nil || !info.IsDir() {
			fmt.Fprintf(stderr, "%q is neither an agent nor a folder\n%s\n", positional[0], connectUsage)
			return 2
		}
	}
	if len(positional) > 1 || len(positional) == 1 && *projectArg != "" || agent == nil && *remove {
		fmt.Fprintln(stderr, connectUsage)
		return 2
	}
	root := "."
	if len(positional) == 1 {
		root = positional[0]
	}
	target, err := connectTarget(root, *projectArg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	system, err := connectSystem()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if agent == nil {
		return connectList(system, target, stdout, stderr)
	}
	// An extension can have settings in more than one place. Each is shown
	// and asked for by itself.
	answers, code := bufio.NewReader(stdin), 0
	for i, a := range system.Variants(*agent) {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		code = max(code, connectAgent(system, a, target, *remove, *printOnly, answers, stdout, stderr))
	}
	return code
}

// connectAgent shows the change for one agent and makes it after a yes.
func connectAgent(system connect.System, agent connect.Agent, target connect.Target, remove, printOnly bool, answers *bufio.Reader, stdout, stderr io.Writer) int {
	plan, err := system.Make(agent, target, remove)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	plan.Write(stdout, system)
	if !remove {
		connectIndexHint(system, target, stdout)
	}
	if plan.State == connect.Connected || plan.State == connect.Absent || plan.Install || plan.Refused != "" || printOnly && plan.Manual == "" {
		return 0
	}
	fmt.Fprintln(stdout)
	if plan.Manual != "" {
		fmt.Fprintln(stdout, plan.ByHand(system))
		return 0
	}
	if !connectAsks() {
		fmt.Fprintln(stdout, "Nothing was changed. In a terminal, this command offers to make the change.")
		return 0
	}
	if plan.New {
		fmt.Fprint(stdout, "Make this change now? [y/N] ")
	} else {
		fmt.Fprint(stdout, "Make this change now? A copy of the settings file is kept. [y/N] ")
	}
	answer, _ := answers.ReadString('\n')
	if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
		fmt.Fprintln(stdout, "Nothing was changed.")
		return 0
	}
	backup, err := plan.Apply(stdout, stderr, time.Now())
	if err != nil {
		fmt.Fprintln(stderr, err)
		if backup != "" {
			fmt.Fprintf(stderr, "The settings as they were: %s\n", backup)
		}
		return 1
	}
	fmt.Fprintln(stdout, plan.Done())
	if backup != "" {
		fmt.Fprintf(stdout, "The settings as they were: %s\n", backup)
	}
	return 0
}

// connectTarget is the absolute folder the agent's server is started for.
func connectTarget(root, projectArg string) (connect.Target, error) {
	if projectArg != "" {
		dir, err := projectDir(projectArg)
		if err != nil {
			return connect.Target{}, err
		}
		project, err := config.LoadProject(dir)
		if err != nil {
			return connect.Target{}, err
		}
		t := connect.Target{Path: dir, Project: true}
		for _, m := range project.Members {
			if m.Path != "" {
				t.Members = append(t.Members, m.Path)
			}
		}
		return t, connect.CheckPath(dir, runtime.GOOS)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return connect.Target{}, fmt.Errorf("resolving %s: %w", root, err)
	}
	if info, err := os.Stat(abs); err != nil {
		return connect.Target{}, fmt.Errorf("repository folder: %w", err)
	} else if !info.IsDir() {
		return connect.Target{}, fmt.Errorf("%s is not a folder", abs)
	}
	return connect.Target{Path: abs}, connect.CheckPath(abs, runtime.GOOS)
}

// connectList shows every agent, whether it is here and connected, and the
// command that connects it.
func connectList(system connect.System, target connect.Target, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "Connect a coding agent to the index of %s:\n\n", target.Path)
	var unclear []connect.Plan
	for _, a := range system.Listed() {
		state := "not found"
		if system.Installed(a) {
			state = "found"
		}
		plan, err := system.Make(a, target, false)
		if err != nil {
			fmt.Fprintln(stderr, err)
		} else if plan.State == connect.Connected {
			state = "connected"
			if plan.Open != "" {
				state = "not certain"
			} else if plan.Off {
				state = "switched off"
			} else if plan.Pending {
				state = "not approved"
			}
		} else if len(plan.Unclear) > 0 {
			state = "not certain"
			unclear = append(unclear, plan)
		}
		fmt.Fprintf(stdout, "  %-19s %-13s %s\n", a.Name, state, system.Command(a, target))
	}
	for _, plan := range unclear {
		fmt.Fprintf(stdout, "\n%s:\n", plan.Agent.Name)
		plan.WriteUnclear(stdout)
	}
	fmt.Fprintln(stdout, "\nEach command shows the change first and asks before it makes it.")
	fmt.Fprintln(stdout, "T3 Code also uses what you connect to the agents it runs.")
	connectIndexHint(system, target, stdout)
	return 0
}

// connectIndexHint says which command builds the index when there is none:
// graphvein mcp does not start without it.
func connectIndexHint(system connect.System, target connect.Target, stdout io.Writer) {
	loc, err := locate(target.Path)
	if err != nil || loc.Origin == storeloc.OriginPostgres {
		return
	}
	if _, err := os.Stat(loc.Path); err == nil {
		return
	}
	command := "graphvein index " + system.Quote(target.Path)
	if target.Project {
		command = "graphvein index --project " + system.Quote(target.Path)
	}
	fmt.Fprintf(stdout, "\nThere is no index yet. Build it first: %s\n", command)
}
