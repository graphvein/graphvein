package clients

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Relative request addresses (rows PB-1 and PB-U of docs/extract/clients.md,
// "Page addresses, build constants, class fields and interceptor writes
// (T137)"). A browser resolves `api/account` against the base address of
// the page that runs the code, which `<base href="/">` sets. The page is the
// one the build configuration names, or the only page of the package that
// loads a script of the repository.

// AssumePageBase is the id of the assumption a link through a page's base
// address rests on.
const AssumePageBase = "PB-V1"

// pageBaseAdjudicated counts the adjudicated links under AssumePageBase
// (all correct); it changes only with an adjudication of real links.
const pageBaseAdjudicated = 0

// PageBaseBand is the confidence of a link under AssumePageBase.
func PageBaseBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "PB-1", Set: AssumePageBase, Adjudicated: pageBaseAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// htmlPage is one page of the repository that is a whole document.
type htmlPage struct {
	file string
	// line and href are those of its first `<base href>`; plain says that
	// href is a path from the root written as plain text.
	line  int
	href  string
	plain bool
	// scripts are the modules of the repository the page loads.
	scripts []string
}

type pageIndex struct {
	pages map[string]htmlPage
	// byPackage are the pages of each package directory.
	byPackage map[string][]string
	// named are the pages an Angular workspace names, by the directory of
	// the project's sources; "" for a project whose page is not read.
	named map[string]string
	// changed marks a repository whose scripts or build commands give a
	// page another base address.
	changed bool
	values  []string
}

var (
	pageDocument = filePattern{re: regexp.MustCompile(`(?i)<(?:html|head|body)\b`)}
	pageBaseTag  = filePattern{re: regexp.MustCompile(`(?is)<!--.*?-->|<base\b([^>]*)>`)}
	pageScript   = filePattern{re: regexp.MustCompile(`(?is)<!--.*?-->|<script\b[^>]*?\bsrc\s*=\s*["']?([^"'\s>]+)`)}
	hrefValue    = regexp.MustCompile(`(?is)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	plainBase    = regexp.MustCompile(`^/(?:[A-Za-z0-9._~-]+/)*[A-Za-z0-9._~-]*$`)
	baseOption   = regexp.MustCompile(`--base-?[hH]ref["',\s=]+([^\s"',\\\]]*)`)
	baseWritten  = regexp.MustCompile(`createElement\s*\(\s*['"]base['"]|document\s*\.\s*write(?:ln)?\s*\([^)]*<base\b`)
	baseSelected = regexp.MustCompile(`(?:querySelector(?:All)?|getElementsByTagName)\s*\(\s*['"]base(?:\[href\])?['"]\s*\)`)
	// baseInCode is the element in a program or a server's configuration: it
	// writes the page or replaces the element in it.
	baseInCode  = regexp.MustCompile(`\bbase(?:\s|\\s\+?)+href`)
	hrefWritten = regexp.MustCompile(`\.\s*href\s*=[^=]|setAttribute\s*\(\s*['"]href['"]`)
	workerFile  = regexp.MustCompile(`(?i)worker|(?:^|/)sw\b`)
	workerNamed = regexp.MustCompile(`(?:\bnew\s+(?:Shared)?Worker\s*\(\s*(?:new\s+URL\s*\(\s*)?|\bserviceWorker\s*\.\s*register\s*\(\s*(?:new\s+URL\s*\(\s*)?)["']([^"'$]+)["']`)
)

// documentText are the files whose text mentions markup without serving it.
var documentText = map[string]bool{".md": true, ".mdx": true, ".rst": true, ".txt": true, ".adoc": true, ".svg": true, ".xml": true, ".json": true, ".map": true}

// commandFile reports a file that may hold a build command.
func commandFile(file string) bool {
	base := path.Base(file)
	switch path.Ext(file) {
	case ".sh", ".yml", ".yaml", ".toml", ".gradle", ".kts", ".bat", ".cmd", ".ps1":
		return true
	}
	return base == "package.json" || base == "pom.xml" || base == "Makefile" || strings.HasPrefix(base, "Dockerfile") || base == "Jenkinsfile"
}

func (r *resolver) pageBases() *pageIndex {
	if r.pages != nil {
		return r.pages
	}
	x := &pageIndex{pages: map[string]htmlPage{}, byPackage: map[string][]string{}, named: map[string]string{}}
	r.pages = x
	files := make([]string, 0, len(r.sources))
	for file := range r.sources {
		files = append(files, file)
	}
	sort.Strings(files)
	for _, file := range files {
		if r.unparsed[file] || testscope.Classify(file, r.woRules) == testscope.Test {
			continue
		}
		ext := path.Ext(file)
		src := r.source(file).src
		if (commandFile(file) || !documentText[ext]) && strings.Contains(src, "--base") {
			for _, m := range baseOption.FindAllStringSubmatch(src, -1) {
				x.values = append(x.values, m[1])
			}
		}
		if auditedJS(file) || scriptExtensions[ext] {
			if baseWritten.MatchString(src) || baseSelected.MatchString(src) && hrefWritten.MatchString(src) {
				x.changed = true
			}
		}
		if ext != ".html" && ext != ".htm" {
			if !documentText[ext] && strings.Contains(src, "href") && baseInCode.MatchString(src) {
				x.changed = true
			}
			continue
		}
		if page, ok := r.readPage(file, src); ok {
			x.pages[file] = page
			dir := r.packageDirectory(file)
			x.byPackage[dir] = append(x.byPackage[dir], file)
		}
	}
	for _, file := range files {
		switch path.Base(file) {
		case "angular.json", "workspace.json", ".angular-cli.json", "project.json":
			r.workspacePages(file, x)
		}
	}
	return x
}

// readPage reads a page that is a whole document.
func (r *resolver) readPage(file, src string) (htmlPage, bool) {
	if len(pageDocument.in(r.texts, src)) == 0 {
		return htmlPage{}, false
	}
	page := htmlPage{file: file}
	for _, m := range pageBaseTag.in(r.texts, src) {
		if m[2] < 0 {
			continue
		}
		v := hrefValue.FindStringSubmatch(src[m[2]:m[3]])
		if v == nil {
			continue
		}
		page.href = v[1] + v[2] + v[3]
		page.line = strings.Count(src[:m[0]], "\n") + 1
		page.plain = plainBase.MatchString(page.href)
		break
	}
	for _, m := range pageScript.in(r.texts, src) {
		if m[2] < 0 {
			continue
		}
		spec, _, _ := strings.Cut(src[m[2]:m[3]], "?")
		if strings.Contains(spec, "//") {
			continue
		}
		for _, dir := range []string{path.Dir(file), r.packageDirectory(file)} {
			if _, ok := r.files[path.Join(dir, spec)]; ok && auditedJS(spec) {
				page.scripts = append(page.scripts, path.Join(dir, spec))
			}
		}
	}
	return page, true
}

// workspacePages reads the page each project of an Angular workspace is
// built with: `index` of its build options, which every configuration that
// names one must repeat. A `baseHref` rewrites the page's base address.
func (r *resolver) workspacePages(file string, x *pageIndex) {
	type options struct {
		Index    any     `json:"index"`
		BaseHref *string `json:"baseHref"`
		Localize any     `json:"localize"`
	}
	type target struct {
		Options        options            `json:"options"`
		Configurations map[string]options `json:"configurations"`
	}
	type project struct {
		Root, SourceRoot   string
		Architect, Targets map[string]target
		I18n               struct {
			Locales map[string]any `json:"locales"`
		} `json:"i18n"`
	}
	var workspace struct {
		Projects map[string]json.RawMessage `json:"projects"`
		Apps     []struct {
			Root, Index string
			BaseHref    *string `json:"baseHref"`
		} `json:"apps"`
	}
	if json.Unmarshal(r.sources[file], &workspace) != nil {
		return
	}
	dir := path.Dir(file)
	base := func(v *string) {
		if v != nil {
			x.values = append(x.values, *v)
		}
	}
	for _, app := range workspace.Apps {
		root := path.Join(dir, app.Root)
		x.named[root] = path.Join(root, app.Index)
		base(app.BaseHref)
	}
	projects := workspace.Projects
	if path.Base(file) == "project.json" {
		projects = map[string]json.RawMessage{"": r.sources[file]}
	}
	for _, raw := range projects {
		var p project
		if json.Unmarshal(raw, &p) != nil {
			continue
		}
		root := path.Join(dir, p.Root)
		source := path.Join(root, "src")
		if p.SourceRoot != "" {
			source = path.Join(dir, p.SourceRoot)
		}
		build, ok := p.Architect["build"]
		if !ok {
			build, ok = p.Targets["build"]
		}
		if !ok {
			continue
		}
		localized := func(o options) {
			base(o.BaseHref)
			if o.Localize != nil && o.Localize != false {
				// Each language is served below its own base address.
				x.changed = true
			}
		}
		localized(build.Options)
		for _, c := range build.Configurations {
			localized(c)
		}
		x.changed = x.changed || len(p.I18n.Locales) > 0
		if path.Base(file) == "project.json" {
			// An Nx project: its paths start at the workspace, which is not
			// named here.
			continue
		}
		page := ""
		index := func(v any) string {
			switch v := v.(type) {
			case string:
				return path.Join(dir, v)
			case map[string]any:
				if s, ok := v["input"].(string); ok {
					return path.Join(dir, s)
				}
			}
			return ""
		}
		if build.Options.Index == nil {
			page = path.Join(source, "index.html")
		} else {
			page = index(build.Options.Index)
		}
		for _, c := range build.Configurations {
			if c.Index != nil && index(c.Index) != page {
				page = ""
			}
		}
		x.named[source] = page
	}
}

// pageAnswer is what pageOf gives for the files of one directory.
type pageAnswer struct {
	page htmlPage
	ok   bool
}

// pageOf is the page whose base address the relative addresses of a file
// are resolved against.
func (r *resolver) pageOf(file string) (htmlPage, bool) {
	dir := path.Dir(file)
	out, ok := r.pageCache[dir]
	if !ok {
		if r.pageCache == nil {
			r.pageCache = map[string]pageAnswer{}
		}
		out.page, out.ok = r.findPage(file)
		r.pageCache[dir] = out
	}
	return out.page, out.ok
}

// worker reports a module that runs as a worker, whose relative addresses
// are resolved against its own script: a name says so, or code of the
// repository starts it.
func (r *resolver) worker(file string) bool {
	if workerFile.MatchString(file) {
		return true
	}
	if r.workers == nil {
		r.workers = map[string]bool{}
		for f := range r.parsedSources() {
			if !auditedJS(f) && !scriptExtensions[path.Ext(f)] {
				continue
			}
			src := r.source(f).src
			if !strings.Contains(src, "Worker") {
				continue
			}
			for _, m := range workerNamed.FindAllStringSubmatch(src, -1) {
				if strings.HasPrefix(m[1], ".") {
					r.workers[path.Join(path.Dir(f), m[1])] = true
				} else {
					r.workers["/"+path.Base(m[1])] = true
				}
			}
		}
	}
	return r.workers[file] || r.workers["/"+path.Base(file)]
}

func (r *resolver) findPage(file string) (htmlPage, bool) {
	x := r.pageBases()
	if x.changed {
		return htmlPage{}, false
	}
	page, ok := htmlPage{}, false
	best := -1
	for root, name := range x.named {
		if (root == "." || strings.HasPrefix(file, root+"/")) && len(root) > best {
			best = len(root)
			page, ok = x.pages[name]
		}
	}
	if best < 0 {
		var loading, all []htmlPage
		for _, name := range x.byPackage[r.packageDirectory(file)] {
			p := x.pages[name]
			all = append(all, p)
			if len(p.scripts) > 0 {
				loading = append(loading, p)
			}
		}
		if len(loading) > 0 {
			all = loading
		}
		if len(all) == 1 {
			page, ok = all[0], true
		}
	}
	if !ok || !page.plain || slices.ContainsFunc(x.values, func(v string) bool { return v != page.href }) {
		return htmlPage{}, false
	}
	return page, true
}

// pageAddress resolves a relative address template (`/api/{id}` for
// `api/${id}`) against the base address of the file's page.
func (r *resolver) pageAddress(file, template string) (string, map[string]any, bool) {
	relative := strings.TrimPrefix(template, "/")
	first, _, _ := strings.Cut(relative, "/")
	if relative == "" || strings.ContainsAny(first, ":\\") {
		pageTag("PB-U")
		return "", nil, false
	}
	page, ok := r.pageOf(file)
	if !ok {
		pageTag("PB-U")
		return "", nil, false
	}
	resolved, ok := outbound.RemoveDots(page.href[:strings.LastIndexByte(page.href, '/')+1] + relative)
	if !ok {
		pageTag("PB-U")
		return "", nil, false
	}
	pageTag("PB-1")
	return resolved, map[string]any{"file": fmt.Sprintf("%s:%d", page.file, page.line), "href": page.href, "address": relative, "path": resolved}, true
}

// pageBaseLinks marks the linked alternatives of a call that were resolved
// against a page's base address: each carries AssumePageBase, the call too,
// and an edge reached only through them takes the band's confidence.
func pageBaseLinks(attrs map[string]any, edges []contract.Edge) []contract.Edge {
	paths, _ := attrs["paths"].([]map[string]any)
	through, plain := map[string]bool{}, map[string]bool{}
	marked := false
	for _, p := range paths {
		if p["status"] != "linked" {
			continue
		}
		targets, _ := p["candidates"].([]string)
		if p["page_base"] == nil {
			for _, t := range targets {
				plain[t] = true
			}
			continue
		}
		marked = true
		list, _ := p["assumes"].([]string)
		p["assumes"] = append(append([]string(nil), list...), AssumePageBase)
		for _, t := range targets {
			through[t] = true
		}
	}
	if !marked {
		return edges
	}
	list, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), list...), AssumePageBase)
	band := PageBaseBand()
	for i := range edges {
		if through[edges[i].Target] && !plain[edges[i].Target] && edges[i].Confidence > band {
			edges[i].Confidence = band
		}
	}
	return edges
}

// AssumePageRoot is the id of the assumption a link of a relative address
// rests on when the base address of the page is not known (row PB-2).
const AssumePageRoot = "PB-V2"

// pageRootAdjudicated counts the adjudicated links under AssumePageRoot (all
// correct); it changes only with an adjudication of real links.
const pageRootAdjudicated = 0

// PageRootBand is the confidence of a link under AssumePageRoot.
func PageRootBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "PB-2", Set: AssumePageRoot, Adjudicated: pageRootAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// matchedTemplate holds, between the matcher and pageRootLinks, the route's
// path a suffix match ends in.
const matchedTemplate = "matched_template"

// pageRootLinks marks the linked relative addresses whose page is not known:
// the route says where the page must be served for the link to hold.
func pageRootLinks(attrs map[string]any, edges []contract.Edge) []contract.Edge {
	paths, _ := attrs["paths"].([]map[string]any)
	through, plain := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		matched, _ := p[matchedTemplate].(string)
		delete(p, matchedTemplate)
		if p["status"] != "linked" {
			continue
		}
		targets, _ := p["candidates"].([]string)
		expression := attrs["base_expression"]
		if e, ok := p["base_expression"]; ok {
			expression = e
		}
		template, _ := p["template"].(string)
		for _, t := range targets {
			if expression != "page-relative" {
				plain[t] = true
				continue
			}
			through[t] = true
			under := "/"
			if p["match"] == "suffix" {
				segments := strings.Split(strings.Trim(matched, "/"), "/")
				if n := len(segments) - strings.Count(template, "/"); n > 0 {
					under = "/" + strings.Join(segments[:n], "/") + "/"
				}
			}
			p["page_root"] = map[string]any{"address": strings.TrimPrefix(template, "/"), "page": under, "path": strings.TrimSuffix(under, "/") + template}
		}
		if expression == "page-relative" {
			list, _ := p["assumes"].([]string)
			p["assumes"] = append(append([]string(nil), list...), AssumePageRoot)
		}
	}
	if len(through) == 0 {
		return edges
	}
	pageTag("PB-2")
	list, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), list...), AssumePageRoot)
	band := PageRootBand()
	for i := range edges {
		if through[edges[i].Target] && !plain[edges[i].Target] && edges[i].Confidence > band {
			edges[i].Confidence = band
		}
	}
	return edges
}

// PageRootText is the shown text of AssumePageRoot for a call's stored
// attributes: one text per address, joined.
func PageRootText(attrs map[string]any) string {
	var out []string
	for _, p := range objectList(attrs["paths"]) {
		b, _ := p["page_root"].(map[string]any)
		if b == nil {
			continue
		}
		text := func(key string) string { s, _ := b[key].(string); return s }
		where := "at the top level"
		if under := text("page"); under != "/" {
			where = "directly below " + under
		}
		filled := "the page that makes this call is served " + where + ", so " + text("address") + " means " + text("path")
		if !slices.Contains(out, filled) {
			out = append(out, filled)
		}
	}
	return strings.Join(out, "; ")
}

// PageBaseAssumption is the shown text of AssumePageBase (template approved
// by the developer on 2026-12-23).
const PageBaseAssumption = "neither the build nor the server changes the base address <base> set in <file>, so <address> means <path>"

// PageBaseText fills PageBaseAssumption from a client call's stored
// attributes: one text per address, joined.
func PageBaseText(attrs map[string]any) string {
	var out []string
	for _, p := range objectList(attrs["paths"]) {
		b, _ := p["page_base"].(map[string]any)
		if b == nil {
			continue
		}
		text := func(key string) string { s, _ := b[key].(string); return s }
		filled := strings.NewReplacer("<base>", text("href"), "<file>", text("file"), "<address>", text("address"), "<path>", text("path")).Replace(PageBaseAssumption)
		if !slices.Contains(out, filled) {
			out = append(out, filled)
		}
	}
	return strings.Join(out, "; ")
}
