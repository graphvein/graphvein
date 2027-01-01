package parse

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
)

// A packed tree is a detached tree without what its source gives: no text
// and no lines. Reading one back costs a small part of parsing the file, and
// it takes less room than the source (ADR 0155, "Trees of the run").
//
// It is a list of names, a list of the token lists, and one record for each
// node in document order: kind, field, token list, number of children, start
// counted from the end of the node before, and length. All numbers are
// varints, and the whole is deflated.

var packers = sync.Pool{New: func() any {
	w, _ := flate.NewWriter(io.Discard, flate.BestSpeed)
	return w
}}

// Pack packs a tree. Trees with ErrorSpans (Angular) are not packed: nil.
func Pack(root *Node) []byte {
	if root == nil || root.ErrorSpans != nil {
		return nil
	}
	var names, lists, nodes []byte
	known, lists0 := map[string]uint64{}, map[string]uint64{"": 0}
	name := func(s string) uint64 {
		id, ok := known[s]
		if !ok {
			id = uint64(len(known))
			known[s] = id
			names = binary.AppendUvarint(names, uint64(len(s)))
			names = append(names, s...)
		}
		return id
	}
	name("")
	var key []byte
	last := uint32(0)
	fits := true
	var visit func(n *Node, field string)
	visit = func(n *Node, field string) {
		key = key[:0]
		for _, t := range n.Tokens {
			key = binary.AppendUvarint(key, name(t))
		}
		tokens, ok := lists0[string(key)]
		if !ok {
			tokens = uint64(len(lists0))
			lists0[string(key)] = tokens
			lists = binary.AppendUvarint(lists, uint64(len(n.Tokens)))
			lists = append(lists, key...)
		}
		nodes = binary.AppendUvarint(nodes, name(n.Kind))
		nodes = binary.AppendUvarint(nodes, name(field))
		nodes = binary.AppendUvarint(nodes, tokens)
		nodes = binary.AppendUvarint(nodes, uint64(len(n.Children)))
		nodes = binary.AppendVarint(nodes, int64(n.Start)-int64(last))
		nodes = binary.AppendVarint(nodes, int64(n.End)-int64(n.Start))
		last = n.Start
		for _, c := range n.Children {
			of := ""
			for f, x := range n.Fields {
				if x == c {
					if of != "" {
						fits = false
					}
					of = f
				}
			}
			visit(c, of)
		}
		last = n.End
	}
	visit(root, "")
	if !fits {
		return nil
	}
	var out bytes.Buffer
	w := packers.Get().(*flate.Writer)
	defer packers.Put(w)
	w.Reset(&out)
	var head []byte
	for _, n := range []int{len(known), len(lists0) - 1, countNodes(root)} {
		head = binary.AppendUvarint(head, uint64(n))
	}
	for _, part := range [][]byte{head, names, lists, nodes} {
		if _, err := w.Write(part); err != nil {
			return nil
		}
	}
	if w.Close() != nil {
		return nil
	}
	return out.Bytes()
}

func countNodes(n *Node) int {
	sum := 1
	for _, c := range n.Children {
		sum += countNodes(c)
	}
	return sum
}

var errPacked = errors.New("reading a packed tree: damaged")

// shared holds the names of kinds, fields and tokens, which every tree uses.
var shared = struct {
	sync.RWMutex
	names map[string]string
}{names: map[string]string{}}

func sharedName(b []byte) string {
	shared.RLock()
	s, ok := shared.names[string(b)]
	shared.RUnlock()
	if ok {
		return s
	}
	shared.Lock()
	defer shared.Unlock()
	s = strings.Clone(string(b))
	if len(shared.names) < 5000 {
		shared.names[s] = s
	}
	return s
}

// Unpack gives the tree that Pack was given; source is the text the file was
// parsed from. A node without named children's fields has no map.
func Unpack(packed, source []byte) (*Node, error) {
	r := flate.NewReader(bytes.NewReader(packed))
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	bad := false
	number := func() uint64 {
		if len(data) > 0 && data[0] < 0x80 {
			v := uint64(data[0])
			data = data[1:]
			return v
		}
		v, n := binary.Uvarint(data)
		if n <= 0 {
			bad = true
			return 0
		}
		data = data[n:]
		return v
	}
	signed := func() int64 {
		v := number()
		return int64(v>>1) ^ -int64(v&1)
	}
	nameCount, listCount, count := number(), number(), number()
	if bad || max(nameCount, listCount, count) > uint64(len(data)) {
		return nil, errPacked
	}
	names := make([]string, nameCount)
	for i := range names {
		n := number()
		if bad || n > uint64(len(data)) {
			return nil, errPacked
		}
		names[i] = sharedName(data[:n])
		data = data[n:]
	}
	lists := make([][]string, listCount+1)
	for i := 1; i < len(lists); i++ {
		n := number()
		if bad || n > uint64(len(data)) {
			return nil, errPacked
		}
		lists[i] = make([]string, n)
		for j := range lists[i] {
			at := number()
			if at >= nameCount {
				return nil, errPacked
			}
			lists[i][j] = names[at]
		}
	}
	text := string(source)
	lines := make([]uint32, 1, len(source)/32+1)
	for i := 0; ; {
		at := strings.IndexByte(text[i:], '\n')
		if at < 0 {
			break
		}
		i += at + 1
		lines = append(lines, uint32(i))
	}
	// Ends and starts are near the place before: look there first.
	near := 0
	place := func(at uint32) (uint32, uint32) {
		if at < lines[near] || near+8 < len(lines) && at >= lines[near+8] {
			i, found := slices.BinarySearch(lines, at)
			if !found {
				i--
			}
			near = i
		}
		for near+1 < len(lines) && at >= lines[near+1] {
			near++
		}
		return uint32(near), at - lines[near]
	}
	nodes := make([]Node, count)
	pointers := make([]*Node, count)
	used, next, last := 0, 0, int64(0)
	var read func() (*Node, uint64)
	read = func() (*Node, uint64) {
		if next >= len(nodes) {
			bad = true
			return nil, 0
		}
		n := &nodes[next]
		next++
		kind, field, tokens, children := number(), number(), number(), number()
		start := last + signed()
		end := start + signed()
		if bad || kind >= nameCount || field >= nameCount || tokens > listCount || children > uint64(len(nodes)-used) || start < 0 || end < start || end > 1<<32-1 {
			bad = true
			return nil, 0
		}
		n.Kind, n.Start, n.End = names[kind], uint32(start), uint32(end)
		n.Row, n.Column = place(n.Start)
		if n.End <= uint32(len(text)) {
			n.Text = text[n.Start:n.End]
		}
		n.Tokens = lists[tokens]
		last = start
		if children > 0 {
			n.Children = pointers[used : used+int(children) : used+int(children)]
			used += int(children)
			for i := range n.Children {
				c, f := read()
				if bad {
					return nil, 0
				}
				n.Children[i] = c
				if f != 0 {
					if n.Fields == nil {
						n.Fields = make(map[string]*Node, 2)
					}
					n.Fields[names[f]] = c
				}
			}
		}
		n.EndRow, n.EndColumn = place(n.End)
		last = end
		return n, field
	}
	root, _ := read()
	if bad || next != len(nodes) {
		return nil, errPacked
	}
	return root, nil
}
