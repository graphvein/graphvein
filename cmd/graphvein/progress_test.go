package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/indexrun"
)

func TestProgressLines(t *testing.T) {
	for _, console := range []bool{true, false} {
		var out bytes.Buffer
		at := time.Unix(0, 0)
		p := &progressLines{w: &out, rewrite: console, now: func() time.Time { return at }}
		counted := func(phase string, done, total int, unit string) indexrun.Progress {
			return indexrun.Progress{Phase: phase, Done: done, Total: total, Unit: unit, Counted: true}
		}
		p.report(indexrun.Progress{Phase: index.PhaseScanning})
		if out.Len() == 0 {
			t.Errorf("console %v: nothing says that the first stage began", console)
		}
		at = at.Add(1500 * time.Millisecond)
		p.report(counted(index.PhaseParsing, 0, 1200, "files"))
		at = at.Add(50 * time.Millisecond) // too soon to write again
		p.report(counted(index.PhaseParsing, 1, 1200, "files"))
		at = at.Add(time.Second)
		p.report(counted(index.PhaseParsing, 1100, 1200, "files"))
		p.report(counted(index.PhaseParsing, 1200, 1200, "files"))
		p.report(indexrun.Progress{Phase: "polishing"}) // a stage of a later version
		p.end()
		p.end()
		want := "Scanning  1.5s\nParsing 1,200 files  1.1s\npolishing  0.0s\n"
		if console {
			want = "Scanning\rScanning  1.5s\n" +
				"Parsing 0 of 1,200 files\rParsing 1,100 of 1,200 files\rParsing 1,200 files  1.1s   \n" +
				"polishing\rpolishing  0.0s\n"
		}
		if out.String() != want {
			t.Errorf("console %v:\n%q\nwant\n%q", console, out.String(), want)
		}
	}
}

// TestProgressIsQuietWithoutATerminal: nothing is written to a file or a
// buffer, so scripts and tests see only the results.
func TestProgressIsQuietWithoutATerminal(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	t.Setenv("TERM_PROGRAM", "")
	if report, _ := newProgress(f); report != nil {
		t.Error("a file gets progress")
	}
	if report, _ := newProgress(w); report != nil {
		t.Error("a pipe gets progress")
	}
	if report, _ := newProgress(&bytes.Buffer{}); report != nil {
		t.Error("a buffer gets progress")
	}
	t.Setenv("TERM_PROGRAM", "mintty")
	if watched, console := terminal(w); !watched || console {
		t.Errorf("the pipe of a Git Bash window: watched %v, console %v", watched, console)
	}
	for phase := range map[string]bool{indexrun.PhaseStarting: true, indexrun.PhaseCompacting: true, index.PhaseScanning: true, index.PhaseCache: true, index.PhaseParsing: true, index.PhaseLinking: true, indexrun.PhaseWriting: true, indexrun.PhaseCommitting: true, indexrun.PhaseFinishing: true} {
		if stageNames[phase] == "" {
			t.Errorf("stage %s has no name", phase)
		}
	}
}
