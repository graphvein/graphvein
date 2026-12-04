package entry

// DeclaredTable is the claim contract for declared dispatch functions of graphvein.yaml
// (rows EDD-). It stays empty until that family's unit writes its public
// table and fills it in this file.
var DeclaredTable = Table{Name: "declared"}

// passDeclared reads the declared dispatch functions and claims through b. Stub: it claims
// nothing, so no record is made.
func passDeclared(in Input, b *Builder) error {
	return nil
}
