// Package shared holds a store whose pointer comes from a type assertion.
package shared

// Total is a count.
type Total struct{ N int }

// Fill sets the numbers of a map.
func Fill(values map[string]any) {
	for _, v := range values {
		if p, ok := v.(*int); ok {
			*p = one()
		}
	}
}

func one() (n int) { return 1 }
