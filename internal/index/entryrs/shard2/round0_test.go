package shard2_test

import (
	"testing"

	"github.com/graphvein/graphvein/internal/index/entryrs"
)

// TestEntryRound0Rust is part 2 of round 0.
func TestEntryRound0Rust(t *testing.T) { entryrs.Round0(t, 1) }
