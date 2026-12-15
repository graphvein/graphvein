package entry

import (
	"strconv"
	"strings"
)

// rsAdmitted are the admitted releases of the Rust API audit (an internal
// record; scripts/oracle/entry_rs/admitted.json, which
// TestRustAdmittedReleases keeps equal): every non-prerelease release of
// clap 4.5.28..4.6.9, the clap_builder and clap_derive releases those clap
// releases pin with `=`, and rmcp and rmcp-macros 1.0.0..3.11.0. clap
// 4.6.10 (published 2026-11-24) is not covered by the audit: it is read
// under EA-2 as the newest audited release of its line (ECL-V1).
var rsAdmitted = map[string][]string{
	"clap": strings.Fields(`4.5.28 4.5.29 4.5.30 4.5.31 4.5.32 4.5.33 4.5.34 4.5.35 4.5.36 4.5.37 4.5.38 4.5.39 4.5.40 4.5.41
		4.5.42 4.5.43 4.5.44 4.5.45 4.5.46 4.5.47 4.5.48 4.5.49 4.5.50 4.5.51 4.5.52 4.5.53 4.5.54 4.5.55 4.5.56 4.5.57 4.5.58
		4.5.59 4.5.60 4.5.61 4.6.0 4.6.1 4.6.2 4.6.3 4.6.4 4.6.5 4.6.6 4.6.7 4.6.8 4.6.9`),
	"clap_builder": strings.Fields(`4.5.27 4.5.29 4.5.30 4.5.31 4.5.32 4.5.33 4.5.34 4.5.35 4.5.36 4.5.37 4.5.38 4.5.39 4.5.40
		4.5.41 4.5.42 4.5.43 4.5.44 4.5.46 4.5.47 4.5.48 4.5.49 4.5.50 4.5.51 4.5.52 4.5.53 4.5.54 4.5.55 4.5.56 4.5.57 4.5.58
		4.5.59 4.5.60 4.5.61 4.6.0 4.6.2 4.6.5 4.6.6 4.6.7`),
	"clap_derive": strings.Fields(`4.5.28 4.5.32 4.5.40 4.5.41 4.5.45 4.5.47 4.5.49 4.5.55 4.5.61 4.6.0 4.6.1 4.6.3 4.6.4 4.6.7
		4.6.8 4.6.9`),
	"rmcp": strings.Fields(`1.0.0 1.1.0 1.1.1 1.2.0 1.3.0 1.4.0 1.5.0 1.6.0 1.7.0 1.8.0 2.0.0 2.1.0 2.2.0 3.0.0 3.0.1 3.1.0
		3.1.1 3.1.2 3.1.3 3.1.4 3.2.0 3.3.0 3.4.0 3.4.1 3.5.0 3.5.1 3.6.0 3.7.0 3.8.0 3.9.0 3.10.0 3.11.0`),
	"rmcp-macros": strings.Fields(`1.0.0 1.1.0 1.1.1 1.2.0 1.3.0 1.4.0 1.5.0 1.6.0 1.7.0 1.8.0 2.0.0 2.1.0 2.2.0 3.0.0 3.0.1
		3.1.0 3.1.1 3.1.2 3.1.3 3.1.4 3.2.0 3.3.0 3.4.0 3.4.1 3.5.0 3.5.1 3.6.0 3.7.0 3.8.0 3.9.0 3.10.0 3.11.0`),
}

// RustAdmitted returns the admitted releases of a library (tests).
func RustAdmitted(lib string) []string { return append([]string(nil), rsAdmitted[lib]...) }

// rsVer is the version decision of one library family for one file (rows
// ECL-V1, EMR-V1; toolchain row GRS-26): ok when every crate of the chain
// is locked at an admitted release (fact) or at a release after the newest
// admitted one of the same major version (EA-2, read as that newest
// release: ea2, read); releases lists every locked release the claims rest
// on, reads the audited release each EA-2 crate is read as.
type rsVer struct {
	ok, ea2  bool
	read     string
	releases []string
	reads    []string
	// locked are the locked releases by crate.
	locked map[string]string
}

// rsSemver parses x.y.z (no pre-release) into three numbers.
func rsSemver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, s := range parts {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func rsSemverLess(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// rsRelease classifies a locked release of a crate: admitted (fact), after
// the newest admitted release of the same major version (EA-2, read as
// that release), or neither.
func rsRelease(crate, version string) (fact bool, read string, ok bool) {
	list := rsAdmitted[crate]
	for _, v := range list {
		if v == version {
			return true, "", true
		}
	}
	got, parsed := rsSemver(version)
	if !parsed || len(list) == 0 {
		return false, "", false
	}
	newest, _ := rsSemver(list[len(list)-1])
	if got[0] == newest[0] && rsSemverLess(newest, got) {
		return false, list[len(list)-1], true
	}
	return false, "", false
}

// rsLockNames maps a crate's lock name (`_`) to the name crates.io lists it
// under.
var rsLockNames = map[string]string{"rmcp_macros": "rmcp-macros"}

// version decides the versions of a chain of crates for a file: the
// first crate is the package's own dependency, the others crates it
// depends on (each a chain from the first). Cached per file and chain.
func (p *rsPass) version(file string, chains ...[]string) rsVer {
	var keyParts []string
	for _, c := range chains {
		keyParts = append(keyParts, strings.Join(c, ">"))
	}
	key := file + "\x00" + strings.Join(keyParts, ",")
	if v, ok := p.versions[key]; ok {
		return v
	}
	v := rsVer{ok: true, locked: map[string]string{}}
	for _, chain := range chains {
		got, ok := p.r.EntryLocked(file, chain)
		if !ok {
			v = rsVer{}
			break
		}
		crate := chain[len(chain)-1]
		version := got[len(got)-1]
		name := crate
		if n, renamed := rsLockNames[crate]; renamed {
			name = n
		}
		fact, read, known := rsRelease(name, version)
		if !known {
			v = rsVer{}
			break
		}
		v.locked[name] = version
		v.releases = append(v.releases, name+"@"+version)
		if !fact {
			v.reads = append(v.reads, name+"@"+read)
			if !v.ea2 {
				v.ea2, v.read = true, name+"@"+read
			}
		}
	}
	p.versions[key] = v
	return v
}

// clapVersion decides clap's versions for a file: clap itself, the
// clap_builder it pins and, for the derive, the clap_derive it pins (row
// ECL-V1).
func (p *rsPass) clapVersion(file string, derive bool) rsVer {
	chains := [][]string{{"clap"}, {"clap", "clap_builder"}}
	if derive {
		chains = append(chains, []string{"clap", "clap_derive"})
	}
	return p.version(file, chains...)
}

// rmcpVersion decides rmcp's and rmcp-macros' versions for a file (row
// EMR-V1): rmcp locks rmcp-macros under a `^` requirement, so both are
// read.
func (p *rsPass) rmcpVersion(file string) rsVer {
	return p.version(file, []string{"rmcp"}, []string{"rmcp", "rmcp_macros"})
}

// rmcpMacrosLine is the behaviour line of rmcp-macros at a version (API
// audit RM-L1..RM-L3): 1 for 1.0.0..1.3.0 (a `#[tool_handler]` without
// `router` serves the field `self.tool_router`), 2 for 1.4.0..3.2.0 and 3
// from 3.3.0 (it serves `Self::tool_router()`).
func rmcpMacrosLine(version string) int {
	v, ok := rsSemver(version)
	switch {
	case !ok:
		return 0
	case rsSemverLess(v, [3]int{1, 4, 0}):
		return 1
	case rsSemverLess(v, [3]int{3, 3, 0}):
		return 2
	}
	return 3
}

// readVersion is the release a family's claims are read at: the audited
// release itself, or the one an EA-2 crate is read as.
func (v rsVer) readVersion(crate string) string {
	for _, r := range v.reads {
		if strings.HasPrefix(r, crate+"@") {
			return strings.TrimPrefix(r, crate+"@")
		}
	}
	return v.locked[crate]
}
