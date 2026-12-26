package entry

import "testing"

func TestPlacesText(t *testing.T) {
	all := []string{"a.js:1", "b.js:2", "c.js:3", "d.js:4", "e.js:5"}
	for n, want := range []string{"", "a.js:1", "a.js:1, b.js:2", "a.js:1, b.js:2, c.js:3", "a.js:1, b.js:2, c.js:3 and 1 more", "a.js:1, b.js:2, c.js:3 and 2 more"} {
		if got := PlacesText(all[:n]); got != want {
			t.Errorf("%d places: %q, want %q", n, got, want)
		}
		if got := len(AllPlaces(all[:n])); got != 0 && n <= 3 || n > 3 && got != n {
			t.Errorf("%d places: %d listed beside the text", n, got)
		}
	}
}
