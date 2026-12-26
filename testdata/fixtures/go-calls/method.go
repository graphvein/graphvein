package calls

// Map has a type parameter of its own (Go 1.27).
func (b *Box[T]) Map[R any](f func(T) R) *Box[R] { return &Box[R]{V: f(b.V)} }

func Mapped(b *Box[A]) {
	b.Map[B](func(A) B { return B{} }).Get()
	b.Map(func(A) B { return B{} }).Get()
}

func Beyond(a A) { a.Run() }
