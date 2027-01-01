package notread

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// EvidenceCode marks an entry that is found in the code itself, not
// declared by a manifest (rows FN-E1 to FN-E6).
const EvidenceCode = "code"

// Labels of the entries found in code.
const (
	Servlets = "Servlets"
	JSP      = "JSP pages"
	// Workers are Cloudflare Workers: one function answers every request.
	Workers = "Cloudflare Workers"
)

// CodeRows are the rows of the table "Found in code", in table order.
var CodeRows = []string{"FN-E1", "FN-E2", "FN-E3", "FN-E4", "FN-E5", "FN-E6"}

// LinkCode returns the entries of the files whose code shows a servlet (per
// file its evidence, routes.Servlets), is a JSP page or a Cloudflare Worker,
// and one info diagnostic per file. It claims no route.
func LinkCode(servlets map[string][]string, sources map[string][]byte) ([]contract.Diagnostic, map[string][]Entry) {
	entries := map[string][]Entry{}
	var diags []contract.Diagnostic
	add := func(file, message string, list []Entry) {
		entries[file] = list
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: Code, Message: message})
	}
	for file, evidence := range servlets {
		var list []Entry
		for _, e := range evidence {
			list = append(list, Entry{Package: e, Framework: Servlets, Area: AreaHTTPRoutes, Evidence: EvidenceCode})
		}
		add(file, fmt.Sprintf("%s holds a servlet (%s). Graphvein doesn't read servlets, so its routes aren't shown.", file, strings.Join(evidence, ", ")), list)
	}
	roots := webFolders(sources)
	for file := range sources {
		if ext := strings.ToLower(path.Ext(file)); (ext == ".jsp" || ext == ".jspx") && inWebFolder(file, roots) {
			tag("FN-E5")
			add(file, file+" is a JSP page. Graphvein doesn't read JSP pages, so its address isn't shown.", []Entry{{Package: ext, Framework: JSP, Area: AreaHTTPRoutes, Evidence: EvidenceCode}})
		}
	}
	for file, config := range workers(sources) {
		tag("FN-E6")
		add(file, fmt.Sprintf("%s is the Cloudflare Worker of %s. Graphvein doesn't read which requests its fetch function answers.", file, config), []Entry{{Package: path.Base(config), Framework: Workers, Area: AreaHTTPRoutes, Evidence: EvidenceCode}})
	}
	sort.Slice(diags, func(i, j int) bool { return diags[i].File < diags[j].File })
	return diags, entries
}

// webFolders are the folders that hold a WEB-INF folder.
func webFolders(sources map[string][]byte) map[string]bool {
	out := map[string]bool{}
	for file := range sources {
		parts := strings.Split(file, "/")
		if i := slices.Index(parts[:len(parts)-1], "WEB-INF"); i >= 0 {
			out[path.Clean(strings.Join(parts[:i], "/"))] = true
		}
	}
	return out
}

// inWebFolder reports a file of a web application: below a folder that
// holds a WEB-INF folder, below a folder with one of the names the build
// tools give a web application, or in a library's META-INF/resources.
func inWebFolder(file string, roots map[string]bool) bool {
	if strings.Contains("/"+file, "/META-INF/resources/") {
		return true
	}
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if roots[dir] || slices.Contains([]string{"webapp", "WebContent", "WebRoot"}, path.Base(dir)) {
			return true
		}
		if dir == "." || dir == "/" {
			return false
		}
	}
}

var (
	workerMain    = regexp.MustCompile(`(?m)^\s*(?:main\s*=|"main"\s*:)\s*["']([^"'\n]+)["']`)
	workerDefault = regexp.MustCompile(`\bexport\s+default\b`)
	workerFetch   = regexp.MustCompile(`(?m)^\s*(?:async\s+)?fetch\s*[(:,]|\{\s*(?:async\s+)?fetch\s*[(:,}]`)
)

// workers are the entry files a Wrangler configuration names whose default
// export answers requests with a fetch function of its own (row FN-E6), each
// with its configuration. A file that hands requests to an HTTP framework is
// that framework's.
func workers(sources map[string][]byte) map[string]string {
	out := map[string]string{}
	for config, source := range sources {
		switch path.Base(config) {
		case "wrangler.toml", "wrangler.json", "wrangler.jsonc":
		default:
			continue
		}
		m := workerMain.FindSubmatch(source)
		if m == nil {
			continue
		}
		file := path.Join(path.Dir(config), string(m[1]))
		code, ok := sources[file]
		if !ok || !scriptFile.MatchString(file) || !workerDefault.Match(code) || !workerFetch.Match(code) || servesFramework(string(code)) {
			continue
		}
		if out[file] == "" || config < out[file] {
			out[file] = config
		}
	}
	return out
}

func servesFramework(source string) bool {
	for _, m := range scriptModules(source) {
		if slices.Contains([]string{"express", "next", "@trpc/server"}, npmPackage(m)) {
			return true
		}
		for _, f := range Frameworks {
			if f.Ecosystem == ecosystemNPM && (f.Area == AreaHTTPRoutes || f.Area == AreaRPC) && f.importedBy(m, source) {
				return true
			}
		}
	}
	return false
}
