// Package checks runs benchmarks inside the program.
package checks

import "testing"

func Run() { testing.Benchmark(func(b *testing.B) {}) }
