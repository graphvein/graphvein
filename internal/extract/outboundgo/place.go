package outboundgo

import (
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
)

// Row PL-L8 inside the repository (the monorepo case of the project link
// rows), the branch rule, suggested targets and external system records
// are the shared server-side linker's (package outboundlink), so a Go
// call and a Python call read the same.

// linkPlaced matches one placed alternative against its endpoint's
// routes, the base URL's path joined first.
func (l *linker) linkPlaced(id outbound.Identity, method string, u urlInfo, test bool) (outboundlink.Placed, string) {
	full := outboundlink.EndpointPath(id, *u.Template, u.Join)
	return l.endpoints.Link(id, method, full, u.Trailing, test), full
}

// joinedURL marks a URL url.JoinPath built from an unread base: the
// library puts one slash between the two (row OB-A11).
func joinedURL(u urlInfo, ev *evaluator) urlInfo {
	if ev.joined {
		u.Join = outbound.JoinNetURL
	}
	return u
}

// withBranch adds the branch assumption (SI-V19) of the branch b picks.
func (l *linker) withBranch(id outbound.Identity, file string, b *branch) outbound.Identity {
	return outboundlink.WithBranch(id, file, b.line)
}

// AssumeBranch is the branch assumption of a call alternative an if or
// a switch over literal cases picks (developer decision 2026-12-13).
const AssumeBranch = outboundlink.AssumeBranch

// Confidence is the confidence of an inferred link of an SI row naming
// the assumption sets assumes (outboundlink.Confidence).
func Confidence(row string, assumes []string) (float64, bool) {
	return outboundlink.Confidence(row, assumes)
}
