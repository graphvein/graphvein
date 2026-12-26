package clients

import (
	"regexp"
	"strings"
)

// Which occurrences the axios audit does not admit rewrite a request's
// address (row AX-G1), and which it only cannot read (row AX-U1). An
// occurrence rewrites when its text says so: a key of the axios config that
// is not URL-keeping (keyKeepsURL) is written, deleted or given in an
// object literal, in the statement that holds the occurrence, in the
// functions it registers, or in the functions those call by name. The
// check is wide on purpose: a wrong yes loses a link, a wrong no leaves the
// link inferred with its place named.

// addressKeys are the config keys whose write may change the address, the
// method or the sender of a request.
var addressKeys = func() []string {
	var out []string
	for _, k := range axiosConfigKeys {
		if !keyKeepsURL(k) {
			out = append(out, k)
		}
	}
	return out
}()

var (
	addressMember = regexp.MustCompile(`\.\s*(` + strings.Join(addressKeys, "|") + `)\b`)
	addressEntry  = regexp.MustCompile(`[{,]\s*(?:get\s+)?['"]?(` + strings.Join(addressKeys, "|") + `)\b['"]?\s*(?:[:,(}])`)
	addressIndex  = regexp.MustCompile(`\[\s*['"` + "`" + `](` + strings.Join(addressKeys, "|") + `)['"` + "`" + `]\s*\]`)
	fileAddress   = regexp.MustCompile(`\.\s*(baseURL|url|method|adapter)\b`)
	calledName    = regexp.MustCompile(`(?:^|[^\w$.])([A-Za-z_$][\w$]*)\s*\(`)
	usedName      = regexp.MustCompile(`(?:^|[^\w$.])([A-Za-z_$][\w$]*)`)
)

// writesMember reports a member matched by re that is the target of a
// write anywhere in the text.
func writesMember(c *codeText, re *regexp.Regexp) bool {
	code := c.code
	c.spend(expressionSteps * len(code))
	for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
		if writtenTarget(c, memberChainStart(c, m[2]), m[3]) {
			return true
		}
	}
	return false
}

// textWritesAddress reports whether a piece of code (src holds its strings)
// writes an address key.
func textWritesAddress(c *codeText, src string) bool {
	code := c.code
	c.spend(2 * expressionSteps * len(code))
	if writesMember(c, addressMember) || addressEntry.MatchString(code) || addressEntry.MatchString(src) {
		return true
	}
	for _, m := range addressIndex.FindAllStringIndex(src, -1) {
		if assignedAt(src[m[1]:]) || wordBefore(strings.TrimRight(src[:memberChainStart(c, m[0])], " \t\r\n"), "delete") {
			return true
		}
	}
	return false
}

// statementAt returns the extent of the statement holding offset at.
func statementAt(c *codeText, at int) (int, int) {
	code := c.code
	from := c.enclosingOpen(at)
	for from >= 0 && (code[from] != '{' || objectBrace(c, from)) {
		from = c.enclosingOpen(from)
	}
	start := statementStart(c, from+1, at)
	return start, max(statementEnd(c, start), at)
}

// rewritesAddress reports whether the occurrence of `defaults` or
// `interceptors` at offset at rewrites the address by its text. followed
// says that the member is one of a followed axios object: writes elsewhere
// in its file (through a local the statement binds) count too, but for the
// recorded base writes.
func rewritesAddress(c *codeText, src string, at int, followed bool, recorded map[int]bool, imported importedText, texts *sourceTexts, statements map[[2]int]bool) bool {
	code := c.code
	start, end := statementAt(c, at)
	if name := leadingName(code[at:]); name == "defaults" {
		links, stop := postfixChain(c, at+len(name))
		begin := memberChainStart(c, at)
		if len(links) == 0 && writtenTarget(c, begin, at+len(name)) {
			return true
		}
		if len(links) > 0 {
			if links[0].kind == '.' && keyKeepsURL(links[0].name) {
				return false
			}
			if writtenTarget(c, begin, stop) {
				return true
			}
		}
	}
	// The rest is one answer for every occurrence of the statement.
	key := [2]int{start, end}
	rewrites, known := statements[key]
	if !known {
		rewrites = statementRewrites(c, src, start, end, imported, texts)
		statements[key] = rewrites
	}
	return rewrites || followed && c.writesAddress(recorded)
}

// statementRewrites reports whether the statement [start,end), a function it
// names or one those call writes an address key.
func statementRewrites(c *codeText, src string, start, end int, imported importedText, texts *sourceTexts) bool {
	stmt := c.code[start:end]
	if textWritesAddress(c.part(stmt), src[start:end]) {
		return true
	}
	// The functions the statement names, and the ones those call.
	seen := map[string]bool{}
	pending := []string{}
	add := func(names []string) {
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				pending = append(pending, n)
			}
		}
	}
	add(c.part(stmt).namesBy(usedName))
	for i := 0; i < len(pending) && i < 256 && !c.spent(); i++ {
		if f := c.function(pending[i]); f.ok {
			if f.rewrites(c) {
				return true
			}
			add(f.calledNames(c))
			continue
		}
		if imported == nil || !importBound(c, pending[i], texts) {
			continue
		}
		if module, _, text, ok := imported(pending[i]); ok {
			if textWritesAddress(c.part(text), text) {
				return true
			}
			// The helpers of the function's own module.
			for _, name := range c.part(text).namesBy(calledName) {
				if helper := module.function(name); helper.ok && helper.rewrites(module) {
					return true
				}
			}
		}
	}
	return false
}

// writesAddress reports a member write of an address key anywhere in the
// file. recorded holds the ends of the receivers of the module-level
// `X.defaults.baseURL = V` statements the audit applies as the object's base:
// such a statement is read, and is no other write.
func (c *codeText) writesAddress(recorded map[int]bool) bool {
	if c.written == nil {
		written := false
		c.spend(expressionSteps * len(c.code))
		for _, m := range fileAddress.FindAllStringSubmatchIndex(c.code, -1) {
			if !recordedWrite(c, m[0], recorded) && writtenTarget(c, memberChainStart(c, m[2]), m[3]) {
				written = true
				break
			}
		}
		c.written = &written
	}
	return *c.written
}

// recordedWrite reports the `.baseURL` at dot of a recorded base write.
func recordedWrite(c *codeText, dot int, recorded map[int]bool) bool {
	if len(recorded) == 0 {
		return false
	}
	owner, ok := strings.CutSuffix(c.before(dot), "defaults")
	if !ok {
		return false
	}
	receiver, ok := strings.CutSuffix(strings.TrimRight(owner, " \t\r\n"), ".")
	return ok && recorded[len(strings.TrimRight(receiver, " \t\r\n"))]
}

// namesBy lists the first group of every match, each name once.
func (c *codeText) namesBy(re *regexp.Regexp) []string {
	c.spend(expressionSteps * len(c.code))
	var out []string
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatchIndex(c.code, -1) {
		if name := c.code[m[2]:m[3]]; !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

var (
	addressWord = regexp.MustCompile(`(^|[^\w$])(defaults|interceptors|` + strings.Join(addressKeys, "|") + `)\b`)
	writeAfter  = regexp.MustCompile(`^\s*['"` + "`" + `]?\s*\]?\s*(?:=[^=>]|\?\?=|\|\|=|&&=|\+=)`)
)

// callNamesAddress reports whether the arguments of the call [start,end)
// name `defaults`, `interceptors` or an address key: as an option, a string
// or a written member (`e.config.url` only reads one).
func (f *follower) callNamesAddress(start, end int) bool {
	text := f.code
	if f.scripts != "" {
		text = f.scripts
	}
	open := strings.IndexByte(text[start:end], '(')
	if open < 0 {
		return false
	}
	f.text.spend(expressionSteps * (end - start))
	args, ok := stripComments(text[start+open+1 : end])
	if !ok {
		return true
	}
	for _, m := range addressWord.FindAllStringSubmatchIndex(args, -1) {
		if args[m[2]:m[3]] == "." && f.code[start+open+1+m[2]] == '.' && !writeAfter.MatchString(args[m[5]:]) {
			continue
		}
		return true
	}
	return false
}

// escapeRewrites reports whether the statement where the tracking lost an
// axios object names its `defaults` or `interceptors` and an address is
// written there or, through a local, in the file.
func escapeRewrites(c *codeText, src string, at int, recorded map[int]bool) bool {
	code := c.code
	start, end := statementAt(c, at)
	c.spend(end - start)
	if text, ok := stripComments(src[start:end]); ok && !strings.Contains(text, "defaults") && !strings.Contains(text, "interceptors") {
		return false
	}
	return textWritesAddress(c.part(code[start:end]), src[start:end]) || c.writesAddress(recorded)
}
