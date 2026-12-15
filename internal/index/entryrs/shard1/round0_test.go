package shard1_test

import (
	"testing"

	"github.com/graphvein/graphvein/internal/index/entryrs"
)

// TestEntryRound0Rust is part 1 of round 0.
func TestEntryRound0Rust(t *testing.T) { entryrs.Round0(t, 0) }
