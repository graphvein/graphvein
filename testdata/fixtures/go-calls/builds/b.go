// Package builds holds declarations that not every build has.
package builds

type base struct{}

func (base) Close() {}

func (base) Open() {}

// Holder gets Close from base where the build has no Close of its own.
type Holder struct{ base }

type Plain struct{ handle }

func Promoted(h Holder, p Plain) {
	h.Close()
	h.Open()
	p.Sync()
}

// Variants uses names each build declares in its own way.
func Variants() {
	open().Close()
	current.Close()
	open()
}
