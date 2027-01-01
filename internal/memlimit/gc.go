package memlimit

import (
	"log/slog"
	"runtime/debug"
	"sync"
)

// GC targets (GOGC percentages) of an index run (ADR 0094 revision 1).
//
// At Go's default of 100 the heap grows to about twice the live heap
// before the collector runs, and an index run's live heap is the facts of
// every parsed file, so its peak RSS is 1.9-2.2 times the live heap
// (T116). The ADR 0094 soft limit only acts near 70% of the machine's
// memory, which a user with other applications open does not have free.
// A lower target lowers the peak at the cost of more collections. The
// developer's limits, measured on langflow with interleaved pairs: a first
// index at most 25% slower, a re-index at most 15% slower.
const (
	// IndexGCPercent applies to a re-index (a run that replays most files
	// from the fact cache), whose peak is in the link passes. After one
	// changed file 35 takes 6 to 10% less memory than 50 on two projects of
	// more than 10,000 files, for 8 to 16% more time; 25 would take 13 to 14%
	// less for 16 to 25% more time (ADR 0094 revision 2).
	IndexGCPercent = 35
	// FirstIndexGCPercent applies from the moment a run starts parsing
	// at least half of its scanned files (a first index, or nearly one)
	// to its end: such a run holds every parsed file's facts through the
	// link passes, where its RSS peaks. 25 costs a langflow first index
	// about 18%; 50 would leave a third more peak memory.
	FirstIndexGCPercent = 25
)

// GC target sources, in the order IndexGCTarget checks them.
const (
	// GCSourceGOGC: GOGC is set; the runtime has applied it.
	GCSourceGOGC = "GOGC"
	// GCSourceGOMEMLIMIT: GOMEMLIMIT is set; the user chose how much
	// memory the GC may use, so the target stays at the runtime's.
	GCSourceGOMEMLIMIT = "GOMEMLIMIT"
	// GCSourceIndex: neither is set; index runs use IndexGCPercent and
	// FirstIndexGCPercent.
	GCSourceIndex = "index run default"
)

// IndexGCTarget decides whether graphvein sets the GC target of an index
// run. It returns true when it should, or false and the variable that
// wins. GOGC set by the user always wins (any value, "off" included), and
// so does GOMEMLIMIT: a user who set a memory limit chose the GC's
// headroom up to it. An empty value is unset, as the runtime treats it.
func IndexGCTarget(getenv func(string) string) (set bool, source string) {
	if getenv("GOGC") != "" {
		return false, GCSourceGOGC
	}
	if getenv("GOMEMLIMIT") != "" {
		return false, GCSourceGOMEMLIMIT
	}
	return true, GCSourceIndex
}

// indexGC holds the GC targets of the index runs in progress in this
// process. A server can run several at once (one per workspace) and the
// GC target is process-wide: the lowest target of the runs in progress
// applies, and when the last run ends the target found before the first
// one returns.
var indexGC = &gcState{set: debug.SetGCPercent}

type gcState struct {
	mu       sync.Mutex
	runs     map[*IndexRun]int
	previous int
	applied  int // 0: no target of ours is applied
	set      func(int) int
}

// IndexRun is one index run's claim on the GC target. A nil IndexRun (the
// environment won) does nothing.
type IndexRun struct {
	g      *gcState
	logger *slog.Logger
}

// BeginIndexRun sets the GC target to IndexGCPercent for an index run
// unless the environment wins (IndexGCTarget), and returns the run's
// claim. The caller reports how many files the run parses with Parsing
// and calls End when the run is over, so a process that continues (graphvein serve)
// returns to its previous target. The ADR 0094 soft limit is unchanged
// and still applies. The target changes when the collector runs, never
// what the run produces.
func BeginIndexRun(logger *slog.Logger, getenv func(string) string) *IndexRun {
	return indexGC.begin(logger, getenv)
}

func (g *gcState) begin(logger *slog.Logger, getenv func(string) string) *IndexRun {
	set, source := IndexGCTarget(getenv)
	if !set {
		logger.Debug("index run GC target unchanged", "source", source)
		return nil
	}
	r := &IndexRun{g: g, logger: logger}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.runs == nil {
		g.runs = map[*IndexRun]int{}
	}
	g.runs[r] = IndexGCPercent
	g.applyLocked(logger)
	return r
}

// Parsing reports that the run starts parsing files of the scanned
// ones. A run that parses at least half of what it scanned is a first
// index, or nearly one: its target drops to FirstIndexGCPercent until it
// ends. Any other run, a re-index replaying most files from the fact
// cache, keeps IndexGCPercent. Repeated reports only ever lower the
// target.
func (r *IndexRun) Parsing(files, scanned int) {
	if r == nil || !FirstIndex(files, scanned) {
		return
	}
	g := r.g
	g.mu.Lock()
	defer g.mu.Unlock()
	if target, ok := g.runs[r]; !ok || target <= FirstIndexGCPercent {
		return
	}
	g.runs[r] = FirstIndexGCPercent
	g.applyLocked(r.logger)
}

// FirstIndex reports whether a run that parses files of the scanned ones
// counts as a first index: it parses at least one file and at least half
// of what it scanned.
func FirstIndex(files, scanned int) bool {
	return files > 0 && files >= scanned-files
}

// End ends the run's claim. A second call does nothing.
func (r *IndexRun) End() {
	if r == nil {
		return
	}
	g := r.g
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.runs[r]; !ok {
		return
	}
	delete(g.runs, r)
	g.applyLocked(r.logger)
}

// applyLocked sets the lowest target of the runs in progress, or restores
// the previous target when none is left. The caller holds g.mu.
func (g *gcState) applyLocked(logger *slog.Logger) {
	if len(g.runs) == 0 {
		if g.applied != 0 {
			g.set(g.previous)
			g.applied = 0
			logger.Debug("index run GC target restored", "gc_percent", g.previous)
		}
		return
	}
	lowest := 0
	for _, target := range g.runs {
		if lowest == 0 || target < lowest {
			lowest = target
		}
	}
	if lowest == g.applied {
		return
	}
	previous := g.set(lowest)
	if g.applied == 0 {
		g.previous = previous
	}
	g.applied = lowest
	logger.Debug("index run GC target", "gc_percent", lowest, "restores", g.previous)
}
