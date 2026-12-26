package routeshape

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Cause is why a section may be incomplete (row SM-32).
type Cause string

// The causes, in the order a section lists them. CauseText writes each as
// one sentence.
const (
	// CauseHandlerNotRead: the handler's code was not found.
	CauseHandlerNotRead Cause = "handler_not_read"
	// CauseMiddlewareEnds: a middleware never passes a request on.
	CauseMiddlewareEnds Cause = "middleware_ends"
	// CauseMiddlewareChanges: middleware may change what the handler
	// sends, so (part of) its responses are not listed.
	CauseMiddlewareChanges Cause = "middleware_changes"
	// CauseRouterAbove: the mounts of the route's router are not all
	// known, so middleware above it may change what the handler sends.
	CauseRouterAbove Cause = "router_above"
	// CauseStatusNotRead: a status that is no number literal.
	CauseStatusNotRead Cause = "status_not_read"
	// CauseStatusElsewhere: a send without a status after code that may
	// have set one.
	CauseStatusElsewhere Cause = "status_elsewhere"
	// CauseTypeElsewhere: code that may set another Content-Type.
	CauseTypeElsewhere Cause = "type_elsewhere"
	// CauseWholeValue: the section's value used as a whole or with a key
	// built at run time.
	CauseWholeValue Cause = "whole_value"
	// CauseRequestUse and CauseResponseUse: the request or the response
	// used in a form that is not read.
	CauseRequestUse  Cause = "request_use"
	CauseResponseUse Cause = "response_use"
	// CauseWritten: the handler writes the section's value itself.
	CauseWritten Cause = "written"
	// CauseReplaced: a middleware replaces the section's value.
	CauseReplaced Cause = "middleware_replaces"
	// CausePackageBuild: a workspace package read from its source, whose
	// build the checkout does not hold (WS-V1), used nothing here.
	CausePackageBuild Cause = "package_build"
	// CauseCall: a call that could not be followed.
	CauseCall Cause = "call_not_followed"
	// CauseDepth: calls beyond the configured depth.
	CauseDepth Cause = "depth_limit"
	// CauseMiddlewareReads, CauseMiddlewareAnswers and
	// CauseMiddlewareErrors name middleware not read to its end.
	CauseMiddlewareReads   Cause = "middleware_reads"
	CauseMiddlewareAnswers Cause = "middleware_answers"
	CauseMiddlewareErrors  Cause = "middleware_errors"
	// CauseLibraryAnswers: the handler gives the request to a library
	// that may answer it.
	CauseLibraryAnswers Cause = "library_answers"
	// CausePassesOn: the handler may pass the request on.
	CausePassesOn Cause = "passes_on"
	// CauseErrors: the handler throws or passes an error on.
	CauseErrors Cause = "errors"
	// CauseSpec: a validator checks requests against a committed spec.
	CauseSpec Cause = "spec_validator"
	// CauseNoBodyParser and CauseNoCookieParser: no parser is found.
	CauseNoBodyParser   Cause = "no_body_parser"
	CauseNoCookieParser Cause = "no_cookie_parser"
	// CauseContentType: the body's content type is not read.
	CauseContentType Cause = "content_type"
	// CauseErrorHandling: errors of called functions and error handlers.
	CauseErrorHandling Cause = "error_handling"
	// CauseUnread: code before or around the handler is not read.
	CauseUnread Cause = "unread_code"
	// CauseOther: any other cause, in its own words (Gap.Text).
	CauseOther Cause = "other"
)

// Causes lists every cause in the order a section states them.
var Causes = []Cause{CauseHandlerNotRead, CauseMiddlewareEnds, CauseMiddlewareChanges, CauseRouterAbove, CauseStatusNotRead, CauseStatusElsewhere, CauseTypeElsewhere,
	CauseWholeValue, CauseRequestUse, CauseResponseUse, CauseWritten, CauseReplaced, CausePackageBuild, CauseCall, CauseDepth, CauseMiddlewareReads, CauseMiddlewareAnswers,
	CauseMiddlewareErrors, CauseLibraryAnswers, CausePassesOn, CauseErrors, CauseSpec, CauseOther, CauseNoBodyParser, CauseNoCookieParser, CauseContentType,
	CauseErrorHandling, CauseUnread}

var causeOrder = func() map[Cause]int {
	out := map[Cause]int{}
	for i, c := range Causes {
		out[c] = i
	}
	return out
}()

// Gap is one cause for which a section may be incomplete, with what it
// concerns (row SM-32). Names are the middleware, library or handler it
// names; Places are the lines it was seen at, each with the function or
// middleware there.
type Gap struct {
	Cause Cause `json:"cause"`
	// Text is the cause as one sentence. It is stored for "other" only;
	// FromAttribute writes the others (CauseText).
	Text   string   `json:"text,omitempty"`
	Names  []string `json:"names,omitempty"`
	Places []Step   `json:"places,omitempty"`
}

// Assumption is what items rest on that Graphvein could not check (row
// SM-33): the middleware of Middleware (where each is registered) doesn't
// change what the route sends. ID is unique in its shape; Provenance.
// Assumes names it.
type Assumption struct {
	ID string `json:"id"`
	// Rule is the claim row of the assumption (SH-V1).
	Rule string `json:"rule"`
	// Text is not stored: FromAttribute writes it (MiddlewareAssumption).
	Text       string `json:"text,omitempty"`
	Middleware []Step `json:"middleware,omitempty"`
	// First is the stored form of a list that is the first middleware of
	// the shape's first assumption: how many. A reader never sees it.
	First int `json:"first,omitempty"`
	// Short is the text for a list, when Text is long (WS-V1).
	Short string `json:"short,omitempty"`
	// Places are the lines an assumption of another rule rests on, such as
	// the build configuration WS-V1 names.
	Places []Step `json:"places,omitempty"`
}

// packed is the stored form of a shape's gaps and assumptions: without
// the sentences CauseText and MiddlewareAssumption write, names that are
// those of the places, and lists the first assumption holds.
func (s *Shape) packed() {
	for _, sec := range s.sections() {
		gaps := append([]Gap(nil), sec.Gaps...)
		for i := range gaps {
			if gaps[i].Cause != CauseOther {
				gaps[i].Text = ""
			}
			if slices.Equal(gaps[i].Names, placeNames(gaps[i].Places)) {
				gaps[i].Names = nil
			}
		}
		sec.Gaps = gaps
	}
	list := append([]Assumption(nil), s.Assumptions...)
	for i := range list {
		if list[i].Rule != AssumptionRuleMiddleware {
			continue
		}
		list[i].Text = ""
		if n := len(list[i].Middleware); i > 0 && n <= len(s.Assumptions[0].Middleware) && slices.Equal(list[i].Middleware, s.Assumptions[0].Middleware[:n]) {
			list[i].First, list[i].Middleware = n, nil
		}
	}
	s.Assumptions = list
}

// unpack is the reverse of packed. named says which causes name what is
// at their places.
func (s *Shape) unpack() {
	for _, sec := range s.sections() {
		for i := range sec.Gaps {
			if g := &sec.Gaps[i]; g.Names == nil && named[g.Cause] {
				g.Names = placeNames(g.Places)
			}
		}
	}
	for i := range s.Assumptions {
		a := &s.Assumptions[i]
		if a.First > 0 && i > 0 && a.First <= len(s.Assumptions[0].Middleware) {
			a.Middleware, a.First = s.Assumptions[0].Middleware[:a.First:a.First], 0
		}
		if a.Text == "" && a.Rule == AssumptionRuleMiddleware {
			a.Text = MiddlewareAssumption(a.Middleware)
		}
	}
}

// named are the causes whose names say what is at their places.
var named = map[Cause]bool{CausePackageBuild: true, CauseMiddlewareEnds: true, CauseMiddlewareChanges: true, CauseMiddlewareReads: true, CauseMiddlewareAnswers: true,
	CauseMiddlewareErrors: true, CauseReplaced: true, CauseSpec: true, CauseHandlerNotRead: true}

func placeNames(places []Step) []string {
	var out []string
	for _, p := range places {
		if !contains(out, p.Function) {
			out = append(out, p.Function)
		}
	}
	return out
}

// AddGap adds a cause to the section: names and places join those already
// there for it (for "other", for the same text).
func (s *Section) AddGap(g Gap) {
	for i := range s.Gaps {
		o := &s.Gaps[i]
		if o.Cause != g.Cause || g.Cause == CauseOther && o.Text != g.Text {
			continue
		}
		for _, n := range g.Names {
			if !contains(o.Names, n) {
				o.Names = append(o.Names, n)
			}
		}
		for _, p := range g.Places {
			dup := false
			for _, q := range o.Places {
				dup = dup || q == p
			}
			if !dup {
				o.Places = append(o.Places, p)
			}
		}
		return
	}
	if len(g.Names) > 1 || len(g.Places) > 1 {
		// Each name and place once.
		s.Gaps = append(s.Gaps, Gap{Cause: g.Cause, Text: g.Text})
		s.AddGap(g)
		return
	}
	s.Gaps = append(s.Gaps, g)
}

// sortGaps puts the gaps in the order of Causes and their places in file
// order.
func (s *Section) sortGaps() {
	if len(s.Gaps) == 0 {
		return
	}
	sort.SliceStable(s.Gaps, func(i, j int) bool { return causeOrder[s.Gaps[i].Cause] < causeOrder[s.Gaps[j].Cause] })
	for i := range s.Gaps {
		SortPlaces(s.Gaps[i].Places)
	}
}

// SortPlaces orders places by file and line.
func SortPlaces(p []Step) {
	sort.SliceStable(p, func(i, j int) bool {
		if p[i].File != p[j].File {
			return p[i].File < p[j].File
		}
		return p[i].Line < p[j].Line
	})
}

// Why is the section's reason and gaps as one text, for a reader that
// shows plain text: the reason, then each cause with its places.
func (s Section) Why() string {
	var out []string
	if s.Reason != "" {
		out = append(out, s.Reason)
	}
	for _, g := range s.Gaps {
		t := g.Text
		if places := PlacesText(g.Places); places != "" {
			t += " (" + places + ")"
		}
		out = append(out, t)
	}
	return strings.Join(out, "; ")
}

// PlacesText writes places with each file once: "src/a.js:3, 9; src/b.js:4".
func PlacesText(places []Step) string {
	var files []string
	lines := map[string][]string{}
	for _, p := range places {
		if lines[p.File] == nil {
			files = append(files, p.File)
		}
		if l := strconv.Itoa(p.Line); !contains(lines[p.File], l) {
			lines[p.File] = append(lines[p.File], l)
		}
	}
	for i, f := range files {
		files[i] = f + ":" + strings.Join(lines[f], ", ")
	}
	return strings.Join(files, "; ")
}

// NamesText joins names as a sentence reads them: "a", "a and b", "a, b
// and c".
func NamesText(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// nouns are what a section lists: one, several, and all of them in the
// request.
var nouns = map[string][3]string{
	SectionPath:      {"path parameter", "path parameters", "the path parameters"},
	SectionQuery:     {"query parameter", "query parameters", "the query"},
	SectionHeader:    {"header", "headers", "the headers"},
	SectionCookie:    {"cookie", "cookies", "the cookies"},
	SectionBody:      {"body field", "body fields", "the body"},
	SectionResponses: {"response", "responses", "the response"},
	SectionSecurity:  {"security requirement", "security requirements", "the credentials"},
}

// Several is what a section lists, in the plural: "query parameters".
func Several(section string) string { return nouns[section][1] }

func counted(n int) string {
	words := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}
	if n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

// CauseText is a gap's cause as one sentence without a full stop (row
// SM-32).
func CauseText(section string, g Gap, depthLimit int) string {
	names, n := NamesText(g.Names), len(g.Places)
	one := len(g.Names) == 1
	noun := nouns[section]
	verb := func(single, several string) string {
		if one {
			return single
		}
		return several
	}
	switch g.Cause {
	case CauseHandlerNotRead:
		if names == "" {
			return "Graphvein couldn't find where this route is registered"
		}
		return "Graphvein couldn't find the code of the handler " + names
	case CauseMiddlewareEnds:
		return names + " never " + verb("passes", "pass") + " a request on, so the handler's responses aren't listed"
	case CauseMiddlewareChanges:
		return names + " may change what the handler sends, so its status, content type or body isn't shown"
	case CausePackageBuild:
		return "Graphvein read " + names + " from " + verb("its source because its build isn't", "their sources because their builds aren't") + " in the repository, so more may be used here"
	case CauseRouterAbove:
		return "Graphvein couldn't find every place this router is mounted, so middleware it doesn't know about may change what the handler sends"
	case CauseStatusNotRead:
		if n == 1 {
			return "Graphvein couldn't read the status sent at one place"
		}
		return "Graphvein couldn't read the status sent at " + counted(n) + " places"
	case CauseStatusElsewhere:
		return "Other code may set the status of a response that names none itself"
	case CauseTypeElsewhere:
		return "Other code may set another content type before the response is sent"
	case CauseWholeValue:
		return "The code uses " + noun[2] + " as a whole or with a name built at run time"
	case CauseRequestUse:
		return "The code uses the request in a way Graphvein couldn't follow"
	case CauseResponseUse:
		return "The code uses the response in a way Graphvein couldn't follow"
	case CauseWritten:
		return "The code changes " + noun[2] + " itself, so " + noun[1] + " read after that aren't listed"
	case CauseReplaced:
		return names + " " + verb("replaces", "replace") + " " + noun[2] + " before the handler reads " + map[bool]string{true: "it", false: "them"}[section == SectionQuery || section == SectionBody]
	case CauseCall:
		if n == 1 {
			return "Graphvein couldn't follow a call"
		}
		return "Graphvein couldn't follow " + counted(n) + " calls"
	case CauseDepth:
		return fmt.Sprintf("Graphvein follows at most %d calls in a row and stopped there; raise index.shape_depth to read further", depthLimit)
	case CauseMiddlewareReads:
		return "Middleware may read other " + noun[1] + ": " + names
	case CauseMiddlewareAnswers:
		return "Middleware may send other responses: " + names
	case CauseMiddlewareErrors:
		return "Graphvein didn't read how errors raised in " + names + " are answered"
	case CauseLibraryAnswers:
		return names + " may answer the request itself"
	case CausePassesOn:
		return "The handler may pass the request on to a later handler"
	case CauseErrors:
		return "Graphvein didn't read how errors raised by the handler are answered"
	case CauseSpec:
		return names + " checks requests against the committed spec, which decides what a request holds"
	case CauseNoBodyParser:
		return "Graphvein found no body parser before this route, so the body may arrive unparsed"
	case CauseNoCookieParser:
		return "Graphvein found no cookie-parser before this route, so req.cookies may be empty"
	case CauseContentType:
		return "Graphvein didn't read the body's content type"
	case CauseErrorHandling:
		return "Errors thrown by called functions and error handlers may add responses"
	case CauseUnread:
		return "Code Graphvein didn't read may use other " + noun[1]
	}
	return g.Text
}

// AssumptionRuleMiddleware is the assumption that middleware which was not
// read completely leaves the response as the route's own code writes it
// (row SH-V1 of docs/contract/claims/route-shape-express.md).
const AssumptionRuleMiddleware = "SH-V1"

// AssumptionRuleBuild is the assumption that a package of the workspace is
// built from the source its build configuration names (row WS-V1 of
// docs/lang/typescript-structure.md; the text is typescript.BuildAssumption).
const AssumptionRuleBuild = "WS-V1"

// AssumptionConfidence is the confidence of an item that rests on an
// assumption nobody has checked yet.
const AssumptionConfidence = 0.3

// MiddlewareAssumption is the text of SH-V1 for the middleware named.
func MiddlewareAssumption(middleware []Step) string {
	var names []string
	for _, m := range middleware {
		if !contains(names, m.Function) {
			names = append(names, m.Function)
		}
	}
	if len(names) == 1 {
		return names[0] + " doesn't change what this route sends"
	}
	return NamesText(names) + " don't change what this route sends"
}

// reasonCauses are the clauses of the reasons other extractors write
// (Go, FastAPI, Axum, and stores of the first format) that have a cause
// of their own; an empty cause is a clause that only says how the section
// was read.
var reasonCauses = []struct {
	match *regexp.Regexp
	cause Cause
}{
	{regexp.MustCompile(`^(read from the handler(,| and) the calls followed from it.*|no .* read( in the handler)?|statuses read from code|names read in code; .*|names read in code)$`), ""},
	{regexp.MustCompile(`^(other )?middleware( \(layers\))? is not read$`), CauseUnread},
	{regexp.MustCompile(`^others may exist$`), CauseUnread},
	{regexp.MustCompile(`^(middleware and error handlers may answer other statuses|statuses from exception handlers, middleware and calls not followed are not read|panics, extractor rejections and middleware \(layers\) are not read|errors thrown by called functions, error middleware and unread calls may add others)$`), CauseErrorHandling},
	{regexp.MustCompile(`^a status (not read|Graphvein does not read)$`), CauseStatusNotRead},
	{regexp.MustCompile(`^a call was not followed \(.*\)$`), CauseCall},
	{regexp.MustCompile(`^the content type is not read$`), CauseContentType},
}

var placeAt = regexp.MustCompile(`(?: \(| at )([^\s():]+\.[A-Za-z]+):(\d+)\)?$`)

// Incomplete is why a section may be incomplete, one entry per cause: its
// gaps, or for an extractor that writes one reason the clauses of it. A
// section that is complete, or proven to hold nothing, has none.
func (s Section) Incomplete(section string, depthLimit int) []Gap {
	if len(s.Gaps) > 0 || s.State != Partial && s.State != NotRead || s.Reason == "" {
		return s.Gaps
	}
	out := Section{}
	for _, clause := range clauses(s.Reason) {
		g := Gap{Cause: CauseOther}
		if m := placeAt.FindStringSubmatchIndex(clause); m != nil {
			line, _ := strconv.Atoi(clause[m[4]:m[5]])
			g.Places = []Step{{File: clause[m[2]:m[3]], Line: line, Function: "code"}}
			clause = clause[:m[0]]
		}
		skip := clause == SpecOnlyReason
		for _, r := range reasonCauses {
			if r.match.MatchString(clause) {
				g.Cause, skip = r.cause, r.cause == ""
				break
			}
		}
		if skip {
			continue
		}
		if g.Cause == CauseOther {
			g.Text = strings.ToUpper(clause[:1]) + clause[1:]
		}
		out.AddGap(g)
	}
	out.sortGaps()
	for i := range out.Gaps {
		out.Gaps[i].Text = CauseText(section, out.Gaps[i], depthLimit)
	}
	return out.Gaps
}

// clauses splits a reason at each "; " outside parentheses.
func clauses(s string) []string {
	var out []string
	depth, from := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ';':
			if depth <= 0 && i+1 < len(s) && s[i+1] == ' ' {
				out = append(out, s[from:i])
				from = i + 2
			}
		}
	}
	if from < len(s) {
		out = append(out, s[from:])
	}
	return out
}

// Served is the section as the API answers it: a reason whose clauses the
// gaps say is left out.
func (s Section) Served(section string, depthLimit int) Section {
	had := len(s.Gaps) > 0
	s.Gaps = s.Incomplete(section, depthLimit)
	if !had && len(s.Gaps) > 0 {
		own := ""
		if strings.HasPrefix(s.Reason, SpecOnlyReason) {
			own = SpecOnlyReason
		}
		s.Reason = own
	}
	return s
}

// Served is the shape as the API answers it: every section that may be
// incomplete lists why in Gaps (SM-32), whichever extractor read it.
func Served(s *Shape) *Shape {
	if s == nil {
		return nil
	}
	c := *s
	for i, sec := range c.sections() {
		*sec = sec.Served(SectionNames[i], c.Follow.DepthLimit)
	}
	if c.extended() {
		c.Version = ModelVersion
	}
	return &c
}
