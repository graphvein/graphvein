// Command summarize turns the events of the Go entry oracle
// (scripts/oracle/entry_go/run.sh) into OUT/truth.jsonl, one row per
// probe, run, mode and call with what the libraries served, and into the
// dumps the oracle tests of the Go entry rows read (cobra-{base,extra}.json,
// mcp-{base,extra}.json and closed-{base,extra}.json, from the runs at the
// versions the probes select).
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/summarize -events FILE -out DIR [-main-alias IMPORT=ALIAS,...]
//
// -main-alias renames the handlers of a main package (runtime name
// "main.f") to ALIAS.f, the names the original drivers gave the copies
// of main packages they imported.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// event is one line of events.jsonl (the hooks', the driver's and
// run.sh's).
type event struct {
	Probe    string            `json:"probe"`
	Call     string            `json:"call"`
	Mode     string            `json:"mode"`
	Run      string            `json:"run"`
	Module   string            `json:"module"`
	Event    string            `json:"event"`
	Kind     string            `json:"kind"`
	Program  string            `json:"program"`
	Commands []json.RawMessage `json:"commands"`
	Defaults []string          `json:"defaults"`
	FindOK   bool              `json:"find_ok"`
	Dispatch json.RawMessage   `json:"dispatch"`
	Server   string            `json:"server"`
	Tools    []json.RawMessage `json:"tools"`
	Error    string            `json:"error"`
	Panic    string            `json:"panic"`
	Text     string            `json:"text"`
	Versions string            `json:"library_versions"`
}

// row is one call's outcome in truth.jsonl.
type row struct {
	Probe    string    `json:"probe"`
	Run      string    `json:"run"`
	Mode     string    `json:"mode"`
	Call     string    `json:"call"`
	Module   string    `json:"module,omitempty"`
	Versions string    `json:"library_versions,omitempty"`
	Outcome  string    `json:"outcome"`
	Panic    string    `json:"panic,omitempty"`
	Programs []program `json:"programs,omitempty"`
	Servers  []server  `json:"servers,omitempty"`
	Stderr   string    `json:"stderr,omitempty"`
}

type program struct {
	Program  string            `json:"program"`
	Defaults []string          `json:"defaults"`
	Commands []json.RawMessage `json:"commands"`
	FindOK   bool              `json:"find_ok"`
	// Dispatch is where the words help and completion lead (the hook's
	// dispatch run per implicit command; absent from older dumps).
	Dispatch json.RawMessage `json:"dispatch,omitempty"`
}

type server struct {
	Server string            `json:"server"`
	Event  string            `json:"event"`
	Kind   string            `json:"kind"`
	Error  string            `json:"error,omitempty"`
	Tools  []json.RawMessage `json:"tools"`
}

func main() {
	eventsFile := flag.String("events", "", "events.jsonl")
	outDir := flag.String("out", "", "output directory")
	aliases := flag.String("main-alias", "", "IMPORT=ALIAS,... for main packages")
	flag.Parse()
	if *eventsFile == "" || *outDir == "" {
		fmt.Fprintln(os.Stderr, "usage: summarize -events FILE -out DIR")
		os.Exit(2)
	}
	alias := map[string]string{}
	for _, a := range strings.Split(*aliases, ",") {
		if k, v, ok := strings.Cut(a, "="); ok {
			alias[k] = v
		}
	}
	f, err := os.Open(*eventsFile)
	if err != nil {
		fail(err)
	}
	defer f.Close()
	rows := map[string]*row{}
	var order []string
	get := func(e event) *row {
		key := strings.Join([]string{e.Probe, e.Run, e.Mode, e.Module, e.Call}, "\x00")
		r := rows[key]
		if r == nil {
			r = &row{Probe: e.Probe, Run: e.Run, Mode: e.Mode, Call: e.Call, Module: e.Module, Outcome: "ok"}
			rows[key] = r
			order = append(order, key)
		}
		return r
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var e event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			fail(fmt.Errorf("%s: %w", sc.Text(), err))
		}
		if e.Kind == "run" && e.Module == "" {
			// run.sh does not know the module of a call; attach the
			// note to the row its call already has.
			for _, k := range order {
				r := rows[k]
				if r.Probe == e.Probe && r.Run == e.Run && r.Mode == e.Mode && r.Call == e.Call {
					e.Module = r.Module
				}
			}
		}
		r := get(e)
		if e.Versions != "" {
			r.Versions = e.Versions
		}
		switch {
		case e.Kind == "cobra":
			if strings.HasPrefix(e.Call, "main:") {
				e.Commands = renameMain(e.Commands, alias[strings.TrimPrefix(e.Call, "main:")])
			}
			r.Programs = append(r.Programs, program{Program: e.Program, Defaults: e.Defaults, Commands: e.Commands, FindOK: e.FindOK, Dispatch: e.Dispatch})
		case strings.HasPrefix(e.Kind, "mcp_go"):
			r.Servers = append(r.Servers, server{Server: e.Server, Event: e.Event, Kind: e.Kind, Error: e.Error, Tools: e.Tools})
		case e.Event == "panic":
			r.Outcome = "panic"
			r.Panic = e.Panic
			if e.Program != "" {
				r.Programs = append(r.Programs, program{Program: e.Program})
			}
		case e.Event == "blocks":
			// The call was still running at run.sh's time limit.
			r.Outcome = "blocks"
		case e.Event == "build_failed":
			r.Outcome = "build_failed"
			r.Stderr = e.Text
		case strings.HasPrefix(e.Event, "exit:"):
			if e.Event != "exit:0" && r.Outcome == "ok" {
				r.Outcome = e.Event
			}
			r.Stderr = strings.TrimSpace(e.Text)
		}
	}
	if err := sc.Err(); err != nil {
		fail(err)
	}
	out, err := os.Create(filepath.Join(*outDir, "truth.jsonl"))
	if err != nil {
		fail(err)
	}
	enc := json.NewEncoder(out)
	for _, k := range order {
		if err := enc.Encode(rows[k]); err != nil {
			fail(err)
		}
	}
	if err := out.Close(); err != nil {
		fail(err)
	}
	for _, mode := range []string{"base", "extra"} {
		var pinned []*row
		for _, k := range order {
			if r := rows[k]; r.Run == "pinned" && r.Mode == mode {
				pinned = append(pinned, r)
			}
		}
		write(filepath.Join(*outDir, "cobra-"+mode+".json"), cobraDump(pinned))
		write(filepath.Join(*outDir, "mcp-"+mode+".json"), mcpDump(pinned))
		write(filepath.Join(*outDir, "closed-"+mode+".json"), closedDump(pinned))
	}
}

// renameMain rewrites the handler names of a main package's commands.
func renameMain(cmds []json.RawMessage, alias string) []json.RawMessage {
	if alias == "" {
		return cmds
	}
	out := make([]json.RawMessage, 0, len(cmds))
	for _, c := range cmds {
		var m map[string]any
		_ = json.Unmarshal(c, &m)
		if h, _ := m["handler"].(string); strings.HasPrefix(h, "main.") {
			m["handler"] = alias + "." + strings.TrimPrefix(h, "main.")
		}
		data, _ := json.Marshal(m)
		out = append(out, data)
	}
	return out
}

// cobraDump is TestCobraOracle's input: one entry per program run.
func cobraDump(rows []*row) []map[string]any {
	out := []map[string]any{}
	for _, r := range rows {
		for _, p := range r.Programs {
			e := map[string]any{"program": p.Program, "module": r.Module, "panic": "", "defaults": nonNil(p.Defaults), "commands": nonNilRaw(p.Commands), "find_ok": p.FindOK}
			if p.Commands == nil && r.Outcome == "panic" {
				e["panic"] = r.Panic
				e["find_ok"] = true
			}
			out = append(out, e)
		}
	}
	return out
}

// pkgDir is the package directory of a driver call ("gosdk.NewServer").
func pkgDir(call string) string {
	d, _, _ := strings.Cut(call, ".")
	return d
}

// mcpDump is TestGoMCPOracle's input: one entry per serving call.
func mcpDump(rows []*row) []map[string]any {
	out := []map[string]any{}
	for _, r := range rows {
		if r.Outcome == "panic" && len(r.Programs) == 0 {
			out = append(out, map[string]any{"server": r.Call, "dir": pkgDir(r.Call), "panic": r.Panic, "tools": []any{}})
			continue
		}
		var tools []json.RawMessage
		for _, s := range r.Servers {
			tools = append(tools, s.Tools...)
		}
		if len(r.Servers) > 0 {
			out = append(out, map[string]any{"server": r.Call, "dir": pkgDir(r.Call), "panic": "", "tools": nonNilRaw(tools)})
		}
	}
	return out
}

// closedDump is TestGoClosedOracle's input: one entry per program or
// server, keyed by probe and program (cobra) or function (MCP).
func closedDump(rows []*row) []map[string]any {
	out := []map[string]any{}
	for _, r := range rows {
		_, fn, _ := strings.Cut(r.Call, ".")
		if r.Call == "" && r.Outcome == "build_failed" {
			// The probe does not build (a version no proxy serves): the
			// oracle cannot run it.
			out = append(out, map[string]any{"key": r.Probe + "|-", "kind": "unbuilt", "panic": ""})
			continue
		}
		if r.Call == "" && r.Outcome == "exit:init" {
			// The package initialization ends the program before any
			// call (a panic in an init function): every program and
			// server of the probe is concerned.
			out = append(out, map[string]any{"key": r.Probe + "|*", "kind": "init", "panic": r.Stderr})
			continue
		}
		if r.Outcome == "panic" {
			key := r.Probe + "|" + fn
			kind := "mcp"
			if len(r.Programs) > 0 && r.Programs[len(r.Programs)-1].Program != "" {
				key = r.Probe + "|" + r.Programs[len(r.Programs)-1].Program
				kind = "cobra"
			}
			out = append(out, map[string]any{"key": key, "kind": kind, "panic": r.Panic})
		}
		for _, p := range r.Programs {
			if p.Commands == nil {
				continue
			}
			out = append(out, map[string]any{"key": r.Probe + "|" + p.Program, "kind": "cobra", "panic": "", "commands": nonNilRaw(p.Commands), "defaults": nonNil(p.Defaults)})
		}
		for _, s := range r.Servers {
			out = append(out, map[string]any{"key": r.Probe + "|" + fn, "kind": "mcp", "panic": "", "tools": nonNilRaw(s.Tools)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i]["key"].(string) < out[j]["key"].(string) })
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilRaw(s []json.RawMessage) []json.RawMessage {
	if s == nil {
		return []json.RawMessage{}
	}
	return s
}

func write(path string, v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "summarize:", err)
	os.Exit(1)
}
