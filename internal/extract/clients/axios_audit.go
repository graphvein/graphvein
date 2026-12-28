package clients

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// The repository-wide axios audit (rows WO-R3, WO-R4, AX-O-R2 and AX-G1 of
// docs/extract/clients.md, "Wrapper objects, URL builders and document
// bases (T125)"). Request interceptors and defaults are process-wide state
// of an axios object: one statement anywhere in the bundle can change the
// URL or the method of every request. The audit admits a closed list of
// shapes for the two names `defaults` and `interceptors` and refuses every
// other occurrence of them in production code, whatever the object they are
// read from: no value's axios origin is ruled out by the text.
//
// Admitted shapes (anything else refuses):
//
//   - `X.defaults.K…` (also `?.`) with K a key of axiosKeepsURL or a name
//     that is no axios request config key, in any read or write form, and
//     a call `X.defaults(…)` (an axios defaults object is no function);
//   - `X.defaults.baseURL = V` where the statement is the module-level write
//     the parser records (facts.ClientDefault) on an object the resolver
//     reads as axios: its base is applied to direct and instance calls by
//     the existing rule, and it refuses the WO-1 and AX-O-1 rows (WO-R4);
//   - `N.defaults.baseURL = E` anywhere, a whole statement, with N the file's
//     default import of 'axios' (bound by nothing else in the file) and E an
//     empty string literal, null or undefined, in a repository with no
//     recorded base write: axios joins a base only when it is not empty
//     (row WO-R4, emptyBaseWrite);
//   - `X.interceptors.request.use(F)` or `use(F, R)` where F is an inline
//     function or a function of the same file whose body is the closed
//     statement list of interceptorKeepsURL, and R is absent, null,
//     undefined or a handler that only rejects;
//   - `X.interceptors.request.eject(…)`, `.clear()`, and every
//     `X.interceptors.response.use|eject|clear(…)` (a response interceptor
//     runs after the request is sent);
//   - an object literal key `defaults` or `interceptors` that is neither a
//     destructuring pattern nor a direct call argument (a literal passed to
//     a call can be merged into an axios object);
//   - a variable that happens to be called `defaults` or `interceptors`
//     (its value comes from one of the forms above or from elsewhere).
//
// Files the bundler runs but the audit does not read as JS/TS (.vue,
// .svelte, .astro, .html, .htm) are read through their script blocks (and
// an .astro frontmatter); outside them any member `.defaults` or
// `.interceptors` refuses.

// axiosKeepsURL lists the axios 1.21.0 request config keys (index.d.ts,
// AxiosRequestConfig) that do not change the request's method, URL,
// destination or the code that sends it. The other keys of that interface,
// axiosConfigKeys minus these, refuse: url, method, baseURL,
// allowAbsoluteUrls, params, paramsSerializer, transformRequest (it runs
// with the config as `this`), adapter, transport, env, fetchOptions,
// socketPath, allowedSocketPaths, lookup, family, beforeRedirect. An
// httpAgent or httpsAgent, like a proxy, opens the connection for the
// request's own URL and method.
var axiosKeepsURL = map[string]bool{
	"headers": true, "withXSRFToken": true, "xsrfCookieName": true, "xsrfHeaderName": true, "withCredentials": true,
	"auth": true, "timeout": true, "timeoutErrorMessage": true, "responseType": true, "responseEncoding": true,
	"transformResponse": true, "validateStatus": true, "maxContentLength": true, "maxBodyLength": true,
	"maxRedirects": true, "maxRate": true, "decompress": true, "proxy": true, "httpAgent": true, "httpsAgent": true, "cancelToken": true, "signal": true,
	"transitional": true, "insecureHTTPParser": true, "onUploadProgress": true, "onDownloadProgress": true,
	"formSerializer": true, "parseReviver": true, "httpVersion": true, "formDataHeaderPolicy": true,
	"redact": true, "sensitiveHeaders": true, "data": true,
}

// axiosConfigKeys are all top-level keys of AxiosRequestConfig in axios
// 1.21.0 (TestAxiosAuditKeys keeps the two lists consistent).
var axiosConfigKeys = []string{
	"url", "method", "baseURL", "allowAbsoluteUrls", "transformRequest", "transformResponse", "headers", "params",
	"paramsSerializer", "data", "timeout", "timeoutErrorMessage", "withCredentials", "adapter", "auth", "responseType",
	"responseEncoding", "xsrfCookieName", "xsrfHeaderName", "onUploadProgress", "onDownloadProgress",
	"maxContentLength", "validateStatus", "maxBodyLength", "maxRedirects", "maxRate", "beforeRedirect", "socketPath",
	"allowedSocketPaths", "transport", "httpAgent", "httpsAgent", "proxy", "cancelToken", "decompress", "transitional",
	"signal", "insecureHTTPParser", "env", "formSerializer", "family", "lookup", "withXSRFToken", "parseReviver",
	"fetchOptions", "httpVersion", "formDataHeaderPolicy", "redact", "sensitiveHeaders",
}

var axiosConfigKey = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range axiosConfigKeys {
		m[k] = true
	}
	return m
}()

// keyKeepsURL reports whether a member K of an axios config or defaults
// object may be read and written without changing a request's method, URL
// or sender: a key of axiosKeepsURL, or a name axios does not read (and
// not one that reaches the object's prototype).
func keyKeepsURL(k string) bool {
	switch k {
	case "__proto__", "constructor", "prototype", "__defineGetter__", "__defineSetter__":
		return false
	}
	return axiosKeepsURL[k] || !axiosConfigKey[k]
}

// auditFinding is one occurrence the audit does not admit.
type auditFinding struct {
	// row is WO-R3 for interceptors, WO-R4 for defaults, AX-T2 for a
	// place the tracking could not follow.
	row, site string
	// rewrites marks an occurrence whose text writes a request's address
	// (rewritesAddress); without it the occurrence is only not read.
	rewrites bool
	// objects are the axios objects it concerns (nil: any), and inherited
	// that the objects created from them are concerned too: `create`
	// copies the defaults, not the interceptors.
	objects   origins
	inherited bool
	// file and at are the place of a `defaults` or `interceptors` name.
	file string
	at   int
}

// axiosAudit is the outcome of the audit.
type axiosAudit struct {
	// row and site name the first finding; empty when none.
	row, site string
	findings  []auditFinding
	// baseWrites are the admitted `defaults.baseURL` writes (WO-R4 for
	// the WO-1 and AX-O-1 rows only), each about the object written.
	baseWrites []auditFinding
	// effects are the interceptors whose writes of the address are read
	// (rows IW-1 to IW-4), guards the writes that only another build runs
	// (row IW-5).
	effects []interceptorFinding
	guards  []guardFinding
	// tracking is the axios value tracking the audit ran under (row
	// AX-T1).
	tracking axiosTracking
	// builds are the workspace build outputs the audit reads as their
	// sources (row AX-B1).
	builds []typescript.BuildUse
}

// refused reports whether some occurrence is not admitted.
func (a axiosAudit) refused() bool { return len(a.findings) > 0 }

func (a *axiosAudit) find(f auditFinding) {
	if len(a.findings) == 0 {
		a.row, a.site = f.row, f.site
	}
	a.findings = append(a.findings, f)
}

// about returns the findings that concern the object key: those naming it
// or naming no object, and those on objects it was created from. An object
// the tracking does not know is concerned by all.
func (a axiosAudit) about(key string) []auditFinding {
	return a.concerning(key, a.findings)
}

// concerning selects the findings of a list that concern the object key.
func (a axiosAudit) concerning(key string, findings []auditFinding) []auditFinding {
	if len(findings) == 0 {
		return nil
	}
	_, created := a.tracking.parents[key]
	known := created || key == defaultOrigin
	ancestors := origins{}
	pending := []string{key}
	for len(pending) > 0 {
		k := pending[0]
		pending = pending[1:]
		for p := range a.tracking.parents[k] {
			if !ancestors[p] {
				ancestors[p] = true
				pending = append(pending, p)
			}
		}
	}
	var out []auditFinding
	for _, f := range findings {
		concerned := !known || f.objects == nil || f.objects[key]
		if !concerned && f.inherited {
			for p := range ancestors {
				concerned = concerned || f.objects[p]
			}
		}
		if concerned {
			out = append(out, f)
		}
	}
	return out
}

// axiosReading is what the audit says about one axios object: refused
// (row and site of an occurrence that rewrites its requests), or read under
// builds (row AX-B1), or read but for the places not followed (row AX-U1).
type axiosReading struct {
	refused   bool
	row       string
	builds    []typescript.BuildUse
	places    []string
	baseWrite bool
	// effects are what the object's interceptors do to an address, one list
	// per interceptor; guards the builds its links assume not to be made.
	effects []appliedEffects
	guards  []buildGuard
}

// audit runs the audit once.
func (r *resolver) audit() axiosAudit {
	if r.axios == nil {
		a := r.runAudit()
		if a.refused() {
			r.axiosBuilt = r.builtAudit()
		}
		r.axios = &a
	}
	return *r.axios
}

// axiosReadingOf reads the audit for the object v.
func (r *resolver) axiosReadingOf(v object) axiosReading {
	if r.collectingDefaults {
		// Not built yet: refuse without keeping the outcome.
		return axiosReading{refused: true, row: "WO-R4"}
	}
	key := objectKey(v)
	if old, ok := r.axiosReadings[key]; ok {
		return old
	}
	a := r.audit()
	out := axiosReading{baseWrite: len(a.concerning(key, a.baseWrites)) > 0}
	rewrites := func(list []auditFinding) bool {
		for _, f := range list {
			if f.rewrites {
				out.refused, out.row = true, f.row
				return true
			}
		}
		return false
	}
	list := a.about(key)
	if len(list) > 0 && !rewrites(list) {
		built := []auditFinding(nil)
		if r.axiosBuilt != nil {
			built = r.axiosBuilt.about(key)
		}
		switch {
		case r.axiosBuilt != nil && rewrites(built):
		case r.axiosBuilt != nil && len(built) == 0:
			out.builds = r.axiosBuilt.builds
		default:
			seen := map[string]bool{}
			for _, f := range list {
				if !seen[f.site] {
					seen[f.site] = true
					out.places = append(out.places, f.site)
				}
			}
			sort.Strings(out.places)
		}
	}
	if len(out.builds) > 0 {
		a = *r.axiosBuilt
	}
	a.applyEffects(key, &out)
	if r.axiosReadings == nil {
		r.axiosReadings = map[string]axiosReading{}
	}
	r.axiosReadings[key] = out
	return out
}

// runAudit tracks the axios objects and audits the repository.
func (r *resolver) runAudit() axiosAudit {
	// Row AX-T1: only the members read on a followed axios object are
	// judged.
	woTag("AX-T1")
	t := r.trackAxios(r.woRules)
	a := r.readFindings(auditAxios(r.parsedSources(), r.woRules, r.defaultsWriteEnds, t.sites, r.importedFunction, r.texts))
	if len(t.escapes) > 0 {
		woTag("AX-T2")
		// Row AX-T2: an object that left the tracking may be any value
		// whose `defaults` or `interceptors` some statement rewrites.
		lost := origins{}
		for _, e := range t.escapes {
			src := r.source(e.file).src
			site := r.texts.site(e.file, src, e.at)
			if e.gaveUp {
				site = e.file
			}
			f := auditFinding{row: "AX-T2", site: site, rewrites: e.written || !e.gaveUp && escapeRewrites(r.source(e.file).text(), src, e.at, r.defaultsWriteEnds[e.file]), objects: e.objects, inherited: true}
			if e.reason == "member written" {
				// `X.get = f`: X is followed on, and an instance created
				// from it has request members of its own.
				f.inherited = false
			} else {
				lost.merge(e.objects)
			}
			a.find(f)
		}
		if len(lost) > 0 {
			for _, f := range auditAxios(r.parsedSources(), r.woRules, r.defaultsWriteEnds, nil, r.importedFunction, r.texts).findings {
				if f.file != "" && auditedJS(f.file) {
					if f.row == "WO-R3" {
						if effects, object, ok := r.interceptorEffects(f.file, f.at); ok && (len(effects) == 0 || a.applied(f.file, f.at, object)) {
							continue
						}
					} else if guard, ok := r.adapterGuard(f.file, f.at); ok {
						f.objects, f.inherited = lost, true
						a.guards = append(a.guards, guardFinding{finding: f, guard: guard})
						continue
					}
				}
				f.objects, f.inherited = lost, true
				a.find(f)
			}
		}
	}
	// A file that was not parsed is not read here either (a bundle of
	// megabytes, a file the grammar cannot take): it may import any object.
	for _, file := range r.unreadFiles() {
		woTag("AX-N3")
		a.find(auditFinding{row: "AX-T2", site: file, inherited: true})
	}
	a.tracking = t
	return a
}

// parsedSources are the sources without the files that were not parsed.
func (r *resolver) parsedSources() map[string][]byte {
	if len(r.unparsed) == 0 {
		return r.sources
	}
	if r.parsed == nil {
		r.parsed = map[string][]byte{}
		for file, data := range r.sources {
			if !r.unparsed[file] {
				r.parsed[file] = data
			}
		}
	}
	return r.parsed
}

// unreadFiles are the production scripts and pages that were not parsed.
func (r *resolver) unreadFiles() []string {
	var out []string
	for file := range r.unparsed {
		if _, ok := r.sources[file]; ok && (auditedJS(file) || scriptExtensions[path.Ext(file)]) && testscope.Classify(file, r.woRules) != testscope.Test {
			out = append(out, file)
		}
	}
	sort.Strings(out)
	return out
}

// scriptExtensions are the files the bundler runs whose script the audit
// reads in blocks.
var scriptExtensions = map[string]bool{".vue": true, ".svelte": true, ".astro": true, ".html": true, ".htm": true}

func auditedJS(file string) bool {
	switch path.Ext(file) {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts":
		return !strings.HasSuffix(file, ".d.ts") && !strings.HasSuffix(file, ".d.mts") && !strings.HasSuffix(file, ".d.cts")
	}
	return false
}

// auditAxios scans the production sources. baseWrites holds, by file, the
// offsets just past the receiver of each recorded module-level
// `defaults.baseURL` write on an axios object. With only (row AX-T1), only
// the `defaults` and `interceptors` members at those offsets are judged;
// with nil, every occurrence of the two names is.
//
// imported, when set, returns the text of the module defining a
// function a file imports by name and the function's text: an interceptor
// imported from another module is judged in that module.
func auditAxios(sources map[string][]byte, rules testscope.Rules, baseWrites map[string]map[int]bool, only map[string]map[int]origins, imported func(file, name string) (module *codeText, src, text string, ok bool), texts *sourceTexts) axiosAudit {
	files := make([]string, 0, len(sources))
	for file := range sources {
		if (auditedJS(file) || scriptExtensions[path.Ext(file)]) && testscope.Classify(file, rules) != testscope.Test {
			files = append(files, file)
		}
	}
	sort.Strings(files)
	out := axiosAudit{}
	// An empty base write erases a base another statement wrote, and which
	// of the two runs last is not read: with a recorded write it refuses.
	recorded := false
	for _, ends := range baseWrites {
		recorded = recorded || len(ends) > 0
	}
	for _, file := range files {
		src := string(sources[file])
		var blocks [][2]int
		if auditedJS(file) {
			blocks = [][2]int{{0, len(src)}}
		} else {
			var outside string
			blocks, outside = scriptBlocks(src, path.Ext(file) == ".astro")
			if at := outsideMember.FindStringIndex(outside); at != nil {
				_, end := postfixChain(newCodeText(outside), at[1])
				out.find(auditFinding{row: auditRow(outside[at[0]:at[1]]), site: texts.site(file, src, at[0]), rewrites: assignedAt(outside[end:]), inherited: true})
			}
		}
		for _, b := range blocks {
			var sites map[int]origins
			if only != nil {
				if sites = only[file]; sites == nil {
					continue
				}
			}
			var fromImport importedText
			if imported != nil {
				file := file
				fromImport = func(name string) (*codeText, string, string, bool) { return imported(file, name) }
			}
			// A block is read as a text of its own; its offsets start at b[0].
			list, base := auditJS(src[b[0]:b[1]], within(baseWrites[file], b), !recorded, within(sites, b), fromImport, texts)
			for _, at := range base {
				at += b[0]
				out.baseWrites = append(out.baseWrites, auditFinding{row: "WO-R4", site: texts.site(file, src, at), objects: sites[at], inherited: true})
			}
			for _, f := range list {
				f.at += b[0]
				if f.rest {
					// The objects of every place not judged, and those made
					// from them: an interceptor among the rest may rewrite
					// the requests of any.
					var objects origins
					if sites != nil {
						objects = origins{}
						for at, o := range sites {
							if at >= f.at && at < b[1] {
								objects.merge(o)
							}
						}
					}
					texts.giveUp(file)
					out.find(auditFinding{row: f.row, site: file, objects: objects, inherited: true})
					continue
				}
				out.find(auditFinding{row: f.row, site: texts.site(file, src, f.at), rewrites: f.rewrites, objects: sites[f.at], inherited: f.row == "WO-R4", file: file, at: f.at})
			}
		}
	}
	return out
}

var outsideMember = regexp.MustCompile(`(\.|\?\.)\s*(defaults|interceptors)\b|\[\s*['"` + "`" + `](defaults|interceptors)['"` + "`" + `]\s*\]`)

func auditRow(text string) string {
	if strings.Contains(text, "interceptors") {
		return "WO-R3"
	}
	return "WO-R4"
}

func siteAt(file, src string, at int) string {
	return fmt.Sprintf("%s:%d", file, strings.Count(src[:at], "\n")+1)
}

var scriptTag = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script\s*>`)

// scriptBlocks returns the script block extents of a component or page
// (and, for .astro, the frontmatter between the leading `---` fences) and
// the text outside them, blanked inside the blocks.
func scriptBlocks(src string, astro bool) ([][2]int, string) {
	var blocks [][2]int
	if astro {
		trimmed := strings.TrimLeft(src, " \t\r\n")
		if strings.HasPrefix(trimmed, "---") {
			start := len(src) - len(trimmed) + 3
			if end := strings.Index(src[start:], "\n---"); end >= 0 {
				blocks = append(blocks, [2]int{start, start + end})
			} else {
				blocks = append(blocks, [2]int{start, len(src)})
			}
		}
	}
	for _, m := range scriptTag.FindAllStringSubmatchIndex(src, -1) {
		blocks = append(blocks, [2]int{m[2], m[3]})
	}
	outside := []byte(src)
	for _, b := range blocks {
		for i := b[0]; i < b[1]; i++ {
			if outside[i] != '\n' {
				outside[i] = ' '
			}
		}
	}
	return blocks, string(outside)
}

var auditName = filePattern{re: regexp.MustCompile(`\b(defaults|interceptors)\b`), sign: holding("defaults", "interceptors")}
var computedName = filePattern{re: regexp.MustCompile(`\[\s*(['"` + "`" + `])(defaults|interceptors)['"` + "`" + `]\s*\]`), sign: holding("defaults", "interceptors")}

// textFinding is an occurrence of auditJS that is not admitted.
type textFinding struct {
	row      string
	at       int
	rewrites bool
	// rest marks the place of a file given up (row AX-N3): it stands for
	// every occurrence from at on.
	rest bool
}

// auditJS audits one JS/TS text: the occurrences it does not admit, and
// where the admitted defaults.baseURL writes are.
//
// With sites (row AX-T1) only the member names at those offsets are
// judged: a computed access of a followed axios object is an escape of the
// tracking, so the computed form needs no check here.
func auditJS(src string, baseWrites map[int]bool, emptyBase bool, sites map[int]origins, imported importedText, texts *sourceTexts) ([]textFinding, []int) {
	var out []textFinding
	c := texts.text(src)
	code := c.code
	var base []int
	memo := map[string]int{}
	statements := map[[2]int]bool{}
	refuse := func(row string, at int) {
		out = append(out, textFinding{row: row, at: at, rewrites: rewritesAddress(c, src, at, sites != nil, baseWrites, imported, texts, statements) && !c.spent()})
	}
	if sites == nil {
		stripped, ok := texts.strip(src)
		if !ok {
			return []textFinding{{row: "AX-T2", rest: true}}, nil
		}
		for _, at := range computedName.in(texts, stripped) {
			refuse(auditRow(stripped[at[4]:at[5]]), at[0])
		}
	}
	judged := -1
	for _, at := range auditName.in(texts, code) {
		if at[0] > 0 && (code[at[0]-1] == '$' || code[at[0]-1] == '#') || at[1] < len(code) && code[at[1]] == '$' {
			continue
		}
		if sites != nil && sites[at[0]] == nil {
			continue
		}
		name := code[at[0]:at[1]]
		row := auditRow(name)
		before, after := c.before(at[0]), c.after(at[1])
		if c.spent() {
			// Not judged any more, but a recorded base write stays one.
			if receiver, ok := strings.CutSuffix(before, "."); ok && name == "defaults" && baseWrites[len(strings.TrimRight(receiver, " \t\r\n"))] {
				base = append(base, at[0])
			}
			if judged < 0 {
				judged = at[0]
			}
			continue
		}
		judged = at[0]
		switch {
		case strings.HasSuffix(before, "...") || strings.HasSuffix(before, "#"):
			// A spread of (or a private field named like) a variable.
			continue
		case strings.HasSuffix(before, "."):
			if name == "defaults" {
				ok, write := defaultsMember(c, at[0], before, after, baseWrites)
				if !ok && emptyBase && emptyBaseWrite(c, src, before, after, texts) {
					continue
				}
				if !ok && !aliasRead(c, at[0], at[1], memo) {
					refuse(row, at[0])
				}
				if write {
					base = append(base, at[0])
				}
				continue
			}
			if !interceptorsMember(c, src, after, imported, texts) {
				refuse(row, at[0])
			}
		case keyPosition(before, after):
			if !literalKey(c, at[0], memo) {
				refuse(row, at[0])
			}
		}
	}
	if judged >= 0 && c.spent() {
		// The steps ran out while the last place was judged, or before the
		// first: what was read of it does not count.
		out = append(out, textFinding{row: "AX-T2", at: judged, rest: true})
	}
	return out, base
}

// keyPosition reports an object literal or pattern key: `{ name: …`,
// `, name: …` or a shorthand `{ name }`, `{ name, …`, `{ name = … }`.
func keyPosition(before, after string) bool {
	if !strings.HasSuffix(before, "{") && !strings.HasSuffix(before, ",") {
		return false
	}
	return strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::") || strings.HasPrefix(after, ",") || strings.HasPrefix(after, "}") ||
		strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "==") && !strings.HasPrefix(after, "=>") || strings.HasPrefix(after, "(")
}

// literalKey reports whether the key at offset at belongs to an object
// literal that is no destructuring pattern (at any nesting) and is not a
// direct argument of a call.
func literalKey(c *codeText, at int, memo map[string]int) bool {
	code := c.code
	open := c.enclosingOpen(at)
	if open < 0 || code[open] != '{' {
		// A typed parameter or an argument named like the key, not a
		// property.
		return true
	}
	name := code[at : at+len(leadingName(code[at:]))]
	if pattern(c, open, 0) {
		// A destructuring pattern takes the property: admitted only as a
		// followed defaults alias.
		return name == "defaults" && patternAlias(c, at, name, memo)
	}
	// A literal handed to a function that merges it into its first
	// argument (Object.assign(axios, { defaults }), lodash merge, ...).
	before := c.before(open)
	if strings.HasSuffix(before, "(") || strings.HasSuffix(before, ",") {
		outer := c.enclosingOpen(open)
		if outer >= 0 && code[outer] == '(' {
			callee := c.before(outer)
			j := len(callee)
			for j > 0 && isIdentifierByte(callee[j-1]) {
				j--
			}
			if mergers[callee[j:]] {
				return false
			}
		}
	}
	return true
}

// mergers are the names of functions that copy an object's properties
// into another object (Object.assign, Object.defineProperties, Reflect.set,
// and the lodash, jQuery and similar helpers).
var mergers = map[string]bool{
	"assign": true, "merge": true, "mergeWith": true, "extend": true, "defaultsDeep": true, "defaults": true,
	"defineProperties": true, "defineProperty": true, "set": true, "setWith": true, "assignIn": true, "assignWith": true,
}

var aliasDeclaration = regexp.MustCompile(`(?:^|[^\w$.])(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=;]+)?=\s*[\w$.?\s]*$`)

// aliasRead admits `const NAME = X.defaults;` (also `?.`, and followed by
// `?? E` or `|| E`) when every use of NAME in the file is admitted
// (followAlias).
func aliasRead(c *codeText, start, end int, memo map[string]int) bool {
	code := c.code
	lineStart := strings.LastIndexAny(code[:start], ";\n{}") + 1
	c.spend(expressionSteps * (start - lineStart))
	m := aliasDeclaration.FindStringSubmatch(code[lineStart:start])
	if m == nil {
		return false
	}
	after := strings.TrimLeft(code[end:], " \t\r")
	if !(after == "" || strings.HasPrefix(after, ";") || strings.HasPrefix(after, "\n") || strings.HasPrefix(after, "??") || strings.HasPrefix(after, "||")) {
		return false
	}
	return followAlias(c, m[1], memo)
}

// patternAlias admits a destructuring key `defaults` bound to a name
// (`{ defaults }`, `{ defaults: d }`, with or without a default value) when
// every use of the name is admitted (followAlias).
func patternAlias(c *codeText, at int, key string, memo map[string]int) bool {
	after := c.after(at + len(key))
	name := key
	if strings.HasPrefix(after, ":") {
		rest := strings.TrimLeft(after[1:], " \t\r\n")
		name = leadingName(rest)
		if name == "" {
			// A nested pattern takes members of the defaults object.
			return false
		}
	}
	return followAlias(c, name, memo)
}

// followAlias admits a local that holds a defaults object when every use
// of its name in the file (a conservative superset of its uses) is a
// member `NAME.K` or `NAME?.K` with K a key of keyKeepsURL, a comparison,
// a `typeof` or `!`, a condition of if/while or the left of `&&`, a
// binding site, or a key of an object or type of that name. Anything else
// (a call argument, a value handed on, a computed member, `??`) refuses.
func followAlias(c *codeText, name string, memo map[string]int) bool {
	if name == "" {
		return false
	}
	switch memo[name] {
	case 1, 3:
		// Admitted, or being followed (its other uses decide).
		return true
	case 2:
		return false
	}
	memo[name] = 3
	ok := followUses(c, name, memo)
	memo[name] = 2
	if ok {
		memo[name] = 1
	}
	return ok
}

func followUses(c *codeText, name string, memo map[string]int) bool {
	code := c.code
	for _, at := range c.occurrences(name) {
		if c.spend(occurrenceSteps); c.spent() {
			return false
		}
		before, after := c.before(at[0]), c.after(at[1])
		switch {
		case strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "..."):
			// A member of another object.
			continue
		case (strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::") || strings.HasPrefix(after, "?:")) &&
			(before == "" || strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",") || strings.HasSuffix(before, ";")):
			// A key of an object literal, a pattern or a type member.
			if open := c.enclosingOpen(at[0]); open >= 0 && code[open] == '{' && pattern(c, open, 0) {
				// The pattern binds another name, followed on its own.
				if !patternAlias(c, at[0], name, memo) {
					return false
				}
			}
			continue
		case wordBefore(before, "const") || wordBefore(before, "let") || wordBefore(before, "var"):
			continue
		case (strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",") || strings.HasSuffix(before, ":")) && enclosingPattern(c, at[0]):
			// A binding of a pattern.
			continue
		case (strings.HasSuffix(before, "(") || strings.HasSuffix(before, ",")) && parameterList(c, at[0]):
			// A parameter of that name: another variable, whose uses
			// are among those checked here.
			continue
		}
		if key, _, ok := memberName(after); ok {
			if !keyKeepsURL(key) {
				return false
			}
			continue
		}
		switch {
		case strings.HasPrefix(after, "==") || strings.HasPrefix(after, "!="),
			strings.HasSuffix(before, "==") || strings.HasSuffix(before, "!="),
			wordBefore(before, "typeof"), strings.HasSuffix(before, "!") && !strings.HasSuffix(before, "!="),
			strings.HasPrefix(after, "&&"),
			strings.HasPrefix(after, ")") && conditionOpen(c, at[0]):
			continue
		}
		return false
	}
	return true
}

// parameterList reports a name in a parameter list: its enclosing
// parenthesis follows a function name, `async`, `=`, `(` or `,` (not a
// ternary branch or an operand) and closes before `=>` or `{`, or before a
// return type that reaches `=>` or `{` ahead of any `;`, `,`, `)`, `}`.
func parameterList(c *codeText, at int) bool {
	code := c.code
	open := c.enclosingOpen(at)
	if open < 0 || code[open] != '(' {
		return false
	}
	return parameters(c, open)
}

// parameters reports whether the parenthesis at open holds the parameters
// of a function: it closes before `=>`, or before `{` or a return type `:`
// where it follows `function [name]`, `catch` or the name of a method that
// stands directly in a class body or object literal, or before a return
// type that reaches `=>` with no conditional open. Any other parenthesis
// holds arguments or an expression.
func parameters(c *codeText, open int) bool {
	code := c.code
	end, ok := c.closeOf(open)
	if !ok {
		return false
	}
	rest := c.after(end + 1)
	switch {
	case strings.HasPrefix(rest, "=>"):
		return true
	case strings.HasPrefix(rest, "{"):
		return declaresParameters(c, open)
	case !strings.HasPrefix(rest, ":"):
		return false
	case declaresParameters(c, open):
		return true
	case conditionalOpen(c, open):
		return false
	}
	for i := len(code) - len(rest) + 1; i < len(code); i++ {
		c.spend(1)
		switch code[i] {
		case '(', '[', '{':
			close, ok := c.closeOf(i)
			if !ok {
				return false
			}
			i = close
		case ')', ']', '}', ';', ',':
			return false
		case '=':
			return i+1 < len(code) && code[i+1] == '>'
		}
	}
	return false
}

// declaresParameters reports a parenthesis after `function [name]`,
// `catch`, or a method's name.
func declaresParameters(c *codeText, open int) bool {
	code := c.code
	head := c.before(open)
	if strings.HasSuffix(head, ">") {
		// Type parameters: from the first `<` with no parenthesis after it.
		start := len(head)
		for i := len(head) - 1; i >= 0 && head[i] != '(' && head[i] != ')'; i-- {
			c.spend(1)
			if head[i] == '<' {
				start = i
			}
		}
		head = head[:start]
	}
	head = strings.TrimRight(head, " \t\r\n*")
	if wordBefore(head, "function") || wordBefore(head, "catch") {
		return true
	}
	at := len(head)
	if strings.HasSuffix(head, "]") {
		start, ok := c.openOf(len(head) - 1)
		if !ok {
			return false
		}
		at = start
	} else {
		w := lastWord(head)
		if w == "" {
			return false
		}
		at -= len(w)
	}
	lead := strings.TrimRight(head[:at], " \t\r\n")
	if wordBefore(strings.TrimRight(lead, "* \t\r\n"), "function") {
		return true
	}
	body := c.enclosingOpen(at)
	if body < 0 || code[body] != '{' {
		return false
	}
	if classBody(c, body) {
		return classModifiers.MatchString(strings.TrimRight(code[statementStart(c, body+1, at):at], "*"))
	}
	if !objectBrace(c, body) {
		return false
	}
	start := body + 1
	for i := at - 1; i > body; i-- {
		c.spend(1)
		switch code[i] {
		case ')', ']', '}':
			i, _ = c.openOf(i)
		case ',':
			start = i + 1
			i = body
		}
	}
	return classModifiers.MatchString(strings.TrimRight(code[start:at], "*"))
}

// conditionalOpen reports a `?` of a conditional before offset at, at its
// bracket level, that no `:` closes.
func conditionalOpen(c *codeText, at int) bool {
	code := c.code
	closed := 0
	for i := at - 1; i >= 0; i-- {
		c.spend(1)
		switch code[i] {
		case ')', ']', '}':
			open, ok := c.openOf(i)
			if !ok {
				return false
			}
			i = open
		case '(', '[', '{', ';':
			return false
		case ':':
			closed++
		case '?':
			if i > 0 && code[i-1] == '?' {
				i--
				continue
			}
			if i+1 < len(code) && (code[i+1] == '.' || code[i+1] == '?' || code[i+1] == ':') {
				continue
			}
			if closed == 0 {
				return true
			}
			closed--
		}
	}
	return false
}

func wordBefore(before, w string) bool {
	return strings.HasSuffix(before, w) && (len(before) == len(w) || !isIdentifierByte(before[len(before)-len(w)-1]))
}

func enclosingPattern(c *codeText, at int) bool {
	code := c.code
	open := c.enclosingOpen(at)
	return open >= 0 && (code[open] == '{' || code[open] == '[') && pattern(c, open, 0)
}

// conditionOpen reports a name that is the whole condition of an if or
// while statement.
func conditionOpen(c *codeText, at int) bool {
	code := c.code
	open := c.enclosingOpen(at)
	if open < 0 || code[open] != '(' || strings.TrimSpace(code[open+1:at]) != "" {
		return false
	}
	before := c.before(open)
	return wordBefore(before, "if") || wordBefore(before, "while")
}

func controlKeyword(before string) bool {
	for _, k := range []string{"if", "while", "for", "switch", "catch", "return", "typeof", "await", "yield", "in", "of", "case", "void"} {
		if strings.HasSuffix(before, k) && (len(before) == len(k) || !isIdentifierByte(before[len(before)-len(k)-1])) {
			return true
		}
	}
	return false
}

// pattern reports whether the bracket opened at open is (part of) a
// destructuring pattern: its close is followed by `=` (not `==`, `=>`),
// `of`, `in`, `:` (a typed binding), or `)` followed by `=>`, `{` or `:`
// (parameters); or it is nested in a pattern.
func pattern(c *codeText, open, depth int) bool {
	code := c.code
	if depth > 16 {
		return true
	}
	end, ok := c.closeOf(open)
	if !ok {
		return true
	}
	after := c.after(end + 1)
	head := c.before(open)
	switch {
	case strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "==") && !strings.HasPrefix(after, "=>"):
		return true
	case strings.HasSuffix(head, "="), strings.HasSuffix(head, "?"):
		// A default value, an assigned value or the first branch of a
		// conditional: a literal.
		return false
	case strings.HasPrefix(after, ":"), wordAt(after, "of"), wordAt(after, "in"):
		if wordBefore(head, "const") || wordBefore(head, "let") || wordBefore(head, "var") {
			return true
		}
		outer := c.enclosingOpen(open)
		if outer < 0 || code[outer] != '(' {
			return false
		}
		return parameters(c, outer) || strings.HasSuffix(head, "(") && wordBefore(c.before(outer), "for")
	case strings.HasPrefix(after, ")"):
		outer := c.enclosingOpen(open)
		return outer >= 0 && code[outer] == '(' && parameters(c, outer)
	case strings.HasPrefix(after, ","), strings.HasPrefix(after, "]"), strings.HasPrefix(after, "}"):
		outer := c.enclosingOpen(open)
		if outer >= 0 {
			if code[outer] == '(' {
				// A parameter list or an argument list.
				return parameters(c, outer)
			}
			return pattern(c, outer, depth+1)
		}
	}
	return false
}

func wordAt(s, w string) bool {
	return strings.HasPrefix(s, w) && (len(s) == len(w) || !isIdentifierByte(s[len(w)]))
}

// closeOf is codeText.closeOf for a small piece of text.
func closeOf(code string, open int) (int, bool) {
	level := 0
	for i := open; i < len(code); i++ {
		switch code[i] {
		case '(', '[', '{':
			level++
		case ')', ']', '}':
			level--
			if level == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// memberName reads `.K` or `?.K` at the start of s: K and the rest.
func memberName(s string) (string, string, bool) {
	switch {
	case strings.HasPrefix(s, "?."):
		s = s[2:]
	case strings.HasPrefix(s, ".") && !strings.HasPrefix(s, ".."):
		s = s[1:]
	default:
		return "", "", false
	}
	s = strings.TrimLeft(s, " \t\r\n")
	name := leadingName(s)
	if name == "" {
		return "", "", false
	}
	return name, strings.TrimLeft(s[len(name):], " \t\r\n"), true
}

// defaultsMember checks a `.defaults` member (before ends with the dot):
// admitted, and whether it is the recorded baseURL write.
func defaultsMember(c *codeText, at int, before, after string, baseWrites map[int]bool) (bool, bool) {
	if strings.HasPrefix(after, "(") {
		// A call `X.defaults(…)` (npm request, lodash): an axios defaults
		// object is no function, so the call cannot reach it.
		return true, false
	}
	key, rest, ok := memberName(after)
	if !ok {
		return false, false
	}
	if keyKeepsURL(key) {
		return true, false
	}
	if primitiveKeys[key] && primitiveRead(c, at, rest) {
		// A read of a string, number or boolean setting cannot change it.
		return true, false
	}
	if key != "baseURL" || !strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, "==") || strings.HasPrefix(rest, "=>") {
		return false, false
	}
	// The receiver ends just before the dot (or `?.`).
	receiver := strings.TrimSuffix(before, ".")
	if strings.HasSuffix(receiver, "?") {
		return false, false
	}
	end := len(strings.TrimRight(receiver, " \t\r\n"))
	return baseWrites[end], baseWrites[end]
}

// emptyBaseWrite reports the statement `N.defaults.baseURL = E;` with N the
// file's default import of 'axios' and E `”`, `""`, an empty template,
// null or undefined (row WO-R4). axios (1.20.0 and 1.21.0:
// lib/core/mergeConfig.js defaultToConfig2, lib/core/buildFullPath.js)
// takes defaults.baseURL only when neither the request nor the instance
// names a base, and joins a base only when it is truthy, whatever
// allowAbsoluteUrls says; the default object starts without one, so the
// write changes no request of the object or of an instance created before
// or after it (TestAxiosEmptyBaseOracle). On an instance the write could
// erase the base create() gave it, so the receiver must be the package's
// own object.
func emptyBaseWrite(c *codeText, src, before, after string, texts *sourceTexts) bool {
	receiver := strings.TrimRight(strings.TrimSuffix(before, "."), " \t\r\n")
	j := len(receiver)
	for j > 0 && isIdentifierByte(receiver[j-1]) {
		j--
	}
	name := receiver[j:]
	if name == "" || strings.HasSuffix(strings.TrimRight(receiver[:j], " \t\r\n"), ".") {
		return false
	}
	key, rest, ok := memberName(after)
	if !ok || key != "baseURL" || !strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, "==") || strings.HasPrefix(rest, "=>") {
		return false
	}
	value := strings.TrimLeft(rest[1:], " \t\r\n")
	end := ""
	for _, e := range []string{"''", `""`, "``", "null", "undefined"} {
		if strings.HasPrefix(value, e) && (len(value) == len(e) || !isIdentifierByte(value[len(e)])) {
			end = value[len(e):]
			ok = false
		}
	}
	if ok {
		return false
	}
	line := strings.TrimLeft(end, " \t\r")
	switch {
	case line == "", line[0] == ';', line[0] == '}':
	case line[0] == '\n' && asiBreak("''", line[1:]):
	default:
		return false
	}
	return axiosDefaultImport(c, src, name, texts)
}

// axiosDefaultImport reports whether name is bound in the file by a default
// import of 'axios' and by nothing else: no declaration, parameter, pattern
// or assignment of the name in any scope.
func axiosDefaultImport(c *codeText, src, name string, texts *sourceTexts) bool {
	code := c.code
	for _, st := range texts.importsOf(code, src) {
		if exported, ok := st.bindings[name]; ok && (st.spec != "axios" || st.require >= 0 || exported != "default") {
			return false
		}
	}
	return onlyImported(c, src, name, texts)
}

// onlyImported reports whether name is bound in the file by one static
// import and by nothing else: no declaration, parameter, pattern or
// assignment of the name in any scope.
func onlyImported(c *codeText, src, name string, texts *sourceTexts) bool {
	code := c.code
	if !importBound(c, name, texts) {
		return false
	}
	from := [2]int{-1, -1}
	for _, st := range texts.importsOf(code, src) {
		if _, ok := st.bindings[name]; ok {
			if st.reexport || st.typeOnly || from[0] >= 0 {
				return false
			}
			from = [2]int{st.start, st.end}
		}
	}
	if from[0] < 0 {
		return false
	}
	for _, at := range c.occurrences(name) {
		if at[0] >= from[0] && at[0] < from[1] {
			continue
		}
		before := strings.TrimRight(code[:at[0]], " \t\r\n")
		if strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...") {
			continue
		}
		if boundAgain(c, at) {
			return false
		}
	}
	return true
}

// boundAgain reports a name at the extent at that a parameter, a pattern, a
// catch clause or a loop head binds: the name may then stand for another
// value than the one the file declares or imports.
func boundAgain(c *codeText, at [2]int) bool {
	code := c.code
	after := strings.TrimLeft(code[at[1]:], " \t\r\n")
	before := strings.TrimRight(code[:at[0]], " \t\r\n")
	return strings.HasPrefix(after, "=>") || parameterList(c, at[0]) || enclosingPattern(c, at[0]) ||
		wordBefore(before, "let") || wordBefore(before, "var") || wordBefore(before, "class") ||
		wordBefore(before, "const") && (wordAt(after, "of") || wordAt(after, "in"))
}

// primitiveKeys are the axios 1.21.0 request config keys outside
// axiosKeepsURL whose value is a string, number or boolean: a read of one
// hands on a copy.
var primitiveKeys = map[string]bool{"url": true, "method": true, "baseURL": true, "allowAbsoluteUrls": true, "socketPath": true, "family": true}

// primitiveRead reports whether `X.defaults.K` (defaults at offset at, rest
// after K) is a read: no assignment or update after K, no `delete`, `++`
// or `--` before the chain, and no destructuring or for-in/of target.
func primitiveRead(c *codeText, at int, rest string) bool {
	code := c.code
	if assignedAt(rest) {
		return false
	}
	start := memberChainStart(c, at)
	end := len(code) - len(rest)
	return !writtenTarget(c, start, end)
}

// interceptorsMember checks a `.interceptors` member (after follows it).
func interceptorsMember(c *codeText, src, after string, imported importedText, texts *sourceTexts) bool {
	code := c.code
	if !strings.HasPrefix(after, ".") || strings.HasPrefix(after, "..") {
		return false
	}
	manager, rest, ok := memberName(after)
	if !ok || manager != "request" && manager != "response" || !strings.HasPrefix(rest, ".") {
		return false
	}
	method, rest, ok := memberName(rest)
	if !ok || !strings.HasPrefix(rest, "(") {
		return false
	}
	switch {
	case manager == "response" && (method == "use" || method == "eject" || method == "clear"):
		return true
	case method == "eject" || method == "clear":
		return true
	case method != "use":
		return false
	}
	start := len(code) - len(rest)
	end, ok := c.closeOf(start)
	if !ok {
		return false
	}
	args := splitTopLevel(code[start+1 : end])
	if len(args) == 0 || len(args) > 2 {
		return false
	}
	if len(args) == 2 && !rejectsOnly(args[1]) {
		return false
	}
	fn := strings.TrimSpace(args[0])
	if name := leadingName(fn); name != "" && name == fn {
		text, ok := functionText(c, name)
		if !ok && !onlyImported(c, src, name, texts) {
			return false
		}
		if !ok {
			// A function imported from another module: judged there,
			// with that module's helpers.
			if imported == nil {
				return false
			}
			module, defining, text, found := imported(name)
			if !found {
				return false
			}
			// Its helpers are those of its own file.
			return interceptorKeepsURL(module, defining, text, nil, texts)
		}
		fn = text
	}
	return interceptorKeepsURL(c, src, fn, imported, texts)
}

var rejectForms = []*regexp.Regexp{
	regexp.MustCompile(`^(?:async\s*)?\(?\s*([A-Za-z_$][\w$]*)\s*(?::[^)=]*)?\)?\s*=>\s*(?:\{\s*return\s+)?Promise\s*\.\s*reject\s*\(\s*([A-Za-z_$][\w$]*)\s*\)\s*;?\s*\}?$`),
	regexp.MustCompile(`^(?:async\s*)?\(?\s*([A-Za-z_$][\w$]*)\s*(?::[^)=]*)?\)?\s*=>\s*\{\s*throw\s+([A-Za-z_$][\w$]*)\s*;?\s*\}$`),
}

// importBound reports a name bound by a static import of the file and by
// nothing else (no declaration or assignment of it).
func importBound(c *codeText, name string, texts *sourceTexts) bool {
	bound := false
	c.spend(len(c.statementsOf(texts)))
	for _, st := range c.statementsOf(texts) {
		if _, ok := st.bindings[name]; ok && !st.reexport && !st.typeOnly {
			bound = true
		}
	}
	if !bound {
		return false
	}
	for _, at := range c.occurrences(name) {
		if c.declaredAt(at[0], "const", "let", "var", "function", "class") {
			return false
		}
		if op, end := c.assignedAt(at); op != "" && (op != "=" || end < len(c.code) && c.code[end] != '=' && c.code[end] != '>') {
			return false
		}
	}
	return true
}

// rejectsOnly admits the onRejected handler of a request interceptor that
// cannot resume the chain with a config: absent, null, undefined, or one
// that only rejects or throws its parameter.
func rejectsOnly(arg string) bool {
	s := strings.TrimSpace(arg)
	if s == "" || s == "null" || s == "undefined" {
		return true
	}
	for _, re := range rejectForms {
		if m := re.FindStringSubmatch(s); m != nil && m[1] == m[2] {
			return true
		}
	}
	return false
}

// functionText returns the text of the one function declaration or const
// arrow/function expression called name in code (masked text), when no
// statement of the file assigns the name (a function declaration can be
// reassigned) and no parameter, pattern or loop of the file binds it.
func functionText(c *codeText, name string) (string, bool) {
	f := c.function(name)
	return f.text, f.ok
}

func findFunction(c *codeText, name string) (string, bool) {
	code := c.code
	start, end, found := 0, 0, 0
	for _, at := range c.occurrences(name) {
		if c.spent() {
			return "", false
		}
		before := c.before(at[0])
		if (!strings.HasSuffix(before, ".") || strings.HasSuffix(before, "...")) && boundAgain(c, at) {
			return "", false
		}
		if op, next := c.assignedAt(at); op != "" {
			comparison := op == "=" && next < len(code) && (code[next] == '=' || code[next] == '>')
			if !comparison && !(op == "=" && wordBefore(before, "const")) {
				return "", false
			}
		}
		if s, e, ok := c.functionHead(at); ok {
			start, end = s, e
			found++
		}
	}
	if found != 1 {
		return "", false
	}
	if strings.HasPrefix(code[start:], "function") {
		// From the parameter list's open parenthesis.
		params := end - 1
		close, ok := c.closeOf(params)
		if !ok {
			return "", false
		}
		rest := code[close+1:]
		brace := strings.Index(rest, "{")
		if brace < 0 || strings.TrimSpace(rest[:brace]) != "" && !strings.HasPrefix(strings.TrimSpace(rest[:brace]), ":") {
			return "", false
		}
		bodyEnd, ok := c.closeOf(close + 1 + brace)
		if !ok {
			return "", false
		}
		return "function " + code[params:bodyEnd+1], true
	}
	// An arrow or function expression up to its body's end.
	s := c.after(end)
	off := len(code) - len(s)
	if strings.HasPrefix(s, "async") {
		s = strings.TrimLeft(s[5:], " \t\r\n")
		off = len(code) - len(s)
	}
	if strings.HasPrefix(s, "function") {
		open := strings.Index(s, "(")
		if open < 0 {
			return "", false
		}
		close, ok := c.closeOf(off + open)
		if !ok {
			return "", false
		}
		rest := code[close+1:]
		brace := strings.Index(rest, "{")
		if brace < 0 {
			return "", false
		}
		bodyEnd, ok := c.closeOf(close + 1 + brace)
		if !ok {
			return "", false
		}
		return code[off : bodyEnd+1], true
	}
	if !strings.HasPrefix(s, "(") {
		return "", false
	}
	close, ok := c.closeOf(off)
	if !ok {
		return "", false
	}
	arrow := strings.Index(code[close:], "=>")
	if arrow < 0 {
		return "", false
	}
	between := strings.TrimSpace(code[close+1 : close+arrow])
	if between != "" && !strings.HasPrefix(between, ":") || strings.ContainsAny(between, "{(=") {
		return "", false
	}
	body := strings.TrimLeft(code[close+arrow+2:], " \t\r\n")
	bodyStart := len(code) - len(body)
	if strings.HasPrefix(body, "{") {
		bodyEnd, ok := c.closeOf(bodyStart)
		if !ok {
			return "", false
		}
		return code[off:close+1] + " => " + code[bodyStart:bodyEnd+1], true
	}
	// An expression body up to the statement's end.
	stop := statementEnd(c, bodyStart)
	return code[off:close+1] + " => " + code[bodyStart:stop], true
}

// statementEnd returns the offset of the `;` ending the expression at
// start (or of a closing bracket of an enclosing level, or the end).
func statementEnd(c *codeText, start int) int {
	code := c.code
	for i := start; i < len(code); i++ {
		c.spend(1)
		switch code[i] {
		case '(', '[', '{':
			close, ok := c.closeOf(i)
			if !ok {
				return len(code)
			}
			i = close
		case ')', ']', '}', ';':
			return i
		case '\n':
			if c.endsStatement(start, i) {
				return i
			}
		}
	}
	return len(code)
}

// functionHead reads the head of a definition of the name at an extent:
// `function NAME<T>(` up to the parenthesis, or `const NAME: T =` up to the
// value.
func (c *codeText) functionHead(at [2]int) (int, int, bool) {
	code := c.code
	word := func(head, w string) bool {
		if !strings.HasSuffix(head, w) {
			return false
		}
		rest := head[:len(head)-len(w)]
		return rest == "" || rest[len(rest)-1] == '$' || !isIdentifierByte(rest[len(rest)-1])
	}
	head := c.before(at[0])
	name := strings.TrimSuffix(head, "*")
	if i := c.blankStart(len(name)); i < at[0] && word(code[:i], "function") {
		k := c.blankEnd(at[1])
		if k < len(code) && code[k] == '<' {
			for k < len(code) && code[k] != '>' && code[k] != '(' {
				k++
			}
			c.spend(k - at[1])
			if k == len(code) || code[k] == '(' {
				return 0, 0, false
			}
			k = c.blankEnd(k + 1)
		}
		if k < len(code) && code[k] == '(' {
			return i - len("function"), k + 1, true
		}
		return 0, 0, false
	}
	if len(head) == at[0] || !word(head, "const") {
		return 0, 0, false
	}
	k := c.blankEnd(at[1])
	if k < len(code) && code[k] == ':' {
		n := strings.IndexByte(code[k:], '=')
		if n < 0 {
			return 0, 0, false
		}
		c.spend(n)
		k += n
	}
	if k == len(code) || code[k] != '=' {
		return 0, 0, false
	}
	return len(head) - len("const"), c.blankEnd(k + 1), true
}

// within shifts the offsets inside a block to its start.
func within[V any](m map[int]V, block [2]int) map[int]V {
	if m == nil || block[0] == 0 {
		return m
	}
	out := map[int]V{}
	for at, v := range m {
		if at >= block[0] && at <= block[1] {
			out[at-block[0]] = v
		}
	}
	return out
}

// asiBreak reports a statement boundary at a line end between done and
// next: the next line does not continue the expression.
func asiBreak(done, next string) bool {
	done = strings.TrimRight(done, " \t\r")
	next = strings.TrimLeft(next, " \t\r\n")
	if done == "" || next == "" {
		return next == ""
	}
	switch done[len(done)-1] {
	case '=', '+', '-', '*', '/', '%', '&', '|', '^', '!', '~', '?', ':', ',', '.', '<', '>', '(', '[', '{':
		return false
	}
	for _, p := range []string{".", "?", ":", "+", "-", "*", "/", "%", "&", "|", "^", "=", "<", ">", "(", "[", ",", "`", "as ", "instanceof", "in "} {
		if strings.HasPrefix(next, p) {
			return false
		}
	}
	return true
}

// maskCode blanks comments, the contents of string and template literals
// (keeping the code of template substitutions) and regex literal bodies,
// keeping every offset and newline. An unterminated quote (JSX text such
// as an apostrophe) is kept as a plain character.
func maskCode(src string) string {
	reading("mask", src)
	b := []byte(src)
	blank := func(from, to int) {
		for k := from; k < to && k < len(b); k++ {
			if b[k] != '\n' {
				b[k] = ' '
			}
		}
	}
	var templates []int // brace levels at which a template substitution resumes its template
	level := 0
	prev := byte(0) // previous significant byte of code
	prevWord := ""
	// A quote or slash that nothing closes on its line stays a character;
	// unclosed and regexes keep that answer for the ones after it, which the
	// same walk to the line's end would give again.
	unclosed := map[byte]int{}
	regexes := regexScan{b: b}
	i := 0
	for i < len(b) {
		c := b[i]
		switch {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			j := i
			for j < len(b) && b[j] != '\n' {
				j++
			}
			blank(i, j)
			i = j
			continue
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			stop := len(b)
			if end >= 0 {
				stop = i + 2 + end + 2
			}
			blank(i, stop)
			i = stop
			continue
		case c == '\'' || c == '"':
			j := i + 1
			closed := false
			for i >= unclosed[c] && j < len(b) {
				if b[j] == '\\' {
					j += 2
					continue
				}
				if b[j] == c {
					closed = true
					break
				}
				if b[j] == '\n' {
					break
				}
				j++
			}
			if !closed {
				unclosed[c] = max(unclosed[c], min(j, len(b)))
				prev = c
				i++
				continue
			}
			blank(i+1, j)
			prev, prevWord = 'a', ""
			i = j + 1
			continue
		case c == '`':
			j := templateText(b, i+1)
			blank(i+1, j)
			if j < len(b) && b[j] == '$' {
				// A substitution: code until the matching brace.
				templates = append(templates, level)
				level++
				prev, prevWord = '{', ""
				i = j + 2
				continue
			}
			prev, prevWord = 'a', ""
			i = j + 1
			continue
		case c == '{':
			level++
		case c == '}':
			level--
			if n := len(templates); n > 0 && templates[n-1] == level {
				templates = templates[:n-1]
				j := templateText(b, i+1)
				blank(i+1, j)
				if j < len(b) && b[j] == '$' {
					templates = append(templates, level)
					level++
					prev, prevWord = '{', ""
					i = j + 2
					continue
				}
				prev, prevWord = 'a', ""
				i = j + 1
				continue
			}
		case c == '/' && regexAllowed(prev, prevWord):
			if j, ok := regexes.end(i); ok {
				blank(i+1, j)
				prev, prevWord = 'a', ""
				i = j + 1
				continue
			}
		}
		if isIdentifierByte(c) {
			j := i
			for j < len(b) && isIdentifierByte(b[j]) {
				j++
			}
			prev, prevWord = 'a', string(b[i:j])
			i = j
			continue
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			prev, prevWord = c, ""
		}
		i++
	}
	return string(b)
}

// templateText returns the offset of the closing backtick or of the `$` of
// a `${` substitution in the template text starting at i.
func templateText(b []byte, i int) int {
	for i < len(b) {
		switch b[i] {
		case '\\':
			i += 2
			continue
		case '`':
			return i
		case '$':
			if i+1 < len(b) && b[i+1] == '{' {
				return i
			}
		}
		i++
	}
	return len(b)
}

func regexAllowed(prev byte, word string) bool {
	if prev == 0 {
		return true
	}
	if prev == 'a' {
		switch word {
		case "return", "typeof", "case", "do", "else", "in", "of", "new", "delete", "void", "throw", "instanceof", "yield", "await":
			return true
		}
		return false
	}
	return strings.IndexByte("(,=:[!&|?{};+-*%<>~^", prev) >= 0
}

// regexScan finds the ends of regex literals. dead marks the states (an
// offset, inside a class or not) from which a walk met no closing slash, so
// that a line of slashes is walked once.
type regexScan struct {
	b    []byte
	dead []byte
}

// end returns the offset of the slash closing a regex literal that starts at
// i, on the same line.
func (r *regexScan) end(i int) (int, bool) {
	at, ok := r.walk(i, false)
	if !ok {
		r.walk(i, true)
		return 0, false
	}
	return at, at > i+1
}

func (r *regexScan) walk(i int, mark bool) (int, bool) {
	if mark && r.dead == nil {
		r.dead = make([]byte, len(r.b))
	}
	state := byte(1)
	for j := i + 1; j < len(r.b); j++ {
		if r.dead != nil && r.dead[j]&state != 0 {
			return 0, false
		}
		if mark {
			r.dead[j] |= state
		}
		switch r.b[j] {
		case '\\':
			j++
		case '[':
			state = 2
		case ']':
			state = 1
		case '/':
			if state == 1 {
				return j, true
			}
		case '\n':
			return 0, false
		}
	}
	return 0, false
}

// AxiosGlobalRows lists the rows that apply the audit and the member-write
// check to direct and instance axios calls, in table order.
var AxiosGlobalRows = []string{"AX-G1", "AX-G2", "AX-G3", "AX-T1", "AX-T2", "AX-B1", "AX-N1", "AX-N2", "AX-N3", "AX-U1"}

// axiosCallRefused applies row AX-G1 to a direct or instance axios call:
// with an occurrence that rewrites the requests of its object, no URL of
// that object's calls is read.
func (r *resolver) axiosCallRefused(v object) bool {
	if r.axiosReadingOf(v).refused {
		woTag("AX-G1")
		return true
	}
	return false
}

// objectWriters are the global functions whose first argument they write.
var objectWriters = map[string]map[string]bool{
	"Object":  {"assign": true, "defineProperty": true, "defineProperties": true, "setPrototypeOf": true},
	"Reflect": {"set": true, "defineProperty": true, "setPrototypeOf": true, "deleteProperty": true},
}

// collectMethodWrites builds row AX-G2's set: the axios objects whose
// request members (instanceMembers) a production statement writes or
// deletes (`api.get = f`, `api['get'] = f`, `delete api.get`, in a factory
// or an importer), or that a global writer receives as its target
// (`Object.assign(api, X)` with X other than a plain literal without
// instance member keys, `Object.defineProperty(api, …)`, `Reflect.set`).
func (r *resolver) collectMethodWrites(rules testscope.Rules) {
	r.methodsWritten = map[string]bool{}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil || testscope.Classify(file, rules) == testscope.Test {
			continue
		}
		for _, c := range d.Clients {
			e := c.Expression
			if e.Kind == "config_mutation" && len(e.Parts()) > 0 {
				target := e.Parts()[0]
				if target.Object == nil || target.Kind != "member_expression" && target.Kind != "subscript_expression" {
					continue
				}
				name := target.Name
				if target.Kind == "subscript_expression" {
					name = ""
					if p := target.Parts(); len(p) > 0 && p[0].Kind == "literal" {
						name = p[0].Name
					}
				}
				if name != "" && !instanceMembers[name] {
					continue
				}
				if v := r.resolve(file, c.Scope, *target.Object, 0, nil); isAxios(v) {
					r.methodsWritten[objectKey(v)] = true
				}
				continue
			}
			callee := e.Object
			if callee == nil || callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind != "identifier" || !objectWriters[callee.Object.Name][callee.Name] || len(e.Args) == 0 {
				continue
			}
			if _, _, shadowed := r.binding(file, c.Scope, callee.Object.Name); shadowed {
				continue
			}
			v := r.resolve(file, c.Scope, e.Args[0], 0, nil)
			if !isAxios(v) {
				continue
			}
			if callee.Object.Name == "Object" && callee.Name == "assign" && len(e.Args) == 2 {
				extra := e.Args[1]
				plain := extra.Kind == "object" && !extra.Invalid() && !extra.Spread() && plainObjectText(r.sources[file], extra)
				for key := range extra.Properties() {
					plain = plain && !instanceMembers[key]
				}
				if plain {
					continue
				}
			}
			r.methodsWritten[objectKey(v)] = true
		}
	}
}
