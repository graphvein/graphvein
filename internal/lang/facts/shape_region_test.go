package facts

import "testing"

// TestShapeCanFollow reads which event may run after which from regions:
//
//	if (bad) { 0; return }   region 1, exits
//	lookup((err) => {        region 2, a nested function
//	  if (err) { 1; return } region 3, exits (the callback only)
//	  if (x) { 2 } else { 3 } regions 4 and 5
//	})
//	4
func TestShapeCanFollow(t *testing.T) {
	f := &ShapeFunction{Events: make([]ShapeEvent, 5), Regions: []ShapeRegion{
		{From: 0, To: 1, Exits: true},
		{From: 1, To: 4, Fn: true},
		{From: 1, To: 2, Exits: true},
		{From: 2, To: 3},
		{From: 3, To: 4, Else: 4},
	}}
	want := map[[2]int]bool{
		{0, 1}: false, {0, 4}: false, // the function returned
		{1, 2}: false, {1, 3}: false, {1, 4}: true, // the callback returned, the caller goes on
		{2, 3}: false, {2, 4}: true, // two branches
		{3, 4}: true,
	}
	for k, v := range want {
		if got := f.CanFollow(k[0], k[1]); got != v {
			t.Errorf("event %d after %d: %v, want %v", k[1], k[0], got, v)
		}
	}
}
