package entry

// PythonTable is the claim contract for click, typer, the Python MCP SDK and fastmcp
// (rows ECK-, ETY-, EMC-, EMF-). It stays empty until that family's unit writes its public
// table and fills it in this file.
var PythonTable = Table{Name: "python"}

// passPython reads the cached Python syntax and claims through b. Stub: it claims
// nothing, so no record is made.
func passPython(in Input, b *Builder) error {
	return nil
}
