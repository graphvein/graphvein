package pages

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const smallAnswer = `{"form": 1, "package": "%s", "sections": [{"id": "purpose", "statements": [{"text": "%s", "refs": ["p1"]}]}]}`

func onePlace() map[string]Place { return map[string]Place{"p1": examplePlaces()["p1"]} }

// TestKeptPackages: the last three can be answered, each once.
func TestKeptPackages(t *testing.T) {
	f := fileWith(t, onePlace())
	for _, id := range []string{"aaaaaaaa", "bbbbbbbb", "cccccccc", "bbbbbbbb"} {
		if err := f.HandOut(&Package{ID: id, Places: onePlace()}); err != nil {
			t.Fatal(err)
		}
	}
	submit := func(id string) error {
		_, err := f.Submit(fmt.Appendf(nil, smallAnswer, id, "A shop "+id[:1]+"."), "Codex", "")
		return err
	}
	if err := submit("5f0c1a2b"); err == nil {
		t.Error("the fourth last package is still kept")
	}
	for _, id := range []string{"aaaaaaaa", "bbbbbbbb"} {
		if err := submit(id); err != nil {
			t.Error(err)
		}
	}
	if err := submit("bbbbbbbb"); err == nil {
		t.Error("a package was answered twice")
	}
	c, err := f.Read()
	if err != nil || c.Page.Package != "bbbbbbbb" || c.Previous.Package != "aaaaaaaa" || len(c.HandedOut) != 1 {
		t.Errorf("%+v %v", c, err)
	}
	info, err := os.Stat(f.Path)
	if err != nil || os.PathSeparator == '/' && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v %v", info.Mode(), err)
	}
	if had, err := f.Remove(); !had || err != nil {
		t.Error(had, err)
	}
	if had, err := f.Remove(); had || err != nil {
		t.Error(had, err)
	}
	if c, _ := f.Read(); c.Page != nil || c.Previous != nil || len(c.HandedOut) != 1 {
		t.Errorf("%+v", c)
	}
}

// TestUnreadableFile: a damaged file is told in words, kept beside the new
// one, and never answered into. A newer or foreign file is not touched.
func TestUnreadableFile(t *testing.T) {
	f := fileWith(t, onePlace())
	write := func(s string) {
		if err := os.WriteFile(f.Path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("{\n \"format\": 1,\n oops\n}")
	_, err := f.Read()
	if want := "The page in overview-page.json cannot be read (line 3: invalid JSON). Have your agent write it again, or restore the file from a backup."; err == nil || err.Error() != want {
		t.Errorf("%v", err)
	}
	if _, err := f.Submit(fmt.Appendf(nil, smallAnswer, "5f0c1a2b", "A shop."), "", ""); err == nil {
		t.Error("an answer was stored over a damaged file")
	}
	if err := f.HandOut(&Package{ID: "dddddddd", Places: onePlace()}); err != nil {
		t.Fatal(err)
	}
	if old, err := os.ReadFile(f.Path + Unreadable); err != nil || !strings.Contains(string(old), "oops") {
		t.Errorf("the damaged file is lost: %v", err)
	}
	for _, c := range []struct{ text, want string }{
		{`{"format": 2, "repository": "shop"}`, "it has format 2; this version of Graphvein reads format 1"},
		{`{"format": 1, "repository": "other"}`, `it belongs to the repository "other"`},
	} {
		write(c.text)
		var unreadable *UnreadableError
		if err := f.HandOut(&Package{ID: "eeeeeeee"}); !errors.As(err, &unreadable) || unreadable.Reason != c.want {
			t.Errorf("%v", err)
		}
		if got, _ := os.ReadFile(f.Path); string(got) != c.text {
			t.Errorf("the file changed: %s", got)
		}
	}
}

func TestCannotWrite(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/file", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := File{Path: dir + "/file/overview-page.json", Repository: "shop"}
	err := f.HandOut(&Package{ID: "aaaaaaaa"})
	var w *WriteError
	if !errors.As(err, &w) || !strings.HasPrefix(err.Error(), "Graphvein cannot write "+f.Path+" (") || !strings.HasSuffix(err.Error(), "). If your agent runs in a sandbox, allow this folder or run the command yourself.") {
		t.Errorf("%v", err)
	}
}

// TestTwoWriters: the lock keeps every package of writers at the same time.
func TestTwoWriters(t *testing.T) {
	f := fileWith(t, onePlace())
	var wg sync.WaitGroup
	for _, id := range []string{"aaaaaaaa", "bbbbbbbb"} {
		wg.Go(func() {
			if err := f.HandOut(&Package{ID: id, Places: onePlace()}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if c, err := f.Read(); err != nil || len(c.HandedOut) != 3 {
		t.Errorf("%d packages, %v", len(c.HandedOut), err)
	}
}

func TestInstruction(t *testing.T) {
	q := func(s string) string { out, _ := quote(s, false); return out }
	want := "Write the overview page of this repository for Graphvein.\n" +
		"1. Run: \"/usr/local/bin/graphvein\" task show overview \"/home/ana/shop\"\n" +
		"2. It prints the facts, the rules and the form of the answer. Follow them.\n" +
		"3. Save the answer in a file outside the repository with your file tool, not with echo, and run: \"/usr/local/bin/graphvein\" task submit overview \"/home/ana/shop\" --file \"<that file>\" --agent \"<your name>\" --model \"<your model>\"\n" +
		"If it lists problems, correct them and send the whole answer again.\n"
	if got := Instruction(q("/usr/local/bin/graphvein"), q("/home/ana/shop")); got != want {
		t.Errorf("%s", got)
	}
	if got := Instruction("graphvein", inFolder); !strings.Contains(got, "1. In the folder of the repository, run: graphvein task show overview .\n") {
		t.Errorf("%s", got)
	}
	if got := q("/a $(touch x) `y` \"z\" \\"); got != "\"/a \\$(touch x) \\`y\\` \\\"z\\\" \\\\\"" {
		t.Error(got)
	}
	for path, ok := range map[string]bool{`C:\Users\Ana B\shop`: true, `C:\$(calc)`: false, "C:\\`x`": false, `C:\%PATH%`: false} {
		if got, fine := quote(path, true); fine != ok || ok && got != `"C:/Users/Ana B/shop"` {
			t.Error(path, got, fine)
		}
	}
	for name, ok := range map[string]bool{"Claude Code": true, "openai/gpt-5.1 (high)": true, "": true, "<b>x</b>": false, "see https://x.example": false, "a\u202eb": false, strings.Repeat("a", 61): false, "Graphvein": false, "<your name>": false} {
		if _, got := ReportedName(name); got != ok {
			t.Errorf("%q: %v", name, got)
		}
	}
}

// TestStoredPageIsChecked: a page changed by hand is not shown as a checked one
// (F-3), and a place without its excerpt stops nothing (F-9).
func TestStoredPageIsChecked(t *testing.T) {
	good := examplePlaces()["d1"]
	good.Excerpt = &Excerpt{Lines: 1, Hash: "x"}
	broken := good
	broken.Excerpt = nil
	badName := examplePlaces()["p1"]
	badName.Name = "shop\u202e"
	for name, c := range map[string]struct {
		text, ref, agent string
		place            Place
		ok               bool
	}{
		"as stored":         {"It takes orders.", "d1", "Codex", good, true},
		"names Graphvein":   {"Graphvein found no tables.", "d1", "Codex", good, true},
		"address":           {"See https://x.example.", "d1", "Codex", good, false},
		"direction":         {"It takes\u202e orders.", "d1", "Codex", good, false},
		"unknown place":     {"It takes orders.", "z9", "Codex", good, false},
		"unused":            {"It is unused.", "d1", "Codex", good, false},
		"agent":             {"It takes orders.", "d1", "Graphvein", good, false},
		"no excerpt":        {"It takes orders.", "d1", "Codex", broken, false},
		"name of the place": {"It takes orders.", "d1", "Codex", badName, false},
	} {
		f := fileWith(t, onePlace())
		page := &Page{Package: "5f0c1a2b", Agent: c.agent, Sections: []Written{{ID: "purpose", Statements: []Statement{{Text: c.text, Refs: []string{c.ref}}}}}, Places: map[string]Place{"d1": c.place}}
		if err := f.change(func(x *Content) error { x.Page = page; return nil }); err != nil {
			t.Fatal(err)
		}
		_, err := f.Read()
		if c.ok != (err == nil) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && err.Error() != "The page in overview-page.json cannot be read (its text does not pass the checks). Have your agent write it again, or restore the file from a backup." {
			t.Errorf("%s: %v", name, err)
		}
	}
	x := &Index{facts: &facts{disk: newDisk(t.TempDir())}}
	if err := os.WriteFile(x.facts.disk.root+"/a.md", []byte("A\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := x.document(Place{Kind: KindDocument, File: "a.md"}); got.State != Changed {
		t.Errorf("%+v", got)
	}
}

// TestLongDocument: a large README with many lines that are not shown is read
// in one pass (F-1).
func TestLongDocument(t *testing.T) {
	root := t.TempDir()
	comments := strings.Repeat("<!-- a line -->\n\n", 22000)
	text := "# Shop\n\nFirst.\n\n" + comments + "Second.\n\n" + comments + strings.Repeat("Same.\n\n", 20000)
	if err := os.WriteFile(root+"/README.md", []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &facts{disk: newDisk(root)}
	start := time.Now()
	p := f.excerpt("README.md", 0, readmeShare)
	if p == nil || p.Excerpt.Text != "First." || p.Line != 3 {
		t.Fatalf("%+v", p)
	}
	lines := f.disk.read("README.md")
	for range 10 {
		if line, times := findLines(lines, *p.Excerpt); line != 3 || times != 1 {
			t.Fatal(line, times)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
	same := []string{"a", "a", "b", "a", "a"}
	if _, times := findLines(same, Excerpt{Lines: 2, Hash: hashLines(same[:2]), Roll: rollLines(same[:2])}); times != 2 {
		t.Errorf("%d places", times)
	}
	if line, times := findLines(same, Excerpt{Lines: 2, Hash: hashLines(same[2:4]), Roll: rollLines(same[2:4])}); line != 3 || times != 1 {
		t.Error(line, times)
	}
}

func TestCommentSentence(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"// DeleteUserByID deletes the user by id\n// swagger:operation DELETE /user/{id}", "DeleteUserByID deletes the user by id"},
		{"// Sends a mail\n//\n// Parameters follow", "Sends a mail"},
		{"// One. Two.", "One."},
	} {
		if got := sentence(strings.Split(c.text, "\n")); got != c.want {
			t.Errorf("%q: %q", c.text, got)
		}
	}
}

func TestLeftAside(t *testing.T) {
	root := t.TempDir()
	if got := LeftAside(root, filepath.Join(root, ".graphvein", "overview-page.json")); got != ".graphvein/overview-page.json was left aside: Graphvein shows only pages that were handed in on this computer." {
		t.Error(got)
	}
}
