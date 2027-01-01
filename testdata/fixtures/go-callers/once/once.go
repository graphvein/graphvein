// Package once builds single values.
package once

import (
	"sync"
	lazy "sync"
)

type Manager struct{}

func (m *Manager) Stop()  {}
func (m *Manager) Start() {}

func newManager() *Manager { return &Manager{} }

func pair() (*Manager, error) { return nil, nil }

// GS-T7: what the argument returns.
var GetManager = sync.OnceValue(func() *Manager { return newManager() })
var byName = sync.OnceValue(newManager)
var typed = lazy.OnceValue[*Manager](newManager)
var both = sync.OnceValues(pair)

type fake struct{}

func (fake) OnceValue(f func() *Manager) func() *other { return nil }

type other struct{}

func (*other) Stop() {}

func Use() {
	GetManager().Stop()
	byName().Start()
	typed().Stop()
	m, _ := both()
	m.Start()
	local := sync.OnceValue(newManager)
	local().Stop()
	{
		sync := fake{}
		f := sync.OnceValue(newManager)
		f().Stop() // other.Stop: a variable named sync
	}
}
