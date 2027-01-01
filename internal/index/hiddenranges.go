package index

import (
	"context"
	"log/slog"

	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// keepHiddenRanges saves which parts of the files no answer may show (ADR
// 0157), so that a server doesn't have to find them while somebody waits. Only
// files with a new content are read for it. Without the row a server finds the
// ranges itself, so a failure is no failure of the run.
func keepHiddenRanges(ctx context.Context, s store.Store, repository string, files []scan.File) {
	before, err := keptRanges(ctx, s, repository)
	if err != nil {
		slog.Warn("reading the ranges of hidden texts failed, so they are made again", "error", err)
	}
	sources := make([]secretplaces.Source, 0, len(files))
	for _, f := range files {
		if f.Source != nil {
			sources = append(sources, secretplaces.Source{File: f.Record.Path, ContentHash: f.Record.ContentHash, Data: f.Source})
		}
	}
	kept, made := secretplaces.Keep(ctx, sources, before)
	if ctx.Err() != nil || made == 0 && len(kept) == len(before) {
		return
	}
	if err := s.SaveFactCache(ctx, repository, store.HiddenRangesPath, store.HiddenRangesPath, secretplaces.HideVersion, kept.Encode()); err != nil {
		slog.Warn("saving the ranges of hidden texts failed; a server finds them itself", "error", err)
	}
}

// keptRanges are the saved ranges of these rules, nil without any or when the
// row is damaged.
func keptRanges(ctx context.Context, s store.Store, repository string) (secretplaces.Kept, error) {
	data, err := s.FactCache(ctx, repository, store.HiddenRangesPath, store.HiddenRangesPath, secretplaces.HideVersion)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	kept, err := secretplaces.DecodeKept(data)
	if err != nil {
		slog.Warn("the saved ranges of hidden texts are damaged, so they are made again", "error", err)
		return nil, nil
	}
	return kept, nil
}
