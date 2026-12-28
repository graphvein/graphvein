package index

import (
	"context"
	"fmt"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
)

// StoredFacts returns the syntax the last index run kept of a TypeScript or
// JavaScript file, so a view can look at a function's parameters without
// parsing. source must be the text the file's stored hash names. It is nil
// when the store holds no entry of this version for the file.
func StoredFacts(ctx context.Context, s store.Store, repository string, file contract.File, source []byte, maxFileSize int64) (*typescript.Facts, error) {
	if !isTypeScript(file.Language) {
		return nil, nil
	}
	data, err := s.FactCache(ctx, repository, file.Path, file.ContentHash, fmt.Sprintf("%s/max=%d", Version, maxFileSize))
	if err != nil {
		return nil, fmt.Errorf("reading the stored syntax of %s: %w", file.Path, err)
	}
	out := decodeCached(scan.File{Record: file, Source: source}, data)
	if out.payload == nil {
		return nil, nil
	}
	return &out.payload.Facts, nil
}
