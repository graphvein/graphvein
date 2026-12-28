package pages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/workspace"
)

// FileFormat is the format of the page file. A newer one is not read.
const FileFormat = 1

const (
	// keptPackages is how many handed-out packages can still be answered:
	// an index run between "show" and "submit" costs the agent nothing.
	keptPackages = 3
	// maxFile bounds the file, reading and writing.
	maxFile = 2 << 20
)

// HandedOut is a package that was printed and can be answered.
type HandedOut struct {
	Package string           `json:"package"`
	At      time.Time        `json:"at"`
	Known   []string         `json:"known"`
	Places  map[string]Place `json:"places"`
}

// Page is a stored page. Its places are those its statements name, without
// the text of excerpts.
type Page struct {
	Package  string           `json:"package"`
	At       time.Time        `json:"at"`
	Agent    string           `json:"agent"`
	Model    string           `json:"model"`
	Sections []Written        `json:"sections"`
	Known    []string         `json:"known"`
	Places   map[string]Place `json:"places"`
}

// Content is the page file of one repository.
type Content struct {
	Format     int         `json:"format"`
	Repository string      `json:"repository"`
	HandedOut  []HandedOut `json:"handed_out"`
	Page       *Page       `json:"page"`
	Previous   *Page       `json:"previous"`
}

// File is the page file of a repository, kept beside its index: what an agent
// wrote is never part of the index (ADR 0132).
type File struct {
	// Path is overview-page.json or the member's file of a project.
	Path       string
	Repository string
	// Prepare makes the folder ready before the first write; may be nil.
	Prepare func() error
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// UnreadableError is a page file that is there and cannot be read. It is left
// as it is.
type UnreadableError struct {
	Path   string
	Reason string
	// Broken says that the content is damaged, so that a new page may take
	// its place. A newer program's file or another repository's is kept.
	Broken bool
}

func (e *UnreadableError) Error() string {
	if !e.Broken {
		return fmt.Sprintf("The page in %s cannot be read (%s). Graphvein leaves the file as it is.", baseName(e.Path), e.Reason)
	}
	return fmt.Sprintf("The page in %s cannot be read (%s). Have your agent write it again, or restore the file from a backup.", baseName(e.Path), e.Reason)
}

func baseName(p string) string { return p[strings.LastIndexAny(p, `/\`)+1:] }

// Read returns the content of the file, empty when there is none.
func (f File) Read() (Content, error) {
	c := Content{Format: FileFormat, Repository: f.Repository}
	info, err := os.Stat(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	bad := func(reason string) (Content, error) {
		return Content{}, &UnreadableError{Path: f.Path, Reason: reason}
	}
	switch {
	case err != nil:
		return bad(reasonOf(err))
	case !info.Mode().IsRegular():
		return bad("it is not a file")
	case info.Size() > maxFile:
		return bad("it is larger than 2 MB")
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return bad(reasonOf(err))
	}
	broken := func(line int, what string) (Content, error) {
		return Content{}, &UnreadableError{Path: f.Path, Reason: fmt.Sprintf("line %d: %s", line, what), Broken: true}
	}
	var got Content
	if err := json.Unmarshal(data, &got); err != nil {
		line := 1
		var syntax *json.SyntaxError
		var typed *json.UnmarshalTypeError
		switch {
		case errors.As(err, &syntax):
			line += bytes.Count(data[:min(int(syntax.Offset), len(data))], []byte("\n"))
		case errors.As(err, &typed):
			line += bytes.Count(data[:min(int(typed.Offset), len(data))], []byte("\n"))
			return broken(line, "unexpected value")
		}
		return broken(line, "invalid JSON")
	}
	if got.Format != FileFormat {
		return bad(fmt.Sprintf("it has format %d; this version of Graphvein reads format %d", got.Format, FileFormat))
	}
	if got.Repository != f.Repository {
		return bad(fmt.Sprintf("it belongs to the repository %q", got.Repository))
	}
	for _, p := range []*Page{got.Page, got.Previous} {
		if p != nil && !p.Verify() {
			return Content{}, &UnreadableError{Path: f.Path, Reason: "its text does not pass the checks", Broken: true}
		}
	}
	return got, nil
}

func reasonOf(err error) string {
	var p *fs.PathError
	if errors.As(err, &p) {
		err = p.Err
	}
	return err.Error()
}

// LeftAside is the sentence for a page file that lies inside the repository.
func LeftAside(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		path = filepath.ToSlash(rel)
	}
	return fmt.Sprintf("%s was left aside: Graphvein shows only pages that were handed in on this computer.", field(path))
}

// WriteError is a page file that cannot be written: often an agent that may
// write in the repository only.
type WriteError struct {
	Path string
	Err  error
}

func (e *WriteError) Error() string {
	return fmt.Sprintf("Graphvein cannot write %s (%s). If your agent runs in a sandbox, allow this folder or run the command yourself.", e.Path, reasonOf(e.Err))
}
func (e *WriteError) Unwrap() error { return e.Err }

// change reads the file, applies edit and writes it as a whole, under a lock
// that keeps a second writer out. A file that cannot be read is set aside:
// nothing of it is lost and the next page takes its place.
func (f File) change(edit func(c *Content) error) error {
	if f.Prepare != nil {
		if err := f.Prepare(); err != nil {
			return &WriteError{Path: f.Path, Err: err}
		}
	}
	unlock, err := workspace.LockFile(baseName(f.Path), f.Path+workspace.LockSuffix)
	if err != nil {
		return &WriteError{Path: f.Path, Err: err}
	}
	defer unlock()
	c, err := f.Read()
	var unreadable *UnreadableError
	if errors.As(err, &unreadable) {
		if !unreadable.Broken {
			return err
		}
		if err := f.setAside(); err != nil {
			return &WriteError{Path: f.Path, Err: err}
		}
		c = Content{Format: FileFormat, Repository: f.Repository}
	}
	if err := edit(&c); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return fmt.Errorf("encoding the page file: %w", err)
	}
	if len(data) > maxFile && c.Previous != nil {
		c.Previous = nil
		if data, err = json.MarshalIndent(c, "", " "); err != nil {
			return fmt.Errorf("encoding the page file: %w", err)
		}
	}
	if len(data) > maxFile {
		return &WriteError{Path: f.Path, Err: errors.New("it would be larger than 2 MB")}
	}
	if err := workspace.WriteFileAtomic(f.Path, append(data, '\n')); err != nil {
		return &WriteError{Path: f.Path, Err: err}
	}
	return nil
}

// Unreadable is appended to the name of a file that could not be read when a
// new page takes its place, so nothing of it is lost.
const Unreadable = ".unreadable"

func (f File) setAside() error {
	to := f.Path + Unreadable
	for n := 2; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(f.Path, to)
		}
		to = fmt.Sprintf("%s-%d", f.Path+Unreadable, n)
	}
}

func (f File) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC().Truncate(time.Second)
	}
	return time.Now().UTC().Truncate(time.Second)
}

// HandOut records a package before it is printed. An agent that may not write
// here then learns it before it wrote the page.
func (f File) HandOut(p *Package) error {
	return f.change(func(c *Content) error {
		c.HandedOut = slices.DeleteFunc(c.HandedOut, func(h HandedOut) bool { return h.Package == p.ID })
		c.HandedOut = append(c.HandedOut, HandedOut{Package: p.ID, At: f.now(), Known: p.Known, Places: p.Places})
		if n := len(c.HandedOut); n > keptPackages {
			c.HandedOut = c.HandedOut[n-keptPackages:]
		}
		return nil
	})
}

// Refused is an answer with problems. Nothing of it is stored.
type Refused struct{ Problems []Problem }

func (r *Refused) Error() string { return Count(len(r.Problems), "problem") }

// Listed are the messages of the problems, at most maxProblems and then the
// number of the rest.
func (r *Refused) Listed() []string {
	var out []string
	for i, p := range r.Problems {
		if i == maxProblems {
			return append(out, fmt.Sprintf("and %d more", len(r.Problems)-i))
		}
		out = append(out, p.Text)
	}
	return out
}

// Review parses and checks an answer without storing it.
func (f File) Review(data []byte) (*Answer, error) {
	c, err := f.Read()
	if err != nil {
		return nil, err
	}
	a, _, err := review(c, data)
	return a, err
}

func review(c Content, data []byte) (*Answer, *HandedOut, error) {
	a, found := Parse(data)
	if a == nil {
		return nil, nil, &Refused{found}
	}
	i := slices.IndexFunc(c.HandedOut, func(h HandedOut) bool { return h.Package == a.Package })
	if i < 0 {
		if a.Package != "" {
			found = append(found, Problem{"OP-2", fmt.Sprintf("Package %s cannot be answered: it was not printed for this repository, already has a stored answer, or three newer ones were printed. Run: graphvein task show overview", shown(a.Package))})
		}
		return nil, nil, &Refused{found}
	}
	h := c.HandedOut[i]
	if found = append(found, Check(a, h.Places)...); len(found) > 0 {
		return nil, nil, &Refused{found}
	}
	return a, &h, nil
}

// Submit checks an answer and stores it as the page. The page before it is
// kept. The package is answered then; what it quoted leaves the file.
func (f File) Submit(data []byte, agent, model string) (*Page, error) {
	var page *Page
	// An answer cannot belong to a file that does not read: say so, and
	// leave the file alone.
	if _, err := f.Read(); err != nil {
		return nil, err
	}
	err := f.change(func(c *Content) error {
		a, h, err := review(*c, data)
		if err != nil {
			return err
		}
		page = &Page{Package: a.Package, At: f.now(), Agent: agent, Model: model, Known: h.Known, Places: map[string]Place{}}
		for _, s := range a.Sections {
			for i := range s.Statements {
				st := &s.Statements[i]
				st.Refs = distinctRefs(st.Refs)
				for _, r := range st.Refs {
					p := h.Places[r]
					if p.Excerpt != nil {
						e := *p.Excerpt
						e.Text = ""
						p.Excerpt = &e
					}
					page.Places[r] = p
				}
			}
			page.Sections = append(page.Sections, s)
		}
		c.HandedOut = slices.DeleteFunc(c.HandedOut, func(x HandedOut) bool { return x.Package == a.Package })
		if c.Page != nil {
			c.Previous = c.Page
		}
		c.Page = page
		return nil
	})
	if err != nil {
		return nil, err
	}
	return page, nil
}

// Remove takes the page and the earlier one away and says whether there was
// one. Packages that were handed out can still be answered.
func (f File) Remove() (bool, error) {
	if _, err := os.Stat(f.Path); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if _, err := f.Read(); err != nil {
		return false, err
	}
	had := false
	err := f.change(func(c *Content) error {
		had = c.Page != nil || c.Previous != nil
		c.Page, c.Previous = nil, nil
		return nil
	})
	return had, err
}

// Statements and References count a page for its texts.
func (p *Page) Statements() int {
	n := 0
	for _, s := range p.Sections {
		n += len(s.Statements)
	}
	return n
}

// References counts the references of all statements.
func (p *Page) References() int {
	n := 0
	for _, s := range p.Sections {
		for _, st := range s.Statements {
			n += len(st.Refs)
		}
	}
	return n
}
