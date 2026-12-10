// Command checkmanifest compares the round-0 manifest of the Go entry rows
// (an internal record: one JSON object per probe with its truth) with what the oracle saw
// (OUT/truth.jsonl of scripts/oracle/entry_go/run.sh, the runs at the
// versions the probes select): per probe, every served command and tool
// with its handler and the attributes the manifest states, every absent
// one, the implicit commands and every panic. A cobra program the oracle
// saw served by a call the manifest lists, but that no entry of that call
// and mode names, is a disagreement too (a probe whose truth is that a
// program is not served). An entry with "outcome": "blocks" expects the
// call to be still running at the time limit (a program that waits
// forever) with what it dumped before. It prints one line per probe,
// "confirmed" or the disagreements, and exits 1 on any disagreement.
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/checkmanifest -manifest FILE -truth FILE
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
)

// expect is one entry of a probe's truth in the manifest.
type expect struct {
	Kind       string                    `json:"kind"`
	Call       string                    `json:"call"`
	Program    string                    `json:"program"`
	Server     string                    `json:"server"`
	Served     map[string]string         `json:"served"`
	Tools      map[string]map[string]any `json:"tools"`
	Absent     []string                  `json:"absent"`
	Defaults   []string                  `json:"defaults"`
	Attributes map[string]map[string]any `json:"attributes"`
	Modes      []string                  `json:"modes"`
	Panic      string                    `json:"panic"`
	Outcome    string                    `json:"outcome"`
}

type probe struct {
	ID      string   `json:"id"`
	Fixture string   `json:"fixture"`
	Truth   []expect `json:"truth"`
	// Oracle says how the truth was confirmed; "direct run ..." marks a
	// probe the oracle cannot run (a replace with a directory of the
	// probe): it is skipped here.
	Oracle string `json:"oracle"`
}

type command struct {
	Path    []string `json:"path"`
	Aliases []string `json:"aliases"`
	Hidden  bool     `json:"hidden"`
	Handler string   `json:"handler"`
}

type truthRow struct {
	Probe    string `json:"probe"`
	Run      string `json:"run"`
	Mode     string `json:"mode"`
	Call     string `json:"call"`
	Outcome  string `json:"outcome"`
	Panic    string `json:"panic"`
	Stderr   string `json:"stderr"`
	Programs []dump `json:"programs"`
	Servers []struct {
		Server string           `json:"server"`
		Event  string           `json:"event"`
		Tools  []map[string]any `json:"tools"`
	} `json:"servers"`
}

// dump is one Execute* of a program: its tree, the implicit commands it
// serves and where the words help and completion lead (the dispatch run
// per implicit command; absent from older truth files).
type dump struct {
	Program  string    `json:"program"`
	Defaults []string  `json:"defaults"`
	Commands []command `json:"commands"`
	Dispatch map[string]struct {
		Path    []string `json:"path"`
		Handler string   `json:"handler"`
	} `json:"dispatch"`
}

func main() {
	manifest := flag.String("manifest", "", "round-0 manifest (JSONL)")
	truthFile := flag.String("truth", "", "truth.jsonl of run.sh")
	flag.Parse()
	var probes []probe
	readLines(*manifest, func(b []byte) {
		var p probe
		if err := json.Unmarshal(b, &p); err != nil {
			fail(err)
		}
		probes = append(probes, p)
	})
	var rows []truthRow
	readLines(*truthFile, func(b []byte) {
		var r truthRow
		if err := json.Unmarshal(b, &r); err != nil {
			fail(err)
		}
		if r.Run == "pinned" {
			rows = append(rows, r)
		}
	})
	bad := 0
	for _, p := range probes {
		name := p.Fixture[strings.LastIndex(p.Fixture, "/")+1:]
		if strings.HasPrefix(p.Oracle, "direct run") {
			fmt.Printf("%s: confirmed by a direct run (not an oracle probe)\n", p.ID)
			continue
		}
		var errs []string
		for _, e := range p.Truth {
			for _, mode := range e.Modes {
				var row *truthRow
				for i := range rows {
					if rows[i].Probe == name && rows[i].Mode == mode && strings.HasSuffix(rows[i].Call, e.Call) {
						row = &rows[i]
					}
				}
				if row == nil {
					errs = append(errs, fmt.Sprintf("%s %s: no oracle run", mode, e.Call))
					continue
				}
				errs = append(errs, check(e, row, mode)...)
			}
		}
		errs = append(errs, unlisted(p, rows, name)...)
		if len(errs) == 0 {
			fmt.Printf("%s: confirmed\n", p.ID)
			continue
		}
		bad++
		fmt.Printf("%s: %s\n", p.ID, strings.Join(errs, "; "))
	}
	if bad > 0 {
		os.Exit(1)
	}
}

func check(e expect, row *truthRow, mode string) []string {
	var errs []string
	at := mode + " " + e.Call
	if e.Panic != "" {
		if strings.HasPrefix(e.Panic, "exit") {
			if !strings.HasPrefix(row.Outcome, "exit:") {
				errs = append(errs, fmt.Sprintf("%s: the program does not exit (%s)", at, row.Outcome))
			}
		} else if row.Outcome != "panic" || !strings.Contains(row.Panic, e.Panic) {
			errs = append(errs, fmt.Sprintf("%s: expected panic %q, oracle %s %q", at, e.Panic, row.Outcome, row.Panic))
		}
		return errs
	}
	want := "ok"
	if e.Outcome != "" {
		want = e.Outcome
	}
	if row.Outcome != want {
		return append(errs, fmt.Sprintf("%s: oracle %s %s%s", at, row.Outcome, row.Panic, row.Stderr))
	}
	if e.Kind == "cobra" {
		// A program may serve more than once in a call (a root event in
		// init and another in main): the entry holds when one of its
		// dumps matches.
		var first []string
		found := false
		for _, p := range row.Programs {
			if p.Program != e.Program {
				continue
			}
			got := checkDump(e, p, at)
			if len(got) == 0 {
				return errs
			}
			if !found {
				first = got
			}
			found = true
		}
		if !found {
			errs = append(errs, fmt.Sprintf("%s: program %q not run", at, e.Program))
		}
		return append(errs, first...)
	}
	found := false
	for _, s := range row.Servers {
		if s.Server != e.Server {
			continue
		}
		found = true
		tools := map[string]map[string]any{}
		for _, t := range s.Tools {
			tools[fmt.Sprint(t["name"])] = t
		}
		for name, want := range e.Tools {
			t, ok := tools[name]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s %s: tool %q not listed", at, e.Server, name))
				continue
			}
			for k, v := range want {
				if k == "annotations" {
					if t["read_only"] != nil || t["destructive"] != nil || t["annotations_title"] != nil {
						errs = append(errs, fmt.Sprintf("%s %s: %q has annotations", at, e.Server, name))
					}
					continue
				}
				if !reflect.DeepEqual(t[k], v) {
					errs = append(errs, fmt.Sprintf("%s %s: %q %s %v, manifest %v", at, e.Server, name, k, t[k], v))
				}
			}
		}
		for _, name := range e.Absent {
			if _, ok := tools[name]; ok {
				errs = append(errs, fmt.Sprintf("%s %s: %q listed, manifest absent", at, e.Server, name))
			}
		}
	}
	if !found {
		errs = append(errs, fmt.Sprintf("%s: server %q not listed", at, e.Server))
	}
	return errs
}

// unlisted returns the cobra programs the oracle saw served by a call and
// mode the manifest lists, that no entry of that call and mode names.
func unlisted(p probe, rows []truthRow, name string) []string {
	type key struct{ mode, call string }
	named := map[key]map[string]bool{}
	for _, e := range p.Truth {
		if e.Kind != "cobra" {
			continue
		}
		for _, mode := range e.Modes {
			k := key{mode, e.Call}
			if named[k] == nil {
				named[k] = map[string]bool{}
			}
			named[k][e.Program] = true
		}
	}
	var errs []string
	for k, programs := range named {
		for i := range rows {
			r := &rows[i]
			if r.Probe != name || r.Mode != k.mode || !strings.HasSuffix(r.Call, k.call) {
				continue
			}
			for _, prog := range r.Programs {
				// A run that panics names the tree it panicked in
				// without listing it: nothing is served there.
				if len(prog.Commands) > 0 && !programs[prog.Program] {
					errs = append(errs, fmt.Sprintf("%s %s: program %q served, the manifest does not name it", k.mode, k.call, prog.Program))
				}
			}
		}
	}
	sort.Strings(errs)
	return errs
}

func toAny(s []string) any {
	out := []any{}
	for _, x := range s {
		out = append(out, x)
	}
	return out
}

func readLines(name string, f func([]byte)) {
	file, err := os.Open(name)
	if err != nil {
		fail(err)
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		if len(sc.Bytes()) > 0 {
			f(sc.Bytes())
		}
	}
	if err := sc.Err(); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "checkmanifest:", err)
	os.Exit(2)
}

// checkDump compares one dump of a program with a manifest entry. Two
// commands at one path (a user child named help beside the implicit
// help) are told apart by the dispatch run: the word reaches the one the
// program serves.
func checkDump(e expect, p dump, at string) []string {
	var errs []string
	cmds := map[string]command{}
	for _, c := range p.Commands {
		path := strings.Join(c.Path, " ")
		if prev, ok := cmds[path]; ok {
			if d, ok := p.Dispatch[path]; ok && d.Handler == prev.Handler {
				continue
			}
		}
		cmds[path] = c
	}
	for path, h := range e.Served {
		c, ok := cmds[path]
		switch {
		case !ok:
			errs = append(errs, fmt.Sprintf("%s: %q not served", at, path))
		case c.Handler != h:
			errs = append(errs, fmt.Sprintf("%s: %q runs %q, manifest %q", at, path, c.Handler, h))
		}
	}
	for _, path := range e.Absent {
		if _, ok := cmds[path]; ok {
			errs = append(errs, fmt.Sprintf("%s: %q served, manifest absent", at, path))
		}
	}
	for path, attrs := range e.Attributes {
		c := cmds[path]
		for k, v := range attrs {
			var got any
			switch k {
			case "hidden":
				got = c.Hidden
			case "aliases":
				got = toAny(c.Aliases)
			}
			if !reflect.DeepEqual(got, v) {
				errs = append(errs, fmt.Sprintf("%s: %q %s %v, manifest %v", at, path, k, got, v))
			}
		}
	}
	if e.Defaults != nil {
		got := append([]string(nil), p.Defaults...)
		want := append([]string(nil), e.Defaults...)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			errs = append(errs, fmt.Sprintf("%s: implicit commands %v, manifest %v", at, got, want))
		}
	}
	return errs
}
