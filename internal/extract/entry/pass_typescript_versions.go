package entry

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"
)

// Version selection of the TypeScript family (toolchain rows GTS-19,
// GTS-23..GTS-27, GTS-34..GTS-36 of docs/contract/claims/entry-typescript.md;
// design record D4): the nearest package.json above a file that declares
// the library picks its range; an exact pin of an audited release is a
// fact, a range wholly inside one behaviour line is inferred (EA-2, the
// newest audited release of the line read), anything else is unknown.

// tsSemver is a release number (no prerelease: ranges exclude them).
type tsSemver [3]int

func (a tsSemver) less(b tsSemver) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func (a tsSemver) String() string {
	return strconv.Itoa(a[0]) + "." + strconv.Itoa(a[1]) + "." + strconv.Itoa(a[2])
}

// tsParseSemver parses "x.y.z" (an optional leading v or =); ok false for
// a prerelease, build metadata or any other form.
func tsParseSemver(s string) (tsSemver, bool) {
	s = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "="), "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return tsSemver{}, false
	}
	var v tsSemver
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" || (len(p) > 1 && p[0] == '0') {
			return tsSemver{}, false
		}
		v[i] = n
	}
	return v, true
}

// tsLine is one behaviour line of a library (API audit "Behaviour
// lines"): the admitted releases from Lo to Hi behave alike for every
// row. A release inside [Lo, End) that is not admitted is EA-2 territory.
type tsLine struct {
	ID     string
	Lo, Hi tsSemver
	// End is the first release outside the line: the next line's first
	// release, or the next major for the newest line of a major.
	End tsSemver
}

// tsLines are the behaviour lines per library, oldest first.
var tsLines = map[string][]tsLine{
	tsCommander: {
		{"CM-L1", tsSemver{8, 0, 0}, tsSemver{8, 3, 0}, tsSemver{9, 0, 0}},
		{"CM-L2", tsSemver{9, 0, 0}, tsSemver{9, 3, 0}, tsSemver{9, 4, 0}},
		{"CM-L3", tsSemver{9, 4, 0}, tsSemver{11, 1, 0}, tsSemver{12, 0, 0}},
		{"CM-L4", tsSemver{12, 0, 0}, tsSemver{12, 1, 0}, tsSemver{13, 0, 0}},
		{"CM-L5", tsSemver{13, 0, 0}, tsSemver{13, 1, 0}, tsSemver{14, 0, 0}},
		{"CM-L6", tsSemver{14, 0, 0}, tsSemver{15, 1, 0}, tsSemver{16, 0, 0}},
	},
	tsYargs: {
		{"YA-L1", tsSemver{17, 7, 0}, tsSemver{17, 7, 3}, tsSemver{18, 0, 0}},
		{"YA-L2", tsSemver{18, 0, 0}, tsSemver{18, 2, 0}, tsSemver{19, 0, 0}},
	},
	tsSDK: {
		{"MS-L1", tsSemver{1, 24, 0}, tsSemver{1, 25, 3}, tsSemver{1, 26, 0}},
		{"MS-L2", tsSemver{1, 26, 0}, tsSemver{1, 27, 1}, tsSemver{1, 28, 0}},
		{"MS-L3", tsSemver{1, 28, 0}, tsSemver{1, 32, 1}, tsSemver{1, 32, 2}},
		{"MS-L4", tsSemver{1, 32, 2}, tsSemver{1, 32, 2}, tsSemver{2, 0, 0}},
	},
	tsServer: {
		{"MV-L1", tsSemver{2, 0, 0}, tsSemver{2, 4, 0}, tsSemver{3, 0, 0}},
	},
}

// tsAudited are the admitted releases per library (API audit "Admitted
// releases"); @commander-js/extra-typings is read through the commander
// release it requires (~x.y.0).
var tsAudited = map[string][]string{
	tsCommander: {"8.0.0", "8.1.0", "8.2.0", "8.3.0", "9.0.0", "9.1.0", "9.2.0", "9.3.0", "9.4.0", "9.4.1", "9.5.0", "10.0.0", "10.0.1",
		"11.0.0", "11.1.0", "12.0.0", "12.1.0", "13.0.0", "13.1.0", "14.0.0", "14.0.1", "14.0.2", "14.0.3", "15.0.0", "15.1.0"},
	tsExtra: {"9.4.0", "9.4.1", "9.5.0", "10.0.0", "10.0.1", "10.0.2", "10.0.3", "11.0.0", "11.1.0", "12.0.0", "12.1.0", "13.0.0", "13.1.0",
		"14.0.0", "15.0.0", "15.1.0"},
	tsYargs: {"17.7.0", "17.7.1", "17.7.2", "17.7.3", "18.0.0", "18.1.0", "18.2.0"},
	tsSDK: {"1.24.0", "1.24.1", "1.24.2", "1.24.3", "1.25.0", "1.25.1", "1.25.2", "1.25.3", "1.26.0", "1.27.0", "1.27.1", "1.28.0", "1.29.0",
		"1.30.0", "1.30.1", "1.31.0", "1.32.0", "1.32.1", "1.32.2"},
	tsServer: {"2.0.0", "2.1.0", "2.2.0", "2.3.0", "2.3.1", "2.4.0"},
}

// Version status of a library for one file (tsVersion.Status).
const (
	tsVerFact    = "fact"    // an exact pin of an audited release
	tsVerLine    = "line"    // a range inside one line: EA-2
	tsVerUnknown = "unknown" // spanning, outside, or not declared
)

// tsVersion is the selected version of a library for a file.
type tsVersion struct {
	Status string
	// Line is the behaviour line (fact and line status).
	Line tsLine
	// Read is the release the rows were read at: the pin, or the newest
	// audited release of the line.
	Read string
	// Manifest is the package.json that decided, Why the reason of an
	// unknown status.
	Manifest, Why string
}

// tsAuditedRelease reports an admitted release.
func tsAuditedRelease(lib string, v tsSemver) bool {
	for _, r := range tsAudited[lib] {
		if r == v.String() {
			return true
		}
	}
	return false
}

// tsLineOf returns the line holding release v.
func tsLineOf(lib string, v tsSemver) (tsLine, bool) {
	for _, l := range tsLines[lib] {
		if !v.less(l.Lo) && v.less(l.End) {
			return l, true
		}
	}
	return tsLine{}, false
}

// tsInterval is [Lo, Hi) of releases; HiOpen false means Hi is included.
type tsInterval struct {
	Lo, Hi tsSemver
	HiInc  bool
}

// tsRangeIntervals parses a node-semver range (GTS-35) into its
// alternatives, each one interval; ok false for any form outside the
// grammar the rows read (tags, *, URLs, prereleases).
func tsRangeIntervals(r string) ([]tsInterval, bool) {
	r = strings.TrimSpace(r)
	if r == "" {
		return nil, false
	}
	var out []tsInterval
	for _, alt := range strings.Split(r, "||") {
		iv, ok := tsAlternative(strings.TrimSpace(alt))
		if !ok {
			return nil, false
		}
		out = append(out, iv)
	}
	return out, true
}

var tsInfinite = tsSemver{1 << 30, 0, 0}

func tsAlternative(s string) (tsInterval, bool) {
	if s == "" || s == "*" || strings.ContainsAny(s, "-+") && !strings.Contains(s, " - ") {
		return tsInterval{}, false
	}
	if lo, hi, ok := strings.Cut(s, " - "); ok {
		a, ok1 := tsPartial(strings.TrimSpace(lo))
		b, ok2 := tsPartial(strings.TrimSpace(hi))
		if !ok1 || !ok2 || a.n == 0 || b.n == 0 {
			return tsInterval{}, false
		}
		return tsInterval{Lo: a.lo(), Hi: b.upper(), HiInc: b.n == 3}, true
	}
	iv := tsInterval{Lo: tsSemver{0, 0, 0}, Hi: tsInfinite}
	for _, tok := range strings.Fields(s) {
		one, ok := tsComparator(tok)
		if !ok {
			return tsInterval{}, false
		}
		if iv.Lo.less(one.Lo) {
			iv.Lo = one.Lo
		}
		if one.Hi.less(iv.Hi) || one.Hi == iv.Hi && !one.HiInc {
			iv.Hi, iv.HiInc = one.Hi, one.HiInc
		}
	}
	return iv, true
}

// tsPart is a partial version "x", "x.y" or "x.y.z" (n parts given; x or
// * parts end it).
type tsPart struct {
	v tsSemver
	n int
}

func tsPartial(s string) (tsPart, bool) {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "="), "v")
	if s == "" {
		return tsPart{}, false
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return tsPart{}, false
	}
	var p tsPart
	for i, x := range parts {
		if x == "x" || x == "X" || x == "*" {
			break
		}
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 || len(x) > 1 && x[0] == '0' {
			return tsPart{}, false
		}
		p.v[i] = n
		p.n = i + 1
	}
	return p, true
}

func (p tsPart) lo() tsSemver { return p.v }

// upper is the first release above every release the partial names.
func (p tsPart) upper() tsSemver {
	switch p.n {
	case 0:
		return tsInfinite
	case 1:
		return tsSemver{p.v[0] + 1, 0, 0}
	case 2:
		return tsSemver{p.v[0], p.v[1] + 1, 0}
	}
	return p.v
}

func tsComparator(tok string) (tsInterval, bool) {
	all := tsInterval{Lo: tsSemver{}, Hi: tsInfinite}
	switch {
	case strings.HasPrefix(tok, "^"):
		p, ok := tsPartial(tok[1:])
		if !ok || p.n == 0 {
			return all, ok
		}
		if p.v[0] == 0 {
			// 0.x carets are not read (no admitted library is below 1.0).
			return all, false
		}
		hi := tsSemver{p.v[0] + 1, 0, 0}
		return tsInterval{Lo: p.v, Hi: hi}, true
	case strings.HasPrefix(tok, "~"):
		p, ok := tsPartial(strings.TrimPrefix(tok[1:], ">"))
		if !ok || p.n == 0 {
			return all, ok
		}
		hi := tsSemver{p.v[0], p.v[1] + 1, 0}
		if p.n == 1 {
			hi = tsSemver{p.v[0] + 1, 0, 0}
		}
		return tsInterval{Lo: p.v, Hi: hi}, true
	case strings.HasPrefix(tok, ">="):
		p, ok := tsPartial(tok[2:])
		return tsInterval{Lo: p.v, Hi: tsInfinite}, ok && p.n > 0
	case strings.HasPrefix(tok, "<="):
		p, ok := tsPartial(tok[2:])
		if p.n == 3 {
			return tsInterval{Lo: tsSemver{}, Hi: p.v, HiInc: true}, ok
		}
		return tsInterval{Lo: tsSemver{}, Hi: p.upper()}, ok && p.n > 0
	case strings.HasPrefix(tok, ">"):
		p, ok := tsPartial(tok[1:])
		if !ok || p.n == 0 {
			return all, false
		}
		if p.n == 3 {
			return tsInterval{Lo: tsSemver{p.v[0], p.v[1], p.v[2] + 1}, Hi: tsInfinite}, true
		}
		return tsInterval{Lo: p.upper(), Hi: tsInfinite}, true
	case strings.HasPrefix(tok, "<"):
		p, ok := tsPartial(tok[1:])
		return tsInterval{Lo: tsSemver{}, Hi: p.v}, ok && p.n > 0
	}
	p, ok := tsPartial(tok)
	if !ok {
		return all, false
	}
	if p.n == 3 {
		return tsInterval{Lo: p.v, Hi: p.v, HiInc: true}, true
	}
	return tsInterval{Lo: p.v, Hi: p.upper()}, p.n > 0
}

// tsSelect decides the version status of a range for a library (GTS-34):
// an exact pin of an admitted release is a fact; a range whose every
// alternative lies inside one line is EA-2 with the line's newest
// admitted release; anything else is unknown.
func tsSelect(lib, declared string) tsVersion {
	if v, ok := tsParseSemver(declared); ok {
		l, inLine := tsLineOf(lib, v)
		switch {
		case inLine && tsAuditedRelease(lib, v):
			return tsVersion{Status: tsVerFact, Line: l, Read: v.String()}
		case inLine:
			return tsVersion{Status: tsVerLine, Line: l, Read: l.Hi.String()}
		}
		return tsVersion{Status: tsVerUnknown, Why: "release " + declared + " is outside every audited line"}
	}
	ivs, ok := tsRangeIntervals(declared)
	if !ok {
		return tsVersion{Status: tsVerUnknown, Why: "range " + declared + " is not read"}
	}
	var line *tsLine
	for _, iv := range ivs {
		empty := !iv.Lo.less(iv.Hi) && !(iv.HiInc && iv.Lo == iv.Hi)
		if empty {
			continue
		}
		l, inLine := tsLineOf(lib, iv.Lo)
		last := iv.Hi
		if !iv.HiInc {
			// The interval is [Lo, Hi): inside the line when Hi <= End.
			if !inLine || l.End.less(last) {
				return tsVersion{Status: tsVerUnknown, Why: "range " + declared + " spans a behaviour line"}
			}
		} else if !inLine || !last.less(l.End) {
			return tsVersion{Status: tsVerUnknown, Why: "range " + declared + " spans a behaviour line"}
		}
		if line != nil && line.ID != l.ID {
			return tsVersion{Status: tsVerUnknown, Why: "range " + declared + " spans a behaviour line"}
		}
		line = &l
	}
	if line == nil {
		return tsVersion{Status: tsVerUnknown, Why: "range " + declared + " admits no release"}
	}
	return tsVersion{Status: tsVerLine, Line: *line, Read: line.Hi.String()}
}

// tsDepFields are the package.json fields a declaration is read from
// (GTS-34: a range only in peerDependencies is the installer's choice).
var tsDepFields = []string{"dependencies", "devDependencies", "optionalDependencies"}

// tsManifest is a parsed package.json (only the fields the rows read).
type tsManifest struct {
	deps      map[string]string
	peerOnly  map[string]bool
	overrides map[string]bool
	bin       map[string]string
	name      string
	// scripts are the package's scripts (GTS-44, GTS-46); typ its "type".
	scripts map[string]string
	typ     string
	valid   bool
	// noSideEffects marks a "sideEffects" field of false or a list: a
	// bundler may drop the package's modules that nothing it keeps uses
	// (review TV2 A9). raw holds every field, for the fields Node reads
	// when it resolves (`imports`, `exports`, `main`: nodeResolve).
	noSideEffects bool
	raw           map[string]json.RawMessage
}

func tsParseManifest(src []byte) tsManifest {
	var raw map[string]json.RawMessage
	m := tsManifest{deps: map[string]string{}, peerOnly: map[string]bool{}, overrides: map[string]bool{}, bin: map[string]string{}}
	if json.Unmarshal(src, &raw) != nil {
		return m
	}
	m.valid = true
	m.raw = raw
	if se := strings.TrimSpace(string(raw["sideEffects"])); se == "false" || strings.HasPrefix(se, "[") {
		m.noSideEffects = true
	}
	_ = json.Unmarshal(raw["name"], &m.name)
	_ = json.Unmarshal(raw["type"], &m.typ)
	var scripts map[string]any
	if json.Unmarshal(raw["scripts"], &scripts) == nil {
		m.scripts = map[string]string{}
		for k, v := range scripts {
			if s, ok := v.(string); ok {
				m.scripts[k] = s
			} else {
				m.scripts[k] = "\x00"
			}
		}
	}
	for _, f := range tsDepFields {
		var d map[string]any
		if json.Unmarshal(raw[f], &d) == nil {
			for k, v := range d {
				if s, ok := v.(string); ok {
					m.deps[k] = s
				} else {
					m.deps[k] = "?"
				}
			}
		}
	}
	var peers map[string]any
	if json.Unmarshal(raw["peerDependencies"], &peers) == nil {
		for k := range peers {
			if _, ok := m.deps[k]; !ok {
				m.peerOnly[k] = true
			}
		}
	}
	// Overrides and resolutions naming a library at any depth (GTS-27).
	for _, key := range []string{"overrides", "resolutions", "pnpm"} {
		if msg, ok := raw[key]; ok {
			tsOverrideNames(msg, m.overrides)
		}
	}
	var binStr string
	if json.Unmarshal(raw["bin"], &binStr) == nil && binStr != "" {
		n := m.name
		if i := strings.LastIndex(n, "/"); i >= 0 {
			n = n[i+1:]
		}
		m.bin[n] = binStr
	} else {
		var bins map[string]string
		if json.Unmarshal(raw["bin"], &bins) == nil {
			for k, v := range bins {
				m.bin[k] = v
			}
		}
	}
	return m
}

// tsOverrideNames collects every key of an overrides object (nested
// objects too, and "a>b" or "a@1" selectors by their package names).
func tsOverrideNames(msg json.RawMessage, out map[string]bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(msg, &obj) != nil {
		return
	}
	for k, v := range obj {
		for _, part := range strings.FieldsFunc(k, func(r rune) bool { return r == '>' || r == '/' && false }) {
			name := part
			if at := strings.LastIndex(name, "@"); at > 0 {
				name = name[:at]
			}
			out[strings.TrimPrefix(name, "**/")] = true
		}
		tsOverrideNames(v, out)
	}
}

// tsLibVersion selects the version of lib for file (GTS-19, GTS-23..27,
// GTS-34): the nearest package.json at or above the file's directory that
// declares lib; an override or resolution of lib in any package.json on
// the way up or at the root, a committed patch, an alias to another
// package, a URL, file:, link:, portal:, workspace: or catalog:
// declaration, or a peer-only declaration make it unknown.
func (p *tsPass) tsLibVersion(lib, file string) tsVersion {
	key := lib + "\x00" + path.Dir(file)
	if v, ok := p.versions[key]; ok {
		return v
	}
	v := p.selectVersion(lib, file)
	p.versions[key] = v
	return v
}

func (p *tsPass) selectVersion(lib, file string) tsVersion {
	auditLib := lib
	declName := lib
	var found *tsVersion
	for d := path.Dir(file); ; d = path.Dir(d) {
		mf := path.Join(d, "package.json")
		if d == "." {
			mf = "package.json"
		}
		if m, ok := p.manifest(mf); ok {
			if m.overrides[declName] {
				return tsVersion{Status: tsVerUnknown, Manifest: mf, Why: "an override or resolution names " + declName}
			}
			if found == nil {
				if r, ok := m.deps[declName]; ok {
					v := p.declaredVersion(auditLib, r)
					v.Manifest = mf
					found = &v
				} else if m.peerOnly[declName] {
					return tsVersion{Status: tsVerUnknown, Manifest: mf, Why: declName + " is declared only as a peer dependency"}
				}
			}
		}
		if p.patched(d, declName) {
			return tsVersion{Status: tsVerUnknown, Manifest: mf, Why: "a patch of " + declName + " is committed"}
		}
		if why := p.managerConfig(d, declName); why != "" {
			return tsVersion{Status: tsVerUnknown, Manifest: mf, Why: why}
		}
		if d == "." || d == "/" || d == "" {
			break
		}
	}
	if found == nil {
		return tsVersion{Status: tsVerUnknown, Why: declName + " is not declared"}
	}
	return *found
}

// declaredVersion reads one declaration (GTS-25..GTS-27).
func (p *tsPass) declaredVersion(lib, r string) tsVersion {
	switch {
	case strings.HasPrefix(r, "npm:"):
		target := strings.TrimPrefix(r, "npm:")
		at := strings.LastIndex(target, "@")
		if at <= 0 || target[:at] != lib {
			return tsVersion{Status: tsVerUnknown, Why: "an alias to another package"}
		}
		r = target[at+1:]
	case strings.Contains(r, ":") || strings.Contains(r, "/"):
		return tsVersion{Status: tsVerUnknown, Why: "a declaration " + r + " that is no registry range"}
	}
	if lib == tsExtra {
		// @commander-js/extra-typings x.y.z runs on commander ~x.y.0 (its
		// peer range): the commander line that range selects decides.
		v := tsSelect(tsExtra, r)
		if v.Status == tsVerUnknown {
			return v
		}
		if pin, ok := tsParseSemver(r); ok {
			cv := tsSelect(tsCommander, "~"+strconv.Itoa(pin[0])+"."+strconv.Itoa(pin[1])+".0")
			return cv
		}
		ivs, _ := tsRangeIntervals(r)
		lo := ivs[0].Lo
		cv := tsSelect(tsCommander, "~"+strconv.Itoa(lo[0])+"."+strconv.Itoa(lo[1])+".0")
		if cv.Status == tsVerUnknown || cv.Line.ID != v.Line.ID && !tsSameCommanderLine(v, cv) {
			return tsVersion{Status: tsVerUnknown, Why: "range " + r + " of @commander-js/extra-typings spans a commander line"}
		}
		return tsVersion{Status: tsVerLine, Line: cv.Line, Read: cv.Line.Hi.String()}
	}
	return tsSelect(lib, r)
}

// tsSameCommanderLine compares an extra-typings line choice with the
// commander line it requires: extra-typings has no lines of its own, so
// the range must stay inside the commander line of its lowest release.
func tsSameCommanderLine(extra, commander tsVersion) bool {
	hiRead, _ := tsParseSemver(extra.Read)
	l, ok := tsLineOf(tsCommander, hiRead)
	return ok && l.ID == commander.Line.ID
}

// patched reports a committed patch of the library in directory d
// (patch-package `patches/<lib>+<version>.patch`, GTS-24).
func (p *tsPass) patched(d, lib string) bool {
	prefix := path.Join(d, "patches") + "/" + strings.ReplaceAll(lib, "/", "+") + "+"
	if d == "." {
		prefix = "patches/" + strings.ReplaceAll(lib, "/", "+") + "+"
	}
	for f := range p.in.Sources {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	return false
}

// manifest returns a parsed package.json of the inventory.
func (p *tsPass) manifest(file string) (tsManifest, bool) {
	if m, ok := p.manifests[file]; ok {
		return m, m.valid
	}
	src, ok := p.in.Sources[file]
	if !ok {
		p.manifests[file] = tsManifest{}
		return tsManifest{}, false
	}
	m := tsParseManifest(src)
	p.manifests[file] = m
	return m, m.valid
}
