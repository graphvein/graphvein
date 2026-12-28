package decision

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/mentions"
	"github.com/graphvein/graphvein/internal/scan"
)

// candidate is a file that a row DR-F1 to DR-F7 takes for a record.
type candidate struct {
	path, folder, number, day, row string
	kep                            string // the kep.yaml beside it
}

// anywhere are the folder names that hold records at any depth (row DR-F1);
// monorepos keep one such folder per package.
var anywhere = map[string]bool{
	"adr": true, "adrs": true, "architecture-decisions": true,
	"architecture_decisions": true, "architecture-decision-records": true,
}

// below are folder names that hold records only below one of the named
// parents (row DR-F2); "" is the repository root.
var below = map[string][]string{
	"decisions": {"doc", "docs", "documentation", "architecture"},
	"rfc":       {"", "doc", "docs"},
	"rfcs":      {"", "doc", "docs"},
	"beps":      {""},
	"oteps":     {""},
}

var (
	numberFirst = regexp.MustCompile(`^(?i:(?:adr|rfc|kep|bep|otep)[-_ ]?)?(\d{1,5})(?:[-_. ]|$)`)
	dateFirst   = regexp.MustCompile(`^(?i:(?:adr|rfc|kep|bep|otep)[-_ ]?)?(\d{4})-?(\d{2})-?(\d{2})(?:[-_. ]|$)`)
	monthFirst  = regexp.MustCompile(`^(?i:(?:adr|rfc|kep|bep|otep)[-_ ]?)?(?:19|20)\d{2}-(?:0[1-9]|1[0-2])(?:[-_. ]|$)`)
	placeholder = regexp.MustCompile(`^(?i:(?:adr|rfc|kep)[-_ ]?)?(?:N{3,}|n{3,}|X{3,}|x{3,}|YYYY.*)(?:[-_. ]|$)`)
	separators  = regexp.MustCompile(`[-_. ]+`)
)

// templateWords may stand beside "template" in the name of a template file. A
// record about templates has other words and stays a record.
var templateWords = map[string]bool{
	"adr": true, "rfc": true, "kep": true, "bep": true, "otep": true, "madr": true, "nygard": true,
	"decision": true, "record": true, "architecture": true, "architectural": true,
	"short": true, "long": true, "bare": true, "minimal": true, "full": true, "example": true,
}

func markup(ext string) bool {
	switch strings.ToLower(ext) {
	case ".md", ".markdown", ".mdx", ".adoc", ".asciidoc":
		return true
	}
	return false
}

func otherText(ext string) bool {
	switch strings.ToLower(ext) {
	case ".rst", ".txt", ".org":
		return true
	}
	return false
}

// candidates picks the files the rows take for records and the files of
// record folders that are left out, in path order.
func candidates(files map[string]*scan.File) ([]candidate, []LeftOut) {
	paths := make([]string, 0, 64)
	for p := range files {
		if markup(path.Ext(p)) || otherText(path.Ext(p)) {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	var found []candidate
	var out []LeftOut
	for _, p := range paths {
		c, reason, row := classify(p, files)
		switch {
		case reason != "":
			out = append(out, LeftOut{Path: p, Row: row, Reason: reason})
		case c != nil:
			found = append(found, *c)
		}
	}
	return withoutTranslations(found, out)
}

// classify returns the record a file may be, or why it is left out, or
// neither for a file outside every record folder.
func classify(p string, files map[string]*scan.File) (*candidate, Reason, string) {
	dir, base := path.Split(p)
	dir = strings.TrimSuffix(dir, "/")
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	folder, row := recordFolder(dir)
	kep := path.Join(dir, "kep.yaml")
	if files[kep] != nil && strings.EqualFold(base, "README.md") {
		folder, row = kepFolder(dir), "DR-F4"
	} else {
		kep = ""
	}
	if folder == "" {
		return nil, "", ""
	}
	if mentions.InTestData(p) {
		return nil, TestData, "DR-F11"
	}
	if !markup(ext) {
		if numberFirst.MatchString(stem) || dateFirst.MatchString(stem) {
			return nil, OtherFormat, "DR-F13"
		}
		return nil, "", ""
	}
	// The names below the record folder: folders and the file itself.
	inside := strings.Split(strings.TrimPrefix(p, folder+"/"), "/")
	for i, s := range inside {
		if i == len(inside)-1 {
			s = stem
		}
		if isTemplate(s) {
			return nil, Template, "DR-F8"
		}
	}
	c := &candidate{path: p, folder: folder, row: row, kep: kep}
	if kep != "" {
		c.number, c.day = nameParts(path.Base(dir))
		return c, "", ""
	}
	if row == "DR-F3" {
		c.number, _ = nameParts(stem)
		if c.number == "" || dir != folder {
			return nil, "", ""
		}
		return c, "", ""
	}
	low := strings.ToLower(stem)
	if dir != folder && (low == "readme" || low == "decision" || low == "index") {
		if number, day := nameParts(path.Base(dir)); number != "" || day != "" {
			c.number, c.day, c.row = number, day, "DR-F6"
			return c, "", ""
		}
	}
	number, day := nameParts(stem)
	name := numberFirst.ReplaceAllString(low, "")
	if day != "" {
		name = dateFirst.ReplaceAllString(low, "")
	}
	switch strings.Trim(name, "-_. ") {
	case "readme", "index", "toc", "summary":
		return nil, Index, "DR-F9"
	}
	c.number, c.day, c.row = number, day, "DR-F5"
	if number == "" && day == "" {
		c.row = "DR-F7"
	}
	return c, "", ""
}

// recordFolder is the deepest folder at or above dir that rows DR-F1 to DR-F3
// name.
func recordFolder(dir string) (string, string) {
	if dir == "" {
		return "", ""
	}
	parts := strings.Split(dir, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		name, parent := strings.ToLower(parts[i]), ""
		if i > 0 {
			parent = strings.ToLower(parts[i-1])
		}
		at := strings.Join(parts[:i+1], "/")
		switch {
		case anywhere[name]:
			return at, "DR-F1"
		case slices.Contains(below[name], parent):
			return at, "DR-F2"
		case name == "text" && i == 0:
			return at, "DR-F3"
		}
	}
	return "", ""
}

// kepFolder is the folder that holds a repository's enhancement proposals.
func kepFolder(dir string) string {
	parts := strings.Split(dir, "/")
	if i := slices.Index(parts, "keps"); i >= 0 && i < len(parts)-1 {
		return strings.Join(parts[:i+1], "/")
	}
	return path.Dir(dir)
}

// nameParts reads the number or the date a name starts with. A date is never
// a number, nor is the year of a month ("2025-01-notes").
func nameParts(name string) (number, day string) {
	if m := dateFirst.FindStringSubmatch(name); m != nil {
		if d := m[1] + "-" + m[2] + "-" + m[3]; validDay(d) {
			return "", d
		}
	}
	if m := numberFirst.FindStringSubmatch(name); m != nil && !monthFirst.MatchString(name) {
		return m[1], ""
	}
	return "", ""
}

func validDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func isTemplate(name string) bool {
	low := strings.ToLower(name)
	if placeholder.MatchString(name) || strings.HasPrefix(low, "0000-") && strings.HasSuffix(low, "-template") {
		return true
	}
	seen := false
	for _, w := range separators.Split(numberFirst.ReplaceAllString(low, ""), -1) {
		switch {
		case w == "template" || w == "templates":
			seen = true
		case w != "" && !templateWords[w]:
			return false
		}
	}
	return seen
}

// withoutTranslations leaves out the copies of a record in another language
// (row DR-F10): the same file name below a language folder, with the record at
// the path without that folder or in its English twin, or the record's name
// with a language before the extension.
func withoutTranslations(found []candidate, out []LeftOut) ([]candidate, []LeftOut) {
	have := map[string]bool{}
	for _, c := range found {
		have[c.path] = true
	}
	var keep []candidate
	for _, c := range found {
		if of := original(c.path, have); of != "" {
			out = append(out, LeftOut{Path: c.path, Row: "DR-F10", Reason: Translation, Of: of})
			continue
		}
		keep = append(keep, c)
	}
	return keep, out
}

func original(p string, have map[string]bool) string {
	parts := strings.Split(p, "/")
	for i, s := range parts[:len(parts)-1] {
		if !mentions.Translated(s) {
			continue
		}
		rest := slices.Concat(parts[:i], parts[i+1:])
		if o := strings.Join(rest, "/"); have[o] {
			return o
		}
		for _, en := range []string{"en", "en-US"} {
			if o := strings.Join(slices.Concat(parts[:i], []string{en}, parts[i+1:]), "/"); have[o] {
				return o
			}
		}
	}
	ext := path.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	if lang := path.Ext(stem); len(lang) > 1 && mentions.Translated(lang[1:]) {
		if o := strings.TrimSuffix(stem, lang) + ext; have[o] {
			return o
		}
	}
	return ""
}

// requestForComments says whether a file of a folder "text" is a request for
// comments: that folder name alone says nothing.
func requestForComments(d *document) bool {
	for _, it := range d.items {
		switch strings.ToLower(it.label) {
		case "rfc pr", "start date", "feature name":
			return true
		}
	}
	return false
}
