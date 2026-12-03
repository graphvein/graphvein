package entry

// RustTable is the claim contract for clap and rmcp
// (rows ECL-, EMR-). It stays empty until that family's unit writes its public
// table and fills it in this file.
var RustTable = Table{Name: "rust"}

// passRust reads the cached Rust syntax and claims through b. Stub: it claims
// nothing, so no record is made.
func passRust(in Input, b *Builder) error {
	return nil
}
