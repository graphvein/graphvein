package effectrpc

import (
	"math"

	"github.com/graphvein/graphvein/internal/contract"
	tier "github.com/graphvein/graphvein/internal/extract/entry"
)

// The evidence bands of ADR 0103: confidence follows from the number of
// different things for which an assumption was judged against real code.
const (
	checkedCap = 0.9
	limitedCap = 0.6
	unchecked  = 0.3
)

// judged counts the claims of one assumption that were judged. things are the
// different things they name (a procedure of a group, a group), held those for
// which the assumption was true: the band counts these. wrong marks an assumption
// with a claim that was wrong: it stays unchecked until the rule is judged again.
type judged struct {
	claims, correct int
	things, held    int
	wrong           bool
}

// evidence has the judged claims by what they assume (docs/extract/effect-rpc.md,
// section "Confidence"). Those of AssumeType are the links that rest on it alone.
var evidence = map[string]judged{
	basisGroup:      {claims: 16, correct: 14, things: 15, held: 13},
	basisClient:     {claims: 11, correct: 11, things: 11, held: 11},
	AssumeType:      {claims: 12, correct: 12, things: 2, held: 2},
	AssumeCondition: {claims: 12, correct: 11, things: 12, held: 11, wrong: true},
	AssumePart:      {claims: 1, correct: 1, things: 1, held: 1},
}

// The three things an assumption of the id AssumeTag can say.
const (
	basisGroup  = AssumeTag + " group"
	basisGroups = AssumeTag + " groups"
	basisClient = AssumeTag + " client"
)

func (a assumption) basis() string {
	switch {
	case a.id != AssumeTag:
		return a.id
	case len(a.groups) == 0:
		return basisClient
	case len(a.groups) == 1:
		return basisGroup
	}
	return basisGroups
}

// confidence is the confidence of a link that rests on a list of assumptions.
// Links that rest on several were not judged as such.
func confidence(list []assumption) float64 {
	if len(list) != 1 {
		return unchecked
	}
	j := evidence[list[0].basis()]
	limit := checkedCap
	if j.things < tier.MinAdjudicated {
		limit = limitedCap
	}
	if j.things < tier.MinLimited || j.wrong {
		return unchecked
	}
	return contract.RoundConfidence(math.Min(tier.WilsonLower(j.held, j.things), limit))
}
