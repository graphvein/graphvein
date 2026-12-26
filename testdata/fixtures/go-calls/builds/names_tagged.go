//go:build tagged

package builds

var signal base

func (base) Reset() {}

func Tagged() { signal.Reset() }
