package tableaccess

// AssumptionText is one environment assumption of the code-to-table
// contract as the schema API's catalogue serves it (GET
// /api/v0/schema/assumptions): Text is the entry of
// docs/extract/table-access.md "Assumptions" as written there
// (TestAssumptionTexts checks it against the document); Title is a short
// name for the catalogue, which the document does not give.
type AssumptionText struct {
	ID, Title, Text string
}

// AssumptionTexts lists Assumptions in their order, with their texts, so
// the impact panel and the Assumptions tab can show what an inferred edge's
// `assumes` id means instead of a bare code (T019b part 2).
var AssumptionTexts = []AssumptionText{
	{ID: "TA-V1", Title: "SQL runs against the schema source", Text: "This SQL runs against the database that the project's schema describes."},
	{ID: "TA-V2", Title: "Model names its table", Text: "The model uses the table name that the code or the library's naming rule gives it, and the app doesn't change that name while it runs."},
	{ID: "TA-V3a", Title: "Prisma receiver", Text: "This object is a Prisma client, judging by the calls made on it."},
	{ID: "TA-V3b", Title: "Drizzle receiver", Text: "This object is a Drizzle database or transaction, judging by the calls made on it."},
	{ID: "TA-V3c", Title: "SQLAlchemy receiver", Text: "This object is a SQLAlchemy session or connection, as its name suggests."},
	{ID: "TA-V4", Title: "Postgres SQL semantics", Text: "Names in this SQL follow PostgreSQL's defaults: the schema public, and lower case unless quoted."},
	{ID: "TA-V5", Title: "Return annotation", Text: "The function returns an object of the class that its return annotation names."},
	{ID: "TA-V6", Title: "Client handed on", Text: "This object is the Prisma client that other code of the same package imports from the package that makes it."},
}
