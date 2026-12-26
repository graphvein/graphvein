// Package lib is built from this folder or from a published version.
package lib

type Store struct{ Base }

type Base struct{}

func (Base) Ping() {}

func (*Store) Load() {}

func New() *Store { return &Store{} }

var Default = New()
