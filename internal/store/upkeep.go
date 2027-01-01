package store

import "context"

type upkeepKey struct{}

// WithUpkeep returns a context whose Tidy calls begin right before it starts
// work that can take minutes on a large index, so that whoever waits can be
// told.
func WithUpkeep(ctx context.Context, begin func()) context.Context {
	return context.WithValue(ctx, upkeepKey{}, begin)
}

// BeginUpkeep reports such work to the caller of Tidy.
func BeginUpkeep(ctx context.Context) {
	if begin, ok := ctx.Value(upkeepKey{}).(func()); ok {
		begin()
	}
}
