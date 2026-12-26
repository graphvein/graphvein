// Package dot reads names through a dot import.
package dot

import . "example.test/calls/sub"

func Use(s Store) {
	s.Load()
	Open().Load()
	Default.Part.Work()
	Open()
}
