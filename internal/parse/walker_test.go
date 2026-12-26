package parse

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zema1/wasitter"

	"github.com/graphvein/graphvein/internal/contract"
)

// accessorDetach reads a tree node by node through wasitter's accessors: the
// reference the walker must match (ADR 0115).
func accessorDetach(tree *wasitter.Tree, source []byte, language string) *Node {
	text := string(source)
	var errorSpans []contract.Span
	var detach func(wasitter.Node) *Node
	detach = func(n wasitter.Node) *Node {
		start, end := n.StartPoint(), n.EndPoint()
		if language == "angular" && (n.Type() == "ERROR" || n.IsMissing()) {
			errorSpans = append(errorSpans, contract.Span{StartLine: int(start.Row) + 1, StartColumn: int(start.Column), EndLine: int(end.Row) + 1, EndColumn: int(end.Column)})
		}
		out := &Node{Kind: n.Type(), Start: n.StartByte(), End: n.EndByte(), Row: start.Row, Column: start.Column, EndRow: end.Row, EndColumn: end.Column, Fields: map[string]*Node{}}
		if out.End <= uint32(len(source)) {
			out.Text = text[out.Start:out.End]
		}
		for j := 0; j < n.ChildCount(); j++ {
			child := n.Child(j)
			if !child.IsNamed() {
				if language == "angular" && child.IsMissing() {
					a, b := child.StartPoint(), child.EndPoint()
					errorSpans = append(errorSpans, contract.Span{StartLine: int(a.Row) + 1, StartColumn: int(a.Column), EndLine: int(b.Row) + 1, EndColumn: int(b.Column)})
				}
				out.Tokens = append(out.Tokens, child.Type())
				continue
			}
			v := detach(child)
			out.Children = append(out.Children, v)
			if field := n.FieldNameForChild(j); field != "" {
				out.Fields[field] = v
			}
		}
		return out
	}
	root := detach(tree.RootNode())
	root.ErrorSpans = errorSpans
	return root
}

// treeDifference names the first difference between two trees ("" none).
func treeDifference(got, want *Node) string {
	a, b := *got, *want
	a.Fields, b.Fields, a.Children, b.Children = nil, nil, nil, nil
	if !reflect.DeepEqual(a, b) {
		return "node " + want.Kind + " against " + got.Kind
	}
	if len(got.Children) != len(want.Children) || len(got.Fields) != len(want.Fields) {
		return "children or fields of " + want.Kind
	}
	index := map[*Node]int{}
	for i := range want.Children {
		index[want.Children[i]] = i
	}
	for name, n := range want.Fields {
		if g := got.Fields[name]; g == nil || g != got.Children[index[n]] {
			return "field " + name + " of " + want.Kind
		}
	}
	for i := range want.Children {
		if d := treeDifference(got.Children[i], want.Children[i]); d != "" {
			return want.Kind + " > " + d
		}
	}
	return ""
}

var walkerLanguages = map[string]string{".ts": "typescript", ".tsx": "tsx", ".js": "javascript", ".jsx": "javascript", ".mjs": "javascript",
	".go": "go", ".py": "python", ".rs": "rust", ".java": "java", ".cs": "c_sharp", ".dart": "dart", ".html": "angular"}

// compareWalker parses every source file under dir of at most limit bytes
// (at most most per grammar) and compares the walker's tree with the
// accessors'. It returns the trees compared per grammar.
func compareWalker(t *testing.T, dir string, limit int64, most int) map[string]int {
	t.Helper()
	engine, err := getEngine(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := worker{engine, map[string]*instance{}}
	defer func() {
		for _, i := range w.instances {
			i.close()
		}
	}()
	counts := map[string]int{}
	compare := func(name, language string, source []byte) {
		got, _, err := w.parse(context.Background(), 0, language, source)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		tree, err := w.instances[language].parser.ParseContext(context.Background(), source, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tree.Close()
		if d := treeDifference(got, accessorDetach(tree, source, language)); d != "" {
			t.Errorf("%s: %s", name, d)
		}
		counts[language]++
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		language := walkerLanguages[strings.ToLower(filepath.Ext(p))]
		if language == "" || !d.Type().IsRegular() || counts[language] >= most {
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > limit {
			return err
		}
		source, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		compare(p, language, source)
		if len(source) > 40 {
			// Cut in the middle: error and missing nodes.
			compare(p+" (cut)", language, source[:len(source)/2])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

func TestWalkerMatchesAccessors(t *testing.T) {
	counts := compareWalker(t, filepath.Join("..", "..", "testdata"), 32<<10, 60)
	for _, language := range []string{"typescript", "tsx", "javascript", "go", "python", "rust", "java", "c_sharp", "dart", "angular"} {
		if counts[language] == 0 {
			t.Errorf("no %s file compared", language)
		}
	}
	t.Logf("compared: %v", counts)
}

// TestWalkerResumes covers a tree of several buffers, wide and deep.
func TestWalkerResumes(t *testing.T) {
	source := "x = [" + strings.Repeat("1,\n", 3*walkRecords) + "]\ny = " + strings.Repeat("(", 1500) + "1" + strings.Repeat(")", 1500) + "\n"
	results, err := Batch(context.Background(), []Job{{Language: "python", Source: []byte(source)}}, Options{CacheDir: t.TempDir()})
	if err != nil || results[0].Err != nil || results[0].SyntaxError {
		t.Fatalf("parse: %v %+v", err, results[0].Err)
	}
	list := results[0].Root.Children[0].Children[0].Fields["right"]
	if list == nil || len(list.Children) != 3*walkRecords || list.Children[3*walkRecords-1].Row != 3*walkRecords-1 {
		t.Fatalf("list read as %+v", list)
	}
	depth := 0
	for n := results[0].Root.Children[1].Children[0].Fields["right"]; n.Kind == "parenthesized_expression"; n = n.Children[0] {
		depth++
	}
	if depth != 1500 {
		t.Fatalf("read %d nested parentheses, want 1500", depth)
	}
}
