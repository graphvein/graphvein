// Package identity reads the facts that say which service or host an
// outbound call's base names (ADR 0107, rows SI of
// docs/contract/claims/outbound-http.md) and answers that question for
// the language passes: Compose services (their build folders, ports and
// environment after Compose's precedence, `.env`, `env_file`, local env
// files and templates), the image's Dockerfile `ENV`, Kubernetes plain
// manifests (Services, workloads, `env` and ConfigMap literals) and Helm
// charts (recorded, never rendered).
//
// Values are read only to resolve services and hosts: every value passes
// the secret classifier (outbound.ClassifyValue) and only a host,
// host:port or plain URL it keeps is stored, as its parts. Local env files
// (ignored by Git) are read at indexing and never stored; an entry says
// which local file gave it.
//
// The reading rows are docs/extract/service-identity.md's (CE for
// Compose and env files, KS for Kubernetes); ReadRows lists them and
// TestReadRows keeps code and table 1:1.
package identity

// ReadRow is one reading row of docs/extract/service-identity.md.
type ReadRow struct {
	ID string
	// Fixture is false for a row no fixture can reach (a command-line
	// choice, which no repository holds).
	Fixture bool
}

// ReadRows lists the reading rows in document order.
var ReadRows = []ReadRow{
	{"CE-1", true}, {"CE-2", true}, {"CE-3", true}, {"CE-4", true}, {"CE-5", true}, {"CE-6", true}, {"CE-7", true},
	{"CE-8", true}, {"CE-9", true}, {"CE-10", true}, {"CE-11", true}, {"CE-12", false}, {"CE-13", true}, {"CE-14", true},
	{"CE-15", false}, {"CE-16", true}, {"CE-17", true}, {"CE-18", true}, {"CE-19", true}, {"CE-20", true}, {"CE-21", false}, {"CE-U", true},
	{"KS-1", true}, {"KS-2", true}, {"KS-3", true}, {"KS-4", true}, {"KS-5", true}, {"KS-6", true}, {"KS-7", true},
	{"KS-8", true}, {"KS-9", true}, {"KS-10", true}, {"KS-11", true}, {"KS-12", true}, {"KS-13", true}, {"KS-14", true},
	{"KS-15", true}, {"KS-16", true}, {"KS-17", true}, {"KS-18", true}, {"KS-19", true}, {"KS-20", true}, {"KS-21", true}, {"KS-22", true}, {"KS-U", true},
	{"SI-folder", true}, {"SI-G4", true}, {"SI-12", true},
	{"NG-S1", false}, {"NG-S2", false}, {"NG-S3", false}, {"NG-S4", false}, {"NG-SU", false},
	{"EP-1", false}, {"EP-2", false}, {"EP-3", false}, {"EP-4", false}, {"EP-5", false}, {"EP-6", false}, {"EP-7", false},
	{"EP-8", false}, {"EP-9", false}, {"EP-10", false}, {"EP-11", false}, {"EP-U", false},
	{"LP-1", false}, {"LP-2", true}, {"LP-3", true}, {"LP-4", true}, {"LP-5", true}, {"LP-6", false}, {"LP-7", false}, {"LP-U", true},
}

// claimTag is a test-only hook: every branch reports its row ("<row>" or
// "<row>/<form>").
var claimTag func(row string)

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}
