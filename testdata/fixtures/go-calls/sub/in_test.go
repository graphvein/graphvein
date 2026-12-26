package sub

import "testing"

func (Store) Shown() {}

func fresh() Store { return Store{} }

func Fresh() Store { return Store{} }

func TestInside(t *testing.T) {
	fresh().Shown()
	fresh().Load()
	Open().secret()
	t.Run("a", func(t *testing.T) { Default.Load() })
}
