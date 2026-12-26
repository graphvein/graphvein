package clients

import (
	"math"

	"github.com/graphvein/graphvein/internal/parse"
)

// packedSyntax is a syntax tree in about a tenth of its memory: the parts of
// parse.Node that value_tree.go reads (kind, extent, text, children, fields
// and tokens), in document order. nodes is nil for a file that was not read.
type packedSyntax struct {
	src    string
	broken bool
	nodes  []packedNode
	tokens []uint16
}

type packedNode struct {
	start, end       uint32
	children, tokens uint32
	kind             uint16
	// field is 1 + the id of the field of the parent that names the node, 0
	// for none.
	field uint16
}

// nameTable numbers the kinds, fields and tokens of the grammars.
type nameTable struct {
	ids  map[string]uint16
	list []string
}

func (n *nameTable) id(s string) (uint16, bool) {
	id, ok := n.ids[s]
	if !ok {
		if len(n.list) >= math.MaxUint16-1 {
			return 0, false
		}
		id = uint16(len(n.list))
		n.ids[s], n.list = id, append(n.list, s)
	}
	return id, true
}

// pack fills p from a tree of p.src; false when the tree has a form the
// packed one cannot hold.
func (p *packedSyntax) pack(root *parse.Node, names *nameTable) bool {
	ok := true
	id := func(s string) uint16 {
		n, fits := names.id(s)
		ok = ok && fits
		return n
	}
	var visit func(n *parse.Node, field uint16)
	visit = func(n *parse.Node, field uint16) {
		if int(n.End) > len(p.src) || n.Start > n.End || n.Text != p.src[n.Start:n.End] {
			ok = false
			return
		}
		p.nodes = append(p.nodes, packedNode{start: n.Start, end: n.End, children: uint32(len(n.Children)), tokens: uint32(len(n.Tokens)), kind: id(n.Kind), field: field})
		for _, t := range n.Tokens {
			p.tokens = append(p.tokens, id(t))
		}
		fields := map[*parse.Node]string{}
		for name, c := range n.Fields {
			fields[c] = name
		}
		named := 0
		for _, c := range n.Children {
			f := uint16(0)
			if name, has := fields[c]; has {
				named++
				f = id(name) + 1
			}
			visit(c, f)
		}
		ok = ok && named == len(n.Fields)
	}
	visit(root, 0)
	if !ok {
		p.nodes, p.tokens = nil, nil
	}
	return ok
}

// unpack builds the tree again. Rows and columns are not kept.
func (p *packedSyntax) unpack(names *nameTable) *parse.Node {
	at, token := 0, 0
	var read func(parent *parse.Node) *parse.Node
	read = func(parent *parse.Node) *parse.Node {
		k := p.nodes[at]
		at++
		n := &parse.Node{Kind: names.list[k.kind], Text: p.src[k.start:k.end], Start: k.start, End: k.end, Fields: map[string]*parse.Node{}}
		for range k.tokens {
			n.Tokens = append(n.Tokens, names.list[p.tokens[token]])
			token++
		}
		if k.field > 0 {
			parent.Fields[names.list[k.field-1]] = n
		}
		for range k.children {
			n.Children = append(n.Children, read(n))
		}
		return n
	}
	return read(nil)
}
