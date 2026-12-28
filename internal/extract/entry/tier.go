package entry

import (
	"fmt"
	"math"
	"sync/atomic"

	"github.com/graphvein/graphvein/internal/contract"
)

// InferredFamily is one row of a family's inferred tier table (design
// record D3 with the evidence bands of the developer decision of
// 2026-12-08, the claim file's section "Inferred tier confidence"): for
// one family and one assumption set, how many of the family's inferred
// claims naming that set were adjudicated against real code and how many
// of those were wrong while their assumptions held. Every row emits
// inferred records unless a wrong claim was adjudicated (Band); its
// evidence band and confidence follow from the count. A record is
// inferred only when every set it names has a row of its family; it
// carries the lowest confidence and the weakest band of those rows. A
// later adjudication changes only these numbers; the pass reads them
// through Band.
//
// Adjudicated counts by what the assumption says (row EF-17): every judged
// claim for a general pattern; for one named thing (a variable, a setting, a
// file, a package) the different things for which it was confirmed, however
// many claims rest on each.
type InferredFamily struct {
	Family string
	// Set is the assumption id (EA-n) the row covers for the family.
	Set         string
	Adjudicated int
	Wrong       int
}

// Evidence bands of inferred records (developer decision 2026-12-08),
// strongest first: how much real code the family's claims under the
// assumption set were checked on. Each band is its own group wherever
// inferred records are listed, the weakest last, and never part of a fact
// answer or count.
const (
	// EvidenceChecked: at least MinAdjudicated adjudicated claims, all
	// correct; confidence the Wilson lower bound capped at 0.9.
	EvidenceChecked = "checked"
	// EvidenceLimited: MinLimited to MinAdjudicated-1 adjudicated
	// claims, all correct; the Wilson lower bound capped at 0.6.
	EvidenceLimited = "limited"
	// EvidenceUnchecked: fewer than MinLimited adjudicated claims (none
	// at all included); a fixed confidence of 0.3.
	EvidenceUnchecked = "unchecked"
)

// MinAdjudicated is the smallest sample of the "checked" band;
// MinLimited the smallest of the "limited" band.
const (
	MinAdjudicated = 30
	MinLimited     = 5
)

// Confidence caps per band and the fixed confidence of the unchecked band.
const (
	checkedCap     = 0.9
	limitedCap     = 0.6
	uncheckedFixed = 0.3
)

// EvidenceRank orders the bands from strongest (0) to weakest; an unknown
// band ranks after every known one.
func EvidenceRank(evidence string) int {
	switch evidence {
	case EvidenceChecked:
		return 0
	case EvidenceLimited:
		return 1
	case EvidenceUnchecked:
		return 2
	}
	return 3
}

// EvidenceLabel is the plain words every view shows for an inferred
// record's band: "checked on N claims", "limited evidence: checked on N
// claims", "not yet checked on real code" (none adjudicated) or "checked
// on N claims" (1 to 4, unchecked band).
func EvidenceLabel(evidence string, adjudicated int) string {
	claims := "claims"
	if adjudicated == 1 {
		claims = "claim"
	}
	switch {
	case evidence == EvidenceLimited:
		return fmt.Sprintf("limited evidence: checked on %d %s", adjudicated, claims)
	case adjudicated <= 0:
		return "not yet checked on real code"
	}
	return fmt.Sprintf("checked on %d %s", adjudicated, claims)
}

// Band returns the confidence and the evidence band of the family's
// inferred records under the set, and whether the set emits any: every
// set does, unless an adjudicated claim was wrong (the set is withheld
// until fixed). 30 or more adjudicated claims: "checked", the lower bound
// of the 95% Wilson interval of the correct share capped at 0.9; 5 to 29:
// "limited", the bound capped at 0.6; fewer: "unchecked", 0.3. The
// confidence is rounded to one decimal.
func (f InferredFamily) Band() (float64, string, bool) {
	if f.Wrong != 0 || f.Adjudicated < 0 {
		return 0, "", false
	}
	var c float64
	var band string
	switch {
	case f.Adjudicated >= MinAdjudicated:
		c, band = math.Min(WilsonLower(f.Adjudicated, f.Adjudicated), checkedCap), EvidenceChecked
	case f.Adjudicated >= MinLimited:
		c, band = math.Min(WilsonLower(f.Adjudicated, f.Adjudicated), limitedCap), EvidenceLimited
	default:
		c, band = uncheckedFixed, EvidenceUnchecked
	}
	c = contract.RoundConfidence(c)
	if c <= 0 {
		return 0, "", false
	}
	return c, band, true
}

// Confidence returns the confidence of the family's inferred records under
// the set and whether the set emits any (Band).
func (f InferredFamily) Confidence() (float64, bool) {
	c, _, ok := f.Band()
	return c, ok
}

// WilsonLower is the lower bound of the 95% Wilson score interval of
// correct out of n.
func WilsonLower(correct, n int) float64 {
	if n <= 0 {
		return 0
	}
	const z = 1.959963984540054
	p := float64(correct) / float64(n)
	nn := float64(n)
	centre := p + z*z/(2*nn)
	spread := z * math.Sqrt(p*(1-p)/nn+z*z/(4*nn*nn))
	return (centre - spread) / (1 + z*z/nn)
}

// inferredOverride, when set, is the confidence every family uses in
// place of its table (tests only).
var inferredOverride atomic.Pointer[float64]

// SetInferredOverride makes every family emit inferred records under
// every assumption set at the given confidence, whatever its table says,
// and returns a function that restores the previous state. Tests only:
// the fixtures and round 0 exercise every set of the inferred tier, also
// those without an adjudicated sample.
// Tests that set it must not run in parallel with other entry tests.
func SetInferredOverride(confidence float64) (restore func()) {
	c := confidence
	previous := inferredOverride.Swap(&c)
	return func() { inferredOverride.Store(previous) }
}

// factOnly, when set, admits no set of any family (tests only).
var factOnly atomic.Bool

// SetFactOnly makes every family emit fact records only, whatever its
// table says, and returns a function that restores the previous state.
// Tests only: the fact tier's goldens, round 0's fact tier and the API
// audit's refusal programs read what the audited forms alone prove. The
// test override (SetInferredOverride) wins over it. Tests that set it must
// not run in parallel with other entry tests.
func SetFactOnly() (restore func()) {
	previous := factOnly.Swap(true)
	return func() { factOnly.Store(previous) }
}

// typeScriptFactTier switches the TypeScript fact tier on (tests only).
// TypeScript has no fact tier in v0.4.0 (developer decision 2026-12-10;
// docs/contract/claims/entry-typescript.md, "Tiers and assumptions"):
// every cli_command and mcp_tool record of the TypeScript pass and its
// edges are inferred, naming EA-3 and EA-7 always (TypeScriptStanding)
// besides the assumptions the pass names for it. A fact tier for
// TypeScript is not offered; its code stays in place behind this switch,
// and round 0 and the oracle tests run with it on, so the fact tier's
// work is still checked.
var typeScriptFactTier atomic.Bool

// TypeScriptStanding are the assumptions every TypeScript record names
// while the TypeScript fact tier is off: the program starts (EA-3) and
// runs as its source reads (EA-7).
var TypeScriptStanding = []string{"EA-3", "EA-7"}

// SetTypeScriptFactTier switches the TypeScript fact tier on or off and
// returns a function that restores the previous state. Tests only: as
// shipped it is off. Tests that set it must not run in parallel with
// other entry tests.
func SetTypeScriptFactTier(on bool) (restore func()) {
	previous := typeScriptFactTier.Swap(on)
	return func() { typeScriptFactTier.Store(previous) }
}

// TypeScriptFactTier reports whether the TypeScript pass has a fact tier
// (off as shipped: SetTypeScriptFactTier).
func TypeScriptFactTier() bool { return typeScriptFactTier.Load() }

// pythonFactTier switches the Python fact tier on (tests only). Python
// follows TypeScript's path (developer decision 2026-12-10;
// docs/contract/claims/entry-python.md, "Tiers and assumptions"): v0.4.1
// ships no Python fact tier, so every cli_command and mcp_tool record of
// the Python pass and its edges are inferred, naming EA-3 and EA-7 always
// (PythonStanding) besides the assumptions the pass names for it. Its
// code stays in place behind this switch, and round 0 and the oracle
// tests run with it on, so the fact tier's work is still checked.
var pythonFactTier atomic.Bool

// PythonStanding are the assumptions every Python record names while the
// Python fact tier is off: the program starts (EA-3) and runs as its
// source reads (EA-7).
var PythonStanding = []string{"EA-3", "EA-7"}

// SetPythonFactTier switches the Python fact tier on or off and returns a
// function that restores the previous state. Tests only: as shipped it is
// off. Tests that set it must not run in parallel with other entry tests.
func SetPythonFactTier(on bool) (restore func()) {
	previous := pythonFactTier.Swap(on)
	return func() { pythonFactTier.Store(previous) }
}

// PythonFactTier reports whether the Python pass has a fact tier (off as
// shipped: SetPythonFactTier).
func PythonFactTier() bool { return pythonFactTier.Load() }

// inferredBand is what a record resting on some assumption sets carries:
// the lowest confidence and the weakest evidence band of the sets, with
// the adjudicated count of that band's weakest set.
type inferredBand struct {
	confidence  float64
	evidence    string
	adjudicated int
}

// inferredConfidence returns the confidence and band a family's inferred
// records resting on the assumption sets carry, and whether the family
// emits them: the test override first (its confidence, the unchecked band:
// the fixtures are no real code), then the lowest confidence and the
// weakest band of the family's rows of table for those sets; a set
// without a row of the family, or one withheld (an adjudicated wrong
// claim), emits none. With no sets it reports whether the family emits any
// inferred record at all (some row emits).
func inferredConfidence(table []InferredFamily, family string, sets ...string) (inferredBand, bool) {
	if c := inferredOverride.Load(); c != nil {
		return inferredBand{confidence: *c, evidence: EvidenceUnchecked}, true
	}
	if factOnly.Load() {
		return inferredBand{}, false
	}
	if len(sets) == 0 {
		for _, f := range table {
			if _, ok := f.Confidence(); ok && f.Family == family {
				return inferredBand{}, true
			}
		}
		return inferredBand{}, false
	}
	out := inferredBand{confidence: 1, evidence: EvidenceChecked, adjudicated: -1}
	for _, set := range sets {
		found := false
		for _, f := range table {
			if f.Family != family || f.Set != set {
				continue
			}
			c, band, ok := f.Band()
			if !ok {
				return inferredBand{}, false
			}
			found = true
			out.confidence = math.Min(out.confidence, c)
			switch r, w := EvidenceRank(band), EvidenceRank(out.evidence); {
			case r > w || out.adjudicated < 0:
				out.evidence, out.adjudicated = band, f.Adjudicated
			case r == w && f.Adjudicated < out.adjudicated:
				out.adjudicated = f.Adjudicated
			}
		}
		if !found {
			return inferredBand{}, false
		}
	}
	return out, true
}
