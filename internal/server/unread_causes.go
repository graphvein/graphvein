package server

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/notread"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// This file groups what the page lists by cause and puts it into words (ADR
// 0145, rows CR-53 to CR-60 of docs/contract/claims/couldnt-read.md). The
// page, its "Copy as text", the Overview's card and the MCP tool unresolved
// show these sentences, so one gap has one wording.

// unreadCausesPath answers the causes without the lists of unreadPath.
const unreadCausesPath = "/api/v0/unread/causes"

// Cause ids, in the order they are listed: what is missing from the lists
// first, then what is incomplete, then what stays unanswered. Those that take
// whole files off the map stand by the number of these files (row CR-53).
const (
	causeLibraries      = "libraries_not_read"
	causeOwnRouters     = "routes_not_listed"
	causeGenerated      = "generated_clients_missing"
	causeRoutesMissing  = "routes_missing"
	causeLeftOut        = "left_out_folders"
	causeSourceNotRead  = "source_not_read"
	causePathsNotOpened = "paths_not_opened"
	causeLanguages      = "languages_not_read"
	causeRoutePaths     = "route_paths"
	causeClientCalls    = "client_calls"
	causePathAsSent     = "path_as_sent"
	causeShapes         = "shapes"
	causeSourceInPart   = "source_in_part"
	causeSettings       = "settings_in_part"
	causeNoCalls        = "function_calls" // one per language: function_calls:java
	// Causes that hold questions only.
	causeBuildFolders    = "build_folders"
	causeDecisionFolders = "decision_folders"
	// Rows under "Also not read".
	alsoFormats      = "formats"
	alsoUnknownCalls = "unknown_calls"
	alsoHelpers      = "helper_requests"
	alsoLinks        = "folder_links"
	alsoCopies       = "copied_repositories" // one per folder: copied_repositories:.repos
	alsoOtherFolders = "other_folders"
	alsoNotChecked   = "not_checked"
)

// causesFirst is how many items the first view of a cause lists.
const causesFirst = 5

// pageCause is one row of the page: what is missing, what that means for
// the reader, the few items that matter most and the whole list.
type pageCause struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
	// Title, Meaning and About are the row's two lines and the sentence
	// above its details.
	Title   string `json:"title"`
	Meaning string `json:"meaning"`
	About   string `json:"about"`
	// Also marks a row under "Also not read": it changes little for the
	// reader and is not counted among the things not read.
	Also bool `json:"also"`
	// First is what to show first, All everything; All is null when First
	// lists everything there is to say.
	First causeView  `json:"first"`
	All   *causeView `json:"all"`
}

type causeView struct {
	Label  string       `json:"label"`
	Groups []causeGroup `json:"groups"`
}

type causeGroup struct {
	Title string `json:"title"`
	Note  string `json:"note"`
	// Code is the stored code all items share.
	Code string `json:"code"`
	unreadList[causeItem]
}

// causeItem is one line: Code as written in the source or Text in words,
// where it is, and what is said about it.
type causeItem struct {
	Method string `json:"method,omitempty"`
	Code   string `json:"code,omitempty"`
	Text   string `json:"text,omitempty"`
	// Full is the whole text when Code or Text is shortened.
	Full string `json:"full,omitempty"`
	// Detail stands beside the place, Right at the end of the line.
	Detail string `json:"detail,omitempty"`
	Right  string `json:"right,omitempty"`
	File   string `json:"file,omitempty"`
	Line   *int   `json:"line,omitempty"`
	// More counts further places of the same item.
	More int  `json:"more,omitempty"`
	Test bool `json:"test,omitempty"`
	// Mark is the stored code of this item alone.
	Mark string `json:"mark,omitempty"`
	// Route links to a route, Mount to a missing part of paths (its key).
	Route string `json:"route,omitempty"`
	Mount string `json:"mount,omitempty"`
	// Include is the line of .graphveinignore that brings a folder in.
	Include string         `json:"include,omitempty"`
	IDE     *query.IDELink `json:"ide,omitempty"`
	// Source is the id GET /api/v0/source takes to show the line, "" for a
	// file the index does not hold.
	Source string `json:"source,omitempty"`
}

// unreadCausesResponse is the answer of unreadCausesPath for one repository.
type unreadCausesResponse struct {
	APIVersion  int       `json:"api_version"`
	Repository  string    `json:"repository"`
	Scope       string    `json:"scope"`
	Service     string    `json:"service,omitempty"`
	IDE         ideStatus `json:"ide"`
	Index       *lastRun  `json:"index"`
	Config      string    `json:"config"`
	ConfigError *string   `json:"config_error"`
	Routes      int       `json:"routes"`
	// Lead is the sentence under the title.
	Lead   string          `json:"lead"`
	Counts map[string]*int `json:"counts"`
	Causes []pageCause     `json:"causes"`
}

type unreadCausesProject struct {
	APIVersion int                    `json:"api_version"`
	Project    string                 `json:"project"`
	Scope      string                 `json:"scope"`
	Members    []unreadCausesResponse `json:"members"`
}

// unreadAll holds the page's lists before they are cut at the request's
// limit, and what only the causes need.
type unreadAll struct {
	unplaced []unplacedRoute
	mounts   []unreadMount
	// hops are all missing parts of paths, those an answer fills included:
	// their routes are known, so they add none that is not listed.
	hops                                                                  []unreadMount
	dynamic, failed, mountsUnresolved, withheld, registrations, fewRoutes []dynamicPattern
	forms                                                                 []routerFormsFile
	dynamicCalls, wrapperCalls                                            []unreadCall
	unplacedCalls                                                         []unplacedCall
	pathCalls                                                             []unreadPathCall
	without, invalid, sections, capped                                    []unreadRoute
	notRead, syntax, dropped, structure, unreadRegistrations              []unreadFile
	// notes are the files with a note of storedCodes (row CR-64).
	notes []unreadFile
	// configs are the TypeScript configurations behind the imports that
	// structure counts as config_unread.
	configs      []unreadConfig
	scanner      []unreadScanGap
	withoutFacts []unreadWithoutFact
	unresolved   []unresolvedFile
	// noCalls are the files read without their function calls, by language.
	noCalls map[string][]string
	// libraries are the frameworks found and not read (row CR-61).
	libraries archNotRead
	folders   []leftOutFolder
	// reach counts, per call identity, the routes without a linked caller
	// the call may reach.
	reach map[string]int
	// known are the mounted functions the login check reader follows or
	// knows (row CR-54).
	known knownFunctions
	// file links are read once the items are chosen.
	place func(file string, line *int) placeDoc
}

// unplacedCall is a client call whose address starts with a value that is
// not read (status unplaced), with the reason's id.
type unplacedCall struct {
	unreadCall
	Reason string
}

// thousands writes n as the page does: 2,510.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func amount(n int, one, many string) string { return thousands(n) + " " + pluralWord(n, one, many) }

// oneLine is a piece of code on one line, at most max characters.
func oneLine(code string, max int) string {
	r := []rune(strings.Join(strings.Fields(code), " "))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max-1]) + "…"
}

// codeItem names a piece of code: a function written in place is called
// "inline function", its code is the full text.
func codeItem(code string) causeItem {
	line := oneLine(code, 80)
	it := causeItem{Code: line}
	if writtenInPlace.MatchString(line) {
		it = causeItem{Text: "inline function"}
	}
	if full := oneLine(code, 600); full != it.Code {
		it.Full = full
	}
	return it
}

var writtenInPlace = regexp.MustCompile(`^(async\s*)?(\(.*(=>|…$)|[\w$]+\s*=>|function\b)`)

// splitReason splits "<code> (<reason>)" as the linkers write it. The
// brackets are matched from the end, so the arguments of a call stay code.
func splitReason(text string) (code, reason string) {
	if !strings.HasSuffix(text, ")") {
		return text, ""
	}
	depth := 0
	for i := len(text) - 1; i > 0; i-- {
		switch text[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth == 0 {
				if inner := text[i+1 : len(text)-1]; text[i-1] == ' ' && strings.Contains(inner, " ") {
					return text[:i-1], inner
				}
				return text, ""
			}
		}
	}
	return text, ""
}

// knownFunctions are the functions in front of routes that the login check
// reader follows or finds in its list of libraries. A function that gets a
// request, a response and next adds no route, so it is no place that may.
type knownFunctions struct {
	sites map[functionSite]bool
	// named are followed functions by the file and the code that uses them.
	named map[[2]string]bool
}

type functionSite struct {
	file string
	line int
	code string
}

var spaces = regexp.MustCompile(`\s+`)

const inlineMiddleware = "<inline middleware>"

func siteCode(code string) string {
	if code == inlineMiddleware || writtenInPlace.MatchString(oneLine(code, 80)) {
		return inlineMiddleware
	}
	return spaces.ReplaceAllString(code, "")
}

// calleeOf is the function of a call: a stored step shortens the arguments.
func calleeOf(code string) string {
	if name, _, call := strings.Cut(code, "("); call && name != "" {
		return name + "("
	}
	return code
}

// readKnown collects them from the routes' stored login checks. A step with
// a reason that says the function itself was not read is not known.
func readKnown(routes []contract.Node) knownFunctions {
	out := knownFunctions{sites: map[functionSite]bool{}, named: map[[2]string]bool{}}
	unread := map[functionSite]bool{}
	site := func(m map[string]any) functionSite {
		file, _ := m["file"].(string)
		name, _ := m["name"].(string)
		line, _ := countAttr(m["line"])
		return functionSite{file, line, calleeOf(siteCode(name))}
	}
	for _, r := range routes {
		check, _ := r.Attributes["login_check"].(map[string]any)
		for _, reason := range objects(check["reasons"]) {
			switch logincheck.Cause(fmt.Sprint(reason["cause"])) {
			case logincheck.CausePath, logincheck.CauseSomeWays:
				// The function was followed; one way through it is open.
			default:
				unread[site(reason)] = true
			}
		}
		for _, step := range objects(check["steps"]) {
			if step["place"] != string(logincheck.PlaceRouter) {
				continue
			}
			s := site(step)
			out.sites[s] = true
			name, _ := step["name"].(string)
			if defined, _ := step["defined_file"].(string); defined != "" && s.code != inlineMiddleware {
				out.named[[2]string{s.file, siteCode(name)}] = true
			}
		}
	}
	for s := range unread {
		delete(out.sites, s)
	}
	return out
}

func (k knownFunctions) has(d dynamicPattern) bool {
	if d.Line == nil || d.Expression == nil {
		return false
	}
	code := siteCode(*d.Expression)
	return k.sites[functionSite{d.File, *d.Line, calleeOf(code)}] || k.named[[2]string{d.File, code}]
}

// unknownStart are the unplaced reasons that say the start of the address is
// not read; the others name what is missing to find the service.
var unknownStart = map[string]bool{"": true, "base_not_read": true}

// callReach counts the routes without a linked caller each call may reach,
// by the rules of the uncalled verdicts (ADR 0114).
func (h *apiHandler) callReach(rd *reader, runs []store.Run, calls, routes []contract.Node, wanted []unreadCall, scope string) (map[string]int, error) {
	if len(wanted) == 0 || len(routes) == 0 {
		return map[string]int{}, nil
	}
	facts, ok, err := h.uncalledFacts(rd, runs, calls, scope)
	if err != nil || !ok {
		return map[string]int{}, err
	}
	called := map[string]bool{}
	for _, c := range calls {
		if statusOf(c) != "linked" || !inScope(c, scope) {
			continue
		}
		for _, id := range stringList(c.Attributes["candidates"]) {
			called[id] = true
		}
		for _, p := range objects(c.Attributes["paths"]) {
			for _, id := range stringList(p["candidates"]) {
				called[id] = true
			}
		}
	}
	var open []uncalled.Route
	for _, r := range routes {
		if !called[r.Identity] {
			open = append(open, uncalled.RouteOf(r))
		}
	}
	ids := make([]string, len(wanted))
	for i, c := range wanted {
		ids[i] = c.ID
	}
	return facts.Reach(ids, open), nil
}

// distinctCounts count a route or file once however many of its parts are
// not read; the page's other counts overlap (row CR-31).
type distinctCounts struct{ unplacedCalls, routesInPart, routesWithGaps, sourceFiles, withoutCalls, notes int }

func distinctOf(a *unreadAll) distinctCounts {
	start, written, withheld := routesInPart(a)
	files := map[string]bool{}
	for _, f := range a.notRead {
		if sourceFile(f) {
			files[f.File] = true
		}
	}
	for _, list := range [][]unreadFile{a.syntax, a.dropped, a.structure, a.unreadRegistrations} {
		for _, f := range list {
			if f.File != "" {
				files[f.File] = true
			}
		}
	}
	out := distinctCounts{unplacedCalls: len(a.unplacedCalls), routesInPart: len(start) + len(written) + len(withheld), routesWithGaps: len(routeGaps(a)), sourceFiles: len(files)}
	out.notes = fileCount(a.notes, func(f unreadFile) string { return f.File })
	for _, l := range a.noCalls {
		out.withoutCalls += len(l)
	}
	return out
}

// causeBuilder writes the causes of one page.
type causeBuilder struct {
	page  *unreadResponse
	all   *unreadAll
	limit int
	out   []pageCause
}

func (b *causeBuilder) group(title, note, code string, items []causeItem) causeGroup {
	return causeGroup{Title: title, Note: note, Code: code, unreadList: listOf(items, b.limit)}
}

// allLabel is "All 24 calls".
func allLabel(n int, one, many string) string {
	if n == 1 {
		return amount(n, one, many)
	}
	return "All " + amount(n, one, many)
}

func groupsOf(groups ...causeGroup) []causeGroup {
	return slices.DeleteFunc(groups, func(g causeGroup) bool { return g.Total == 0 })
}

// firstLabel is "First 5" when there are more, else the number of all.
func firstLabel(n int, one, many string) string {
	if n > causesFirst {
		return fmt.Sprintf("First %d", causesFirst)
	}
	return amount(n, one, many)
}

func firstFew[T any](list []T) []T { return list[:min(len(list), causesFirst)] }

// causesOf builds the rows of the page (row CR-53).
func causesOf(page *unreadResponse, all *unreadAll, limit int) ([]pageCause, error) {
	b := &causeBuilder{page: page, all: all, limit: limit, out: []pageCause{}}
	if page.Index == nil {
		return b.out, nil
	}
	helpers := len(all.wrapperCalls) > 0 && len(all.dynamicCalls)+len(all.unplacedCalls) > 0
	b.libraries()
	b.ownRouters()
	b.generatedClients()
	b.routesMissing()
	b.leftOut()
	b.sourceNotRead()
	b.pathsNotOpened()
	b.languages()
	b.configs()
	b.routePaths()
	b.clientCalls()
	b.pathAsSent()
	b.shapes()
	b.sourceInPart()
	b.settingsInPart()
	b.noCalls()
	b.formats()
	b.unknownCalls()
	if !helpers {
		b.helperRequests()
	}
	b.folderLinks()
	b.copies()
	b.otherFolders()
	b.notChecked()
	b.orderFiles()
	b.oneView()
	b.links()
	return b.out, nil
}

// orderFiles puts the causes that take whole source files off the map in the
// order of the number of those files, at the place of the first of them.
func (b *causeBuilder) orderFiles() {
	files := func(c pageCause) (n int, ok bool) {
		switch c.ID {
		case causeLeftOut:
			for _, f := range b.all.folders {
				if f.Counted {
					n += max(valueOf(f.SourceFiles), 0)
				}
			}
			return n, true
		case causeSourceNotRead, causeLanguages:
			return c.Count, true
		case causeConfigs:
			return len(b.all.configFiles()), true
		}
		return 0, false
	}
	var whole, rest []pageCause
	at := -1
	for _, c := range b.out {
		if _, ok := files(c); !ok {
			rest = append(rest, c)
			continue
		}
		if at < 0 {
			at = len(rest)
		}
		whole = append(whole, c)
	}
	if len(whole) == 0 {
		return
	}
	sort.SliceStable(whole, func(i, j int) bool {
		x, _ := files(whole[i])
		y, _ := files(whole[j])
		return x > y
	})
	b.out = slices.Insert(rest, at, whole...)
}

// oneView joins the two views of a cause whose whole list is no longer than
// a first view: a switch would lead to the same items.
func (b *causeBuilder) oneView() {
	for i := range b.out {
		c := &b.out[i]
		if c.All == nil || c.ID == causeLibraries || c.ID == causeOwnRouters {
			// The first view has kinds or files, the second the places.
			continue
		}
		n := 0
		for _, g := range c.All.Groups {
			n += g.Total
		}
		if n <= causesFirst {
			c.First, c.All = causeView{"", c.All.Groups}, nil
		}
	}
}

// links adds to each item that names a file how to look at it.
func (b *causeBuilder) links() {
	if b.all.place == nil {
		return
	}
	known := map[string]placeDoc{}
	for i := range b.out {
		views := []*causeView{&b.out[i].First}
		if b.out[i].All != nil {
			views = append(views, b.out[i].All)
		}
		for _, v := range views {
			for g := range v.Groups {
				for j := range v.Groups[g].Items {
					it := &v.Groups[g].Items[j]
					if it.File == "" {
						continue
					}
					key := placeKey(it.File, it.Line)
					p, ok := known[key]
					if !ok {
						p = b.all.place(it.File, it.Line)
						known[key] = p
					}
					it.Source = p.Source
					if it.IDE == nil {
						it.IDE = p.IDE
					}
				}
			}
		}
	}
}

// ranked groups items by key, the largest group first.
func ranked[T any](list []T, key func(T) string) [][]T {
	at := map[string]int{}
	var out [][]T
	for _, x := range list {
		k := key(x)
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], x)
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

func fileCount[T any](list []T, file func(T) string) int {
	seen := map[string]bool{}
	for _, x := range list {
		if f := file(x); f != "" {
			seen[f] = true
		}
	}
	return len(seen)
}

func patternCode(d dynamicPattern) (code, reason string) {
	if d.Expression == nil {
		return "", ""
	}
	return splitReason(*d.Expression)
}

func patternItem(d dynamicPattern) causeItem {
	code, reason := patternCode(d)
	it := causeItem{Text: d.Message}
	if d.Expression != nil {
		it = codeItem(code)
	}
	it.Detail, it.File, it.Line, it.IDE = reason, d.File, d.Line, d.IDE
	if it.File == "" {
		it.Detail = "whole index run"
	}
	return it
}

func patternItems(list []dynamicPattern) []causeItem {
	out := make([]causeItem, len(list))
	for i, d := range list {
		out[i] = patternItem(d)
	}
	return out
}

// mayAddRoutes are the places of row CR-54: the mounts that are not named by
// a route path's cause and whose function is not known, and the Go router
// code beside them.
func mayAddRoutes(all *unreadAll) (mounts []dynamicPattern, forms []routerFormsFile, formPlaces int) {
	type site struct {
		file string
		line int
	}
	hops := map[site]bool{}
	for _, m := range all.hops {
		hops[site{m.File, m.Line}] = true
	}
	named := map[string]int{}
	for _, d := range all.mountsUnresolved {
		named[d.File]++
		if d.Line != nil && hops[site{d.File, *d.Line}] || all.known.has(d) {
			continue
		}
		mounts = append(mounts, d)
	}
	for _, f := range all.forms {
		if f.Forms == nil {
			forms = append(forms, f)
			formPlaces++
			continue
		}
		// A wrapped or handed-on router is named by its mount too.
		same := min(f.ByForm["wrapped_router"]+f.ByForm["escaped_router"], named[f.File])
		if n := *f.Forms - same; n > 0 {
			f.Forms = &n
			forms = append(forms, f)
			formPlaces += n
		}
	}
	return mounts, forms, formPlaces
}

func formList(by map[string]int) string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(by)) {
		out = append(out, fmt.Sprintf("%s %d", strings.ReplaceAll(k, "_", " "), by[k]))
	}
	return strings.Join(out, ", ")
}

func (b *causeBuilder) routesMissing() {
	a := b.all
	mounts, forms, formPlaces := mayAddRoutes(a)
	var notes []fileNotes
	inNotes := 0
	for _, g := range groupNotes(a.notes) {
		if g.kind == noteRoutes {
			notes = append(notes, g)
			inNotes += len(g.items)
		}
	}
	n := inNotes + len(mounts) + formPlaces + len(a.dynamic) + len(a.registrations) + len(a.failed) + len(a.fewRoutes)
	if n == 0 {
		return
	}
	places := append(append(append(append(append([]dynamicPattern{}, a.registrations...), a.dynamic...), mounts...), a.failed...), a.fewRoutes...)
	formItems := make([]causeItem, len(forms))
	for i, f := range forms {
		formItems[i] = causeItem{Text: "Go router code that Graphvein doesn't read", Full: f.Message, Detail: formList(f.ByForm), File: f.File, IDE: f.IDE}
		if f.Forms != nil {
			formItems[i].Right = amount(*f.Forms, "place", "places")
		}
	}
	type row struct {
		n  int
		it causeItem
	}
	var rows []row
	for _, l := range ranked(places, func(d dynamicPattern) string {
		code, _ := patternCode(d)
		return code + "\n" + d.File + "\n" + d.Code
	}) {
		it := patternItem(l[0])
		it.More, it.Right = len(l)-1, amount(len(l), "place", "places")
		rows = append(rows, row{len(l), it})
	}
	for i, it := range formItems {
		k := 1
		if forms[i].Forms != nil {
			k = *forms[i].Forms
		}
		rows = append(rows, row{k, it})
	}
	for _, g := range notes {
		for _, it := range g.causeItems() {
			it.Right = "1 place"
			rows = append(rows, row{1, it})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].n > rows[j].n })
	first := make([]causeItem, 0, causesFirst)
	for _, r := range firstFew(rows) {
		if rows[0].n == 1 {
			// The same on every row: said nowhere.
			r.it.Right = ""
		}
		first = append(first, r.it)
	}
	places = append(append([]dynamicPattern{}, places...), formFiles(forms)...)
	for _, g := range notes {
		for _, f := range g.items {
			places = append(places, dynamicPattern{File: f.File})
		}
	}
	files := fileCount(places, func(d dynamicPattern) string { return d.File })
	about := fmt.Sprintf("At these places, in %s, the code may add routes that Graphvein can't read.", amount(files, "file", "files"))
	if len(mounts) == n {
		about = fmt.Sprintf("The code adds a function to the router at these places, in %s. If that function adds routes, they aren't listed.", amount(files, "file", "files"))
	}
	groups := []causeGroup{
		b.group(amount(len(a.registrations), "route registration", "route registrations")+" found, but not listed as "+pluralWord(len(a.registrations), "a route", "routes"), "", codeRegistrationUnread, patternItems(a.registrations)),
		b.group(amount(len(a.dynamic), "route", "routes")+" whose path or method is built when the program runs", "", codeDynamicPattern, patternItems(a.dynamic)),
	}
	for _, l := range ranked(mounts, func(d dynamicPattern) string { return d.File }) {
		groups = append(groups, b.group(amount(len(l), "place", "places")+" in "+l[0].File, "", codeMountUnresolved, patternItems(l)))
	}
	for _, g := range notes {
		groups = append(groups, b.group(g.title(), "", "", g.causeItems()))
	}
	groups = append(groups, b.group(amount(len(a.fewRoutes), "file creates a server", "files create a server")+" with at most one route found", "If the code adds more routes, they aren't listed.", routepaths.CodeFewRoutes, patternItems(a.fewRoutes)))
	groups = append(groups,
		b.group(amount(len(forms), "file", "files")+" with Go router code that Graphvein doesn't read", "", codeGoRoutesUnread, formItems),
		b.group(amount(len(a.failed), "error", "errors")+" while reading Go routes", "", codeGoRoutesFailed, patternItems(a.failed)))
	b.out = append(b.out, pageCause{ID: causeRoutesMissing, Count: n,
		Title: amount(n, "place", "places") + " may add routes that aren't listed", Meaning: "The API list may be incomplete.", About: about,
		First: causeView{firstLabel(n, "place", "places"), []causeGroup{b.group("", "", "", first)}},
		All:   &causeView{allLabel(n, "place", "places"), groupsOf(groups...)}})
}

func formFiles(forms []routerFormsFile) []dynamicPattern {
	out := make([]dynamicPattern, len(forms))
	for i, f := range forms {
		out[i].File = f.File
	}
	return out
}

// leftOutBring is said once above the folders.
const leftOutBring = "If a folder holds your own code, bring it in: its line goes into .graphveinignore, and the next index run reads the files that Git tracks."

func folderItem(f leftOutFolder) causeItem {
	it := causeItem{Code: f.Path, Text: strings.ReplaceAll(f.Text, "`", ""), Mark: f.Reason, Test: f.Test != nil && *f.Test}
	if f.SourceFiles != nil {
		it.Right = amount(*f.SourceFiles, "source file", "source files")
	}
	if f.Include != nil {
		it.Include = *f.Include
	}
	return it
}

func (b *causeBuilder) leftOut() {
	var items []causeItem
	for _, f := range b.all.folders {
		if f.Counted {
			items = append(items, folderItem(f))
		}
	}
	part := b.page.LeftOutFolders
	if len(items) == 0 || len(part.NotChecked) > 0 || part.Text == nil {
		return
	}
	bring := ""
	if slices.ContainsFunc(items, func(i causeItem) bool { return i.Include != "" }) {
		bring = leftOutBring
	}
	n := len(items)
	b.out = append(b.out, pageCause{ID: causeLeftOut, Count: n, Title: amount(n, "folder was left out because of its name", "folders were left out because of their names"), Meaning: "Calls and routes in " + pluralWord(n, "it", "them") + " are not on the map.",
		About: pluralWord(n, "It holds", "They hold") + " source code. " + leftOutAbout,
		First: causeView{firstLabel(n, "folder", "folders"), []causeGroup{b.group("", bring, "", firstFew(items))}},
		All:   &causeView{allLabel(len(items), "folder", "folders"), []causeGroup{b.group("", bring, scan.CodeLeftOut, items)}}})
}

// copies has one row for each folder of copied repositories (row CR-50), in
// the words of every other place that names it.
func (b *causeBuilder) copies() {
	next := 0
	for _, f := range b.all.folders {
		if f.Reason != scan.ReasonCopies || next >= len(b.page.LeftOutFolders.Copies) {
			continue
		}
		line := b.page.LeftOutFolders.Copies[next]
		next++
		b.out = append(b.out, pageCause{ID: alsoCopies + ":" + f.Path, Count: 1, Also: true, Title: strings.TrimSuffix(line, "."), About: "They are not the project's own code.",
			First: causeView{"", []causeGroup{b.group("", "", scan.CodeLeftOut, []causeItem{folderItem(f)})}}})
	}
}

// otherFolders names the folders that hold no code of the project.
func (b *causeBuilder) otherFolders() {
	var items []causeItem
	for _, f := range b.all.folders {
		if !f.Counted && f.Reason != scan.ReasonCopies {
			items = append(items, folderItem(f))
		}
	}
	if len(items) == 0 {
		return
	}
	b.out = append(b.out, pageCause{ID: alsoOtherFolders, Count: len(items), Also: true, Title: amount(len(items), "folder holds", "folders hold") + " other code than the project's own",
		About: "Installed packages and files for coding agents are left out.",
		First: causeView{"", []causeGroup{b.group("", "", scan.CodeLeftOut, items)}}})
}

func (b *causeBuilder) notChecked() {
	part := b.page.LeftOutFolders
	if len(part.NotChecked) == 0 || part.Text == nil {
		return
	}
	var items []causeItem
	for _, name := range part.NotChecked {
		items = append(items, causeItem{Code: name + "/"})
	}
	b.out = append(b.out, pageCause{ID: alsoNotChecked, Count: len(items), Also: true, Title: "Folders left out without a check for source code", About: strings.ReplaceAll(*part.Text, "`", ""),
		First: causeView{"", []causeGroup{b.group("", "", scan.CodeNotChecked, items)}}})
}

func isTest(t *bool) bool { return t != nil && *t }

func fileItems(list []unreadFile, detail func(unreadFile) string) []causeItem {
	out := make([]causeItem, len(list))
	for i, f := range list {
		out[i] = causeItem{Code: f.File, Text: detail(f), File: f.File, Test: isTest(f.Test), Mark: f.Code}
		if f.File == "" {
			out[i].Text = f.Message
		}
	}
	return out
}

// sourceFile says whether a file that was not read is source code: of a
// language with a reader, or of a programming language without one.
func sourceFile(f unreadFile) bool {
	return f.Category == "code_with_reader" || scan.UnreadLanguage(f.File) != ""
}

func (b *causeBuilder) sourceNotRead() {
	var list []unreadFile
	for _, f := range b.all.notRead {
		if sourceFile(f) {
			list = append(list, f)
		}
	}
	n := fileCount(list, func(f unreadFile) string { return f.File })
	if n == 0 {
		return
	}
	items := fileItems(list, func(f unreadFile) string { return f.Message })
	b.out = append(b.out, pageCause{ID: causeSourceNotRead, Count: n,
		Title: amount(n, "source file isn't", "source files aren't") + " read", Meaning: "What " + pluralWord(n, "it contains", "they contain") + " is missing from the map.",
		About: "Graphvein found " + pluralWord(n, "this file", "these files") + " but could not read " + pluralWord(n, "it", "them") + ".",
		First: causeView{firstLabel(n, "file", "files"), []causeGroup{b.group("", "", "", firstFew(items))}},
		All:   &causeView{allLabel(n, "file", "files"), []causeGroup{b.group("", "", "", items)}}})
}

func (b *causeBuilder) gapItems(links bool) []causeItem {
	var out []causeItem
	for _, g := range b.all.scanner {
		if (g.Code == "symlink") == links {
			out = append(out, causeItem{Code: g.Path, Text: g.Message, Mark: g.Code})
		}
	}
	return out
}

func (b *causeBuilder) pathsNotOpened() {
	items := b.gapItems(false)
	n := len(items)
	if n == 0 {
		return
	}
	b.out = append(b.out, pageCause{ID: causePathsNotOpened, Count: n,
		Title: amount(n, "path", "paths") + " could not be opened", Meaning: "What " + pluralWord(n, "it contains", "they contain") + " is missing from the map.", About: "Graphvein could not list or read " + pluralWord(n, "this path.", "these paths."),
		First: causeView{firstLabel(n, "path", "paths"), []causeGroup{b.group("", "", "", firstFew(items))}},
		All:   &causeView{allLabel(n, "path", "paths"), []causeGroup{b.group("", "", "", items)}}})
}

// folderLinks has a row only where no row of formats lists the links.
func (b *causeBuilder) folderLinks() {
	items := b.gapItems(true)
	n := len(items)
	if n == 0 || slices.ContainsFunc(b.out, func(c pageCause) bool { return c.ID == alsoFormats && c.Count > 0 }) {
		return
	}
	b.out = append(b.out, pageCause{ID: alsoLinks, Count: n, Also: true, Title: amount(n, "symbolic link isn't", "symbolic links aren't") + " followed",
		About: "Graphvein reads files where they are, not through links to them.",
		First: causeView{"", []causeGroup{b.group("", "", "symlink", items)}}})
}

func factItem(f unreadWithoutFact) causeItem {
	return causeItem{Code: f.File, File: f.File, Test: isTest(f.Test)}
}

func (b *causeBuilder) languages() {
	var list []unreadWithoutFact
	for _, f := range b.all.withoutFacts {
		if scan.UnreadLanguage(f.File) != "" {
			list = append(list, f)
		}
	}
	if len(list) == 0 {
		return
	}
	byLanguage := ranked(list, func(f unreadWithoutFact) string { return scan.UnreadLanguage(f.File) })
	name := func(l []unreadWithoutFact) string { return scan.UnreadLanguage(l[0].File) }
	n := len(list)
	title := amount(n, name(byLanguage[0])+" file isn't", name(byLanguage[0])+" files aren't") + " read"
	switch len(byLanguage) {
	case 1:
	case 2:
		title = fmt.Sprintf("%s in %s and %s aren't read", amount(n, "file", "files"), name(byLanguage[0]), name(byLanguage[1]))
	default:
		title = fmt.Sprintf("%s in %d languages aren't read", amount(n, "file", "files"), len(byLanguage))
	}
	var first []causeItem
	firstName := "First 5 folders"
	if len(byLanguage) > 1 {
		firstName = "By language"
		for _, l := range byLanguage {
			first = append(first, causeItem{Text: name(l), Right: amount(len(l), "file", "files")})
		}
	} else {
		folders := folderItems(list, func(f unreadWithoutFact) string { return f.File })
		first = firstFew(folders)
		if len(folders) <= causesFirst {
			firstName = amount(len(folders), "folder", "folders")
		}
	}
	var groups []causeGroup
	for _, l := range byLanguage {
		items := make([]causeItem, len(l))
		for i, f := range l {
			items[i] = factItem(f)
		}
		groups = append(groups, b.group(amount(len(l), name(l)+" file", name(l)+" files"), "", "", items))
	}
	b.out = append(b.out, pageCause{ID: causeLanguages, Count: n, Title: title, Meaning: pluralWord(n, "Its", "Their") + " routes, calls and functions are missing.",
		About: "Graphvein has no reader for " + pluralWord(len(byLanguage), "this language", "these languages") + ", so the routes, calls and functions in these files are missing from the map.",
		First: causeView{firstName, []causeGroup{b.group("", "", "", first)}},
		All:   &causeView{allLabel(n, "file", "files"), groups}})
}

// folderItems counts files by their folder, the fullest folder first.
func folderItems[T any](list []T, file func(T) string) []causeItem {
	var out []causeItem
	for _, l := range ranked(list, func(x T) string { return path.Dir(file(x)) }) {
		folder := path.Dir(file(l[0]))
		if folder == "." {
			out = append(out, causeItem{Text: "top folder", Right: amount(len(l), "file", "files")})
			continue
		}
		out = append(out, causeItem{Code: folder, Right: amount(len(l), "file", "files")})
	}
	return out
}

func (b *causeBuilder) noCalls() {
	for _, l := range []struct{ language, name string }{{"java", "Java"}, {"c_sharp", "C#"}, {"dart", "Dart"}} {
		files := b.all.noCalls[l.language]
		n := len(files)
		if n == 0 {
			continue
		}
		folders := folderItems(files, func(f string) string { return f })
		label := amount(len(folders), "folder", "folders")
		if len(folders) > causesFirst {
			label = fmt.Sprintf("First %d folders", causesFirst)
		}
		items := make([]causeItem, n)
		for i, f := range files {
			items[i] = causeItem{Code: f, File: f}
		}
		stop := "Call paths stop at " + pluralWord(n, "this file.", "these files.")
		b.out = append(b.out, pageCause{ID: causeNoCalls + ":" + l.language, Count: n,
			Title: "Function calls in " + amount(n, l.name+" file", l.name+" files") + " aren't read", Meaning: stop,
			About: "Graphvein reads the types, methods and imports of " + l.name + " files, but not their calls. " + stop,
			First: causeView{label, []causeGroup{b.group("", "", "", firstFew(folders))}},
			All:   &causeView{allLabel(n, "file", "files"), []causeGroup{b.group("", "", "", items)}}})
	}
}

// Words for how a router leaves the code Graphvein follows. The stored hop
// keeps its first wording, because graphvein.yaml names hops by it.
var (
	hopWrapped  = "router behind another call or a closure"
	hopPassed   = regexp.MustCompile(`^router passed to (.+), which no rule reads it through$`)
	hopReturned = "router returned where no rule reads the return"
)

func mountItem(m unreadMount) causeItem {
	code, reason := splitReason(m.Hop)
	it := codeItem(code)
	it.File, it.Line, it.IDE, it.Mount, it.Right = m.File, intPtr(m.Line), m.IDE, m.Key, amount(m.Routes, "route", "routes")
	switch {
	case reason == hopWrapped:
		it.Detail, it.Mark = "goes through a function Graphvein doesn't follow", "wrapped_router"
	case reason == hopReturned:
		it.Detail, it.Mark = "is returned to code Graphvein doesn't follow", "escaped_router"
	case hopPassed.MatchString(reason):
		it.Detail, it.Mark = "goes to "+hopPassed.FindStringSubmatch(reason)[1]+", which Graphvein doesn't follow", "escaped_router"
	}
	return it
}

// routesInPart are the routes of row CR-55: those without a full path, and
// those whose path is withheld and not among them.
func routesInPart(a *unreadAll) (start, written []unplacedRoute, withheld []dynamicPattern) {
	type site struct {
		file string
		line int
	}
	sites := map[site]bool{}
	for _, d := range a.withheld {
		if d.Line != nil {
			sites[site{d.File, *d.Line}] = true
		}
	}
	for _, r := range a.unplaced {
		switch {
		case sites[site{r.File, r.Line}]:
		case r.PrefixUnknown != nil:
			start = append(start, r)
		default:
			written = append(written, r)
		}
	}
	return start, written, a.withheld
}

func (b *causeBuilder) routePaths() {
	a, doc := b.all, b.page.RoutePaths.Document
	if !doc.Available {
		about := "Graphvein can't load graphvein.yaml, so it can't put the paths of the routes together."
		if doc.Error != nil {
			about += " " + *doc.Error
		}
		b.out = append(b.out, pageCause{ID: causeRoutePaths, Title: "Route paths are not checked", Meaning: "graphvein.yaml does not load.", About: about, First: causeView{"", []causeGroup{}}})
		return
	}
	start, asWritten, withheld := routesInPart(a)
	n := len(start) + len(asWritten) + len(withheld)
	if n == 0 {
		return
	}
	about := "Graphvein found these routes, but can't tell their whole path."
	if len(start) == n {
		example := start[0].PrefixUnknown.Path
		for _, r := range start {
			if p := r.PrefixUnknown.Path; len(p) > len("…/") {
				example = p
				break
			}
		}
		about = "Graphvein knows how these paths end, for example " + example + ", but not how they start."
	}
	routeItem := func(r unplacedRoute, code string) causeItem {
		it := causeItem{Method: r.Method, Code: code, File: r.File, Line: intPtr(r.Line), Route: r.Route, IDE: r.IDE}
		it.Detail = r.Unknown.Text
		return it
	}
	written := func(r unplacedRoute) string {
		if r.Pattern == "" {
			return r.Route
		}
		return r.Pattern
	}
	var startItems, writtenItems, mounts []causeItem
	for _, r := range start {
		it := routeItem(r, r.PrefixUnknown.Path)
		it.Full = "Written in the code: " + written(r)
		startItems = append(startItems, it)
	}
	for _, r := range asWritten {
		writtenItems = append(writtenItems, routeItem(r, written(r)))
	}
	for _, m := range a.mounts {
		mounts = append(mounts, mountItem(m))
	}
	places := amount(len(mounts), "place", "places")
	placesTitle := places + " in the code " + pluralWord(len(mounts), "decides", "decide") + " how these paths start"
	first := causeView{places, []causeGroup{b.group(placesTitle, "", "", firstFew(mounts))}}
	if len(mounts) == 0 {
		first = causeView{firstLabel(n, "route", "routes"), []causeGroup{b.group("", "", "", firstFew(append(append(append([]causeItem{}, patternItems(withheld)...), startItems...), writtenItems...)))}}
	}
	startNote := "… stands for the part of the path that isn't known."
	// The places in front of these routes are the reason, listed above them.
	if d := sharedDetail(startItems); d != "" && len(mounts) == 0 {
		startNote = sentenceOf(d) + " " + startNote
	}
	writtenNote := "The path is as written in the code; what stands in front of it isn't known."
	if d := sharedDetail(writtenItems); d != "" {
		writtenNote = sentenceOf(d) + " " + writtenNote
	}
	b.out = append(b.out, pageCause{ID: causeRoutePaths, Count: n,
		Title: amount(n, "route shows only part of its path", "routes show only part of their path"), Meaning: pluralWord(n, "Its", "Their") + " callers may be missing.", About: about,
		First: first,
		All: &causeView{allLabel(n, "route", "routes"), groupsOf(
			b.group(placesTitle, "", "", mounts),
			b.group(amount(len(startItems), "route", "routes"), startNote, codeMountUnresolved, startItems),
			b.group(amount(len(writtenItems), "route", "routes")+" with the path as written", writtenNote, codeMountUnresolved, writtenItems),
			b.group(amount(len(withheld), "route", "routes")+" shown without a path", "Requests may not reach them there.", codeMountUnresolved, patternItems(withheld)))}})
}

// sharedDetail takes the detail from the items when all of them have the
// same, so that it is written once above them.
func sharedDetail(items []causeItem) string {
	if len(items) == 0 || items[0].Detail == "" {
		return ""
	}
	d := items[0].Detail
	for _, it := range items {
		if it.Detail != d {
			return ""
		}
	}
	for i := range items {
		items[i].Detail = ""
	}
	return d
}

func sentenceOf(s string) string {
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

func valueOr(s *string, other string) string {
	if s == nil {
		return other
	}
	return *s
}

var callMethod = regexp.MustCompile(`^(DYNAMIC|UNKNOWN|GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|ANY) `)

func callItem(c unreadCall) causeItem {
	it := codeItem(callMethod.ReplaceAllString(c.Name, ""))
	if it.Text != "" {
		it = causeItem{Code: oneLine(c.Name, 80)}
	}
	it.File, it.Line, it.IDE = c.File, c.Line, c.IDE
	if c.Owner != nil && c.Owner.QualifiedName != "" && c.Owner.QualifiedName != c.File {
		it.Detail = "in " + c.Owner.QualifiedName
	}
	return it
}

func callItems(list []unreadCall) []causeItem {
	out := make([]causeItem, len(list))
	for i, c := range list {
		out[i] = callItem(c)
	}
	return out
}

func (b *causeBuilder) helperGroup() causeGroup {
	n := len(b.all.wrapperCalls)
	return b.group(amount(n, "request", "requests")+" inside a helper function", "Each call of the helper is listed on its own, so "+pluralWord(n, "this one is", "these are")+" not counted.", "wrapper_inner", callItems(b.all.wrapperCalls))
}

func (b *causeBuilder) clientCalls() {
	a := b.all
	n := len(a.dynamicCalls) + len(a.unplacedCalls)
	if n == 0 {
		return
	}
	calls := slices.Clone(a.dynamicCalls)
	sort.SliceStable(calls, func(i, j int) bool { return a.reach[calls[i].ID] > a.reach[calls[j].ID] })
	top := firstFew(calls)
	equal := len(top) > 0 && a.reach[top[0].ID] > 0
	for _, c := range top {
		equal = equal && a.reach[c.ID] == a.reach[top[0].ID]
	}
	items := callItems(top)
	title := "The calls that may reach the most routes without a known caller"
	switch {
	case equal && a.routesMissing():
		// The calls may just as well reach a route that isn't listed.
		title = "The " + pluralWord(len(top), "address of this call isn't", fmt.Sprintf("addresses of these %d calls aren't", len(top))) + " known"
	case equal && len(top) > 1:
		title = fmt.Sprintf("Each of these %d calls may reach %s", len(top), routesReached(a.reach[top[0].ID], b.page.Shapes.Routes))
	case equal:
		title = "This call may reach " + routesReached(a.reach[top[0].ID], b.page.Shapes.Routes)
	case len(top) > 0 && a.reach[top[0].ID] == 0:
		title = "Calls whose address Graphvein can't read"
	default:
		for i, c := range top {
			if r := a.reach[c.ID]; r > 0 {
				items[i].Right = "may reach " + amount(r, "route", "routes")
			}
		}
	}
	first := []causeGroup{b.group(title, "The code of each address:", "", items)}
	var groups []causeGroup
	listed := callItems(a.dynamicCalls)
	if len(listed) <= causesFirst {
		// The whole list may be all there is to show (oneView).
		for i, c := range a.dynamicCalls {
			if r := a.reach[c.ID]; r > 0 {
				listed[i].Right = "may reach " + amount(r, "route", "routes")
			}
		}
	}
	groups = append(groups, b.group(amount(len(a.dynamicCalls), "call", "calls")+" whose address Graphvein can't read from the code", "", statusDynamicCall, listed))
	byReason := ranked(a.unplacedCalls, func(c unplacedCall) string {
		if unknownStart[c.Reason] {
			return ""
		}
		return c.Reason
	})
	for _, l := range byReason {
		plain := make([]unreadCall, len(l))
		for i, c := range l {
			plain[i] = c.unreadCall
		}
		head, code := amount(len(l), "call", "calls")+" whose address starts with a value Graphvein can't read", "base_not_read"
		note := ""
		if !unknownStart[l[0].Reason] {
			head, code = amount(len(l), "call", "calls")+" without a known service", l[0].Reason
			note = sentenceOf(notPlaced(l[0].Reason))
		}
		groups = append(groups, b.group(head, note, code, callItems(plain)))
		if len(a.dynamicCalls) == 0 {
			first = append(first, b.group(head, note, "", callItems(firstFew(plain))))
		}
	}
	groups = append(groups, b.helperGroup())
	b.out = append(b.out, pageCause{ID: causeClientCalls, Count: n,
		Title: amount(n, "client call has", "client calls have") + " an unknown address", Meaning: "Some routes may look unused.",
		About: "Graphvein can't read the full address from the code, so the routes " + pluralWord(n, "it calls", "they call") + " may look unused.",
		First: causeView{firstLabel(n, "call", "calls"), groupsOf(first...)},
		All:   &causeView{allLabel(n, "call", "calls"), groupsOf(groups...)}})
}

func (b *causeBuilder) helperRequests() {
	n := len(b.all.wrapperCalls)
	if n == 0 {
		return
	}
	b.out = append(b.out, pageCause{ID: alsoHelpers, Count: n, Also: true, Title: amount(n, "request is", "requests are") + " inside a helper function",
		About: "Each call of the helper is listed on its own.", First: causeView{"", []causeGroup{b.group("", "", "wrapper_inner", callItems(b.all.wrapperCalls))}}})
}

func (b *causeBuilder) pathAsSent() {
	n := len(b.all.pathCalls)
	if n == 0 {
		return
	}
	items := make([]causeItem, n)
	for i, c := range b.all.pathCalls {
		items[i] = callItem(c.unreadCall)
		items[i].Code, items[i].Text, items[i].Full = c.Path, "", c.Name
		items[i].Mark = c.Reason
		if m := c.Missed; m != nil {
			items[i].Route = m.ID
			items[i].Text = fmt.Sprintf("Does not reach %s: %s treats // as part of the path. This changes only if a proxy or middleware removes the extra slash.", m.Label, m.Framework)
		}
	}
	b.out = append(b.out, pageCause{ID: causePathAsSent, Count: n,
		Title: amount(n, "client call sends", "client calls send") + " a path with // or a dot segment", Meaning: "Which route answers depends on the server.",
		About: "The path contains //, /./ or /../. Servers treat such paths differently, so Graphvein names no route for " + pluralWord(n, "it.", "them."),
		First: causeView{firstLabel(n, "call", "calls"), []causeGroup{b.group("", "", "", firstFew(items))}},
		All:   &causeView{allLabel(n, "call", "calls"), []causeGroup{b.group("", "", "", items)}}})
}

var sectionWords = map[string]string{"path": "path parameters", "query": "query parameters", "header": "headers", "cookie": "cookies", "body": "body", "responses": "responses", "security": "login check"}

// shapeGap says what is not read of a route: "" for all of it.
func shapeGap(sections []string) string {
	if len(sections) == 0 || len(sections) > 4 {
		return ""
	}
	words := make([]string, 0, len(sections))
	if slices.Contains(sections, "security") {
		words = append(words, "the login check")
	}
	for _, s := range sections {
		if s != "security" {
			words = append(words, sectionWords[s])
		}
	}
	if len(words) == 1 {
		return "without " + words[0]
	}
	return "without " + strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// routeGap is what is not read of one route (row CR-57).
type routeGap struct {
	route unreadRoute
	what  string
}

// routeGaps lists every route with a gap once; the routes that go deeper
// than Graphvein follows and have no other gap come last.
func routeGaps(a *unreadAll) []routeGap {
	var out []routeGap
	seen := map[string]bool{}
	add := func(list []unreadRoute, what func(unreadRoute) string) {
		for _, r := range list {
			if !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, routeGap{r, what(r)})
			}
		}
	}
	add(a.without, func(unreadRoute) string { return "not read at all" })
	add(a.invalid, func(unreadRoute) string { return "that can't be loaded" })
	add(a.sections, func(r unreadRoute) string {
		if w := shapeGap(r.Sections); w != "" {
			return w
		}
		return "not read at all"
	})
	add(a.capped, func(unreadRoute) string { return "deeper than Graphvein follows" })
	return out
}

func (b *causeBuilder) shapes() {
	gaps := routeGaps(b.all)
	n := len(gaps)
	if n == 0 {
		return
	}
	all := ""
	if n == b.page.Shapes.Routes && n > 1 {
		all = "All "
	}
	var files []causeItem
	byFile := ranked(gaps, func(g routeGap) string { return g.route.File })
	for _, l := range firstFew(byFile) {
		var what []string
		for _, w := range ranked(l, func(g routeGap) string { return g.what }) {
			what = append(what, thousands(len(w))+" "+w[0].what)
		}
		files = append(files, causeItem{Code: l[0].route.File, Text: strings.Join(what, " · "), File: l[0].route.File, Right: amount(len(l), "route", "routes")})
	}
	item := func(r unreadRoute) causeItem {
		return causeItem{Method: valueOr(r.Method, ""), Code: r.Label, File: r.File, Line: r.Line, Route: r.ID, IDE: r.IDE}
	}
	var groups []causeGroup
	for _, l := range ranked(gaps, func(g routeGap) string { return g.what }) {
		if l[0].what == "deeper than Graphvein follows" {
			continue
		}
		items := make([]causeItem, len(l))
		for i, g := range l {
			items[i] = item(g.route)
		}
		groups = append(groups, b.group(amount(len(l), "route", "routes")+" "+l[0].what, "", strings.Join(l[0].route.Sections, ", "), items))
	}
	var capped []causeItem
	for _, r := range b.all.capped {
		it := item(r)
		it.Right = fmt.Sprintf("%s stopped at depth %d", amount(valueOf(r.DepthCap), "call path", "call paths"), valueOf(r.Limit))
		capped = append(capped, it)
	}
	groups = append(groups, b.group(amount(len(capped), "route goes", "routes go")+" deeper than Graphvein follows", "Graphvein follows the code of a route to a fixed depth. What lies behind it may be missing.", "depth_cap", capped))
	label := "First 5 files"
	if len(byFile) <= causesFirst {
		label = amount(len(byFile), "file", "files")
	}
	b.out = append(b.out, pageCause{ID: causeShapes, Count: n,
		Title: all + amount(n, "route has", "routes have") + " gaps in request or response", Meaning: "Fields or a login check may be missing there.", About: "Fields or a login check may be missing there.",
		First: causeView{label, []causeGroup{b.group("", "What isn't read, by file:", "", files)}},
		All:   &causeView{allLabel(n, "route", "routes"), groupsOf(groups...)}})
}

// structureForms reads "(name=n, name=n)" at the end of a
// ts_structure_unread message, the form its reader writes.
var structureForms = regexp.MustCompile(`\(((?:[a-z_]+=\d+)(?:, [a-z_]+=\d+)*)\)$`)

var structureWords = map[string]string{
	"dynamic_import": "imports made while the program runs", "namespace_member": "declarations inside a namespace", "require_call": "require calls",
	"syntax_error": "syntax that Graphvein can't read yet", "misparse": "code the parser misreads", "binding_pattern": "names taken apart in a declaration", "declaration_or_implementation": "functions declared more than once",
	"workspace_entry_missing": "packages of this repository without a source file to start from", "not_a_package": "imports of a folder that is no package", "unlinked_package": "imports of a package that is not linked", "paths_target_missing": "import paths of tsconfig.json without a file",
	"undeclared_package": "imports of a package that is not declared", "unsupported_package": "imports of a package with an entry Graphvein doesn't read", "import_attributes": "imports with attributes", "import_equals": "import assignments",
}

func structureText(message string) (text string, places int) {
	m := structureForms.FindStringSubmatch(message)
	if m == nil {
		return message, 0
	}
	var words []string
	for _, part := range strings.Split(m[1], ", ") {
		name, count, _ := strings.Cut(part, "=")
		if name == unreadConfigForm {
			// A cause of its own (configs).
			continue
		}
		n, _ := strconv.Atoi(count)
		places += n
		w, ok := structureWords[name]
		if !ok {
			w = strings.ReplaceAll(name, "_", " ")
		}
		if !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	return "Not read: " + strings.Join(words, ", "), places
}

func (b *causeBuilder) sourceInPart() {
	a := b.all
	type part struct {
		it causeItem
		n  int
	}
	var parts []part
	add := func(list []unreadFile, text func(unreadFile) (string, int)) []causeItem {
		out := make([]causeItem, 0, len(list))
		for _, f := range list {
			t, n := text(f)
			it := causeItem{Code: f.File, Text: t, File: f.File, Test: isTest(f.Test), Mark: f.Code, Full: f.Message}
			if n > 0 {
				it.Right = amount(n, "place", "places")
			}
			out = append(out, it)
			parts = append(parts, part{it, n})
		}
		return out
	}
	message := func(f unreadFile) (string, int) { return f.Message, 0 }
	syntax := add(a.syntax, func(unreadFile) (string, int) {
		return "Graphvein can't read some of its syntax yet. Code from this file may be missing.", 0
	})
	dropped := add(a.dropped, message)
	registrations := add(a.unreadRegistrations, message)
	outside := slices.DeleteFunc(slices.Clone(a.structure), func(f unreadFile) bool {
		_, rest := configImports(f.Message)
		return rest == 0
	})
	structure := add(outside, func(f unreadFile) (string, int) { return structureText(f.Message) })
	var noteGroups []causeGroup
	for _, g := range groupNotes(a.notes) {
		if g.kind == noteSource {
			noteGroups = append(noteGroups, b.group(g.title(), "", "", add(g.items, func(f unreadFile) (string, int) { return structureText(f.Message) })))
		}
	}
	if len(parts) == 0 {
		return
	}
	n := fileCount(parts, func(p part) string { return p.it.File })
	first := make([]causeItem, 0, causesFirst)
	seen := map[string]bool{}
	if len(syntax)+len(dropped)+len(registrations) == 0 {
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].n > parts[j].n })
	}
	for _, p := range parts {
		if len(first) < causesFirst && !seen[p.it.File] {
			seen[p.it.File] = true
			first = append(first, p.it)
		}
	}
	meaning := "Some of what " + pluralWord(n, "it contains", "they contain") + " may be missing."
	if len(structure) == len(parts) {
		meaning = "Some of " + pluralWord(n, "its", "their") + " imports and types may be missing."
	}
	title := amount(n, "source file is", "source files are") + " read only in part"
	if n == 0 {
		// Only records without a file: the whole run names them.
		title = amount(len(parts), "record was", "records were") + " left out because " + pluralWord(len(parts), "it was", "they were") + " not valid"
	}
	b.out = append(b.out, pageCause{ID: causeSourceInPart, Count: max(n, 1), Title: title, Meaning: meaning, About: meaning,
		First: causeView{firstLabel(max(n, 1), "file", "files"), []causeGroup{b.group("", "", "", first)}},
		All: &causeView{"All " + amount(max(n, 1), "file", "files"), append(groupsOf(
			b.group(amount(len(syntax), "file", "files")+" with syntax that isn't read yet", "Some of their code may be missing from the map.", codeSyntaxError, syntax),
			b.group(amount(len(dropped), "record", "records")+" left out because "+pluralWord(len(dropped), "it was", "they were")+" not valid", "Facts from these files may be missing.", codeRecordDropped, dropped),
			b.group(amount(len(registrations), "place", "places")+" with commands or MCP tools that aren't read", "", "", registrations),
			b.group(amount(len(structure), "file", "files")+" with declarations or imports that aren't read", "", codeTSStructure, structure)), noteGroups...)}})
}

// formatWords names why files of a format are not read, for files that are no
// source code.
func formatWords(f unreadFile) string {
	switch f.Code {
	case "file_binary":
		return "images and other binary files"
	case "file_not_utf8":
		return "text that isn't valid UTF-8"
	case "file_too_large":
		return "files over the size limit"
	}
	return f.Message
}

// ownFiles are Graphvein's own settings: it reads them, though no fact of
// the program comes from them.
var ownFiles = map[string]bool{config.File: true, config.ProjectFile: true, ignoreFile: true}

func (b *causeBuilder) formats() {
	a := b.all
	page := b.page
	if !page.Files.WithoutFacts.Available {
		b.out = append(b.out, pageCause{ID: alsoFormats, Also: true, Title: "Other files and function calls are not checked",
			About: "Another indexer wrote this index, and Graphvein can't tell which languages it reads.", First: causeView{"", []causeGroup{}}})
		return
	}
	type kind struct {
		title string
		items []causeItem
	}
	var kinds []kind
	var other []unreadFile
	for _, f := range a.notRead {
		if !sourceFile(f) {
			other = append(other, f)
		}
	}
	for _, l := range ranked(other, formatWords) {
		k := kind{title: formatWords(l[0])}
		for _, f := range l {
			k.items = append(k.items, causeItem{Code: f.File, File: f.File, Test: isTest(f.Test), Mark: f.Code})
		}
		kinds = append(kinds, k)
	}
	var plain []unreadWithoutFact
	for _, f := range a.withoutFacts {
		if scan.UnreadLanguage(f.File) == "" && !ownFiles[f.File] {
			plain = append(plain, f)
		}
	}
	for _, l := range ranked(plain, func(f unreadWithoutFact) string { return f.Extension }) {
		k := kind{title: l[0].Extension}
		if k.title == "" {
			k.title = "no extension"
		}
		for _, f := range l {
			k.items = append(k.items, factItem(f))
		}
		kinds = append(kinds, k)
	}
	sort.SliceStable(kinds, func(i, j int) bool { return len(kinds[i].items) > len(kinds[j].items) })
	n := len(other) + len(plain)
	if n == 0 {
		return
	}
	var first []causeItem
	var groups []causeGroup
	for _, k := range kinds {
		first = append(first, causeItem{Text: k.title, Right: amount(len(k.items), "file", "files")})
		groups = append(groups, b.group(amount(len(k.items), "file", "files")+": "+k.title, "", "", k.items))
	}
	links := b.group("", "", "", nil)
	if items := b.gapItems(true); len(items) > 0 {
		links = b.group(amount(len(items), "symbolic link isn't", "symbolic links aren't")+" followed", "Graphvein reads files where they are, not through links to them.", "symlink", items)
	}
	note := "Dockerfiles, go.mod and Compose files that Graphvein uses are not among them. Nor is what .gitignore, .graphveinignore or the built-in list (such as node_modules) leaves out, or another repository inside this one."
	b.out = append(b.out, pageCause{ID: alsoFormats, Count: n, Also: true, Title: amount(n, "file is", "files are") + " in formats Graphvein doesn't read", About: pluralWord(n, "It adds", "They add") + " nothing to the map.",
		First: causeView{"By format", append([]causeGroup{b.group("", "", "", first)}, groupsOf(links)...)},
		All:   &causeView{allLabel(n, "file", "files"), append([]causeGroup{b.group("", note, "", nil)}, groupsOf(append(groups, links)...)...)}})
}

func (b *causeBuilder) unknownCalls() {
	calls := b.page.CodeCalls
	notLinked, noName, external := valueOf(calls.NotLinked), valueOf(calls.NoName), valueOf(calls.External)
	// listed are those of noName in the files that the scope holds.
	listed := 0
	for _, f := range b.all.unresolved {
		listed += f.Unknown - f.NotLinked
	}
	if !calls.Available || notLinked+listed+external == 0 {
		return
	}
	c := pageCause{ID: alsoUnknownCalls, Also: true}
	tests := b.page.Scope == scopeTest
	count, notes := func(f unresolvedFile) int { return f.NotLinked }, []string{}
	outside := func() {
		notes = append(notes, amount(external, "call goes", "calls go")+" to code outside the repository.")
	}
	switch {
	case notLinked > 0:
		c.Count, c.Title, c.About = notLinked, amount(notLinked, "call was", "calls were")+" not linked to a function of this repository", "Callers may be missing there."
		if t := valueOf(calls.NotLinkedTests); t > 0 {
			notes = append(notes, thousands(t)+" more "+pluralWord(t, "is", "are")+" in tests.")
		}
		if noName > 0 {
			notes = append(notes, amount(noName, "call uses", "calls use")+" a name that no function here has"+pluralWord(noName, "", ", most of them from libraries")+".")
		}
		if external > 0 {
			outside()
		}
	case listed > 0:
		c.Count, c.Title, c.About = listed, amount(listed, "call uses", "calls use")+" a name that no function here has", "Call paths may stop there."
		count, tests = func(f unresolvedFile) int { return f.Unknown - f.NotLinked }, true
		if external > 0 {
			outside()
		}
	default:
		c.Count, c.Title, c.About = external, amount(external, "function call goes", "function calls go")+" to code outside the repository", "Call paths end there."
		count, tests = func(f unresolvedFile) int { return f.External }, true
	}
	var list []unresolvedFile
	for _, f := range b.all.unresolved {
		if count(f) > 0 && (tests || !isTest(f.Test)) {
			list = append(list, f)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return count(list[i]) > count(list[j]) })
	items := make([]causeItem, 0, len(list))
	for _, f := range list {
		items = append(items, causeItem{Code: f.File, File: f.File, Test: isTest(f.Test), IDE: f.IDE, Right: amount(count(f), "call", "calls")})
	}
	counted := "Counted in " + amount(valueOf(calls.FilesCounted), "file", "files")
	if k := valueOf(calls.FilesNotCounted); k > 0 {
		counted += "; " + amount(k, "file", "files") + " with reading errors " + pluralWord(k, "is", "are") + " not counted"
	}
	c.First = causeView{firstLabel(len(items), "file", "files"), []causeGroup{b.group("", "", "", firstFew(items))}}
	c.All = &causeView{allLabel(len(items), "file", "files"), []causeGroup{b.group("", strings.Join(append(notes, counted+"."), " "), "", items)}}
	b.out = append(b.out, c)
}

// leadOf is the sentence under the page's title (row CR-53).
func leadOf(page *unreadResponse, causes []pageCause) string {
	if page.Index == nil {
		return page.Repository + " is not indexed, so there is nothing to list or count yet."
	}
	n, only := 0, true
	for _, c := range causes {
		if !c.Also {
			n++
			only = only && strings.HasPrefix(c.ID, causeNoCalls)
		}
	}
	switch {
	case n > 0:
		s := amount(n, "gap", "gaps") + "."
		if !only {
			s += " Other views show what depends on " + pluralWord(n, "it", "them") + " as unknown."
		}
		return s
	case page.Shapes.Routes > 0:
		return "Nothing is missing in routes, client calls, requests or responses."
	}
	return "Nothing is missing in the code that Graphvein reads here. It found no routes."
}

// readNoCalls lists the files of the languages whose function calls are not
// read (row CR-58).
func readNoCalls(files []contract.File, skip map[string]bool, keep func(string) bool) map[string][]string {
	out := map[string][]string{}
	for _, f := range files {
		if index.Reads(f.Language) && !index.CountsUnresolvedCalls(f.Language) && f.Language != "html" && !skip[f.Path] && keep(f.Path) {
			out[f.Language] = append(out[f.Language], f.Path)
		}
	}
	return out
}

// unreadCausesHandler answers unreadCausesPath for one repository or member.
type unreadCausesHandler struct{ opt Options }

func readCauses(ctx context.Context, opt Options, req unreadRequest) (unreadCausesResponse, error) {
	req.causes = true
	page, err := unreadRepository(ctx, opt, req)
	if err != nil {
		return unreadCausesResponse{}, err
	}
	return unreadCausesResponse{Repository: page.Repository, Scope: page.Scope, Service: page.Service, IDE: page.IDE, Index: page.Index, Config: page.Config, ConfigError: page.ConfigError,
		Routes: page.Shapes.Routes, Lead: leadOf(&page, page.causes), Counts: page.Counts, Causes: append([]pageCause{}, page.causes...)}, nil
}

func (h unreadCausesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, err := parseUnread(r.URL.Query())
	var body any
	if err == nil {
		body, err = readCauses(r.Context(), h.opt, req)
	}
	answer(w, r, h.opt, plainAnswer{body}, err)
}

// unreadCausesProjectHandler answers a member's causes with repository=, else
// every member's.
type unreadCausesProjectHandler struct {
	ps       *projectState
	dispatch http.Handler
}

func (h unreadCausesProjectHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if _, present := q["repository"]; present {
		h.dispatch.ServeHTTP(w, r)
		return
	}
	body, err := h.members(r.Context(), q)
	answer(w, r, h.ps.opt, plainAnswer{body}, err)
}

func (h unreadCausesProjectHandler) members(ctx context.Context, q url.Values) (any, error) {
	req, err := parseUnread(q)
	if err != nil {
		return nil, err
	}
	if req.service != "" {
		return nil, badRequest("services are per member: name the member in repository")
	}
	out := unreadCausesProject{Project: h.ps.project.Name, Scope: req.scope, Members: []unreadCausesResponse{}}
	for _, name := range h.ps.names {
		m, err := readCauses(ctx, h.ps.members[name], req)
		if err != nil {
			return nil, err
		}
		out.Members = append(out.Members, m)
	}
	return out, nil
}

// routesMissing reports that the project registers routes that are known not to
// be listed: behind its own router, or with a framework that isn't read.
func (a *unreadAll) routesMissing() bool {
	return len(a.libraries.RoutesNotListed) > 0 || slices.ContainsFunc(a.libraries.Frameworks, func(f archNotReadFramework) bool { return f.Area == notread.AreaHTTPRoutes })
}

// routesReached is "171 of the 174 routes", or "any of the 174 routes".
func routesReached(n, all int) string {
	if n >= all {
		return "any of the " + thousands(all) + " routes"
	}
	return thousands(n) + " of the " + thousands(all) + " routes"
}
