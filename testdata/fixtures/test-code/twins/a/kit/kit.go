package kit

import "testing"

// Bench is used by the tests and by the program.
func Bench() { testing.Benchmark(func(b *testing.B) {}) }
