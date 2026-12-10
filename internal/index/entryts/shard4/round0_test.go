package shard4_test

import (
	"testing"

	"github.com/graphvein/graphvein/internal/index/entryts"
)

// TestEntryRound0TS is part 4 of round 0.
func TestEntryRound0TS(t *testing.T) { entryts.Round0(t, 3) }
