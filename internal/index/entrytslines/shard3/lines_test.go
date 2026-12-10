package shard3_test

import (
	"testing"

	"github.com/graphvein/graphvein/internal/index/entrytslines"
)

// TestEntryOracleLinesTS is part 3 of the behaviour-line oracle check.
func TestEntryOracleLinesTS(t *testing.T) { entrytslines.Run(t, 2) }
