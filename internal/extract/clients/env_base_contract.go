package clients

// EnvBaseRows are the rows of the client env-base forms table
// (docs/extract/clients.md, "Client env-base forms (T086)") in table
// order; EB-D is the single default branch and comes last. Every branch
// that decides one of these rows reports it through envBaseTag, so
// TestEBContract can check that the code, the table and the fixture stay
// 1:1.
var EnvBaseRows = []string{"EB-2", "EB-3", "EB-4", "EB-R1", "EB-D"}

var envBaseTagHook func(row string)

// SetEnvBaseTagHook installs (or, with nil, removes) the hook every
// env-base form branch reports its row to. Tests only; linking is
// single-threaded.
func SetEnvBaseTagHook(hook func(row string)) {
	envBaseTagHook = hook
}

func envBaseTag(row string) {
	if envBaseTagHook != nil {
		envBaseTagHook(row)
	}
}

// envChain reports whether e, a `??` or `||` binary expression, is row
// EB-2's chain: three or more operands
// joined by one operator (any association), every operand but the last an
// environment member and the last a literal fallback CP-5 admits. Any
// other chain is refused (row EB-D).
func envChain(e expr) bool {
	operands := chainOperands(e, e.Operator(), nil)
	if len(operands) < 3 {
		return false
	}
	last := operands[len(operands)-1]
	for _, o := range operands[:len(operands)-1] {
		if !envMember(o) {
			envBaseTag("EB-D")
			return false
		}
	}
	if last.Kind != "literal" || !loopbackOrEmptyFallback(last.Name) {
		// A non-literal last operand can be unset too; an external
		// fallback may leave for another server; a path fallback prefixes
		// the path only when every variable is unset (T086 Revision 1).
		envBaseTag("EB-D")
		return false
	}
	envBaseTag("EB-2")
	return true
}

// chainOperands flattens nested binary expressions of one operator, left
// to right; parentheses are already transparent in the URL syntax. An
// operand joined by another operator stays whole, so a mixed chain has an
// operand that is no environment member.
func chainOperands(e expr, operator string, out []expr) []expr {
	if e.Kind == "binary_expression" && e.Operator() == operator && len(e.Parts()) == 2 {
		out = chainOperands(e.Parts()[0], operator, out)
		return chainOperands(e.Parts()[1], operator, out)
	}
	return append(out, e)
}

// envReplace reports whether e is row EB-3's `X.replace(R, "")`: X an
// environment member with a literal fallback (CP-5's two-operand form or
// an EB-2 chain), R a trailing-slash regex literal. A bare member X is
// refused: `X?.replace` gives undefined for an unset variable and the
// cached syntax does not keep the optional chain.
func envReplace(e expr) bool {
	if e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Object == nil {
		return false
	}
	receiver := *e.Object.Object
	if receiver.Kind != "binary_expression" || receiver.Operator() != "??" && receiver.Operator() != "||" {
		return false
	}
	if e.Object.Name != "replace" || len(e.Args) != 2 || !trailingSlashPattern(e.Args[0]) || e.Args[1].Kind != "literal" || e.Args[1].Name != "" {
		envBaseTag("EB-D")
		return false
	}
	if !envBase(receiver) {
		return false
	}
	envBaseTag("EB-3")
	return true
}

// trailingSlashPattern reports whether e is the regex literal /\/$/ or
// /\/+$/, without flags or with the g flag (which changes nothing for an
// end-anchored pattern). The URL syntax keeps a regex's spelling in Name;
// other syntax keeps it in Text.
func trailingSlashPattern(e expr) bool {
	if e.Kind != "regex" {
		return false
	}
	spelling := e.Name
	if spelling == "" {
		spelling = e.Text
	}
	switch spelling {
	case `/\/$/`, `/\/$/g`, `/\/+$/`, `/\/+$/g`:
		return true
	}
	return false
}

// newEnvForm reports whether e is base-shaped only through rows EB-2 or
// EB-3 (not row CP-5's two-operand form or a bare member), the
// initializers row EB-4 reads through a function-local const.
func newEnvForm(e expr) bool {
	switch e.Kind {
	case "binary_expression":
		return (e.Operator() == "??" || e.Operator() == "||") && len(e.Parts()) == 2 && envChain(e)
	case "call_expression":
		return envReplace(e)
	}
	return false
}
