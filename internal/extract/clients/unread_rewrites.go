package clients

import (
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
)

// Places the axios and wrapper object rows could not follow (row AX-U1 of
// docs/extract/clients.md). An axios object or a wrapper object that
// reaches code the tracking cannot read, or an interceptor whose body the
// audit cannot read, may have its requests' address changed there, and may
// not. Its calls keep their URL and their links, as inferred links that name
// every such place. A place whose text writes the address is no such place:
// it refuses the object's calls (rows AX-G1, WO-R2).

// AssumeUnreadRewrite is the id of the assumption (text approved by the
// developer on 2026-12-23).
const AssumeUnreadRewrite = "AX-V1"

// unreadRewriteAdjudicated counts the axios objects on which the assumption
// was checked, each with its places: it held for all 21, in 18 public
// projects. Links that share an object are one observation of it. Of the 60
// links read, 59 were right; the other runs only in a build with a flag,
// which the assumption says nothing about (docs/known-gaps.md).
const unreadRewriteAdjudicated = 21

// UnreadRewriteBand is the confidence of a link under AssumeUnreadRewrite.
func UnreadRewriteBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "AX-U1", Set: AssumeUnreadRewrite, Adjudicated: unreadRewriteAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// unreadPlaces are the places (file:line) where one object is not
// followed.
type unreadPlaces struct {
	object string
	sites  []string
}

func sortedSet(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// unreadOf are the places a call rests on: its axios object's, and those of
// the wrapper object it goes through.
func (r *resolver) unreadOf(q request) []unreadPlaces {
	out := append([]unreadPlaces(nil), q.unread...)
	if q.library == "axios" {
		if places := r.axiosReadingOf(q.object).places; len(places) > 0 {
			name := "axios"
			if key := objectKey(q.object); key != defaultOrigin {
				name = "the axios instance created at " + r.originSite(key)
			}
			out = append(out, unreadPlaces{object: name, sites: places})
		}
	}
	return out
}

// originSite is the file:line of an object key `file:offset`.
func (r *resolver) originSite(key string) string {
	i := strings.LastIndexByte(key, ':')
	if i < 0 {
		return key
	}
	at, err := strconv.Atoi(key[i+1:])
	src := r.source(key[:i]).src
	if err != nil || at > len(src) {
		return key[:i]
	}
	return siteAt(key[:i], src, at)
}

// markUnreadRewrites puts the assumption on a linked call and lowers its
// links to the band.
func markUnreadRewrites(attrs map[string]any, places []unreadPlaces, edges []contract.Edge) {
	if len(places) == 0 || len(edges) == 0 {
		return
	}
	woTag("AX-U1")
	var list []map[string]any
	for _, p := range places {
		list = append(list, map[string]any{"object": p.object, "places": p.sites})
	}
	attrs["unread_rewrites"] = list
	band := UnreadRewriteBand()
	for i := range edges {
		if edges[i].Confidence > band {
			edges[i].Confidence = band
		}
	}
}

// unreadRewriteAssumes adds the assumption's id to the call's assumes.
func unreadRewriteAssumes(attrs map[string]any) {
	if len(objectList(attrs["unread_rewrites"])) == 0 {
		return
	}
	assumes, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), assumes...), AssumeUnreadRewrite)
}

// UnreadRewriteTexts are the shown texts of a call's AssumeUnreadRewrite,
// one per object. The text names at most three places; the call's
// unread_rewrites and the assumption's Places hold all of them.
func UnreadRewriteTexts(attrs map[string]any) []LinkAssumption {
	var out []LinkAssumption
	for _, p := range objectList(attrs["unread_rewrites"]) {
		object, _ := p["object"].(string)
		sites := stringValues(p["places"])
		if object == "" || len(sites) == 0 {
			continue
		}
		out = append(out, LinkAssumption{ID: AssumeUnreadRewrite, Places: entry.AllPlaces(sites), Short: unreadRewriteShort(object, len(sites)),
			Text: "the code at " + entry.PlacesText(sites) + ", which Graphvein could not follow, does not change the address of requests made with " + object})
	}
	return out
}

// unreadRewriteShort is the short text of AX-V1 for n places.
func unreadRewriteShort(object string, n int) string {
	what := "don't change"
	places := strconv.Itoa(n) + " places"
	if n == 1 {
		places, what = "1 place", "doesn't change"
	}
	if object == "axios" {
		return places + " Graphvein couldn't follow " + what + " where axios sends requests"
	}
	if at, ok := strings.CutPrefix(object, "the axios instance created at "); ok {
		if i := strings.LastIndexByte(at, ':'); i > 0 {
			at = at[:i]
		}
		object = at
	}
	object = strings.TrimPrefix(object, "the wrapper object of ")
	return places + " Graphvein couldn't follow " + what + " the address of requests sent through " + object
}
