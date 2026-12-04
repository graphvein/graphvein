package entry

// GoTable is the claim contract for cobra and the Go MCP SDKs
// (rows ECB-, EMG-). It stays empty until that family's unit writes its public
// table and fills it in this file.
var GoTable = Table{Name: "go"}

// passGo reads the cached Go syntax and claims through b. Stub: it claims
// nothing, so no record is made.
func passGo(in Input, b *Builder) error {
	return nil
}
