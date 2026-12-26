package one

type T struct{}

func (T) Run() {}

func New() T { return T{} }
