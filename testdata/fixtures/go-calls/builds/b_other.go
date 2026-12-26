//go:build !linux

package builds

type handle struct{}

func (handle) Sync() {}

func open() Holder { return Holder{} }

var current = open()

func Elsewhere() { open().Close() }
