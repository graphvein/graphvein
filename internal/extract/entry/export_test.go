package entry

import "github.com/graphvein/graphvein/internal/contract"

// GoSemverCompareForTest exposes the version order to the external tests.
func GoSemverCompareForTest(a, b string) int { return goSemverCompare(a, b) }

// RefineForTest splits the records of a shipped run by those of a fact
// run as Link does (row EF-18).
func RefineForTest(shipped, fact *Builder) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	return refine(shipped, fact)
}

// TSAPITables exposes the TypeScript API tables (pass_typescript_api.go).
func TSAPITables() (map[string]tsAPIEntry, map[string]tsAPIEntry) { return tsAPIMembers, tsAPIExports }

// TSSelectForTest exposes version selection (GTS-34, GTS-35).
func TSSelectForTest(lib, declared string) (string, string) {
	v := tsSelect(lib, declared)
	return v.Status, v.Read
}

// SetTSTrace installs the TypeScript pass's trace hook (nil removes it).
func SetTSTrace(f func(string)) { tsTrace = f }

// TSBuiltinRows exposes the rows of closed list 3b (pass_typescript_shape.go).
func TSBuiltinRows() []string { return tsBuiltinRows }

// GoRangeSwitchAudit returns the forms and dispositions of the range and
// switch audit (T126 class 3b).
func GoRangeSwitchAudit() [][2]string {
	var out [][2]string
	for _, f := range goRangeSwitchAudit {
		out = append(out, [2]string{f.form, f.disposition})
	}
	return out
}

// UnreadRegistrations runs row EF-19 on one held and one unread
// registration.
func UnreadRegistrations(nodes []contract.Node, file string, held, unread contract.Span) []contract.Diagnostic {
	return registrationSet{regs: []registration{{file: file, transport: regCommand, library: "cobra", span: held}, {file: file, transport: regCommand, library: "cobra", span: unread}}}.unread(nodes, nil)
}

// SetGoStepHook installs the Go pass's step hook (nil removes it).
func SetGoStepHook(f func()) { goStepHook = f }
