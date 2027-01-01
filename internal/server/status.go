package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/indexrun"
	"github.com/graphvein/graphvein/internal/store"
)

// maxChangedFiles caps the listed paths so a repository with every file
// changed (or never indexed) still answers with a small body; the count
// stays exact.
const maxChangedFiles = 1000

// Freshness states of HTTP API v0. Clients treat any other value as unknown,
// never as fresh.
const (
	stateFresh      = "fresh"
	stateStale      = "stale"
	stateNotIndexed = "not_indexed"
	stateUnknown    = "unknown"
	// stateChecking: the files are not compared yet. Only a request with
	// wait=false gets it.
	stateChecking = "checking"
)

// statusResponse is the body of GET /api/v0/status. Field order is the
// documented order (docs/cli/serve.md).
type statusResponse struct {
	APIVersion    int             `json:"api_version"`
	Repository    string          `json:"repository"`
	ServerVersion string          `json:"server_version"`
	Extractor     extractorStatus `json:"extractor"`
	Index         indexStatus     `json:"index"`
	Freshness     freshnessStatus `json:"freshness"`
}

type extractorStatus struct {
	Current string  `json:"current"`
	Indexed *string `json:"indexed"`
	Matches *bool   `json:"matches"`
}

type indexStatus struct {
	Indexed bool     `json:"indexed"`
	LastRun *lastRun `json:"last_run"`
	// ParseFailed counts the files the stored run could not parse
	// (parse_failed diagnostics, T074): every count of the index is
	// incomplete while it is nonzero. Omitted when zero.
	ParseFailed int `json:"parse_failed,omitempty"`
	// CheckedAt is when a later re-index found that nothing had changed since
	// the stored run, so it kept that run. Omitted when none did.
	CheckedAt string `json:"checked_at,omitempty"`
}

// codeParseFailed is the diagnostic of a file whose parse failed, a timeout
// included once the serial retry also timed out.
const codeParseFailed = "parse_failed"

// parseFailedFiles counts the distinct files of repo's stored parse_failed
// diagnostics (T074), the files that make a run's counts incomplete.
func parseFailedFiles(ctx context.Context, s store.Store, repo string) (int, error) {
	diagnostics, err := s.DiagnosticsWithCodes(ctx, repo, []string{codeParseFailed}, nil)
	if err != nil {
		return 0, fmt.Errorf("reading parse_failed diagnostics: %w", err)
	}
	seen := map[string]bool{}
	for _, d := range diagnostics {
		seen[d.File] = true
	}
	return len(seen), nil
}

type lastRun struct {
	FinishedAt      string           `json:"finished_at"`
	Indexer         contract.Indexer `json:"indexer"`
	ContractVersion int              `json:"contract_version"`
	Commit          string           `json:"commit,omitempty"`
}

type freshnessStatus struct {
	State                 string   `json:"state"`
	CheckedAt             string   `json:"checked_at"`
	ChangedCount          *int     `json:"changed_count"`
	ChangedFiles          []string `json:"changed_files"`
	ChangedFilesTruncated bool     `json:"changed_files_truncated"`
	// Progress counts the files of a running check, whose changed files so
	// far are in ChangedFiles; only in the state checking.
	Progress *checkProgress `json:"progress,omitempty"`
	Error    string         `json:"error,omitempty"`
	// Settings compares the settings the last run read with the current
	// graphvein.yaml (rows ST-43..ST-46); set by /api/v0/status and the
	// project members, omitted by the change endpoints.
	Settings *settingsStatus `json:"settings,omitempty"`
}

type checkProgress struct {
	Checked int `json:"checked"`
	Total   int `json:"total"`
}

// statusHandler answers GET /api/v0/status with a freshness calculation;
// no result is cached or shared, so "fresh" always describes the files as they
// were after the request arrived and its check started. A check ends with its
// request; what it read stays known (index.FileCheck). With wait=false the
// answer comes at once, without a check.
type statusHandler struct {
	opt Options
}

func newStatusHandler(opt Options) *statusHandler { return &statusHandler{opt: opt} }

// waitParam reads the parameter wait: false asks for an answer that doesn't
// wait for the files to be compared.
func waitParam(q url.Values) (bool, error) {
	v, present, err := param(q, "wait")
	if err != nil || !present || v == "true" {
		return true, err
	}
	if v != "false" {
		return true, badRequest("wait must be true or false, not %q", v)
	}
	return false, nil
}

// notCompared is the freshness before the files are compared: what a running
// check has found so far, never that nothing changed. runs are the runs the
// answer is about.
func (o Options) notCompared(runs []store.Run) freshnessStatus {
	out := freshnessStatus{State: stateChecking, ChangedFiles: []string{}}
	at := o.now()
	last := store.LatestRun(runs)
	if o.noCheckout {
		out = freshnessFor(nil, errNoCheckout, true)
	} else if last == nil {
		out.State = stateNotIndexed
	} else if p, ok := o.files.of(o.Root).Progress(); ok && p.Total > 0 && p.Run == last.ID {
		sort.Strings(p.Changed)
		out = freshnessFor(p.Changed, nil, true)
		out.State, out.Progress = stateChecking, &checkProgress{p.Checked, p.Total}
		at = p.Started
	}
	out.CheckedAt = at.UTC().Format(time.RFC3339Nano)
	return out
}

func (h *statusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wait, err := waitParam(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	body, err := h.compute(ctx, wait)
	if ctx.Err() != nil {
		// The walk stopped early, so its result says nothing.
		cancelled(w, ctx)
		return
	}
	if err != nil {
		logFailure(h.opt.logger(), r, err)
		writeError(w, http.StatusInternalServerError, "store_error", err.Error())
		return
	}
	if wait && h.opt.onStatus != nil {
		h.opt.onStatus(h.opt.Repository, h.opt.checkedPath(), body.Freshness, body.Extractor.Matches != nil && !*body.Extractor.Matches)
	}
	writeJSON(w, http.StatusOK, body)
}

// cancelled answers a request whose context ended. A stopping server says
// so with 503; a client that left gets nothing, because nobody reads it.
func cancelled(w http.ResponseWriter, ctx context.Context) {
	if errors.Is(context.Cause(ctx), errStopping) {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "the server is stopping; the request was cancelled")
	}
}

// compute builds the status body with the same freshness calculation as
// graphvein status. Only a failure to read runs is an error; a failed
// freshness check is reported as state unknown.
//
// checked_at is the instant the check starts, taken before the walk: a file
// edited while the walk runs may be missed, so "fresh as of checked_at" is
// only true for an instant no later than the scan's start.
func (h *statusHandler) compute(ctx context.Context, wait bool) (statusResponse, error) {
	opt := h.opt
	var checkedAt time.Time
	var changed []string
	var freshErr error
	if wait {
		checkedAt = opt.now()
		changed, freshErr = opt.freshness(ctx)
	} else {
		defer opt.files.urgent()()
	}
	runs, err := opt.Store.Runs(ctx, opt.Repository)
	if err != nil {
		return statusResponse{}, fmt.Errorf("reading runs: %w", err)
	}
	last := latestRun(runs)
	if err := withGitCommit(ctx, opt.Store, opt.Repository, runs, last); err != nil {
		return statusResponse{}, err
	}
	out := statusResponse{
		APIVersion:    0,
		Repository:    opt.Repository,
		ServerVersion: opt.Version,
		Extractor:     extractorFor(index.Version, last),
		Index:         indexStatus{Indexed: len(runs) > 0, LastRun: last},
	}
	if wait {
		out.Freshness = freshnessFor(changed, freshErr, len(runs) > 0)
		out.Freshness.CheckedAt = checkedAt.UTC().Format(time.RFC3339Nano)
	} else {
		out.Freshness = opt.notCompared(runs)
	}
	if len(runs) > 0 {
		if out.Index.ParseFailed, err = parseFailedFiles(ctx, opt.Store, opt.Repository); err != nil {
			return statusResponse{}, err
		}
		if latest := latestStoreRun(runs); latest != nil {
			if out.Index.CheckedAt, err = indexrun.CheckedAt(ctx, opt.Store, opt.Repository, latest.ID); err != nil {
				return statusResponse{}, err
			}
		}
	}
	out.Freshness.Settings = opt.statusSettings(runs)
	return out, nil
}

// freshnessFor applies the state table of docs/cli/serve.md. Fresh is
// produced only when runs exist, the check succeeded and nothing changed.
func freshnessFor(changed []string, err error, indexed bool) freshnessStatus {
	if err != nil {
		return freshnessStatus{State: stateUnknown, ChangedFiles: []string{}, Error: err.Error()}
	}
	count := len(changed)
	out := freshnessStatus{ChangedCount: &count, ChangedFiles: changed}
	if out.ChangedFiles == nil {
		out.ChangedFiles = []string{}
	}
	if count > maxChangedFiles {
		out.ChangedFiles = changed[:maxChangedFiles]
		out.ChangedFilesTruncated = true
	}
	switch {
	case !indexed:
		out.State = stateNotIndexed
	case count > 0:
		out.State = stateStale
	default:
		out.State = stateFresh
	}
	return out
}

// latestRun picks the run with the greatest finish time. Run IDs are random
// and RFC3339Nano trims trailing zeros, so neither store order nor string
// comparison finds the latest run; parsed times do. Runs whose finish time
// does not parse are skipped; nil means no usable run.
func latestRun(runs []store.Run) *lastRun {
	best := latestStoreRun(runs)
	if best == nil {
		return nil
	}
	bestAt, _ := time.Parse(time.RFC3339Nano, best.FinishedAt)
	return &lastRun{
		FinishedAt:      bestAt.UTC().Format(time.RFC3339Nano),
		Indexer:         best.Header.Indexer,
		ContractVersion: best.Header.ContractVersion,
		Commit:          best.Header.Commit,
	}
}

// withGitCommit fills the last run's commit, when its header names none,
// with the commit the run recorded from the checkout's HEAD (ADR 0056: the
// git state of a built-in run, on a branch or detached), kept with the
// run's change journal entry. A run the journal no longer keeps, or one
// that recorded no commit (not a git checkout), stays without one.
func withGitCommit(ctx context.Context, s store.Store, repository string, runs []store.Run, last *lastRun) error {
	if last == nil || last.Commit != "" {
		return nil
	}
	best := latestStoreRun(runs)
	if best == nil {
		return nil
	}
	journal, err := s.ChangeRuns(ctx, repository)
	if err != nil {
		return fmt.Errorf("reading the change runs of %s: %w", repository, err)
	}
	for _, r := range journal {
		if r.RunID == best.ID {
			last.Commit = r.Commit
		}
	}
	return nil
}

// extractorFor compares this binary's extractor version with the one that
// produced the last run. Runs from an external indexer carry that
// indexer's own version, so they are not comparable: indexed and matches
// are null then.
func extractorFor(current string, last *lastRun) extractorStatus {
	out := extractorStatus{Current: current}
	if last == nil || last.Indexer.Name != "graphvein" {
		return out
	}
	indexed := last.Indexer.Version
	matches := indexed == current
	out.Indexed, out.Matches = &indexed, &matches
	return out
}
