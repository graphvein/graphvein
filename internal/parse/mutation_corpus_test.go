//go:build graphveincorpus

package parse

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The mutation run of ADR 0115: damaged and extreme inputs, parsed in a
// child process whose silence the parent takes for a hang: if the runtime's
// interruption were lost, nothing inside the process could end a guest loop
// that never reaches tree-sitter's own checks. Read-only on the corpora; it
// runs none of their code. Run it when a grammar, wasitter or wazero changes.
//
//	go test -tags graphveincorpus ./internal/parse -run TestMutatedInputsEnd -v
//
// GRAPHVEIN_MUTATIONS is the number of inputs per grammar (default 300),
// GRAPHVEIN_MUTATION_SEED the seed, GRAPHVEIN_MUTATION_LANGUAGE one grammar,
// GRAPHVEIN_MUTATION_SIZE the size of the extreme inputs in bytes (0: none),
// which repeat every token of the grammar, only oddTokens with
// GRAPHVEIN_MUTATION_ODD, or the JSON list GRAPHVEIN_MUTATION_UNITS.

// mutationTokens are openers, closers and separators of each grammar's
// strings, comments, templates and blocks; damaged input repeats them.
var mutationTokens = map[string][]string{
	"javascript": {"`", "${", "}", "/*", "*/", "//", "<!--", "-->", "<a>", "</a>", "<", ">", "{", "(", ")", "[", "]", "'", "\"", "\\", "/", "?", "?.", "\n", " ", "a", "1", "=>", "in", "=", ",", ";", "&", "&a;", "@", "#", "\u2028", "\x00", "\xff", "async ", "function ", "class ", "if(", "else "},
	"python":     {"'", "\"", "'''", "\"\"\"", "f'", "f\"\"\"", "rb'", "{", "}", "{{", "(", ")", "[", "]", "\\", "\\\n", "#", "\n", "\n ", "\n\t", " ", "a", "1", ":", "=", ",", "if a:\n", "def f(", "lambda ", "except", "print ", "\r", "\f", "\x00", "\xff", "`", "$", "@", "*", "match "},
	"rust":       {"\"", "'", "r#\"", "\"#", "r\"", "b\"", "#", "/*", "*/", "/**", "/*!", "//", "///", "//!", "\n", " ", "a", "1", "1.", "1e", "{", "}", "(", ")", "[", "]", "<", ">", "::", "|", "&", "\\", "'a", "!", "macro_rules! ", "fn ", "\x00", "\xff", "$", "=", ",", ";", "."},
	"go":         {"`", "\"", "'", "\\", "/*", "*/", "//", "\n", " ", "a", "1", "{", "}", "(", ")", "[", "]", "func ", "type ", "var ", "if ", "<-", "chan ", "*", "&", ".", ",", ";", ":=", "=", "\x00", "\xff", "$", "#", "interface{", "struct{"},
	"java":       {"\"", "\"\"\"", "'", "\\", "\\{", "/*", "*/", "/**", "//", "\n", " ", "a", "1", "{", "}", "(", ")", "[", "]", "<", ">", "@", "->", "::", ".", ",", ";", "=", "class ", "new ", "\x00", "\xff", "#", "?", "case "},
	"c_sharp":    {"\"", "\"\"\"", "\"\"\"\"", "$\"", "$@\"", "@$\"", "$$\"\"\"", "$", "@", "{", "}", "{{", "}}", "'", "\\", "/*", "*/", "//", "\n#if a\n", "\n#endif\n", "\n#", "\n", " ", "a", "1", "(", ")", "[", "]", "<", ">", "?", ":", ";", ",", "=", "=>", "class ", "\x00", "\xff"},
	"dart":       {"'", "\"", "'''", "\"\"\"", "r'", "$", "${", "}", "{", "/*", "*/", "/**", "//", "\\", "\n", " ", "a", "1", "(", ")", "[", "]", "<", ">", "?", ":", ";", ",", "=", "=>", "@", "#", "\x00", "\xff", "class ", "async ", ".."},
	"angular":    {"<!--", "-->", "--", "<", ">", "</", "/>", "<a>", "</a>", "<x-y>", "</x-y>", "<p>", "<li>", "<td>", "<br>", "<script>", "</script>", "<style>", "</scrip", "{{", "}}", "{", "}", "@", "@if (", "@for (", "@{", "\"", "\"\"", "'", "=", "|", "(", ")", "[", "]", "*a=\"", "&", "&a;", "\n", " ", "a", "1", "`", "${", "\x00", "\xff", "$", "?.", ";"},
}

// oddTokens are characters most grammars have no token for: tree-sitter skips
// them one at a time inside a single lexer call, without looking at its clock.
var oddTokens = []string{"\xff", "\u00e9", "\u4e2d", "\U0001f600", "\x01", "\x7f", "\u00a0", "\u2028", "\ufeff", "\ufffd", "\v", "\x00\x01", "\u00e9 ", "\u00e9\n", "\x01\"", "\x01<", "\x01/*", "\x01/", "\x01#", "\x01\\"}

func init() {
	mutationTokens["tsx"] = append([]string{"type ", "interface ", ": ", "<T>", "as ", "keyof ", "|", "!", "...", "abstract "}, mutationTokens["javascript"]...)
	mutationTokens["typescript"] = mutationTokens["tsx"]
	for language, tokens := range mutationTokens {
		mutationTokens[language] = append(append([]string{}, tokens...), oddTokens...)
	}
}

// mutate builds input i of a language's run: the same bytes for the same
// seed, number and files.
func mutate(r *rand.Rand, files [][]byte, tokens []string) (string, []byte) {
	file := func() []byte {
		if len(files) == 0 {
			return []byte("a\n")
		}
		return bytes.Clone(files[r.IntN(len(files))])
	}
	unit := func() string {
		var b strings.Builder
		for range 1 + r.IntN(4) {
			b.WriteString(tokens[r.IntN(len(tokens))])
		}
		return b.String()
	}
	run := func(limit int) (string, []byte) {
		u := unit()
		size := 1 << (6 + r.IntN(11))
		return fmt.Sprintf("%q", u), []byte(strings.Repeat(u, max(1, min(size, limit)/len(u))))
	}
	insert := func(b, x []byte) []byte {
		at := r.IntN(len(b) + 1)
		return append(append(bytes.Clone(b[:at]), x...), b[at:]...)
	}
	switch r.IntN(7) {
	case 0:
		b := file()
		return "cut", b[:r.IntN(len(b)+1)]
	case 1:
		b := file()
		for range 1 + r.IntN(60) {
			if len(b) > 0 {
				b[r.IntN(len(b))] = byte(r.IntN(256))
			}
		}
		return "bytes", b
	case 2:
		b := file()
		for range 1 + r.IntN(30) {
			b = insert(b, []byte(tokens[r.IntN(len(tokens))]))
		}
		return "tokens", b
	case 3:
		u, x := run(1 << 15)
		return "run in file " + u, insert(file(), x)
	case 4:
		b, c := file(), file()
		return "splice", append(b[:r.IntN(len(b)+1)], c[r.IntN(len(c)+1):]...)
	case 5:
		var b []byte
		for range 1 + r.IntN(4000) {
			b = append(b, tokens[r.IntN(len(tokens))]...)
		}
		return "soup", b
	}
	u, x := run(1 << 16)
	return "run " + u, x
}

// extremes are inputs of about size bytes that repeat one or two tokens.
func extremes(tokens []string, size int) (names []string, input func(int) []byte) {
	var units []string
	if os.Getenv("GRAPHVEIN_MUTATION_ODD") != "" {
		tokens = oddTokens
	}
	if only := os.Getenv("GRAPHVEIN_MUTATION_UNITS"); only != "" {
		var given []string
		if err := json.Unmarshal([]byte(only), &given); err == nil {
			tokens = nil
			units = given
		}
	}
	for i, a := range tokens {
		units = append(units, a, a+"\n", a+tokens[(i*7+3)%len(tokens)])
	}
	return units, func(i int) []byte { return []byte(strings.Repeat(units[i], max(1, size/len(units[i])))) }
}

func mutationFiles(language string) [][]byte {
	const most, limit = 400, 48 << 10
	var files [][]byte
	dirs, _ := filepath.Glob(filepath.Join("..", "..", "spike", "parsing", ".corpus", "*"))
	if dir := os.Getenv("GRAPHVEIN_WALKER_CORPUS"); dir != "" {
		dirs, _ = filepath.Glob(filepath.Join(dir, "*"))
	}
	for _, dir := range append(dirs, filepath.Join("..", "..", "testdata")) {
		here := 0
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || len(files) >= most || here >= most/8 {
				return fs.SkipAll
			}
			if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
				return fs.SkipDir
			}
			if walkerLanguages[strings.ToLower(filepath.Ext(p))] != language || !d.Type().IsRegular() {
				return nil
			}
			if info, err := d.Info(); err != nil || info.Size() > limit {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil {
				files, here = append(files, b), here+1
			}
			return nil
		})
	}
	return files
}

func mutationNumber(name string, otherwise int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return otherwise
}

// TestMutationChild is the child process: one line before and one after
// every input.
func TestMutationChild(t *testing.T) {
	language := os.Getenv("GRAPHVEIN_MUTATION_CHILD")
	if language == "" {
		t.Skip("run by TestMutatedInputsEnd")
	}
	e, err := getEngine(context.Background(), os.Getenv("GRAPHVEIN_MUTATION_CACHE"))
	if err != nil {
		t.Fatal(err)
	}
	w := worker{e, map[string]*instance{}}
	seed, count, size := uint64(mutationNumber("GRAPHVEIN_MUTATION_SEED", 1)), mutationNumber("GRAPHVEIN_MUTATIONS", 300), mutationNumber("GRAPHVEIN_MUTATION_SIZE", 0)
	// Compile outside the measured time.
	if _, _, err := w.parse(context.Background(), 0, language, nil); err != nil {
		t.Fatal(err)
	}
	try := func(i int, name string, source []byte, deadline time.Duration, compare bool) {
		fmt.Printf("\n@start %d %d %s\n", i, len(source), strings.ReplaceAll(name, "\n", " "))
		started := time.Now()
		collected := make(chan time.Duration, 1)
		go func() {
			time.Sleep(10 * time.Millisecond)
			at := time.Now()
			runtime.GC()
			collected <- time.Since(at)
		}()
		root, _, err := w.parse(context.Background(), deadline, language, source)
		took, state := time.Since(started), "ok"
		collection := <-collected
		if IsTimeout(err) {
			state = "timeout"
		} else if err != nil {
			state = "error " + strings.SplitN(err.Error(), "\n", 2)[0]
		} else if compare {
			tree, err := w.instances[language].parser.ParseContext(context.Background(), source, nil)
			if err != nil {
				state = "reparse " + err.Error()
			} else {
				if d := treeDifference(root, accessorDetach(tree, source, language)); d != "" {
					state = "difference " + d
				}
				tree.Close()
			}
		}
		fmt.Printf("\n@end %d %d %d %s\n", i, took.Microseconds(), collection.Microseconds(), state)
	}
	if size > 0 {
		names, input := extremes(mutationTokens[language], size)
		for i, name := range names {
			try(i, fmt.Sprintf("%q", name), input(i), 2*time.Second, false)
		}
		return
	}
	files := mutationFiles(language)
	for i := range count {
		r := rand.New(rand.NewPCG(seed, uint64(i)))
		name, source := mutate(r, files, mutationTokens[language])
		try(i, name, source, 5*time.Second, len(source) < 24<<10)
	}
}

// TestMutatedInputsEnd reports any input the child does not finish within
// two minutes, any tree the walker reads differently, and the slowest inputs.
func TestMutatedInputsEnd(t *testing.T) {
	cache := t.TempDir()
	for language := range checksums {
		if only := os.Getenv("GRAPHVEIN_MUTATION_LANGUAGE"); only != "" && only != language {
			continue
		}
		t.Run(language, func(t *testing.T) {
			child := exec.Command(os.Args[0], "-test.run=^TestMutationChild$", "-test.timeout=0")
			child.Env = append(os.Environ(), "GRAPHVEIN_MUTATION_CHILD="+language, "GRAPHVEIN_MUTATION_CACHE="+cache)
			out, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			child.Stderr = os.Stderr
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			lines := make(chan string)
			go func() {
				defer close(lines)
				s := bufio.NewScanner(out)
				s.Buffer(nil, 1<<20)
				for s.Scan() {
					lines <- s.Text()
				}
			}()
			type result struct {
				micros, collection int
				text               string
			}
			var results []result
			states := map[string]int{}
			last := ""
		read:
			for {
				select {
				case line, ok := <-lines:
					if !ok {
						break read
					}
					if strings.HasPrefix(line, "@start ") {
						last = line[len("@start "):]
					} else if strings.HasPrefix(line, "@end ") {
						f := strings.SplitN(line, " ", 5)
						micros, _ := strconv.Atoi(f[2])
						collection, _ := strconv.Atoi(f[3])
						results = append(results, result{micros, collection, f[4] + " | " + last})
						state := strings.Fields(f[4])[0]
						states[state]++
						if state == "difference" || state == "reparse" {
							t.Errorf("%s: %s", last, f[4])
						}
						last = ""
					}
				case <-time.After(2 * time.Minute):
					t.Errorf("no end: %s", last)
					child.Process.Kill()
					break read
				}
			}
			if err := child.Wait(); err != nil {
				t.Errorf("child: %v (input: %s)", err, last)
			}
			sort.Slice(results, func(i, j int) bool { return results[i].micros > results[j].micros })
			t.Logf("%d inputs %v", len(results), states)
			for _, r := range results[:min(6, len(results))] {
				t.Logf("%8.1f ms, collection %7.1f ms: %.200s", float64(r.micros)/1000, float64(r.collection)/1000, r.text)
			}
			sort.Slice(results, func(i, j int) bool { return results[i].collection > results[j].collection })
			for _, r := range results[:min(3, len(results))] {
				t.Logf("longest collection %.1f ms: %.200s", float64(r.collection)/1000, r.text)
			}
			for _, r := range results {
				if strings.HasPrefix(r.text, "error") {
					t.Logf("%.300s", r.text)
				}
			}
		})
	}
}
