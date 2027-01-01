package routes

// ExpressFactoryRow is one row of the express-router-factories claim table
// (docs/extract/routes.md, "Router factories (T127)"). Forms are phrases
// the row's text must name; Tags are the outcome and refusal tags the code
// reports for the row through efTag; Cases are the fixture cases
// (testdata/fixtures/express-factories/README.md) that exercise it.
// TestExpressFactoryContract keeps the table, the document, the code and
// the fixture 1:1.
type ExpressFactoryRow struct {
	ID    string
	Forms []string
	Tags  []string
	Cases []string
}

// ExpressFactoryContract lists the rows in document order.
var ExpressFactoryContract = []ExpressFactoryRow{
	{"EF-1", []string{"ends with a `return` statement", "one and the same app or router", "CJ-E1..CJ-E3", "does not end with a `return`", "returns of different objects", "assigns a member that Express reads or calls"},
		[]string{"EF-1/no-final-return", "EF-1/returns", "EF-1/replaced-member"}, []string{"F1", "F2", "F3", "R4", "R5", "R6"}},
	{"EF-2", []string{"a call `F(...)`", "neither async nor a generator", "a generator F", "an async F", "throw at `use`"},
		[]string{"EF-2/call", "EF-2/async", "EF-2/generator"}, []string{"F3", "F4", "F6", "F8", "R1", "R2"}},
	{"EF-3", []string{"`await F(...)`", "async or not", "an async generator"},
		[]string{"EF-3/await", "EF-3/async-generator"}, []string{"F1", "F2", "F3", "R3"}},
	{"EF-4", []string{"F's own body", "branch, loop, `try` or short-circuit operator", "nested in the body", "after a `return` or `throw`"},
		[]string{"EF-4/conditional", "EF-4/unconditional"}, []string{"F1", "F4", "F5", "F6"}},
	{"EF-5", []string{"outside F's body", "`const r = F(); r.get(...)`", "an object of its own", "in a test file"},
		[]string{"EF-5/instance"}, []string{"F7"}},
	{"D", []string{"every other form"}, nil, nil},
}

// efTagHook receives the row tags the code reports (nil outside tests).
var efTagHook func(tag string)

func efTag(tag string) {
	if efTagHook != nil {
		efTagHook(tag)
	}
}
