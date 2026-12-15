package rust

import (
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Token trees of the entry capture (grammar rows RSG-137, RSG-134..RSG-138,
// RSG-92, RSG-59): the parser keeps a token tree's named tokens as nodes
// and its anonymous tokens (punctuation, keywords, delimiters) as an
// ordered list without positions. entryTokens places each anonymous token
// between the named ones by the text between them (white space only may
// separate tokens there, as the parser skipped it), so the token order is
// the parser's own; a tree where that fails is kept as one unaligned
// token, which the link pass reads as nothing.

// tokens returns the contents of a token tree (or token tree pattern),
// without its own delimiters.
func (c *entryCapture) tokens(n *parse.Node) []facts.RsToken {
	if n == nil {
		return nil
	}
	_, list := c.tree(n)
	return list
}

// tree returns a token tree's delimiter and contents.
func (c *entryCapture) tree(n *parse.Node) (string, []facts.RsToken) {
	anon := n.Tokens
	pos := int(n.Start)
	var out []facts.RsToken
	ok := true
	// take places the anonymous tokens found in source[pos:end].
	take := func(end int) {
		for pos < end && ok {
			for pos < end && unicode.IsSpace(rune(c.source[pos])) {
				pos++
			}
			if pos >= end {
				return
			}
			if len(anon) == 0 {
				ok = false
				return
			}
			t := anon[0]
			if !strings.HasPrefix(string(c.source[pos:end]), t) {
				ok = false
				return
			}
			anon = anon[1:]
			out = append(out, facts.RsToken{Kind: facts.RsTokPunct, Text: t})
			pos += len(t)
		}
	}
	for _, ch := range n.Children {
		take(int(ch.Start))
		if !ok {
			break
		}
		if t, keep := c.token(ch); keep {
			out = append(out, t)
		}
		pos = int(ch.End)
	}
	if ok {
		take(int(n.End))
	}
	if !ok || len(anon) != 0 {
		return "", []facts.RsToken{{Kind: facts.RsTokUnaligned, Text: n.Text}}
	}
	// The first and last anonymous tokens are the tree's delimiters.
	delim := ""
	if len(out) >= 2 && out[0].Kind == facts.RsTokPunct && strings.Contains("([{", out[0].Text) && out[len(out)-1].Kind == facts.RsTokPunct {
		delim = out[0].Text
		out = out[1 : len(out)-1]
	}
	// Keywords are anonymous tokens: an identifier-like punct is an ident.
	for i := range out {
		if out[i].Kind == facts.RsTokPunct && isWord(out[i].Text) {
			out[i].Kind = facts.RsTokIdent
		}
	}
	return delim, exact(out)
}

func isWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

// token converts one named node of a token tree.
func (c *entryCapture) token(n *parse.Node) (facts.RsToken, bool) {
	line, col := int32(n.Row)+1, int32(n.Column)
	switch n.Kind {
	case "line_comment", "block_comment", "doc_comment":
		return facts.RsToken{}, false
	case "token_tree", "token_tree_pattern", "token_repetition", "token_repetition_pattern":
		d, list := c.tree(n)
		k := facts.RsTokTree
		if n.Kind == "token_repetition" || n.Kind == "token_repetition_pattern" {
			// `$( .. ) sep op`: Text "(", Tokens the group's contents,
			// Value the separator and operator as written.
			if len(list) >= 3 && list[0].Text == "$" && list[1].Text == "(" {
				close := -1
				for i := len(list) - 1; i >= 2; i-- {
					if list[i].Kind == facts.RsTokPunct && list[i].Text == ")" {
						close = i
						break
					}
				}
				if close > 0 {
					var tail strings.Builder
					for _, t := range list[close+1:] {
						tail.WriteString(t.Text)
					}
					return facts.RsToken{Kind: facts.RsTokRep, Text: "(", Tokens: list[2:close], Value: tail.String(), Line: line, Col: col}, true
				}
			}
			return facts.RsToken{Kind: facts.RsTokUnaligned, Text: n.Text, Line: line, Col: col}, true
		}
		return facts.RsToken{Kind: k, Text: d, Tokens: list, Line: line, Col: col}, true
	case "token_binding_pattern":
		// `$name:fragment` in a matcher.
		return facts.RsToken{Kind: facts.RsTokMeta, Text: facts.Text(n.Fields["name"]), Value: facts.Text(n.Fields["type"]), Line: line, Col: col}, true
	case "metavariable":
		return facts.RsToken{Kind: facts.RsTokMeta, Text: n.Text, Line: line, Col: col}, true
	case "identifier", "self", "super", "crate", "mutable_specifier", "primitive_type", "fragment_specifier":
		return facts.RsToken{Kind: facts.RsTokIdent, Text: n.Text, Line: line, Col: col}, true
	case "lifetime", "label":
		return facts.RsToken{Kind: facts.RsTokLife, Text: n.Text, Line: line, Col: col}, true
	case "string_literal", "raw_string_literal":
		t := facts.RsToken{Kind: facts.RsTokLit, Text: n.Text, Line: line, Col: col}
		if v, ok := StringLiteral(n.Text); ok {
			t.Value = v
		}
		return t, true
	}
	// Other literals (integer, float, char, boolean) and any other named
	// node: kept as a literal of its text.
	return facts.RsToken{Kind: facts.RsTokLit, Text: n.Text, Line: line, Col: col}, true
}

// tokenIdents records the identifier tokens of a token tree as value
// occurrences (context macro): a proven object's binding among them is
// visible to the closed-world rules whether or not the macro is read.
func (c *entryCapture) tokenIdents(fr *entryFrame, n *parse.Node, block int) {
	if fr == nil || n == nil {
		return
	}
	for _, ch := range n.Children {
		switch ch.Kind {
		case "identifier", "self":
			fr.f.Uses = append(fr.f.Uses, facts.RsEntryUse{Name: entryIdent(ch.Text), Ctx: facts.RsCtxMacro, Block: block, Span: rspan(ch)})
		case "token_tree", "token_repetition":
			c.tokenIdents(fr, ch, block)
		}
	}
}

// attribute reads an attribute item: its path, token tree or value, and
// the cfg, cfg_attr and derive forms the audit reads (RSG-14, RSG-195,
// RSG-197).
func (c *entryCapture) attribute(fr *entryFrame, item *parse.Node, block int, inner bool) facts.RsAttr {
	a := facts.RsAttr{Inner: inner, Span: rspan(item)}
	attr := firstOfKind(item, "attribute")
	if attr == nil {
		return a
	}
	for _, ch := range attr.Children {
		if ch != attr.Fields["arguments"] && ch != attr.Fields["value"] && !trivia(ch) {
			a.Path = pathText(ch)
			break
		}
	}
	if args := attr.Fields["arguments"]; args != nil {
		a.Delim, a.Args = c.tree(args)
		c.tokenIdents(fr, args, block)
	}
	if v := attr.Fields["value"]; v != nil {
		a.Value = c.constPtr(v)
	}
	switch a.Path {
	case "cfg":
		p := cfgPredicate(a.Args)
		a.Cfg = &p
	case "cfg_attr":
		parts := splitComma(a.Args)
		if len(parts) > 0 {
			p := cfgPredicate(parts[0])
			a.Cfg = &p
			for _, part := range parts[1:] {
				if t, ok := attrOfTokens(part); ok {
					t.Span = a.Span
					if t.Path == "derive" {
						t.Derives = derivePaths(t.Args)
					}
					a.Then = append(a.Then, t)
				}
			}
		}
	case "derive":
		a.Derives = derivePaths(a.Args)
	}
	return a
}

// splitComma splits a token list at its top-level commas (nested trees
// are single tokens), dropping empty parts.
func splitComma(list []facts.RsToken) [][]facts.RsToken {
	var out [][]facts.RsToken
	var cur []facts.RsToken
	for _, t := range list {
		if t.Kind == facts.RsTokPunct && t.Text == "," {
			if len(cur) > 0 {
				out = append(out, cur)
			}
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// tokenPath joins a leading path of identifier and `::` tokens; n is the
// number of tokens it took.
func tokenPath(list []facts.RsToken) (string, int) {
	var b strings.Builder
	i := 0
	for i < len(list) {
		t := list[i]
		switch {
		case t.Kind == facts.RsTokIdent:
			b.WriteString(entryIdent(t.Text))
		case t.Kind == facts.RsTokPunct && t.Text == "::":
			b.WriteString("::")
		default:
			return b.String(), i
		}
		i++
	}
	return b.String(), i
}

// attrOfTokens reads an attribute written as tokens (a cfg_attr's
// attribute): a path, then a token tree or `= literal`.
func attrOfTokens(list []facts.RsToken) (facts.RsAttr, bool) {
	p, n := tokenPath(list)
	if p == "" {
		return facts.RsAttr{}, false
	}
	a := facts.RsAttr{Path: p}
	rest := list[n:]
	switch {
	case len(rest) == 1 && rest[0].Kind == facts.RsTokTree:
		a.Delim, a.Args = rest[0].Text, rest[0].Tokens
	case len(rest) == 2 && rest[0].Text == "=" && rest[1].Kind == facts.RsTokLit:
		v := facts.RsExpr{Kind: facts.RsUnknown, Name: "literal", Value: rest[1].Text}
		if rest[1].Value != "" || strings.HasSuffix(rest[1].Text, "\"") {
			v = facts.RsExpr{Kind: facts.RsString, Value: rest[1].Value}
		}
		a.Value = &v
	case len(rest) == 0:
	default:
		a.Args = rest
	}
	if a.Path == "cfg" {
		p := cfgPredicate(a.Args)
		a.Cfg = &p
	}
	return a, true
}

// cfgPredicate reads a configuration predicate (Reference, "Conditional
// compilation"): `name`, `name = "value"`, `all(..)`, `any(..)`,
// `not(..)`, `true`, `false`; any other form is unknown.
func cfgPredicate(list []facts.RsToken) facts.RsCfg {
	if len(list) == 1 && list[0].Kind == facts.RsTokIdent && (list[0].Text == "true" || list[0].Text == "false") {
		return facts.RsCfg{Kind: facts.RsCfgBool, Value: list[0].Text}
	}
	if len(list) >= 1 && list[0].Kind == facts.RsTokIdent {
		name := entryIdent(list[0].Text)
		switch {
		case len(list) == 1:
			return facts.RsCfg{Kind: facts.RsCfgOption, Name: name}
		case len(list) == 3 && list[1].Text == "=" && list[2].Kind == facts.RsTokLit && list[2].Value != "" || len(list) == 3 && list[1].Text == "=" && list[2].Text == `""`:
			return facts.RsCfg{Kind: facts.RsCfgOption, Name: name, Value: list[2].Value}
		case len(list) == 2 && list[1].Kind == facts.RsTokTree && list[1].Text == "(" && (name == "all" || name == "any" || name == "not"):
			out := facts.RsCfg{Kind: name}
			for _, part := range splitComma(list[1].Tokens) {
				out.Args = append(out.Args, cfgPredicate(part))
			}
			if name == "not" && len(out.Args) != 1 {
				return facts.RsCfg{Kind: facts.RsCfgUnknown}
			}
			return out
		}
	}
	return facts.RsCfg{Kind: facts.RsCfgUnknown}
}

// derivePaths are the paths a derive attribute names.
func derivePaths(list []facts.RsToken) []string {
	var out []string
	for _, part := range splitComma(list) {
		if p, n := tokenPath(part); p != "" && n == len(part) {
			out = append(out, p)
		} else {
			out = append(out, "?")
		}
	}
	return out
}

// macroRead says why an invocation keeps its tokens (RsRead*), "" when it
// is read by no name.
func (c *entryCapture) macroRead(name string) string {
	bare, qualified := name, ""
	if i := strings.LastIndex(name, "::"); i >= 0 {
		bare, qualified = name[i+2:], strings.TrimPrefix(name[:i], "::")
	}
	top, _, _ := strings.Cut(qualified, "::")
	switch {
	case qualified == "" && c.rules[bare]:
		return facts.RsReadLocal
	case (qualified == "" || qualified == "std" || qualified == "core" || qualified == "alloc" || qualified == "std::ptr" || qualified == "core::ptr") && entryStdMacros[bare]:
		return facts.RsReadStd
	case facts.RsEntryLibrary(qualified) != "" && entryLibraryMacros[bare] || qualified == "" && entryLibraryMacros[bare]:
		return facts.RsReadLibrary
	case qualified != "" && reviewedMacros[top].has(bare) && !strings.Contains(qualified, "::"):
		return facts.RsReadReviewed
	case qualified == "" && reviewedBare(bare):
		return facts.RsReadReviewed
	case qualified == "" || top == "crate" || top == "self" || top == "super" || top == "$crate":
		if c.lite {
			return ""
		}
		return facts.RsReadCrate
	}
	return ""
}

// reviewedBare reports a bare macro name some reviewed crate exports (a
// `use` of that crate decides at link time).
func reviewedBare(name string) bool {
	for _, rc := range reviewedMacros {
		if rc.has(name) {
			return true
		}
	}
	return false
}

// macro records one macro invocation: its path, its tokens when the
// capture reads it by name, its exit or panic by name, its identifier
// occurrences, and an RSG-194 marker when no name reads it.
func (c *entryCapture) macro(fr *entryFrame, n *parse.Node, block int, position string) int {
	name := strings.TrimPrefix(pathText(n.Fields["macro"]), "")
	m := facts.RsEntryMacro{Name: name, Position: position, Func: frIndex(fr), Block: block, Span: rspan(n)}
	m.Read = c.macroRead(name)
	tt := firstOfKind(n, "token_tree")
	if tt != nil {
		if m.Read != "" {
			m.Delim, m.Tokens = c.tree(tt)
		} else if len(tt.Tokens) > 0 {
			m.Delim = tt.Tokens[0]
		}
	}
	index := len(c.out.Macros)
	c.out.Macros = append(c.out.Macros, m)
	c.macros[n] = index + 1
	if m.Read == "" || m.Read == facts.RsReadCrate {
		c.refuseRow(fr, "RSG-194", "macro_invocation", name, n, block)
	}
	bare := name
	if i := strings.LastIndex(name, "::"); i >= 0 {
		bare = name[i+2:]
	}
	if fr != nil {
		if k := entryExitMacros[bare]; k != "" && (m.Read == facts.RsReadStd || m.Read == facts.RsReadLocal) {
			fr.f.Exits = append(fr.f.Exits, facts.RsEntryExit{Kind: k, Name: name, Block: block, Span: rspan(n)})
		}
		c.tokenIdents(fr, tt, block)
		// Names a `let` in the tokens binds (a read macro's statement
		// form; link time expands what binds them).
		if tt != nil {
			var names []string
			toks := c.out.Macros[index].Tokens
			for i := 0; i+1 < len(toks); i++ {
				if toks[i].Kind == facts.RsTokIdent && toks[i].Text == "let" {
					j := i + 1
					if toks[j].Text == "mut" && j+1 < len(toks) {
						j++
					}
					if toks[j].Kind == facts.RsTokIdent {
						names = append(names, entryIdent(toks[j].Text))
					}
				}
			}
			if len(names) > 0 {
				fr.f.Bindings = append(fr.f.Bindings, facts.RsBinding{Kind: facts.RsBindMacro, Names: names, Block: block, Scope: block, Macro: index + 1, Span: rspan(n)})
			}
		}
	}
	return index + 1
}
