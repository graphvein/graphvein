package calls

// Map has a type parameter of its own (Go 1.27).
func (b *Box[T]) Map[R any](f func(T) R) *Box[R] { return &Box[R]{V: f(b.V)} }

func Mapped(b *Box[A]) {
	b.Map[B](func(A) B { return B{} }).Get()
	b.Map(func(A) B { return B{} }).Get()
}

func Beyond(a A) { a.Run() }

type Flash struct{ text string }

func (f *Flash) set(text string) { f.text = text }

// Error has a type parameter that is a union, and one of its body's calls.
func (f *Flash) Error[T string | []byte](text T) { f.set(string(text)) }

// Pair has two, on several lines.
func (f *Flash) Pair[
	K comparable,
	V any,
](k K, v V) {
	f.Error("pair")
}

// Hide has a type parameter named like a package type: x is no A.
func (f *Flash) Hide[A interface{ Run() }](x A) { x.Run() }

func Save(f *Flash) {
	f.Error("not saved")
	f.Error([]byte("not saved"))
	f.Pair[string, int]("a", 1)
}
