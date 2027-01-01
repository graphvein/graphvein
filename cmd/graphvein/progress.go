package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/indexrun"
)

// graphvein index names each stage on standard error while it runs, with the
// words and counts of the app's re-index (web/src/shell/reindexModel.ts,
// PHASE_LABELS). Output that no one watches (a pipe, a file, a build server)
// gets none.

// stageNames are the stages in run order.
var stageNames = map[string]string{
	indexrun.PhaseStarting:   "Starting",
	indexrun.PhaseCompacting: "Compacting the index, once after the update",
	index.PhaseScanning:      "Scanning",
	index.PhaseCache:         "Fact cache",
	index.PhaseParsing:       "Parsing",
	index.PhaseLinking:       "Linking",
	indexrun.PhaseWriting:    "Writing",
	indexrun.PhaseCommitting: "Committing",
	indexrun.PhaseFinishing:  "Finishing",
}

// progressEvery is how often the line of a running stage is written again.
const progressEvery = 200 * time.Millisecond

// progressLines writes one line for each stage. On a console the line of the
// running stage is written again with its count; elsewhere its name is written
// when the stage begins, and its count and time when it ends.
type progressLines struct {
	w       io.Writer
	rewrite bool
	now     func() time.Time

	stage   string
	count   string
	started time.Time
	written time.Time
	width   int
}

// newProgress returns the progress function of a run that writes to w, or nil
// when w is nobody's terminal; end writes the last stage's line.
func newProgress(w io.Writer) (report func(indexrun.Progress), end func()) {
	watched, console := terminal(w)
	if !watched {
		return nil, func() {}
	}
	p := &progressLines{w: w, rewrite: console, now: time.Now}
	return p.report, p.end
}

// terminal reports whether someone watches w, and whether it is a console
// whose line can be written again. The window of Git Bash (mintty) hands a
// program a pipe instead of a console and names itself in TERM_PROGRAM.
func terminal(w io.Writer) (watched, console bool) {
	f, ok := w.(*os.File)
	if !ok {
		return false, false
	}
	info, err := f.Stat()
	if err != nil {
		return false, false
	}
	if info.Mode()&os.ModeCharDevice != 0 {
		return true, true
	}
	return info.Mode()&os.ModeNamedPipe != 0 && os.Getenv("TERM_PROGRAM") == "mintty", false
}

func (p *progressLines) report(r indexrun.Progress) {
	at := p.now()
	begins := r.Phase != p.stage
	if begins {
		p.end()
		p.stage, p.started, p.written = r.Phase, at, time.Time{}
	}
	p.count = ""
	if r.Counted {
		p.count = " " + grouped(r.Total) + " " + r.Unit
		if r.Done < r.Total {
			p.count = " " + grouped(r.Done) + " of" + p.count
		}
	}
	if p.rewrite && at.Sub(p.written) >= progressEvery {
		p.written = at
		p.line("", "\r")
	}
	if !p.rewrite && begins {
		fmt.Fprint(p.w, p.name())
	}
}

// end writes the running stage's line for good.
func (p *progressLines) end() {
	if p.stage == "" {
		return
	}
	p.line(fmt.Sprintf("  %.1fs", p.now().Sub(p.started).Seconds()), "\n")
	p.stage, p.width = "", 0
}

// name is the running stage's name, the stage itself for one of a later version.
func (p *progressLines) name() string {
	if name := stageNames[p.stage]; name != "" {
		return name
	}
	return p.stage
}

func (p *progressLines) line(tail, last string) {
	if !p.rewrite {
		fmt.Fprint(p.w, p.count+tail+last) // behind the name
		return
	}
	text := p.name() + p.count + tail
	// A shorter line covers the longer one before it.
	pad := strings.Repeat(" ", max(0, p.width-len(text)))
	p.width = len(text)
	fmt.Fprint(p.w, text+pad+last)
}

// grouped writes n with a comma between thousands.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
