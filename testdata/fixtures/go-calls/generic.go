package calls

import "example.test/calls/sub"

type Box[T any] struct {
	V    T
	Next *Box[T]
	List []T
	A    A
}

func (b *Box[T]) Get() T { return b.V }

func (b *Box[A]) Own(x A) {
	any(x).(Runner).Run()
	b.V = x
	b.A.Run()
}

func NewBox[T any](v T) *Box[T] { return &Box[T]{V: v} }

func Param[A Runner, C interface{ B }](x A, y C, z []A) {
	x.Run()
	any(y).(Runner).Run()
	z[0].Run()
}

func FieldOf(b Box[A], c Box[B]) {
	b.V.Run()
	x := b.Get()
	x.Run()
	b.List[0].Run()
	c.V.Only()
}

type Set[K comparable, V any] struct {
	Box[V]
	m map[K]B
}

func (Set[K, V]) Len() int { return 0 }

func Instances(s Set[string, A], k []Set[int, B]) {
	s.Len()
	s.Next.Get()
	s.Next.Next.A.Run()
	s.m["a"].Only()
	k[0].Len()
}

func Explicit(b *Box[A]) {
	NewBox[int](1).Get()
	NewBox(1).A.Run()
	NewBox[int](1)
	sub.Make[int]().Load()
	sub.Make[int]()
}

type (
	Pair[A any] struct{ Left, Right A }
	// Behind names the package's A and Pair, not Pair's parameter.
	Behind struct {
		one A
		Pair[int]
		Last
	}
	Last struct{ B }
)

func (Pair[A]) Swap() {}

func Group(a Behind) {
	a.one.Run()
	a.Swap()
	a.Only()
	a.Last.Run()
}

func Two[K, V any](k K, v ...V) *Box[V] { return &Box[V]{} }

func Several() {
	Two[int, B](1).Get()
	Two[int, B](1)
	Two[int](1, 2)
}

type C struct{}

func (C) Run() {}

// Keeps names its type parameter like the package's A in every place.
type Keeps[A Runner] struct {
	one  A
	many []A
}

func (k *Keeps[A]) One() A { return k.one }

func (k Keeps[A]) Both() (A, []A) { return k.one, k.many }

func (k Keeps[A]) Inside(x A, more ...A) {
	x.Run()
	more[0].Run()
	k.one.Run()
	var y A
	y.Run()
	for _, z := range k.many {
		z.Run()
	}
	func(w A) { w.Run() }(x)
	{
		type A = C
		var again A
		again.Run()
	}
}

type ListOf[A any] = []A

func Given[A any]() (a A) { return }

func Kept(k *Keeps[B], l ListOf[B]) {
	k.One().Run()
	k.one.Run()
	a, b := k.Both()
	a.Run()
	b[0].Run()
	l[0].Run()
	Given[B]().Run()
}

// Core indexes a value whose type is a type parameter with one type.
func Core[L interface{ []B }](x L) { x[0].Run() }
