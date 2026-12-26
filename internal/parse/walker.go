package parse

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/graphvein/graphvein/internal/contract"
)

// The tree walker (ADR 0115). Reading a syntax tree through the grammar
// module's accessors takes about ten guest calls per node, and finding a
// node's n-th child or its field name walks the n-1 children before it, so a
// list of many thousand elements (a bundled script) took time quadratic in
// its length. The walker is a small WebAssembly module of our own that
// imports a grammar instance's memory and accessors, moves a tree cursor
// over the tree once and writes one fixed-size record per node into a
// buffer, so one guest call reads some two thousand nodes. The records hold
// what the accessors return, so the detached tree is the same.
//
// It is assembled here from the instruction list below instead of being
// embedded as a binary: no toolchain, nothing to verify against a source.

// walkerImports are the grammar module's exports the walker calls, in
// function index order.
var walkerImports = []struct {
	name  string
	wide  bool // returns i64 (a packed point) instead of i32
	empty bool // returns nothing
}{
	walkCurrentNode: {name: "tsw_tree_cursor_current_node"},
	walkTypePtr:     {name: "tsw_node_type_ptr"},
	walkStartByte:   {name: "tsw_node_start_byte"},
	walkEndByte:     {name: "tsw_node_end_byte"},
	walkStartPoint:  {name: "tsw_node_start_point", wide: true},
	walkEndPoint:    {name: "tsw_node_end_point", wide: true},
	walkFieldPtr:    {name: "tsw_tree_cursor_current_field_name_ptr"},
	walkIsNamed:     {name: "tsw_node_is_named"},
	walkIsMissing:   {name: "tsw_node_is_missing"},
	walkNodeDelete:  {name: "tsw_node_delete", empty: true},
	walkFirstChild:  {name: "tsw_tree_cursor_goto_first_child"},
	walkNextSibling: {name: "tsw_tree_cursor_goto_next_sibling"},
	walkParent:      {name: "tsw_tree_cursor_goto_parent"},
}

const (
	walkCurrentNode = iota
	walkTypePtr
	walkStartByte
	walkEndByte
	walkStartPoint
	walkEndPoint
	walkFieldPtr
	walkIsNamed
	walkIsMissing
	walkNodeDelete
	walkFirstChild
	walkNextSibling
	walkParent
)

// A record is walkRecord bytes, little endian: the kind name's address,
// start byte, end byte, start point and end point (each a 64-bit row<<32 |
// column), the field name's address (0 for none), the flags and the depth
// below the root.
const (
	walkRecord  = 40
	walkRecords = 2048
	walkNamed   = 1
	walkMissing = 2
)

// walkerModule assembles the walker:
//
//	(func (export "walk") (param $cursor i32) (param $out i32) (param $end i32) (result i32)
//
// writes records from the cursor's node on, in document order, until the
// tree or the buffer ends, and returns the address after the last record. The
// cursor and the global $depth keep the position between calls; the global
// $done is 1 once the root is finished. Unnamed nodes are written but not
// entered.
func walkerModule() []byte {
	const (
		i32, i64            = 0x7f, 0x7e
		block, loop, ifThen = 0x02, 0x03, 0x04
		end, br, brIf       = 0x0b, 0x0c, 0x0d
		ret, call           = 0x0f, 0x10
		get, set, tee       = 0x20, 0x21, 0x22
		getGlobal           = 0x23
		setGlobal           = 0x24
		store32, store64    = 0x36, 0x37
		constant            = 0x41
		eqz, gtU            = 0x45, 0x4b
		add, sub, and, or   = 0x6a, 0x6b, 0x71, 0x72
		shl, drop           = 0x74, 0x1a
		unreachable, void   = 0x00, 0x40
		cursor, out, limit  = 0, 1, 2 // parameters
		node, flags         = 3, 4    // locals
		depth, done         = 0, 1    // globals
	)
	var code []byte
	op := func(b ...byte) { code = append(code, b...) }
	// field writes one record field: the value of accessor fn for v.
	field := func(offset, fn, v byte) {
		op(get, out, get, v, call, fn)
		if walkerImports[fn].wide {
			op(store64, 2, offset) // alignment hint 4: records are 40 bytes
		} else {
			op(store32, 2, offset)
		}
	}
	op(loop, void) // $emit: write the cursor's node
	{
		op(get, out, constant, walkRecord, add, get, limit, gtU, ifThen, void, get, out, ret, end)
		op(get, cursor, call, walkCurrentNode, tee, node, eqz, ifThen, void, unreachable, end) // out of guest memory
		field(0, walkTypePtr, node)
		field(4, walkStartByte, node)
		field(8, walkEndByte, node)
		field(12, walkStartPoint, node)
		field(20, walkEndPoint, node)
		field(28, walkFieldPtr, cursor)
		op(get, out, get, node, call, walkIsNamed, get, node, call, walkIsMissing, constant, 1, shl, or, tee, flags, store32, 2, 32)
		op(get, out, getGlobal, depth, store32, 2, 36)
		op(get, node, call, walkNodeDelete)
		op(get, out, constant, walkRecord, add, set, out)
		op(get, flags, constant, walkNamed, and, ifThen, void)
		op(get, cursor, call, walkFirstChild, ifThen, void)
		op(getGlobal, depth, constant, 1, add, setGlobal, depth, br, 2) // $emit
		op(end, end)
		op(loop, void) // $up: the next node after a finished subtree
		{
			op(getGlobal, depth, eqz, ifThen, void, constant, 1, setGlobal, done, get, out, ret, end)
			op(get, cursor, call, walkNextSibling, brIf, 1) // $emit
			op(get, cursor, call, walkParent, drop)
			op(getGlobal, depth, constant, 1, sub, setGlobal, depth, br, 0) // $up
		}
		op(end)
	}
	op(end, unreachable, end)

	// Section and vector encoding. Every length below the code's fits one
	// LEB128 byte except the import section's.
	leb := func(n int) []byte { return binary.AppendUvarint(nil, uint64(n)) }
	name := func(s string) []byte { return append(leb(len(s)), s...) }
	module := []byte{0, 'a', 's', 'm', 1, 0, 0, 0}
	section := func(id byte, count int, body []byte) {
		body = append(leb(count), body...)
		module = append(append(append(module, id), leb(len(body))...), body...)
	}
	section(1, 4, []byte{
		0x60, 1, i32, 1, i32, // 0: accessor
		0x60, 1, i32, 1, i64, // 1: point accessor
		0x60, 1, i32, 0, // 2: delete
		0x60, 3, i32, i32, i32, 1, i32, // 3: walk
	})
	imports := append(append(name("grammar"), name("memory")...), 2, 0, 1)
	for _, f := range walkerImports {
		kind := byte(0)
		if f.wide {
			kind = 1
		} else if f.empty {
			kind = 2
		}
		imports = append(append(append(imports, name("grammar")...), name(f.name)...), 0, kind)
	}
	section(2, len(walkerImports)+1, imports)
	section(3, 1, []byte{3})
	section(6, 2, []byte{i32, 1, constant, 0, end, i32, 1, constant, 0, end}) // mutable depth, done
	exports := append(name("walk"), 0, byte(len(walkerImports)))
	exports = append(append(exports, name("depth")...), 3, depth)
	exports = append(append(exports, name("done")...), 3, done)
	section(7, 3, exports)
	body := append([]byte{1, 2, i32}, code...) // one group of two i32 locals
	section(10, 1, append(leb(len(body)), body...))
	return module
}

// treeWalker reads the trees of one grammar instance. It belongs to one
// worker, like the instance.
type treeWalker struct {
	grammar, module api.Module
	walk            api.Function
	newCursor       api.Function
	deleteCursor    api.Function
	hasError        api.Function
	depth, done     api.MutableGlobal
	buffer          uint32
	// names holds the kind and field names read so far by address: they
	// are static strings of the grammar, so each is read once.
	names map[uint32]string
}

func newTreeWalker(ctx context.Context, rt wazero.Runtime, compiled wazero.CompiledModule, grammar api.Module) (*treeWalker, error) {
	ctx = experimental.WithImportResolver(ctx, func(name string) api.Module {
		if name == "grammar" {
			return grammar
		}
		return nil
	})
	module, err := rt.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName("").WithStartFunctions())
	if err != nil {
		return nil, fmt.Errorf("loading tree walker: %w", err)
	}
	w := &treeWalker{grammar: grammar, module: module, walk: module.ExportedFunction("walk"),
		newCursor: grammar.ExportedFunction("tsw_tree_cursor_new"), deleteCursor: grammar.ExportedFunction("tsw_tree_cursor_delete"),
		hasError: grammar.ExportedFunction("tsw_node_has_error"), names: map[uint32]string{}}
	var ok, ok2 bool
	w.depth, ok = module.ExportedGlobal("depth").(api.MutableGlobal)
	w.done, ok2 = module.ExportedGlobal("done").(api.MutableGlobal)
	alloc := grammar.ExportedFunction("tsw_alloc")
	if !ok || !ok2 || w.newCursor == nil || w.deleteCursor == nil || w.hasError == nil || alloc == nil {
		module.Close(ctx)
		return nil, errors.New("loading tree walker: missing export")
	}
	result, err := alloc.Call(ctx, walkRecord*walkRecords)
	if err == nil && uint32(result[0]) == 0 {
		err = errors.New("no guest memory")
	}
	if err != nil {
		module.Close(ctx)
		return nil, fmt.Errorf("loading tree walker: %w", err)
	}
	w.buffer = uint32(result[0])
	return w, nil
}

// close releases the walker; its buffer goes with the grammar's memory.
func (w *treeWalker) close() error { return w.module.Close(context.Background()) }

// name reads the NUL-terminated static string at p.
func (w *treeWalker) name(p uint32) (string, error) {
	if s, ok := w.names[p]; ok {
		return s, nil
	}
	memory := w.grammar.Memory()
	var text []byte
	for q := p; ; q++ {
		b, ok := memory.ReadByte(q)
		if !ok {
			return "", errors.New("reading syntax tree: name outside guest memory")
		}
		if b == 0 {
			break
		}
		text = append(text, b)
	}
	s := string(text)
	w.names[p] = s
	return s, nil
}

// detach copies the tree under the guest node handle root out of guest
// memory and reports whether it holds a syntax error. source is the parsed
// text, language the grammar's name. The end of ctx stops it; the instance is
// unusable after an error.
func (w *treeWalker) detach(ctx context.Context, root uint32, source []byte, language string) (*Node, bool, error) {
	if root == 0 {
		return nil, false, errors.New("reading syntax tree: no root")
	}
	result, err := w.hasError.Call(ctx, uint64(root))
	if err != nil {
		return nil, false, err
	}
	syntaxError := result[0] != 0
	node, err := w.read(ctx, root, source, language == "angular")
	return node, syntaxError, err
}

func (w *treeWalker) read(ctx context.Context, root uint32, source []byte, angular bool) (*Node, error) {
	// Every node's Text is a substring of one copy of the file, so the
	// detached tree costs the file's bytes once. A copy per node cost the
	// bytes times the tree's depth: a generated 19,307-member union type
	// (717 KB, a left-nested tree as deep as the union is long) took more
	// than 7 GB (T058).
	text := string(source)
	result, err := w.newCursor.Call(ctx, uint64(root))
	if err != nil {
		return nil, err
	}
	cursor := result[0]
	if cursor == 0 {
		return nil, errors.New("reading syntax tree: no cursor")
	}
	w.depth.Set(0)
	w.done.Set(0)
	var errorSpans []contract.Span
	// path holds the open ancestors of the next record, the root first.
	var path []*Node
	for w.done.Get() == 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := w.walk.Call(ctx, cursor, uint64(w.buffer), uint64(w.buffer+walkRecord*walkRecords))
		if err != nil {
			return nil, err
		}
		end := uint32(result[0])
		// A view of guest memory: read before the next guest call.
		records, ok := w.grammar.Memory().Read(w.buffer, end-w.buffer)
		if !ok {
			return nil, errors.New("reading syntax tree: records outside guest memory")
		}
		for ; len(records) >= walkRecord; records = records[walkRecord:] {
			field := func(offset int) uint32 { return binary.LittleEndian.Uint32(records[offset:]) }
			kind, err := w.name(field(0))
			if err != nil {
				return nil, err
			}
			column, row, endColumn, endRow := field(12), field(16), field(20), field(24)
			flags, depth := field(32), int(field(36))
			if depth > len(path) || depth == 0 && len(path) > 0 {
				return nil, errors.New("reading syntax tree: record out of order")
			}
			named := flags&walkNamed != 0 || depth == 0
			if angular && (flags&walkMissing != 0 || named && kind == "ERROR") {
				errorSpans = append(errorSpans, contract.Span{StartLine: int(row) + 1, StartColumn: int(column), EndLine: int(endRow) + 1, EndColumn: int(endColumn)})
			}
			if !named {
				parent := path[depth-1]
				parent.Tokens = append(parent.Tokens, kind)
				continue
			}
			n := &Node{Kind: kind, Start: field(4), End: field(8), Row: row, Column: column, EndRow: endRow, EndColumn: endColumn, Fields: map[string]*Node{}}
			if n.End <= uint32(len(source)) {
				n.Text = text[n.Start:n.End]
			}
			if depth > 0 {
				parent := path[depth-1]
				parent.Children = append(parent.Children, n)
				if p := field(28); p != 0 {
					name, err := w.name(p)
					if err != nil {
						return nil, err
					}
					if name != "" {
						parent.Fields[name] = n
					}
				}
			}
			path = append(path[:depth], n)
		}
	}
	if _, err := w.deleteCursor.Call(ctx, cursor); err != nil {
		return nil, err
	}
	path[0].ErrorSpans = errorSpans
	return path[0], nil
}
