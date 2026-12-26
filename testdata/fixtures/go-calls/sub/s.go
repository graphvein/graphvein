package sub

type Store struct {
	Part Part
	secretly
}

type Part struct{}

func (Part) Work() {}

type secretly struct{}

func (secretly) Shown() {}

func (Store) Load() {}

func (Store) secret() {}

func Open() *Store { return &Store{} }

func Make[T any]() Store { return Store{} }

var Default = Open()

// Hidden calls the promoted Shown; in the test build Store has its own.
func Hidden(s Store) {
	s.Shown()
	s.secret()
}
