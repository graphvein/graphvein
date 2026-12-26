package clients

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// The fetcher of an SWR provider (row SK-5 of docs/extract/clients.md): a
// call `useSWR(key)` without a fetcher uses that of the nearest
// `<SWRConfig value={{ fetcher }}>` around its component. Which component
// stands where is not read, so a provider counts only when it encloses
// everything its application renders.

// swrProvider is the one provider of an application: its fetcher, read at
// the top level of file, and the files of the components around it, whose
// own calls stand outside it.
type swrProvider struct {
	file    string
	fetcher expr
	around  map[string]bool
	// scope is the route scope of the component that holds the provider,
	// [start,end) its place, for a fetcher declared in it.
	scope      int
	start, end int
	// pages and app say which part of a Next.js application it encloses
	// when the application has both routers.
	pages, app bool
}

// swrApplication is what the providers of one application say: middleware
// that one of them adds a middleware, which may change the key of any call,
// and provider the one that encloses everything, nil when none does.
type swrApplication struct {
	middleware bool
	provider   *swrProvider
}

// swrApplicationOf reads the providers of the application of a file.
func (r *resolver) swrApplicationOf(file string) swrApplication {
	app := r.applicationOf(file)
	if r.swrApplications == nil {
		r.swrApplications = map[string]swrApplication{}
	}
	out, ok := r.swrApplications[app]
	if !ok {
		out = r.readSWRProviders(app)
		r.swrApplications[app] = out
	}
	return out
}

// swrProviderOf is the provider that encloses the components of a file.
func (r *resolver) swrProviderOf(file string) *swrProvider {
	if testscope.Classify(file, r.woRules) == testscope.Test {
		// A test renders what it likes.
		return nil
	}
	p := r.swrApplicationOf(file).provider
	if p == nil || p.around[file] {
		return nil
	}
	if rel := belowApplication(r.applicationOf(file), file); p.pages && !nextPagesRouter.MatchString(rel) || p.app && !nextAppRouter.MatchString(rel) {
		// Both routers: what the other one shows stands outside.
		return nil
	}
	return p
}

// jsxUse is one element of a component in a file: path holds the nodes from
// the root to the element.
type jsxUse struct {
	file string
	path []*parse.Node
}

// maxProviderDepth bounds the components followed from the provider to the
// place that renders the application.
const maxProviderDepth = 4

// readSWRProviders finds the SWRConfig elements of an application, under any
// name an import gives the component.
func (r *resolver) readSWRProviders(app string) swrApplication {
	files := r.applicationScripts(app)
	var out swrApplication
	var element jsxUse
	var fetcher *parse.Node
	read := true
	provider := func(file string) func(expr) bool {
		return func(name expr) bool {
			b := r.token(file, 0, name)
			return b.External && b.File == "swr" && b.Name == "SWRConfig"
		}
	}
	for _, file := range files {
		if src := r.source(file).src; testLibrary.MatchString(src) || !strings.Contains(src, "SWRConfig") && !r.importsSWRConfig(file) {
			// A helper of tests renders no application.
			continue
		}
		uses, ok := r.elementsOf(file, provider(file))
		if !ok || r.passesSWRConfig(file, provider(file)) {
			read = false
			continue
		}
		for _, u := range uses {
			node := u.path[len(u.path)-1]
			out.middleware = out.middleware || r.addsMiddleware(file, node)
			f, ok := providerFetcher(node)
			if !ok || f != nil && fetcher != nil {
				read = false
			}
			if f != nil {
				element, fetcher = u, f
			}
		}
	}
	if !read || fetcher == nil {
		return out
	}
	p := &swrProvider{file: element.file, fetcher: typescript.URLExpression(fetcher), around: map[string]bool{element.file: true}}
	for _, n := range element.path {
		if functionKind(n) {
			p.start, p.end = int(n.Start), int(n.End)
			p.scope = r.scopeAt(element.file, p.start)
		}
	}
	root, ok := r.rendersWhole(app, files, element, p.around)
	if !ok {
		return out
	}
	if root.next {
		both := 0
		for _, router := range []*regexp.Regexp{nextPagesRouter, nextAppRouter} {
			if slices.ContainsFunc(files, func(file string) bool {
				rel := belowApplication(app, file)
				return router.MatchString(rel) && nextAny.MatchString(rel) && !nextHandler.MatchString(rel)
			}) {
				both++
			}
		}
		if both == 2 {
			p.pages = nextPagesRouter.MatchString(belowApplication(app, root.file))
			p.app = !p.pages
		}
	}
	out.provider = p
	return out
}

// scopeAt is the route scope of the function that starts at an offset.
func (r *resolver) scopeAt(file string, start int) int {
	if d := r.files[file].Routes; d != nil {
		for i, s := range d.Scopes {
			if s.Function && s.Start == start {
				return i
			}
		}
	}
	return 0
}

// belowApplication is the path of a file below an application's directory.
func belowApplication(app, file string) string {
	if app == "" || app == "." {
		return file
	}
	return strings.TrimPrefix(file, app+"/")
}

// importsSWRConfig reports an import that gives SWR's SWRConfig another name
// (`export { SWRConfig as Provider } from 'swr'` in a module between).
func (r *resolver) importsSWRConfig(file string) bool {
	d := r.files[file].Routes
	if d == nil || len(d.Scopes) == 0 {
		return false
	}
	if r.namesSWRConfig == nil {
		r.namesSWRConfig = map[string]bool{}
		for f := range r.parsedSources() {
			if auditedJS(f) && strings.Contains(r.source(f).src, "SWRConfig") {
				r.namesSWRConfig[f] = true
			}
		}
	}
	if len(r.namesSWRConfig) == 0 {
		return false
	}
	for _, b := range d.Scopes[0].Bindings {
		if b.Module == "" {
			continue
		}
		if t := r.modules.ImportBinding(file, b.Module, b.Export, ""); t.External && t.File == "swr" && t.Name == "SWRConfig" {
			return true
		}
	}
	return false
}

// passesSWRConfig reports a use of SWRConfig as a value: under another name,
// or in a call, it may stand anywhere.
func (r *resolver) passesSWRConfig(file string, match func(expr) bool) bool {
	t := r.tree(file)
	var visit func(n, parent *parse.Node) bool
	visit = func(n, parent *parse.Node) bool {
		if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier" {
			switch parent.Kind {
			case "jsx_opening_element", "jsx_closing_element", "jsx_self_closing_element", "import_specifier", "import_clause", "namespace_import", "export_specifier", "type_query", "member_expression", "nested_identifier":
				return false
			}
			return match(expr{Kind: "identifier", Name: n.Text})
		}
		return slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return visit(c, n) })
	}
	return visit(t.root, t.root)
}

// addsMiddleware reports a provider whose value names `use`, in place, in a
// function that gives it, or in a constant it is or spreads.
func (r *resolver) addsMiddleware(file string, element *parse.Node) bool {
	for _, a := range jsxHead(element).Children {
		if a.Kind != "jsx_attribute" || len(a.Children) < 2 || a.Children[0].Text != "value" {
			continue
		}
		var names func(*parse.Node) bool
		names = func(n *parse.Node) bool {
			if (n.Kind == "property_identifier" || n.Kind == "shorthand_property_identifier") && n.Text == "use" {
				return true
			}
			return slices.ContainsFunc(n.Children, names)
		}
		if names(a.Children[1]) {
			return true
		}
		list := uncommented(a.Children[1])
		if len(list) == 1 {
			steps := r.options(file, 0, typescript.URLExpression(unwrapped(list[0])), "use", 0)
			return slices.ContainsFunc(steps, func(s optionStep) bool { return s.source != nil || s.maybe })
		}
	}
	return false
}

// applicationScripts are the production scripts of one application, sorted.
func (r *resolver) applicationScripts(app string) []string {
	var out []string
	for file := range r.parsedSources() {
		if auditedJS(file) && testscope.Classify(file, r.woRules) != testscope.Test && r.applicationOf(file) == app {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return out
}

// elementsOf lists the JSX elements of a file whose name match accepts; ok
// is false when the file is not read whole.
func (r *resolver) elementsOf(file string, match func(name expr) bool) ([]jsxUse, bool) {
	t := r.tree(file)
	if t == nil || t.broken {
		return nil, false
	}
	var out []jsxUse
	var stack []*parse.Node
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		stack = append(stack, n)
		if head := jsxHead(n); head != nil && head.Fields["name"] != nil && match(typescript.URLExpression(head.Fields["name"])) {
			out = append(out, jsxUse{file, slices.Clone(stack)})
		}
		for _, c := range n.Children {
			visit(c)
		}
		stack = stack[:len(stack)-1]
	}
	visit(t.root)
	return out, true
}

// jsxHead is the node that holds an element's name and attributes.
func jsxHead(n *parse.Node) *parse.Node {
	switch n.Kind {
	case "jsx_self_closing_element":
		return n
	case "jsx_element":
		for _, c := range n.Children {
			if c.Kind == "jsx_opening_element" {
				return c
			}
		}
	}
	return nil
}

// providerFetcher is the value of `fetcher` in an SWRConfig element's
// `value`, nil when the object has none. read is false for a value that may
// hold another one: a function, a name, a spread after the fetcher.
func providerFetcher(element *parse.Node) (fetcher *parse.Node, read bool) {
	for _, a := range jsxHead(element).Children {
		if a.Kind == "jsx_expression" {
			// A spread of attributes.
			return nil, false
		}
		if a.Kind != "jsx_attribute" || len(a.Children) < 2 || a.Children[0].Text != "value" {
			continue
		}
		list := uncommented(a.Children[1])
		if a.Children[1].Kind != "jsx_expression" || len(list) != 1 {
			return nil, false
		}
		object := unwrapped(list[0])
		if object == nil || object.Kind != "object" {
			return nil, false
		}
		spread := false
		for _, p := range uncommented(object) {
			switch {
			case p.Kind == "spread_element":
				spread, fetcher = true, nil
			case p.Kind == "shorthand_property_identifier":
				if p.Text == "use" {
					return nil, false
				}
				if p.Text == "fetcher" {
					// A name: read as the expression it stands for.
					clone := *p
					clone.Kind = "identifier"
					fetcher, spread = &clone, false
				}
			case p.Kind == "pair" && p.Fields["key"] != nil && p.Fields["key"].Kind == "property_identifier":
				switch p.Fields["key"].Text {
				case "fetcher":
					fetcher, spread = unwrapped(p.Fields["value"]), false
				case "use":
					// A middleware may change the key.
					return nil, false
				}
			default:
				return nil, false
			}
		}
		return fetcher, !spread
	}
	return nil, true
}

// rendersWhole reports whether an element holds all the application renders:
// it is the outermost component of a function that a Next.js root (`_app`,
// the root layout) or the only render call of the application shows, itself
// or through functions used once in the same way. The files on the way are
// added to around.
func (r *resolver) rendersWhole(app string, files []string, u jsxUse, around map[string]bool) (renderRoot, bool) {
	roots := r.renderRoots(app, files)
	if len(roots) != 1 {
		return renderRoot{}, false
	}
	root := roots[0]
	for range maxProviderDepth {
		around[u.file] = true
		holder, name, ok := outermost(u.path)
		if !ok {
			return root, false
		}
		if holder == nil {
			// Shown by a render call itself.
			return root, root.file == u.file && !root.next
		}
		if root.next && root.file == u.file {
			return root, r.files[u.file].Routes != nil && r.files[u.file].Routes.Exports["default"] == name
		}
		var next []jsxUse
		for _, file := range files {
			if !strings.Contains(r.source(file).src, "<") {
				continue
			}
			local := r.namesOf(file, u.file, name)
			if len(local) == 0 {
				continue
			}
			uses, ok := r.elementsOf(file, func(e expr) bool { return e.Kind == "identifier" && slices.Contains(local, e.Name) })
			if !ok {
				return root, false
			}
			next = append(next, uses...)
		}
		if len(next) != 1 {
			return root, false
		}
		u = next[0]
	}
	return root, false
}

// namesOf are the names a file has for the function name of module at.
func (r *resolver) namesOf(file, at, name string) []string {
	if file == at {
		return []string{name}
	}
	d := r.files[file].Routes
	if d == nil || len(d.Scopes) == 0 {
		return nil
	}
	var out []string
	for _, local := range sortedKeys(d.Scopes[0].Bindings) {
		if b := d.Scopes[0].Bindings[local]; b.Module != "" {
			if t := r.modules.ImportBinding(file, b.Module, b.Export, ""); t.File == at && t.Name == name && !t.External && !t.Ambiguous {
				out = append(out, local)
			}
		}
	}
	return out
}

// renderRoot is a place that shows an application: a render call, or the
// file of a Next.js root.
type renderRoot struct {
	file string
	next bool
}

// testLibrary matches an import of a library that only tests use.
var testLibrary = regexp.MustCompile(`from\s*['"](?:@testing-library/[\w-]+|vitest|@jest/globals|@storybook/[\w/-]+)['"]`)

var (
	nextRoot        = regexp.MustCompile(`^(?:src/)?(?:pages/_app|app/layout)\.[jt]sx?$`)
	nextAny         = regexp.MustCompile(`^(?:src/)?(?:pages/.*|app/(?:.*/)?(?:page|layout|template))\.[jt]sx?$`)
	nextHandler     = regexp.MustCompile(`^(?:src/)?pages/(?:api/|_document\.)`)
	nextPagesRouter = regexp.MustCompile(`^(?:src/)?pages/`)
	nextAppRouter   = regexp.MustCompile(`^(?:src/)?app/`)
	renderCall      = regexp.MustCompile(`(?:^|[^\w$])(?:render|hydrate|hydrateRoot)\s*\(`)
)

// renderRoots lists the places that show an application. A Next.js
// application has its root file, one without it none.
func (r *resolver) renderRoots(app string, files []string) []renderRoot {
	var out []renderRoot
	next := false
	for _, file := range files {
		rel := file
		if app != "" && app != "." {
			rel = strings.TrimPrefix(file, app+"/")
		}
		if r.nextApplication(app) && nextAny.MatchString(rel) {
			next = true
			if nextRoot.MatchString(rel) {
				out = append(out, renderRoot{file, true})
			}
			continue
		}
		src := r.source(file).src
		if !strings.Contains(src, "react-dom") {
			continue
		}
		for range renderCall.FindAllStringIndex(r.source(file).text().code, -1) {
			out = append(out, renderRoot{file: file})
		}
	}
	if next && !slices.ContainsFunc(out, func(o renderRoot) bool { return o.next }) {
		return nil
	}
	return out
}

// nextApplication reports a package that names next as a dependency.
func (r *resolver) nextApplication(app string) bool {
	return strings.Contains(string(r.sources[path.Join(app, "package.json")]), `"next"`)
}

// outermost follows an element up to the function that returns it: every
// element on the way has no other component beside it, and the function
// returns no other element. holder is that function and name its name; a nil
// holder is a render call that shows the element.
func outermost(list []*parse.Node) (holder *parse.Node, name string, ok bool) {
	for i := len(list) - 1; i > 0; i-- {
		n, parent := list[i], list[i-1]
		switch parent.Kind {
		case "jsx_element", "jsx_fragment":
			if head := jsxHead(parent); head != nil && slices.ContainsFunc(head.Children, shownByAttribute) {
				return nil, "", false
			}
			for _, c := range parent.Children {
				if c != n && showsComponent(c) {
					return nil, "", false
				}
			}
		case "parenthesized_expression":
		case "arguments":
			call := list[i-2]
			f := call.Fields["function"]
			if call.Kind != "call_expression" || f == nil {
				return nil, "", false
			}
			callee := f.Text
			if f.Kind == "member_expression" {
				callee = text(f.Fields["property"])
			}
			return nil, "", callee == "render" || callee == "hydrate" || callee == "hydrateRoot"
		case "return_statement":
			if i < 3 || list[i-2].Kind != "statement_block" || !functionKind(list[i-3]) {
				return nil, "", false
			}
			if otherElements(list[i-2], parent) {
				return nil, "", false
			}
			return functionName(list, i-3)
		case "arrow_function":
			return functionName(list, i-1)
		default:
			return nil, "", false
		}
	}
	return nil, "", false
}

// functionName is the name the function list[i] is bound to at the top level
// of its module.
func functionName(list []*parse.Node, i int) (*parse.Node, string, bool) {
	fn := list[i]
	name, at := text(fn.Fields["name"]), i-1
	if name == "" && i >= 2 && list[i-1].Kind == "variable_declarator" && list[i-1].Fields["name"] != nil && list[i-1].Fields["name"].Kind == "identifier" {
		name, at = list[i-1].Fields["name"].Text, i-3
	}
	if name == "" || at < 0 {
		return nil, "", false
	}
	if list[at].Kind == "export_statement" {
		at--
	}
	return fn, name, at == 0
}

// showsComponent reports a child of an element that shows something of its
// own: a component, or an expression.
func showsComponent(n *parse.Node) bool {
	switch n.Kind {
	case "jsx_opening_element", "jsx_closing_element", "jsx_text", "comment", "html_character_reference":
		return false
	case "jsx_expression":
		return len(uncommented(n)) > 0
	}
	if head := jsxHead(n); head != nil {
		name := head.Fields["name"]
		if name == nil || name.Kind != "identifier" || name.Text == "" || name.Text[0] < 'a' || name.Text[0] > 'z' {
			return true
		}
	}
	return slices.ContainsFunc(n.Children, showsComponent)
}

// shownByAttribute reports an attribute that may show a component: it holds
// an element or a function.
func shownByAttribute(n *parse.Node) bool {
	if n.Kind == "identifier" || n.Kind == "jsx_attribute" && len(n.Children) < 2 {
		return false
	}
	return jsxHead(n) != nil || n.Kind == "jsx_fragment" || functionKind(n) || slices.ContainsFunc(n.Children, shownByAttribute)
}

// otherElements reports a return of the function, other than the given one,
// that may show something: anything but null, undefined and false.
func otherElements(body, except *parse.Node) bool {
	var visit func(*parse.Node) bool
	visit = func(n *parse.Node) bool {
		if n == except || functionKind(n) || n.Kind == "method_definition" {
			return false
		}
		if n.Kind == "return_statement" {
			list := uncommented(n)
			if len(list) == 0 {
				return false
			}
			switch v := unwrapped(list[0]); v.Text {
			case "null", "undefined", "false":
				return false
			}
			return true
		}
		return slices.ContainsFunc(n.Children, visit)
	}
	return visit(body)
}
