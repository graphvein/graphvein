package testcode

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Uses that give no import edge: an import in a Vue, Svelte, Astro, MDX or HTML
// file, one through an alias of a bundler, import.meta.glob, a worker's address.

var (
	mentionsCode = regexp.MustCompile(`\.(?:[cm]?[jt]sx?|vue|svelte|astro|mdx|html?)$`)
	// toolFile is the configuration of a tool that names files it checks, tests
	// or draws, none that the program uses.
	toolFile = regexp.MustCompile(`(?:^|/)(?:(?:vitest|jest|playwright|cypress|karma|eslint|prettier|knip|commitlint|lint-staged|stryker|codecept|wdio|oxlint|lingui|biome|stylelint)[\w.-]*\.(?:[cm]?[jt]s|json)|\.(?:storybook|eslintrc|ladle)[\w.-]*(?:/.*)?)$`)
	// globCall matches a call that loads or lists files by a pattern.
	globCall = regexp.MustCompile(`(?i)\b(?:glob\w*|fg|fastGlob)(?:\.\w+)?\s*(?:<[^()]*>)?\(\s*([^()]*)`)
	quoted   = regexp.MustCompile("[\"'`]([^\"'`\\s]{2,200})[\"'`]")
)

// globWord is in every text that globCall matches.
var globWord = regexp.MustCompile(`[gG][lL][oO][bB]|[fF][gG]`)

// quotedTexts is quoted.FindAllStringIndex(s, -1): it reads every script of a
// repository, for which the expression takes ten times as long.
func quotedTexts(s string) (out [][2]int) {
	for i := 0; i < len(s); {
		k := strings.IndexAny(s[i:], "\"'`")
		if k < 0 {
			break
		}
		i += k
		end := strings.IndexAny(s[i+1:], "\"'` \t\n\f\r")
		if end < 0 {
			break
		}
		text, next := s[i+1:i+1+end], i+1+end
		if c := s[next]; c == '"' || c == '\'' || c == '`' {
			if n := utf8.RuneCountInString(text); n >= 2 && n <= 200 {
				out = append(out, [2]int{i, next + 1})
				next++
			}
		}
		i = next
	}
	return out
}

// withoutCommentLines is commentLine.ReplaceAllString(s, "").
func withoutCommentLines(s string) string {
	var out strings.Builder
	kept := 0
	for at := 0; at < len(s); {
		text := strings.TrimLeft(s[at:], " \t\n\f\r")
		if strings.HasPrefix(text, "//") || strings.HasPrefix(text, "*") || strings.HasPrefix(text, "/*") || strings.HasPrefix(text, "<!--") {
			end := len(s)
			if k := strings.IndexByte(text, '\n'); k >= 0 {
				end = len(s) - len(text) + k
			}
			out.WriteString(s[kept:at])
			kept, at = end, end+1
			continue
		}
		k := strings.IndexByte(s[at:], '\n')
		if k < 0 {
			break
		}
		at += k + 1
	}
	if kept == 0 {
		return s
	}
	out.WriteString(s[kept:])
	return out.String()
}

// commentLine matches a line that is a comment.
var commentLine = regexp.MustCompile(`(?m)^\s*(?://|/?\*|<!--).*$`)

// importBefore matches what stands in front of a path that is imported or put
// together. A path without the end of a code file says only there that it is
// one: "/admin/posts" is an address.
var importBefore = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire|\bresolve|\bURL|\bjoin)\s*\(?\s*$`)

// users are the files that use p: those that import it and those that name it.
func (f *finder) users(p string) []string {
	if len(f.mentions[p]) == 0 {
		return f.importers[p]
	}
	return append(append([]string(nil), f.importers[p]...), f.mentions[p]...)
}

// pathEnd is the last two parts of a path without its extension; the index of a
// folder is named by the folder.
func pathEnd(p string) string {
	p = codeEnd.ReplaceAllString(p, "")
	p = strings.TrimSuffix(p, "/index")
	parts := strings.Split(p, "/")
	if len(parts) < 2 {
		return ""
	}
	return strings.Join(parts[len(parts)-2:], "/")
}

// readMentions finds the files of folders of helpers that a quoted path in
// another file stands for.
func (f *finder) readMentions() map[string][]string {
	out := map[string][]string{}
	byEnd := map[string][]string{}
	var wanted []string
	for _, p := range f.files {
		if !scriptCode.MatchString(p) || f.named[p] || !helperFolder.MatchString("/"+path.Dir(p)+"/") && !f.inSuite(p) {
			continue
		}
		wanted = append(wanted, p)
		if end := pathEnd(p); end != "" {
			byEnd[end] = append(byEnd[end], p)
		}
	}
	if len(wanted) == 0 {
		return out
	}
	for _, from := range f.files {
		if f.named[from] || !mentionsCode.MatchString(from) || toolFile.MatchString(from) {
			continue
		}
		source := withoutCommentLines(string(f.in.Sources[from]))
		var texts, globs []string
		if vitestFile.MatchString(path.Base(from)) {
			for _, v := range literals(source) {
				if len(v.path) == 0 || v.path[0] != "test" {
					texts = append(texts, v.text)
				}
			}
		} else {
			for _, m := range quotedTexts(source) {
				text := source[m[0]+1 : m[1]-1]
				if !strings.Contains(text, "/") || strings.Contains(text, "*") {
					continue // no path (below)
				}
				plain, _, _ := strings.Cut(text, "?")
				if codeEnd.MatchString(plain) || importBefore.MatchString(source[max(0, m[0]-24):m[0]]) {
					texts = append(texts, text)
				}
			}
		}
		if !strings.Contains(source, "*") || !globWord.MatchString(source) {
			source = "" // no pattern, or no call that takes one
		}
		for _, m := range globCall.FindAllStringSubmatch(source, -1) {
			for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
				if strings.Contains(q[1], "*") {
					globs = append(globs, q[1])
				}
			}
		}
		seen := map[string]bool{from: true}
		add := func(p string) {
			if !seen[p] {
				seen[p] = true
				out[p] = append(out[p], from)
			}
		}
		for _, text := range texts {
			if !strings.Contains(text, "/") || strings.Contains(text, "*") {
				continue
			}
			text, _, _ = strings.Cut(text, "?")
			text = strings.TrimSuffix(text, "/")
			if strings.HasPrefix(text, ".") {
				if p := f.target(path.Dir(from), text); p != "" {
					add(p)
					continue
				}
			}
			for _, p := range byEnd[pathEnd(text)] {
				add(p)
			}
		}
		for _, text := range globs {
			if strings.HasPrefix(text, "!") {
				continue
			}
			at := path.Join(path.Dir(from), text)
			if !strings.HasPrefix(text, ".") {
				_, rest, ok := strings.Cut(text, "/")
				if !ok || strings.HasPrefix(text, "*") {
					continue
				}
				// /src/x/*.js, ~/x/*.js, @/x/*.js
				at = "**/" + rest
			}
			if re, ok := glob(at); ok {
				for _, p := range wanted {
					if re.MatchString(p) {
						add(p)
					}
				}
			}
		}
	}
	return out
}
