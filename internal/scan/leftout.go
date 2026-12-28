package scan

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/generated"
)

// This file decides about folders by their name (ADR 0144, rows CR-48 to
// CR-52 of docs/contract/claims/couldnt-read.md): most names of the list
// stay out, a `build` folder that holds source is read, and every folder
// left out although Git tracks source in it is named.

// nameKind groups the default names by what the folder usually holds.
type nameKind int

const (
	// ownName is the repository's Git data and Graphvein's store: they
	// never hold source, so nothing is said about them.
	ownName nameKind = iota + 1
	agentName
	packagesName
	// outputName can be included with a line of .graphveinignore.
	outputName
	buildName
)

var nameKinds = map[string]nameKind{
	".git": ownName, ".graphvein": ownName,
	".kilo": agentName, ".opencode": agentName, ".claude": agentName, ".codex": agentName, ".agents": agentName, ".cursor": agentName, ".worktrees": agentName,
	"node_modules": packagesName, ".venv": packagesName, "venv": packagesName, "__pycache__": packagesName,
	"worktrees": outputName, "target": outputName, "dist": outputName, "vendor": outputName, "vendored": outputName,
	"build": buildName,
}

// Codes of the three records (rows CR-48, CR-51 and CR-52).
const (
	CodeLeftOut    = "folder_left_out_by_name"
	CodeNotChecked = "folder_names_not_checked"
	// CodeAddsNothing: a line of .graphveinignore includes a folder in which
	// Git tracks no file.
	CodeAddsNothing = "included_folder_adds_nothing"
)

// Reasons a folder is left out for its name (row CR-48).
const (
	ReasonName          = "name"
	ReasonBesidePackage = "beside_package_file"
	ReasonTopFolder     = "top_folder"
	ReasonNoSource      = "no_source_beside"
	ReasonGenerated     = "generated"
	ReasonAgentFolder   = "agent_folder"
	ReasonPackages      = "installed_packages"
	ReasonCopies        = "copied_repositories"
	// ReasonNotRead: the folder holds source of languages without a reader
	// only, so including it would add nothing.
	ReasonNotRead = "language_not_read"
)

// LeftOutFolder is one folder left out for its name (row CR-48).
type LeftOutFolder struct {
	Path   string
	Reason string
	// Detail is the package file beside it (ReasonBesidePackage), the
	// copied repositories (ReasonCopies) or the languages (ReasonNotRead).
	Detail string
	// SourceFiles counts the source files Git tracks in it, of Languages;
	// -1 when Git did not answer.
	SourceFiles int
	Languages   []string
	// Generated is a file in it, relative to the folder, that shows it was
	// generated; empty when none was found.
	Generated string
	// Repositories and Files are the number of copied repositories and of the
	// files Git tracks in them, of any kind (ReasonCopies); Files is 0 when
	// Git did not answer.
	Repositories, Files int
}

// Name is the folder's own name.
func (f LeftOutFolder) Name() string { return path.Base(f.Path) }

// OwnCode reports a folder that may hold the project's own code: agent
// folders, installed packages and copied repositories do not, so they are
// named, but not counted.
func (f LeftOutFolder) OwnCode() bool {
	return f.Reason != ReasonAgentFolder && f.Reason != ReasonPackages && f.Reason != ReasonCopies
}

// IncludeLine is the line of the root .graphveinignore that includes the
// folder (row CR-51), empty when no line can.
func (f LeftOutFolder) IncludeLine() string {
	if f.Reason == ReasonAgentFolder || f.Reason == ReasonPackages || f.Reason == ReasonNotRead {
		return ""
	}
	return "!/" + strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(f.Path) + "/"
}

// Text says why the folder was left out, for the reader.
func (f LeftOutFolder) Text() string {
	name := f.Name()
	inIt := ""
	if f.Generated != "" {
		inIt = fmt.Sprintf(" `%s` in it is a generated file.", f.Generated)
	}
	switch f.Reason {
	case ReasonBesidePackage:
		return fmt.Sprintf("`%s` is next to `%s`. A folder in this place usually holds build output, so Graphvein left it out.%s", f.Path, f.Detail, inIt)
	case ReasonTopFolder:
		return fmt.Sprintf("`%s` is at the top of the project. A folder in this place usually holds build output, so Graphvein left it out.%s", f.Path, inIt)
	case ReasonNoSource:
		return fmt.Sprintf("Graphvein left out `%s` because `%s` has no source files of its own.%s", f.Path, path.Dir(f.Path), inIt)
	case ReasonGenerated:
		return fmt.Sprintf("Graphvein left out `%s` because `%s` in it is a generated file.", f.Path, f.Generated)
	case ReasonAgentFolder:
		if name == ".worktrees" {
			return "Graphvein never reads `.worktrees`. It holds further checkouts of the project."
		}
		return fmt.Sprintf("Graphvein never reads `%s`. It holds files for coding agents, not program code.", name)
	case ReasonPackages:
		return fmt.Sprintf("Graphvein never reads `%s`. It holds installed packages, not the project's own code.", name)
	case ReasonNotRead:
		return fmt.Sprintf("Graphvein left out `%s` because of its name. Its source files are %s, which Graphvein doesn't read yet, so a line in .graphveinignore would add nothing.", f.Path, f.Detail)
	case ReasonCopies:
		return fmt.Sprintf("Graphvein left out `%s` because it holds whole copies of other repositories: %s.", f.Path, f.Detail)
	}
	return fmt.Sprintf("Graphvein leaves out folders named `%s` because they usually hold %s.%s", name, usually(name), inIt)
}

func usually(name string) string {
	switch name {
	case "vendor", "vendored":
		return "copied libraries"
	case "worktrees":
		return "further checkouts of the project"
	}
	return "build output"
}

// LeftOutSummary is the one line about the folders left out: how many hold
// source of the project and what that means, or that Git did not answer.
// It is empty when there is nothing to say.
func LeftOutSummary(folders []LeftOutFolder, notChecked []string) string {
	if len(notChecked) > 0 {
		return fmt.Sprintf("Graphvein could not ask Git which files belong to this project, so it left out every folder named %s without checking for source code.", quotedList(notChecked, "or"))
	}
	n := 0
	for _, f := range folders {
		if f.OwnCode() {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return "1 folder with source code was left out because of its name. Calls and routes in it are not on the map."
	}
	return fmt.Sprintf("%d folders with source code were left out because of their names. Calls and routes in them are not on the map.", n)
}

// CopiesSummary has one line for each folder of copied repositories (row
// CR-50): they are no code of the project, but often most of its files.
func CopiesSummary(folders []LeftOutFolder) []string {
	var out []string
	for _, f := range folders {
		if f.Reason != ReasonCopies {
			continue
		}
		what := fmt.Sprintf("Copies of %d other repositories in %s were left out", f.Repositories, f.Path)
		if f.Repositories == 1 {
			what = fmt.Sprintf("A copy of another repository in %s was left out", f.Path)
		}
		switch f.Files {
		case 0:
			out = append(out, what+".")
		case 1:
			out = append(out, what+" (1 file).")
		default:
			out = append(out, fmt.Sprintf("%s (%s files).", what, grouped(f.Files)))
		}
	}
	return out
}

// grouped writes a number with a comma between thousands.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func quotedList(names []string, last string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "`" + n + "`"
	}
	if len(quoted) == 1 {
		return quoted[0]
	}
	return strings.Join(quoted[:len(quoted)-1], ", ") + " " + last + " " + quoted[len(quoted)-1]
}

// SortLeftOut orders folders for the reader: those that may hold the
// project's own code first, of these the ones without a generated file
// first, then by the number of source files.
func SortLeftOut(folders []LeftOutFolder) {
	sort.SliceStable(folders, func(i, j int) bool {
		a, b := folders[i], folders[j]
		if a.OwnCode() != b.OwnCode() {
			return a.OwnCode()
		}
		if (a.Generated == "") != (b.Generated == "") {
			return a.Generated == ""
		}
		if a.SourceFiles != b.SourceFiles {
			return a.SourceFiles > b.SourceFiles
		}
		return a.Path < b.Path
	})
}

// The records keep their facts in a fixed message form, as the route
// linkers do (row CR-9): contract v1 diagnostics have no other field.
var (
	leftOutForm    = regexp.MustCompile(`(?s)^(?:(\d+) tracked source files?(?: \(([a-z_, ]*)\))?|source files not counted) left out: ([a-z_]+)(?: \((.*?)\))?(?:; copies: (\d+) repositories, (\d+) files)?(?:; generated: (.+))?$`)
	notCheckedForm = regexp.MustCompile(`(?s)^not checked with Git: (.+)$`)
)

func (f LeftOutFolder) diagnostic() contract.Diagnostic {
	var b strings.Builder
	switch f.SourceFiles {
	case -1:
		b.WriteString("source files not counted")
	case 1:
		b.WriteString("1 tracked source file")
	default:
		fmt.Fprintf(&b, "%d tracked source files", f.SourceFiles)
	}
	if len(f.Languages) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(f.Languages, ", "))
	}
	b.WriteString(" left out: " + f.Reason)
	if f.Detail != "" {
		b.WriteString(" (" + f.Detail + ")")
	}
	if f.Reason == ReasonCopies {
		fmt.Fprintf(&b, "; copies: %d repositories, %d files", f.Repositories, f.Files)
	}
	if f.Generated != "" {
		b.WriteString("; generated: " + f.Generated)
	}
	return contract.Diagnostic{Type: "diagnostic", File: f.Path, Severity: "info", Code: CodeLeftOut, Message: b.String()}
}

// ParseLeftOut reads a stored CodeLeftOut record; ok is false for any other
// record or form.
func ParseLeftOut(d contract.Diagnostic) (f LeftOutFolder, ok bool) {
	m := leftOutForm.FindStringSubmatch(d.Message)
	if d.Code != CodeLeftOut || m == nil {
		return LeftOutFolder{}, false
	}
	f = LeftOutFolder{Path: d.File, Reason: m[3], Detail: m[4], Generated: m[7], SourceFiles: -1}
	if m[5] != "" {
		var errs [2]error
		f.Repositories, errs[0] = strconv.Atoi(m[5])
		f.Files, errs[1] = strconv.Atoi(m[6])
		if errs[0] != nil || errs[1] != nil {
			return LeftOutFolder{}, false
		}
	}
	if m[1] != "" {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return LeftOutFolder{}, false
		}
		f.SourceFiles = n
	}
	if m[2] != "" {
		f.Languages = strings.Split(m[2], ", ")
	}
	return f, true
}

// ParseNotChecked reads the folder names of a stored CodeNotChecked record.
func ParseNotChecked(d contract.Diagnostic) ([]string, bool) {
	m := notCheckedForm.FindStringSubmatch(d.Message)
	if d.Code != CodeNotChecked || m == nil {
		return nil, false
	}
	return strings.Split(m[1], ", "), true
}

// gitTracked is what `git ls-files` answers for the scanned folder, asked at
// most once per walk and only when a folder's name has to be decided.
type gitTracked struct {
	ctx    context.Context
	root   string
	asked  bool
	known  bool
	sorted []string
}

func (g *gitTracked) ask() bool {
	if g.asked {
		return g.known
	}
	g.asked = true
	out, err := GitCommand(g.ctx, g.root, "ls-files", "-z").Output()
	if err != nil {
		return false
	}
	g.known = true
	g.sorted = strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	slices.Sort(g.sorted)
	return true
}

func (g *gitTracked) has(file string) bool {
	_, found := slices.BinarySearch(g.sorted, file)
	return found
}

// below lists the tracked files below a folder.
func (g *gitTracked) below(folder string) []string {
	prefix := folder + "/"
	from, _ := slices.BinarySearch(g.sorted, prefix)
	to := from
	for to < len(g.sorted) && strings.HasPrefix(g.sorted[to], prefix) {
		to++
	}
	return g.sorted[from:to]
}

// sourceLanguages are the languages a tracked file counts as source for
// (row CR-48).
var sourceLanguages = map[string]bool{"typescript": true, "tsx": true, "javascript": true, "go": true, "rust": true, "python": true, "java": true, "c_sharp": true, "dart": true, "sql": true, "shell": true}

// TrackedSource lists the first max source files Git tracks in each folder,
// or, where a folder has none, the files of languages Graphvein doesn't read.
// It is empty when Git does not answer.
func TrackedSource(ctx context.Context, root string, folders []string, max int) map[string][]string {
	out := map[string][]string{}
	g := &gitTracked{ctx: ctx, root: root}
	if !g.ask() {
		return out
	}
	for _, f := range folders {
		var source, unread []string
		for _, file := range g.below(f) {
			if len(source) == max {
				break
			}
			if isSource(file) {
				source = append(source, file)
			} else if UnreadLanguage(file) != "" && len(unread) < max {
				unread = append(unread, file)
			}
		}
		if len(source) == 0 {
			source = unread
		}
		if len(source) > 0 {
			out[f] = source
		}
	}
	return out
}

func isSource(file string) bool { return sourceLanguages[Language(file, nil)] }

// packageFiles say that a folder is the root of a package (row CR-49).
var packageFiles = map[string]bool{"package.json": true, "go.mod": true, "Cargo.toml": true, "pyproject.toml": true, "setup.py": true, "setup.cfg": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "pubspec.yaml": true}

func packageFile(entries []fs.DirEntry) string {
	for _, e := range entries {
		if !e.IsDir() && (packageFiles[e.Name()] || strings.HasSuffix(e.Name(), ".csproj")) {
			return e.Name()
		}
	}
	return ""
}

// included reports a folder a line of the root .graphveinignore includes
// (row CR-51): the last line that excludes it or names it decides.
func included(folder string, rules []rule) bool {
	for i := len(rules) - 1; i >= 0; i-- {
		r := &rules[i]
		if r.negate && !r.include {
			continue
		}
		rel, below := strings.CutPrefix(folder, r.prefix)
		if below && r.match(rel) {
			return r.include
		}
	}
	return false
}

// folderNames decides about folders by their name during one walk.
type folderNames struct {
	git     gitTracked
	leftOut []LeftOutFolder
	// notChecked holds the names met while Git did not answer.
	notChecked map[string]bool
	// addsNothing are included folders without a file Git tracks.
	addsNothing []string
}

// decide reports whether the folder p is read. rules are the ignore rules
// that apply to it, none of which excludes it; beside are the entries of its
// parent. trackedOnly says that only files Git tracks are read in it.
func (n *folderNames) decide(p string, rules []rule, beside []fs.DirEntry) (read, trackedOnly bool) {
	kind := nameKinds[path.Base(p)]
	copies, repositories := "", 0
	if kind == 0 {
		if !strings.HasPrefix(path.Base(p), ".") {
			return true, false
		}
		if copies, repositories = copiedRepositories(filepath.Join(n.git.root, filepath.FromSlash(p))); copies == "" {
			return true, false
		}
	}
	if kind == ownName {
		return false, false
	}
	if kind != agentName && kind != packagesName && included(p, rules) {
		return true, n.git.ask()
	}
	f := LeftOutFolder{Path: p, SourceFiles: -1, Languages: []string{}, Repositories: repositories}
	if !n.git.ask() {
		switch {
		case copies != "":
			f.Reason, f.Detail = ReasonCopies, copies
			n.leftOut = append(n.leftOut, f)
		case kind == outputName || kind == buildName:
			n.notChecked[path.Base(p)] = true
		}
		return false, false
	}
	var source []string
	languages, unread := map[string]bool{}, map[string]bool{}
	unreadFiles := 0
	tracked := n.git.below(p)
	for _, file := range tracked {
		if isSource(file) {
			source = append(source, file)
			languages[Language(file, nil)] = true
		} else if l := UnreadLanguage(file); l != "" {
			unread[l] = true
			unreadFiles++
		}
	}
	f.SourceFiles = len(source)
	if len(source) == 0 && copies == "" {
		if unreadFiles == 0 {
			return false, false
		}
		f.SourceFiles = unreadFiles
		if kind == outputName || kind == buildName {
			f.Reason, f.Detail = ReasonNotRead, wordList(slices.Sorted(maps.Keys(unread)))
			n.leftOut = append(n.leftOut, f)
			return false, false
		}
	}
	for l := range languages {
		f.Languages = append(f.Languages, l)
	}
	sort.Strings(f.Languages)
	switch {
	case copies != "":
		f.Reason, f.Detail, f.Files = ReasonCopies, copies, len(tracked)
	case kind == agentName:
		f.Reason = ReasonAgentFolder
	case kind == packagesName:
		f.Reason = ReasonPackages
	case kind == outputName:
		f.Reason, f.Generated = ReasonName, n.generatedFile(p, source, labelReads)
	default:
		switch manifest := packageFile(beside); {
		case manifest != "":
			f.Reason, f.Detail = ReasonBesidePackage, manifest
		case !strings.Contains(p, "/"):
			f.Reason = ReasonTopFolder
		case !n.sourceIn(path.Dir(p), beside):
			f.Reason = ReasonNoSource
		}
		if f.Reason != "" {
			f.Generated = n.generatedFile(p, source, labelReads)
			break
		}
		if f.Generated = n.generatedFile(p, readBelow(p, source), len(source)); f.Generated == "" {
			return true, true
		}
		f.Reason = ReasonGenerated
	}
	n.leftOut = append(n.leftOut, f)
	return false, false
}

// checkIncluded finds the folders a line includes although Git tracks no file
// in them: the line adds nothing, which the user would not learn otherwise.
func (n *folderNames) checkIncluded(rules []rule) {
	for _, r := range rules {
		if !r.include || slices.Contains(n.addsNothing, r.folder) || !included(r.folder, rules) || !contract.ValidPath(r.folder, false) {
			continue
		}
		switch nameKinds[path.Base(r.folder)] {
		case outputName, buildName:
		default:
			// Any other folder is read with the files Git doesn't track too.
			if copies, _ := copiedRepositories(filepath.Join(n.git.root, filepath.FromSlash(r.folder))); copies == "" {
				continue
			}
		}
		if n.git.ask() && len(n.git.below(r.folder)) == 0 {
			n.addsNothing = append(n.addsNothing, r.folder)
		}
	}
}

// AddsNothingText says that the line of an included folder adds nothing.
func AddsNothingText(folder string) string {
	return fmt.Sprintf("Git tracks no file in `%s`, so its line in .graphveinignore adds nothing.", folder)
}

func wordList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// readBelow leaves out the files in a folder with a default name below p:
// they are not read with p, so they say nothing about it.
func readBelow(p string, source []string) []string {
	var out []string
	for _, file := range source {
		folders := strings.Split(path.Dir(file), "/")[strings.Count(p, "/")+1:]
		if !slices.ContainsFunc(folders, func(s string) bool { return nameKinds[s] != 0 }) {
			out = append(out, file)
		}
	}
	return out
}

// sourceIn reports a source file Git tracks directly in the folder.
func (n *folderNames) sourceIn(folder string, entries []fs.DirEntry) bool {
	for _, e := range entries {
		if file := path.Join(folder, e.Name()); !e.IsDir() && isSource(file) && n.git.has(file) {
			return true
		}
	}
	return false
}

// labelReads is the number of files read to say that a folder that stays
// out holds generated files: a label, so a few files are enough.
const labelReads = 20

// generatedFile is the first of the files, relative to folder p, that shows
// it was generated: by its name, or by the content of the first reads files.
func (n *folderNames) generatedFile(p string, files []string, reads int) string {
	for _, file := range files {
		if generated.Name(file) {
			return strings.TrimPrefix(file, p+"/")
		}
	}
	for _, file := range files[:min(len(files), reads)] {
		// A file that cannot be read shows nothing here; the walk records it.
		if data, err := os.ReadFile(filepath.Join(n.git.root, filepath.FromSlash(file))); err == nil && generated.Output(file, data) {
			return strings.TrimPrefix(file, p+"/")
		}
	}
	return ""
}

var licenceFile = regexp.MustCompile(`(?i)^(?:licen[cs]e|copying|unlicense)(?:[.-].*)?$`)

// copiedRepositories names the repositories a folder consists of (row
// CR-50) and counts them; empty when a folder in it is not a whole repository.
func copiedRepositories(folder string) (string, int) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return "", 0
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		inside, err := os.ReadDir(filepath.Join(folder, e.Name()))
		if err != nil {
			return "", 0
		}
		has := func(test func(string) bool) bool {
			return slices.ContainsFunc(inside, func(x fs.DirEntry) bool { return test(x.Name()) })
		}
		if !has(func(s string) bool { return s == ".git" }) && (packageFile(inside) == "" || !has(licenceFile.MatchString)) {
			return "", 0
		}
		names = append(names, "`"+e.Name()+"`")
	}
	if len(names) > 3 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:3], ", "), len(names)-3), len(names)
	}
	return strings.Join(names, ", "), len(names)
}

// diagnostics are the records of the walk's decisions, by path.
func (n *folderNames) diagnostics() []contract.Diagnostic {
	var out []contract.Diagnostic
	for _, f := range n.leftOut {
		out = append(out, f.diagnostic())
	}
	for _, folder := range n.addsNothing {
		out = append(out, contract.Diagnostic{Type: "diagnostic", File: folder, Severity: "info", Code: CodeAddsNothing, Message: "Git tracks no file in this folder"})
	}
	if len(n.notChecked) > 0 {
		names := make([]string, 0, len(n.notChecked))
		for name := range n.notChecked {
			names = append(names, name)
		}
		sort.Strings(names)
		out = append(out, contract.Diagnostic{Type: "diagnostic", Severity: "info", Code: CodeNotChecked, Message: "not checked with Git: " + strings.Join(names, ", ")})
	}
	return out
}

// LeftOutName reports whether a line of .graphveinignore decides about the
// folder p (row CR-51): its name is one that is left out and can be brought
// in, or it may hold copied repositories.
func LeftOutName(p string) bool {
	name := path.Base(p)
	kind := nameKinds[name]
	return kind == outputName || kind == buildName || kind == 0 && strings.HasPrefix(name, ".")
}
