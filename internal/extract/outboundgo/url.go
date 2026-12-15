package outboundgo

import (
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundurl"
)

// The URL argument is read by the classifier shared with the other
// server-side pass (package outboundurl, rows OB-A1 to OB-A7 and OB-A10).
type (
	segment = outboundurl.Segment
	urlInfo = outboundurl.Info
)

// Segment kinds (outboundurl).
const (
	SegLiteral = outboundurl.SegLiteral
	SegHole    = outboundurl.SegHole
	SegEnv     = outboundurl.SegEnv
	SegOther   = outboundurl.SegOther
)

// classify reads evaluated segments as the OB-A rows do.
func classify(segs []segment) urlInfo { return outboundurl.Classify(segs, envText) }

func merge(segs []segment) []segment { return outboundurl.Merge(segs) }

// envText spells an environment read as the code writes it.
func envText(s segment) string {
	if s.Form == outbound.EnvGoLookupEnv {
		return `os.LookupEnv("` + s.Env + `")`
	}
	return `os.Getenv("` + s.Env + `")`
}
