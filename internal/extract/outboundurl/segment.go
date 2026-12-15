package outboundurl

// Segment kinds of an evaluated URL (the bounded evaluators of rows
// OB-GO4 and OB-RS5).
const (
	SegLiteral = iota
	// SegHole is a value the evaluator does not give (a format argument,
	// a parameter inside the path): {} in the path.
	SegHole
	// SegEnv is an environment read (rows OB-E3, OB-E4).
	SegEnv
	// SegOther is an expression the evaluator does not read; Text is its
	// spelling (a base expression when it leads the URL).
	SegOther
)

// Segment is one piece of an evaluated URL.
type Segment struct {
	Kind int
	Text string
	// Env, Def and HasDef describe an environment read; Form is its row
	// form (outbound.EnvGoGetenv, outbound.EnvGoLookupEnv,
	// outbound.EnvRustVar, outbound.EnvRustMacro).
	Env    string
	Def    string
	HasDef bool
	Form   string
}
