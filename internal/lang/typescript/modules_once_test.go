package typescript

import "testing"

// TestModuleResolverOnce: what linkers share is worked out once for each key.
func TestModuleResolverOnce(t *testing.T) {
	type key struct{ of string }
	r, calls := NewModuleResolver(map[string]Facts{}, nil), 0
	make := func() any { calls++; return &calls }
	if r.Once(key{"a"}, make) != r.Once(key{"a"}, make) || calls != 1 {
		t.Errorf("made %d times for one key", calls)
	}
	if r.Once(key{"b"}, make); calls != 2 {
		t.Errorf("made %d times for two keys", calls)
	}
}
