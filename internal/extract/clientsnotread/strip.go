package clientsnotread

import "strings"

// withoutStrings replaces every block comment and every string literal in
// quotes with a blank. An opener that nothing closes stays; the walk that
// found that out is not made again for the next one, so a text of unclosed
// openers takes one walk.
func withoutStrings(source string) string {
	var b strings.Builder
	last := 0
	open := map[byte]int{} // up to where no quote of the kind closes
	comments := true
	for i := 0; i < len(source); i++ {
		end := -1
		switch c := source[i]; c {
		case '/':
			if comments && strings.HasPrefix(source[i:], "/*") {
				k := strings.Index(source[i+2:], "*/")
				if comments = k >= 0; comments {
					end = i + 2 + k + 2
				}
			}
		case '\'', '"':
			if i < open[c] {
				continue
			}
			j := i + 1
			for ; j < len(source) && source[j] != c && source[j] != '\n'; j++ {
				if source[j] == '\\' {
					j++
				}
			}
			if j < len(source) && source[j] == c {
				end = j + 1
			} else {
				open[c] = min(j, len(source))
			}
		}
		if end > 0 {
			b.WriteString(source[last:i])
			b.WriteByte(' ')
			last, i = end, end-1
		}
	}
	return b.String() + source[last:]
}

// templateMarks are the delimiters of the template expressions, in the order
// they are looked for.
var templateMarks = [][2]string{{"{{", "}}"}, {"{%", "%}"}, {"<%", "%>"}, {"<?", "?>"}, {"${", "}"}}

// replaceTemplates replaces every template expression with replace of it.
func replaceTemplates(source string, replace func(string) string) string {
	var b strings.Builder
	last := 0
	unclosed := map[string]bool{}
	for i := 0; i < len(source); i++ {
		if c := source[i]; c != '{' && c != '<' && c != '$' {
			continue
		}
		for _, mark := range templateMarks {
			if unclosed[mark[0]] || !strings.HasPrefix(source[i:], mark[0]) {
				continue
			}
			k := strings.Index(source[i+2:], mark[1])
			if k < 0 {
				unclosed[mark[0]] = true
				continue
			}
			end := i + 2 + k + len(mark[1])
			b.WriteString(source[last:i])
			b.WriteString(replace(source[i:end]))
			last, i = end, end-1
			break
		}
	}
	return b.String() + source[last:]
}
