package indexrun

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// A run that finds everything it would read as the last run read it ends
// there: the stored index is what it would write (ADR 0149, part 3). What the
// last run read is kept in the parse cache under the run's id, so it is about
// the index that is stored, whoever wrote a run in between, and a store whose
// cache was deleted is indexed in full.

// inputsPath and inputsVersion place the record in the parse cache.
var inputsPath = store.LinkCachePath("run-inputs")

const inputsVersion = "1"

// storedInputs is the record of one run.
type storedInputs struct {
	index.Inputs
	// Commit and Dirty are the state of the Git checkout that the run stored.
	Commit string `json:"commit,omitempty"`
	Dirty  *bool  `json:"dirty,omitempty"`
	// CheckedAt is when a later run last found nothing changed.
	CheckedAt string `json:"checked_at,omitempty"`
}

func readInputs(ctx context.Context, s store.Store, repository, run string) (*storedInputs, error) {
	data, err := s.FactCache(ctx, repository, inputsPath, run, inputsVersion)
	if err != nil {
		return nil, fmt.Errorf("reading what the last run read: %w", err)
	}
	var in storedInputs
	if len(data) == 0 || json.Unmarshal(data, &in) != nil {
		return nil, nil
	}
	return &in, nil
}

// saveInputs keeps the record of a run. Without it the next run does all its
// work, so a failure is only logged.
func saveInputs(ctx context.Context, s store.Store, repository, run string, in storedInputs) {
	data, err := json.Marshal(in)
	if err == nil {
		err = s.SaveFactCache(ctx, repository, inputsPath, run, inputsVersion, data)
	}
	if err != nil {
		slog.Warn("could not note what this run read; the next one reads everything again", "error", err)
	}
}

// CheckedAt is when a run last found nothing changed since run, the latest of
// repository; "" when none has.
func CheckedAt(ctx context.Context, s store.Store, repository, run string) (string, error) {
	in, err := readInputs(ctx, s, repository, run)
	if err != nil || in == nil {
		return "", err
	}
	return in.CheckedAt, nil
}

// lastRun is the run a new one may find unchanged, with its record: the
// latest, when this program's indexer made it.
func lastRun(ctx context.Context, s store.Store, repository string) (*store.Run, *storedInputs, error) {
	runs, err := s.Runs(ctx, repository)
	if err != nil {
		return nil, nil, fmt.Errorf("reading runs: %w", err)
	}
	last := store.LatestRun(runs)
	if last == nil || last.Header.Indexer.Name != "graphvein" {
		return nil, nil, nil
	}
	in, err := readInputs(ctx, s, repository, last.ID)
	return last, in, err
}

// same reports whether a run over root that starts with now and files would
// store what the run of in stored.
func (in storedInputs) same(ctx context.Context, root string, now index.Inputs, files []scan.File) bool {
	if !in.Inputs.Same(root, now) {
		return false
	}
	oids := make(map[string]string, len(files))
	for _, f := range files {
		oids[f.Record.Path] = f.Record.GitBlobOID
	}
	state := scan.ReadGitState(ctx, root, oids)
	sameDirty := (state.Dirty == nil) == (in.Dirty == nil) && (state.Dirty == nil || *state.Dirty == *in.Dirty)
	return state.Commit == in.Commit && sameDirty
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
