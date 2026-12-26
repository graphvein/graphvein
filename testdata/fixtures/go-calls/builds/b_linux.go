package builds

type handle struct{}

func (handle) Sync() {}

type file struct{}

func (file) Close() {}

func open() file { return file{} }

var current = open()

func OnLinux(h handle) {
	open().Close()
	current.Close()
	h.Sync()
}
