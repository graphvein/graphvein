// Package pages builds what the user's own agent needs to write the overview
// page of a repository, checks the answer, keeps it in one file beside the
// index and says which statements rest on code that changed since (ADR 0132,
// ADR 0133).
//
// Graphvein calls no model here. The package is plain text made from the
// answers the views already read and from the repository's documents; the
// answer names, for every sentence, the numbered places it rests on. The
// checks of docs/contract/claims/overview-page.md prove that these places
// exist, not that a sentence is right.
package pages

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// The kinds of places, one per block of the package.
const (
	KindPart     = "part"
	KindLink     = "link"
	KindRoute    = "route"
	KindCommand  = "command"
	KindTable    = "table"
	KindOutside  = "outside"
	KindCode     = "code"
	KindNotRead  = "not_read"
	KindDocument = "document"
)

// Anchor is something of the index a place rests on. Hash is empty where the
// place's own line says everything the agent was given about it (a part, whose
// hash would be that of its whole manifest).
type Anchor struct {
	Identity string `json:"identity"`
	Hash     string `json:"hash,omitempty"`
	// Name and File word the message when the anchor is gone.
	Name string `json:"name,omitempty"`
	File string `json:"file,omitempty"`
}

// Excerpt is a run of whole lines of a document. Hash is that of the lines as
// they are shown, with credentials masked.
type Excerpt struct {
	Lines int    `json:"lines"`
	Hash  string `json:"hash"`
	// Roll finds the lines again without hashing every run of a document.
	Roll uint64 `json:"roll"`
	// Text is what the agent was given of them. It is kept with a package
	// until its answer is stored, and never with a page.
	Text string `json:"text,omitempty"`
}

// Place is one numbered line of the package: a part, a route, a function, an
// excerpt of a document.
type Place struct {
	Kind string `json:"kind"`
	// Key finds the same place in a later index.
	Key string `json:"key"`
	// Word says what it is where the name alone does not ("function").
	Word string `json:"word,omitempty"`
	Name string `json:"name"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	End  int    `json:"end,omitempty"`
	// Facts are what the package says about it, without its position: line
	// numbers move without anything having changed.
	Facts []string `json:"facts,omitempty"`
	// Note is the start of the comment that describes it, FileNote that it
	// is the comment its file begins with.
	Note     string   `json:"note,omitempty"`
	FileNote bool     `json:"file_note,omitempty"`
	Anchors  []Anchor `json:"anchors,omitempty"`
	Excerpt  *Excerpt `json:"excerpt,omitempty"`

	handler string // identity of a route's or command's handler
}

// position is where the place stands, "" for one that is no single position.
func (p Place) position() string {
	if p.File == "" || p.Kind == KindPart {
		return ""
	}
	at := p.File
	if p.Line > 0 {
		at += ":" + strconv.Itoa(p.Line)
		if p.End > p.Line {
			at += "-" + strconv.Itoa(p.End)
		}
	}
	return at
}

// line is the place as the package writes it, without its number.
func (p Place) line() string {
	if p.Kind == KindDocument {
		return p.position()
	}
	name := p.Name
	if p.Word != "" {
		name = p.Word + " " + name
	}
	parts := []string{name}
	if at := p.position(); at != "" {
		parts = append(parts, at)
	}
	parts = append(parts, p.Facts...)
	if p.FileNote {
		parts = append(parts, "the file begins with")
	}
	return strings.Join(parts, ", ")
}

// quoted are the lines the authors of the repository wrote.
func (p Place) quoted() []string {
	var out []string
	if p.Note != "" {
		out = append(out, p.Note)
	}
	if p.Excerpt != nil && p.Excerpt.Text != "" {
		out = append(out, strings.Split(p.Excerpt.Text, "\n")...)
	}
	return out
}

// text is everything the place says; numbers says it without line numbers,
// which prove no number of a sentence.
func (p Place) text() string {
	return strings.Join(append([]string{p.line()}, p.quoted()...), "\n")
}

func (p Place) numbers() string {
	name := p.Name
	if p.Kind == KindDocument {
		name = ""
	}
	return strings.Join(append(append([]string{name, p.File}, p.Facts...), p.quoted()...), "\n")
}

// maxField is the most characters of a name or fact in the package.
const maxField = 160

// field makes a name or fact from the repository safe to print in one line:
// no line breaks, no characters that do not show, credentials masked.
func field(s string) string {
	s = strings.Join(strings.Fields(visible(s)), " ")
	s = secretclass.HideLine(s)
	if r := []rune(s); len(r) > maxField {
		s = string(r[:maxField-1]) + "…"
	}
	return s
}

// hidden says whether a character does not show or changes the direction of
// the text around it.
func hidden(r rune) bool {
	if r == '\u2800' || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || r > unicode.MaxLatin1 && !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z) {
		return true // a blank braille cell, ignorable or not assigned
	}
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co) || unicode.Is(unicode.Variation_Selector, r) || r == unicode.ReplacementChar || r == '\u3164' || r == '\u115f' || r == '\u1160' || r == '\uffa0'
}

// manyMarks finds more than two accents on one letter.
func manyMarks(s string) bool {
	n := 0
	for _, r := range s {
		if n++; !unicode.Is(unicode.Mn, r) {
			n = 0
		}
		if n > 2 {
			return true
		}
	}
	return false
}

// visible replaces line breaks and tabs by spaces and drops what does not
// show: a text for the agent holds nothing a reader of it cannot see.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029':
			return ' '
		case hidden(r):
			return -1
		}
		return r
	}, s)
}

// Count writes a number with its noun: "1 route", "3 routes".
func Count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	switch {
	case strings.HasSuffix(noun, "s"):
		noun += "es"
	case strings.HasSuffix(noun, "y"):
		noun = strings.TrimSuffix(noun, "y") + "ies"
	default:
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
