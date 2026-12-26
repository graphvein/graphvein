package angularjs

import (
	"html"
	"regexp"
	"strings"
)

// element is one start tag with its attributes; text is a script's body.
type element struct {
	name  string
	attrs map[string]string
	text  string
	at    int // the offset of text
}

// document is what the pass reads of an HTML file: its start tags in order,
// the files its server-side includes name, and whether it holds another
// server-side directive.
type document struct {
	elements  []element
	includes  []string
	directive string
}

func space(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// rawText are the elements whose content is text, not tags.
var rawText = map[string]bool{"script": true, "style": true, "textarea": true, "title": true, "xmp": true, "iframe": true, "noembed": true, "noframes": true, "noscript": true}

var includeDirective = regexp.MustCompile(`^#\s*include\s+(?:file|virtual)="([^"$]+)"\s*$`)

// readHTML reads the start tags of an HTML file as a browser's tokenizer
// does; comments and the text of raw text elements hold no tags.
// The content of a template element is not part of the page.
func readHTML(src string) document {
	var d document
	template := 0
	for i := 0; i < len(src); {
		if src[i] != '<' {
			i++
			continue
		}
		rest := src[i:]
		if strings.HasPrefix(rest, "<!--") {
			body, _, found := strings.Cut(rest[4:], "-->")
			if strings.HasPrefix(body, "#") {
				if m := includeDirective.FindStringSubmatch(body); m != nil {
					d.includes = append(d.includes, m[1])
				} else if d.directive == "" {
					d.directive = strings.Join(strings.Fields(body), " ")
				}
			}
			if !found {
				return d
			}
			i += 4 + len(body) + 3
			continue
		}
		if template > 0 && len(rest) >= 10 && strings.EqualFold(rest[:10], "</template") {
			template--
		}
		if len(rest) < 2 || !letter(rest[1]) {
			i++
			continue
		}
		e, end := startTag(rest)
		i += end
		if rawText[e.name] {
			close := closing(src[i:], e.name)
			e.text, e.at = src[i:i+close], i
			i += close
		}
		if template == 0 {
			d.elements = append(d.elements, e)
		}
		if e.name == "template" {
			template++
		}
	}
	return d
}

// closing is the index of an element's end tag, or the text's length.
func closing(text, name string) int {
	lower := strings.ToLower(text)
	for from := 0; ; {
		at := strings.Index(lower[from:], "</"+name)
		if at < 0 {
			return len(text)
		}
		at += from
		after := at + 2 + len(name)
		if after >= len(text) || space(text[after]) || text[after] == '>' || text[after] == '/' {
			return at
		}
		from = after
	}
}

// startTag reads the start tag at the start of src and returns its length.
// The first of two attributes with one name counts.
func startTag(src string) (element, int) {
	i := 1
	for i < len(src) && !space(src[i]) && src[i] != '>' && src[i] != '/' {
		i++
	}
	e := element{name: strings.ToLower(src[1:i]), attrs: map[string]string{}}
	for i < len(src) {
		for i < len(src) && (space(src[i]) || src[i] == '/') {
			i++
		}
		if i >= len(src) {
			break
		}
		if src[i] == '>' {
			return e, i + 1
		}
		start := i
		for i < len(src) && !space(src[i]) && src[i] != '>' && src[i] != '/' && (src[i] != '=' || i == start) {
			i++
		}
		name := strings.ToLower(src[start:i])
		for i < len(src) && space(src[i]) {
			i++
		}
		value := ""
		if i < len(src) && src[i] == '=' {
			i++
			for i < len(src) && space(src[i]) {
				i++
			}
			if i < len(src) && (src[i] == '"' || src[i] == '\'') {
				quote := src[i]
				i++
				start = i
				for i < len(src) && src[i] != quote {
					i++
				}
				value = src[start:i]
				if i < len(src) {
					i++
				}
			} else {
				start = i
				for i < len(src) && !space(src[i]) && src[i] != '>' {
					i++
				}
				value = src[start:i]
			}
		}
		if _, given := e.attrs[name]; !given {
			e.attrs[name] = html.UnescapeString(value)
		}
	}
	return e, len(src)
}

// javascript reports a script element the browser runs.
func (e element) javascript() bool {
	if e.name != "script" {
		return false
	}
	kind, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(e.attrs["type"])), ";")
	kind = strings.TrimSpace(kind)
	if _, old := e.attrs["nomodule"]; old && kind != "module" {
		return false
	}
	switch kind {
	case "", "text/javascript", "application/javascript", "module", "text/ecmascript", "application/ecmascript", "application/x-javascript", "text/jscript":
		return true
	}
	return false
}

// prefixes are angularInit's attribute prefixes, in its order.
var prefixes = []string{"ng-", "data-ng-", "ng:", "x-ng-"}

// directive is the value of an AngularJS bootstrap attribute (`app` or
// `strict-di`) with one of angularInit's prefixes.
func (e element) directive(name string) (string, bool) {
	for _, prefix := range prefixes {
		if v, ok := e.attrs[prefix+name]; ok {
			return v, true
		}
	}
	return "", false
}
