package clients

import (
	"slices"
	"testing"
)

// TestUnreadRewriteTexts names at most three places of an object and
// lists all of them beside the text (row AX-U1).
func TestUnreadRewriteTexts(t *testing.T) {
	places := []any{"a.js:1", "a.js:9", "b.js:2", "c.js:3", "d.js:4"}
	attrs := map[string]any{"assumes": []any{AssumeUnreadRewrite}, "unread_rewrites": []any{
		map[string]any{"object": "axios", "places": places},
		map[string]any{"object": "the axios instance created at a.js:2", "places": places[:1]},
	}}
	got := LinkAssumptions(attrs, "")
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if want := "the code at a.js:1, a.js:9, b.js:2 and 2 more, which Graphvein could not follow, does not change the address of requests made with axios"; got[0].Text != want || got[0].ID != AssumeUnreadRewrite || !slices.Equal(got[0].Places, stringValues(places)) {
		t.Errorf("%+v, want %q with every place", got[0], want)
	}
	if want := "the code at a.js:1, which Graphvein could not follow, does not change the address of requests made with the axios instance created at a.js:2"; got[1].Text != want || got[1].Places != nil {
		t.Errorf("%+v, want %q", got[1], want)
	}
}

// TestUnreadRewriteShort names the file the requests go through, whatever
// the object is (the approved short text of AX-V1).
func TestUnreadRewriteShort(t *testing.T) {
	for object, want := range map[string]string{
		"axios":                                "16 places Graphvein couldn't follow don't change where axios sends requests",
		"the wrapper object of src/request.ts": "16 places Graphvein couldn't follow don't change the address of requests sent through src/request.ts",
		"the axios instance created at src/instance.ts:4": "16 places Graphvein couldn't follow don't change the address of requests sent through src/instance.ts",
	} {
		if got := unreadRewriteShort(object, 16); got != want {
			t.Errorf("%s: %q, want %q", object, got, want)
		}
	}
	if got, want := unreadRewriteShort("the wrapper object of src/request.ts", 1), "1 place Graphvein couldn't follow doesn't change the address of requests sent through src/request.ts"; got != want {
		t.Errorf("one place: %q, want %q", got, want)
	}
}
