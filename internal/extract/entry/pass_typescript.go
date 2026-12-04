package entry

// TypeScriptTable is the claim contract for commander, yargs and the TypeScript MCP SDK
// (rows ECM-, EYA-, EMT-). It stays empty until that family's unit writes its public
// table and fills it in this file.
var TypeScriptTable = Table{Name: "typescript"}

// passTypeScript reads the cached TypeScript and JavaScript syntax and claims through b. Stub: it claims
// nothing, so no record is made.
func passTypeScript(in Input, b *Builder) error {
	return nil
}
