package electron

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"sort"

	"github.com/graphvein/graphvein/internal/parse"
)

// Trees holds the packed trees of the scripts a run parsed, so that the pass
// does not parse them again (ADR 0155, "Trees of the run"). Only a repository
// whose manifests name Electron keeps them.
type Trees struct {
	keep   bool
	packed map[string][]byte
}

// NewTrees takes the files of a run with a function that reads one.
func NewTrees(files []string, source func(int) []byte) *Trees {
	t := &Trees{packed: map[string][]byte{}}
	for i, file := range files {
		if path.Base(file) == "package.json" && bytes.Contains(source(i), []byte("electron")) {
			t.keep = true
			break
		}
	}
	return t
}

// Add keeps the tree of a script that was parsed in the language.
func (t *Trees) Add(file, language string, root *parse.Node) {
	if t.keep && scriptFile(file) && languageOf(file) == language {
		if packed := parse.Pack(root); packed != nil {
			t.packed[file] = packed
		}
	}
}

const (
	treesPass = "electron-trees"
	treesKey  = "electron-trees-1"
	// maxStored bounds the packed trees kept for the next run.
	maxStored = 24 << 20
)

// root is the tree of a script: that of this run or the last one, or else
// the script is parsed.
func (l *linker) root(file string, job parse.Job) *parse.Node {
	packed := l.packed[file]
	if packed == nil && l.in.Trees != nil {
		packed = l.in.Trees.packed[file]
	}
	if packed == nil {
		packed = l.stored()[l.treeKey(file)]
	}
	if packed != nil {
		if root, err := parse.Unpack(packed, job.Source); err == nil {
			l.packed[file] = packed
			return root
		}
	}
	if l.parser == nil {
		// One parser stays open: its memory is most of what the pass needs,
		// and more of them side by side are hardly faster.
		l.parser = parse.NewSession(parse.Options{})
	}
	r := l.parser.Parse(context.Background(), job)
	if r.Err != nil || r.Root == nil {
		return nil
	}
	if packed = parse.Pack(r.Root); packed != nil {
		l.packed[file] = packed
	}
	return r.Root
}

// treeKey stands for a script's text and its language, "" without a hash.
func (l *linker) treeKey(file string) string {
	hash := l.in.Hashes[file]
	if hash == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(hash + "\x00" + path.Ext(file)))
	return hex.EncodeToString(sum[:12])
}

// stored are the trees that the last run of the pass used.
func (l *linker) stored() map[string][]byte {
	if l.storedTrees == nil {
		l.storedTrees = map[string][]byte{}
		if l.in.Cache != nil {
			if data, ok := l.in.Cache.Load(treesPass, treesKey); ok && json.Unmarshal(data, &l.storedTrees) != nil {
				l.storedTrees = map[string][]byte{}
			}
		}
		delete(l.storedTrees, "")
	}
	return l.storedTrees
}

// rememberTrees stores the trees that this run used. They hold the names of
// the grammar and numbers, nothing of a file's text.
func (l *linker) rememberTrees() {
	if l.in.Cache == nil {
		return
	}
	files := make([]string, 0, len(l.packed))
	for file := range l.packed {
		files = append(files, file)
	}
	sort.Strings(files)
	before, same, size := l.stored(), true, 0
	out := map[string][]byte{}
	for _, file := range files {
		key, packed := l.treeKey(file), l.packed[file]
		if key == "" || size+len(packed) > maxStored {
			continue
		}
		size += len(packed)
		out[key] = packed
		same = same && before[key] != nil
	}
	if same && len(out) == len(before) {
		return
	}
	if data, err := json.Marshal(out); err == nil {
		l.in.Cache.SaveUnmasked(treesPass, treesKey, data)
	}
}
