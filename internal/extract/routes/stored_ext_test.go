package routes_test

import (
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
)

// storedShape is the shape value a node holds, nil when it has none.
func storedShape(n contract.Node) any {
	v, _ := routeshape.Stored(n.Attributes)
	return v
}
