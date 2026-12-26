package changes

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Page limits of Items (ADR 0056).
const (
	DefaultLimit = 100
	MaxLimit     = 500
)

// Filter selects items. Empty fields select everything; test-scope items
// are left out unless IncludeTests is set (G7), and counted in Hidden.
type Filter struct {
	Group, Change, Cause, Kind string
	// Q matches a substring of the identity or the name.
	Q            string
	IncludeTests bool
	// Service names the service filter for the cursor; File keeps the
	// items with a side in a file it accepts, and every item without a
	// file (nil: no filter).
	Service string
	File    func(file string) bool
	// Raw adds both stored payloads to every item.
	Raw bool
}

func (f Filter) key() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{f.Group, f.Change, f.Cause, f.Kind, f.Q, fmt.Sprint(f.IncludeTests), f.Service}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

func (f Filter) match(it *Item) bool {
	return (f.Group == "" || it.Group == f.Group) && (f.Change == "" || it.Change == f.Change) &&
		(f.Cause == "" || it.Cause != nil && *it.Cause == f.Cause) && (f.Kind == "" || it.Kind == f.Kind) &&
		(f.Q == "" || strings.Contains(it.Identity, f.Q) || strings.Contains(it.Name, f.Q)) &&
		(f.File == nil || inFile(it, f.File))
}

// inFile reports that a side of it is in a file keep accepts, or that it
// has no file: a move between two services belongs to both.
func inFile(it *Item, keep func(string) bool) bool {
	known := false
	for _, s := range []*State{it.Before, it.After} {
		if s != nil && s.File != "" {
			known = true
			if keep(s.File) {
				return true
			}
		}
	}
	return !known
}

// FilesOf calls f with the distinct files of each item's sides.
func (c *Comparison) FilesOf(f func(files []string)) {
	for i := range c.items {
		var files []string
		for _, s := range []*State{c.items[i].Before, c.items[i].After} {
			if s != nil && s.File != "" && (len(files) == 0 || files[0] != s.File) {
				files = append(files, s.File)
			}
		}
		f(files)
	}
}

// SummaryOf is the summary with the items of keep's files only: the total
// and each group's items, changes, causes, kinds and hidden tests. Moves,
// other changes and context are counted per record, not per item, and
// stay the whole comparison's.
func (c *Comparison) SummaryOf(keep func(file string) bool) Summary {
	out := c.Summary
	out.Total = 0
	out.Groups = make([]GroupCount, len(c.Summary.Groups))
	at := map[string]int{}
	for i, g := range c.Summary.Groups {
		at[g.Group] = i
		g.Items, g.HiddenTests = 0, 0
		g.Changes, g.Causes, g.Kinds = map[string]int{}, map[string]int{}, map[string]int{}
		out.Groups[i] = g
	}
	for i := range c.items {
		it := &c.items[i]
		if !inFile(it, keep) {
			continue
		}
		out.Total++
		g := &out.Groups[at[it.Group]]
		g.Items++
		g.Changes[it.Change]++
		if it.Cause != nil {
			g.Causes[*it.Cause]++
		}
		g.Kinds[it.Kind]++
		if it.Test {
			g.HiddenTests++
		}
	}
	return out
}

// Page is one request's position: an opaque cursor from the previous page
// (empty for the first) and a limit (0 = DefaultLimit).
type Page struct {
	Cursor string
	Limit  int
}

// ItemPage is one page of items.
type ItemPage struct {
	Items []Item `json:"items"`
	// Total counts the matching items, Hidden the matching test-scope
	// items left out (G7).
	Total  int     `json:"total"`
	Hidden int     `json:"hidden_tests"`
	Next   *string `json:"next_cursor"`
}

type cursor struct {
	C string `json:"c"`
	F string `json:"f"`
	O int    `json:"o"`
}

// Items returns one page of the comparison's items in their stable order.
// A cursor from another comparison or filter is refused with
// ErrCursorMismatch (G6).
func (c *Comparison) Items(f Filter, p Page) (ItemPage, error) {
	limit := p.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		return ItemPage{}, fmt.Errorf("limit %d is above the maximum %d", limit, MaxLimit)
	}
	offset := 0
	if p.Cursor != "" {
		data, err := base64.RawURLEncoding.DecodeString(p.Cursor)
		var cur cursor
		if err != nil || json.Unmarshal(data, &cur) != nil || cur.O < 0 {
			return ItemPage{}, ErrCursorInvalid
		}
		if cur.C != c.ID() || cur.F != f.key() {
			return ItemPage{}, ErrCursorMismatch
		}
		offset = cur.O
	}
	out := ItemPage{Items: []Item{}}
	for i := range c.items {
		it := &c.items[i]
		if !f.match(it) {
			continue
		}
		if it.Test && !f.IncludeTests {
			out.Hidden++
			continue
		}
		if out.Total >= offset && len(out.Items) < limit {
			out.Items = append(out.Items, c.present(it, f.Raw))
		}
		out.Total++
	}
	if offset+len(out.Items) < out.Total {
		data, _ := json.Marshal(cursor{C: c.ID(), F: f.key(), O: offset + len(out.Items)})
		next := base64.RawURLEncoding.EncodeToString(data)
		out.Next = &next
	}
	return out, nil
}

// Item returns one item by id ("<record>:<key>", or a node identity).
func (c *Comparison) Item(id string, raw bool) (Item, bool) {
	i, ok := c.byID[id]
	if !ok {
		return Item{}, false
	}
	return c.present(&c.items[i], raw), true
}

// AllItems returns every item, test scope included, in the stable order.
func (c *Comparison) AllItems() []Item {
	out := make([]Item, len(c.items))
	for i := range c.items {
		out[i] = c.present(&c.items[i], false)
	}
	return out
}

func (c *Comparison) present(it *Item, raw bool) Item {
	out := *it
	c.mu.Lock()
	r, ok := c.impacts[it.ID()]
	c.mu.Unlock()
	if ok {
		n := len(r.Paths)
		out.ImpactCount = &n
	}
	if raw && out.Raw == nil {
		r := it.raw
		out.Raw = &r
	}
	return out
}
