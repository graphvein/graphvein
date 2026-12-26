// Package dep is imported by the call cases.
package dep

// Load is called through the import, and hidden by local names.
func Load() {}

// Store has the method Load as well.
type Store struct{}

// Load is not dep.Load.
func (Store) Load() {}
