package index

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/outside"
	"github.com/graphvein/graphvein/internal/scan"
)

// ErrUnchanged ends an Emit whose Options.Unchanged said that a run with the
// same inputs is stored.
var ErrUnchanged = errors.New("nothing has changed since the stored run")

// Inputs names everything a run reads, so that a run with the same Inputs
// stores the same facts (ADR 0149, part 3): the program itself, graphvein.yaml
// and the options, the scan (every file read, every name left out and why,
// and what Git tracks), and what the passes read beside the scan. The state of
// the Git checkout is not part of the facts; indexrun compares it.
type Inputs struct {
	// Build is the digest of the program; "" when it can't be read, and then
	// no run is ever skipped.
	Build string `json:"build"`
	// Digest is over the settings, the options and the scan.
	Digest string `json:"digest"`
	// Beside are the reads beside the scan, BesideDigest what they gave.
	Beside       []outside.Probe `json:"beside"`
	BesideDigest string          `json:"beside_digest"`
}

// Same reports whether a run over root that starts with now would read what
// the run of the record in read.
func (in Inputs) Same(root string, now Inputs) bool {
	return in.Build != "" && in.Build == now.Build && in.Digest == now.Digest && in.BesideDigest == outside.Digest(root, in.Beside)
}

func newInputs(configText string, shapeDepth int, version string, s scan.Result) Inputs {
	type file struct {
		contract.File
		LoneCR bool
	}
	files := make([]file, len(s.Files))
	for i, f := range s.Files {
		files[i] = file{f.Record, f.LoneCR}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00", version, configText, shapeDepth)
	// Encoding plain records into a hash can't fail.
	_ = json.NewEncoder(h).Encode([]any{files, s.Skipped, s.Dirs, s.Diagnostics, s.LeftOut, s.NotChecked, s.AddsNothing})
	in := Inputs{Digest: hex.EncodeToString(h.Sum(nil))}
	if build, ok := entry.BuildDigest(); ok {
		in.Build = build
	}
	return in
}

// configDigest is the digest of root's graphvein.yaml.
func configDigest(root string) string {
	return outside.Digest(root, []outside.Probe{outside.File(config.File)})
}
