package entry

import (
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

// The dependency audit of the Go rows (claim file section "Dependency
// audit"): how a call of a function or method of an audited dependency
// may end other than by returning, the type of its first result, and
// which of its parameters may run repository code. The audited
// dependencies are the Go standard library (its API listing at go1.27.4,
// for modules whose go directive is at most 1.27), github.com/spf13/pflag
// (every release from v1.0.3 to v1.1.0) and the four packages the rows
// read (cobra, go-sdk's mcp, mark3labs' server and mcp).
//
// pass_go_deps.txt is generated from the audit records
// (scripts/oracle/entry_go/depaudit table); a test keeps it equal to them.
//
//go:embed pass_go_deps.txt
var goDepsText string

// Classes of the dependency audit.
const (
	DepReturns  = "returns"   // returns (the standard library: normally or by a panic)
	DepMayPanic = "may-panic" // panics when a startup check fails (Check names it)
	DepMayExit  = "may-exit"  // ends the program on some paths
	DepExits    = "exits"     // the standard library: ends the program or goroutine
	DepBlocks   = "blocks"    // may not return (a server, a wait)
	DepMayBlock = "may-block" // the standard library: may block indefinitely
)

// GoDep is one row of the dependency audit as the pass reads it.
type GoDep struct {
	Path, Symbol string
	// Lo and Hi bound the releases that have it (the standard library:
	// Lo is the Go release that added it, Hi is "-").
	Lo, Hi string
	Class  string
	// Check names the startup check of a may-panic row ("flag-def:N:S"
	// with the name and shorthand argument positions, "flag-def",
	// "flag-merge", "shorthand-lookup:0", ...).
	Check string
	// Result is the named type of the first result ("importpath.Name").
	Result string
	// Params gives each parameter's kind ("v", "i" an interface, "f" a
	// function; a trailing "+" for a variadic last one); "x": the call
	// runs code the receiver holds.
	Params string
}

var (
	goDepsOnce sync.Once
	goDepsRows map[string][]GoDep
)

// GoDeps returns every row of the dependency audit, in table order.
func GoDeps() []GoDep {
	var out []GoDep
	for _, line := range strings.Split(goDepsText, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 8 {
			continue
		}
		for i := range f {
			if f[i] == "-" && i != 3 {
				f[i] = ""
			}
		}
		out = append(out, GoDep{Path: f[0], Symbol: f[1], Lo: f[2], Hi: f[3], Class: f[4], Check: f[5], Result: f[6], Params: f[7]})
	}
	return out
}

func goDepIndex() map[string][]GoDep {
	goDepsOnce.Do(func() {
		goDepsRows = map[string][]GoDep{}
		for _, d := range GoDeps() {
			k := d.Path + "\x00" + d.Symbol
			goDepsRows[k] = append(goDepsRows[k], d)
		}
	})
	return goDepsRows
}

// goStdMaxMinor is the newest Go release the standard library audit read
// (go1.27.4's API listing).
const goStdMaxMinor = 27

// goStdPath reports an import path of the standard library (no dot in its
// first element).
func goStdPath(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".") && path != "C"
}

// goPflag is pflag's module path.
const goPflag = "github.com/spf13/pflag"

// goPflagAudited lists the pflag releases the dependency audit read.
var goPflagAudited = []string{"v1.0.3", "v1.0.4", "v1.0.5", "v1.0.6", "v1.0.7", "v1.0.8", "v1.0.9", "v1.0.10", "v1.1.0"}

// goGoMinor parses a go directive ("1.25", "1.25.0", "1.21rc1") into its
// minor release, false when it is not a Go 1 release.
func goGoMinor(directive string) (int, bool) {
	major, rest, ok := strings.Cut(directive, ".")
	if !ok || major != "1" {
		return 0, false
	}
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(rest[:end])
	return n, err == nil
}

// dep returns the audit row of a dependency symbol (a function F, a method
// T.M or a variable) as the build of file's module selects it, and false
// when the symbol is not audited there: the standard library for a go
// directive at most go1.27 (and the symbol added at or before it), pflag
// at an audited release the module requires, the read packages at any
// release.
func (p *goPass) dep(file, path, symbol string) (GoDep, bool) {
	rows := goDepIndex()[path+"\x00"+symbol]
	if len(rows) == 0 {
		return GoDep{}, false
	}
	switch {
	case goStdPath(path):
		minor, ok := p.goDirectiveMinor(file)
		if !ok || minor > goStdMaxMinor {
			return GoDep{}, false
		}
		for _, r := range rows {
			if since, ok := goGoMinor(strings.TrimPrefix(r.Lo, "go")); ok && since <= minor || r.Lo == "go1.0" {
				return r, true
			}
		}
		return GoDep{}, false
	case path == goPflag:
		v, ok := p.requirement(file, goPflag)
		if !ok {
			return GoDep{}, false
		}
		audited := false
		for _, a := range goPflagAudited {
			audited = audited || a == v
		}
		if !audited {
			return GoDep{}, false
		}
		for _, r := range rows {
			if goSemverCompare(v, r.Lo) >= 0 && goSemverCompare(v, r.Hi) <= 0 {
				return r, true
			}
		}
		return GoDep{}, false
	}
	return rows[len(rows)-1], true
}

// goDirectiveMinor returns the minor release of the go directive of
// file's module (its go.mod), false when there is none.
func (p *goPass) goDirectiveMinor(file string) (int, bool) {
	base, _ := goModuleAt(file, p)
	name := "go.mod"
	if base != "." && base != "" {
		name = base + "/go.mod"
	}
	data, ok := p.in.Sources[name]
	if !ok {
		return 0, false
	}
	return goGoMinor(parseGoMod(string(data)).goDirective)
}

// paramKind returns the kind of the i-th parameter of a row ('v', 'i' or
// 'f'; a variadic last parameter covers every later argument).
func (d GoDep) paramKind(i int) byte {
	ps := strings.TrimSuffix(d.Params, "+")
	if i < len(ps) {
		return ps[i]
	}
	if strings.HasSuffix(d.Params, "+") && len(ps) > 0 {
		return ps[len(ps)-1]
	}
	return 'v'
}
