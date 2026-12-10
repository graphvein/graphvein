package entry

import (
	"path"
	"strconv"
	"strings"
)

// Version selection and the admitted releases of the Go rows (toolchain
// rows GT-12..GT-24 and the version section of
// docs/contract/claims/entry-go.md). The admitted releases are exactly the
// releases the library API audit read; a release inside an audited
// behaviour line that was not read holds only under EA-2 (the inferred
// tier); any other version is outside the rows.

// goLine is one audited behaviour line of a library: the releases
// from Lo to Hi (inclusive) behave alike for every read row.
type goLine struct {
	Name, Lo, Hi string
}

// GoAudited lists, per library module, the releases the API audit read
// (every release the module proxy lists in the audited ranges).
var GoAudited = map[string][]string{
	"github.com/spf13/cobra": {"v1.0.0", "v1.1.0", "v1.1.1", "v1.1.2", "v1.1.3", "v1.2.0", "v1.2.1", "v1.3.0", "v1.4.0", "v1.5.0",
		"v1.6.0", "v1.6.1", "v1.7.0", "v1.8.0", "v1.8.1", "v1.9.0", "v1.9.1", "v1.10.0", "v1.10.1", "v1.10.2"},
	"github.com/modelcontextprotocol/go-sdk": {"v1.8.0-pre.1", "v1.8.0-pre.2", "v1.8.0", "v1.9.0-pre.1", "v1.9.0", "v1.9.1"},
	"github.com/mark3labs/mcp-go": {"v0.44.0", "v0.44.1", "v0.45.0", "v0.46.0", "v0.47.0", "v0.47.1", "v0.48.0", "v0.49.0", "v0.50.0",
		"v0.51.0", "v0.52.0", "v0.53.0", "v0.54.0", "v0.54.1", "v0.55.0", "v0.55.1", "v0.56.0", "v0.57.0", "v0.58.0", "v1.0.0-beta.1",
		"v1.0.0", "v1.1.0", "v1.1.1", "v1.2.0", "v1.2.1", "v1.3.0", "v1.4.0", "v1.5.0", "v1.6.0", "v1.7.0", "v1.8.0"},
}

// GoLines lists the audited behaviour lines per library module.
var GoLines = map[string][]goLine{
	"github.com/spf13/cobra": {{"C1", "v1.0.0", "v1.1.3"}, {"C2", "v1.2.0", "v1.5.0"}, {"C3", "v1.6.0", "v1.6.0"}, {"C4", "v1.6.1", "v1.8.1"},
		{"C5", "v1.9.0", "v1.10.2"}},
	"github.com/modelcontextprotocol/go-sdk": {{"S1", "v1.8.0-pre.1", "v1.9.1"}},
	"github.com/mark3labs/mcp-go":            {{"M1", "v0.44.0", "v0.58.0"}, {"M2", "v1.0.0-beta.1", "v1.8.0"}},
}

// Admission of a selected version (goAdmit).
const (
	goOutside = iota
	goAdmitted
	goInLine
)

// goAdmit classifies a selected version of a library module: goAdmitted
// for an audited release, goInLine for a release inside an audited line
// that was not read (EA-2; read names the line's nearest audited release
// at or below it), goOutside otherwise.
func goAdmit(module, version string) (status int, read string) {
	for _, v := range GoAudited[module] {
		if v == version {
			return goAdmitted, module + "@" + v
		}
	}
	for _, l := range GoLines[module] {
		if goSemverCompare(version, l.Lo) < 0 || goSemverCompare(version, l.Hi) > 0 {
			continue
		}
		read = l.Lo
		for _, v := range GoAudited[module] {
			if goSemverCompare(v, l.Lo) >= 0 && goSemverCompare(v, version) <= 0 && goSemverCompare(v, read) > 0 {
				read = v
			}
		}
		return goInLine, module + "@" + read
	}
	return goOutside, ""
}

// goSemverCompare compares two module versions by semantic versioning
// (vMAJOR.MINOR.PATCH[-PRERELEASE][+BUILD]); an unparsable version sorts
// before every valid one.
func goSemverCompare(a, b string) int {
	pa, oka := goSemver(a)
	pb, okb := goSemver(b)
	switch {
	case !oka && !okb:
		return strings.Compare(a, b)
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := 0; i < 3; i++ {
		if pa.nums[i] != pb.nums[i] {
			if pa.nums[i] < pb.nums[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case pa.pre == pb.pre:
		return 0
	case pa.pre == "":
		return 1
	case pb.pre == "":
		return -1
	}
	x, y := strings.Split(pa.pre, "."), strings.Split(pb.pre, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		nx, ex := strconv.Atoi(x[i])
		ny, ey := strconv.Atoi(y[i])
		switch {
		case ex == nil && ey == nil:
			if nx < ny {
				return -1
			}
			return 1
		case ex == nil:
			return -1
		case ey == nil:
			return 1
		}
		return strings.Compare(x[i], y[i])
	}
	switch {
	case len(x) < len(y):
		return -1
	case len(x) > len(y):
		return 1
	}
	return 0
}

type goVersion struct {
	nums [3]int
	pre  string
}

func goSemver(v string) (goVersion, bool) {
	var out goVersion
	if !strings.HasPrefix(v, "v") {
		return out, false
	}
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v, out.pre = v[:i], v[i+1:]
		if out.pre == "" {
			return out, false
		}
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out.nums[i] = n
	}
	return out, true
}

// goModFile is the part of a go.mod the version rows read.
type goModFile struct {
	goDirective string
	require     map[string]string
	replaced    map[string]bool
	excluded    map[string]bool
	// replaces holds every replace of a module path, in file order.
	replaces map[string][]goReplace
}

// goReplace is one replace directive: old is the version on the left
// ("" for every version), to the replacement's path and version ("" for
// a directory).
type goReplace struct {
	old, path, version string
}

// effective returns the replace that applies to a module at the selected
// version (Go modules reference, "replace directive": a replace naming a
// version on the left applies only to that version and takes precedence
// over one without; T104 verification VF, B2).
func (m goModFile) effective(module, version string) (goReplace, bool) {
	var any *goReplace
	for i, r := range m.replaces[module] {
		switch r.old {
		case version:
			return r, true
		case "":
			any = &m.replaces[module][i]
		}
	}
	if any != nil {
		return *any, true
	}
	return goReplace{}, false
}

// release reports a replace by the same module at a release (`m => m vX`
// or `m vOld => m vX`): the build selects that release, whose content the
// checksum database fixes, so it is no substitution (GT-14).
func (r goReplace) release(module string) (string, bool) {
	return r.version, r.path == module && r.version != ""
}

// parseGoMod reads a go.mod's go directive, requirements, replaces and
// excludes (by module path).
func parseGoMod(data string) goModFile {
	m := goModFile{require: map[string]string{}, replaced: map[string]bool{}, excluded: map[string]bool{}, replaces: map[string][]goReplace{}}
	block := ""
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		switch {
		case words[0] == ")":
			block = ""
			continue
		case len(words) == 2 && words[1] == "(":
			block = words[0]
			continue
		case block == "":
			switch words[0] {
			case "go":
				if len(words) == 2 {
					m.goDirective = words[1]
				}
				continue
			case "require", "replace", "exclude", "use":
				m.directive(words[0], words[1:])
			}
			continue
		}
		m.directive(block, words)
	}
	return m
}

func (m *goModFile) directive(kind string, words []string) {
	if len(words) == 0 {
		return
	}
	module := strings.Trim(words[0], "\"")
	switch kind {
	case "require":
		if len(words) >= 2 && strings.HasPrefix(words[1], "v") {
			m.require[module] = words[1]
		}
	case "replace":
		m.replaced[module] = true
		// module [vOld] => path [vNew]
		r := goReplace{}
		rest := words[1:]
		if len(rest) > 0 && rest[0] != "=>" {
			r.old, rest = rest[0], rest[1:]
		}
		if len(rest) < 2 || rest[0] != "=>" {
			// Unreadable: a replace of every version by an unknown target.
			r = goReplace{}
		} else {
			r.path = strings.Trim(rest[1], "\"")
			if len(rest) >= 3 && strings.HasPrefix(rest[2], "v") {
				r.version = rest[2]
			}
		}
		m.replaces[module] = append(m.replaces[module], r)
	case "exclude":
		m.excluded[module] = true
	}
}

// pruned reports a go directive of 1.17 or later (module graph pruning:
// the listed requirement is the selected version, GT-12).
func (m goModFile) pruned() bool {
	parts := strings.SplitN(m.goDirective, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && (major > 1 || major == 1 && minor >= 17)
}

// requirement returns the version of a library module the build of
// file's module selects, and false when the rows cannot know it:
// GT-12 the main module's requirement with module graph pruning; GT-13
// no pruning; GT-14, GT-15 a replace or exclude of the library; GT-21 a
// go.work in the module's directory or above, inside the repository,
// resolved by MVS over its used modules (every one in the repository with
// pruning, no replace or exclude of the library in any of them or in the
// go.work); GT-22 vendor/modules.txt next to the go.mod, a fact only when
// it lists the library at the required version, explicitly, without a
// replacement.
func (p *goPass) requirement(file, modulePath string) (string, bool) {
	if p.librarySupplied(file, modulePath) {
		return "", false
	}
	base, _ := goModuleAt(file, p)
	prefix := ""
	if base != "." {
		prefix = base + "/"
	}
	for dir := base; ; dir = path.Dir(dir) {
		work := "go.work"
		if dir != "." && dir != "/" {
			work = dir + "/go.work"
		}
		if data, ok := p.in.Sources[work]; ok {
			v, ok, _ := p.workspace(work, string(data), base, modulePath)
			// A vendor directory next to the go.work (`go work vendor`):
			// the workspace builds from it, under the same rule as a
			// module's own vendor/ (GT-22; VF A3).
			if vendor, vendored := p.goVendorAt(dir); ok && vendored && !goVendorAgrees(string(vendor), modulePath, v) {
				return "", false
			}
			return v, ok
		}
		if dir == "." || dir == "/" || dir == "" {
			break
		}
	}
	mod := parseGoMod(string(p.in.Sources[prefix+"go.mod"]))
	version, ok := mod.require[modulePath]
	if !ok || !mod.pruned() || mod.excluded[modulePath] {
		return "", false
	}
	if r, ok := mod.effective(modulePath, version); ok {
		if v, ok := r.release(modulePath); ok {
			// The same module at another release: that release is built.
			version = v
		}
	}
	// A replace keeps the required version for the rows; the library code
	// is the replacement's, so every claim of the module rests on EA-2
	// (goPass.substituted, GT-14).
	vendor, vendored := p.in.GoVendor[base]
	if !vendored {
		vendor, vendored = p.in.Sources[prefix+"vendor/modules.txt"]
	}
	if vendored && !goVendorAgrees(string(vendor), modulePath, version) {
		return "", false
	}
	return version, true
}

// substituted reports a module whose build compiles library code the
// repository holds or names in place of the release the API audit read
// (T104 review RG, A4; toolchain rows GT-14, GT-21, GT-22): a vendor
// directory (the go command builds from vendor/ and never checks it
// against go.sum), or a replace of the library in the go.mod, the go.work
// or a used module's go.mod (a local directory, or another module). Every
// claim of such a module rests on library behaviour, so it holds only
// under EA-2: read is "<module>@<release>", the audited release its
// claims read (the required version when admitted, the line's nearest
// read release when inside a line), or "" when no release can be named
// (the version is unknown or outside the audited lines): no record then,
// in either tier.
func (p *goPass) substituted(file, modulePath string) (read string, sub bool) {
	if p.librarySupplied(file, modulePath) {
		// The repository supplies the library itself (VF2 A4): no
		// audited release names its code.
		return "", true
	}
	base, _ := goModuleAt(file, p)
	prefix := ""
	if base != "." {
		prefix = base + "/"
	}
	for dir := base; ; dir = path.Dir(dir) {
		work := "go.work"
		if dir != "." && dir != "/" {
			work = dir + "/go.work"
		}
		if data, ok := p.in.Sources[work]; ok {
			_, _, replaced := p.workspace(work, string(data), base, modulePath)
			if replaced {
				return "", true
			}
			// The workspace's own vendor directory (`go work vendor`,
			// next to the go.work): the go command builds every used
			// module from it without checking it against go.sum, as
			// for a module's vendor/ (GT-21, GT-22 under EA-2; VF A3).
			if _, vendored := p.goVendorAt(dir); !vendored {
				return "", false
			}
			return p.substitutedRead(file, modulePath), true
		}
		if dir == "." || dir == "/" || dir == "" {
			break
		}
	}
	mod := parseGoMod(string(p.in.Sources[prefix+"go.mod"]))
	_, vendored := p.in.GoVendor[base]
	if !vendored {
		_, vendored = p.in.Sources[prefix+"vendor/modules.txt"]
	}
	required, isRequired := mod.require[modulePath]
	r, replaced := mod.effective(modulePath, required)
	if _, release := r.release(modulePath); release {
		replaced = false
	}
	if !replaced && !(vendored && isRequired) {
		return "", false
	}
	return p.substitutedRead(file, modulePath), true
}

// substitutedRead is the release a substituted module's claims read: the
// selected version when admitted or inside a line, "" otherwise.
func (p *goPass) substitutedRead(file, modulePath string) string {
	version, ok := p.requirement(file, modulePath)
	if !ok {
		return ""
	}
	switch status, release := goAdmit(modulePath, version); status {
	case goAdmitted, goInLine:
		return release
	}
	return ""
}

// goVendorAt returns the vendor/modules.txt of a directory (a module's or
// a workspace's): the scanner skips vendor directories, so the index
// passes it in GoVendor; a committed copy among the sources counts too.
func (p *goPass) goVendorAt(dir string) ([]byte, bool) {
	if data, ok := p.in.GoVendor[dir]; ok {
		return data, true
	}
	prefix := ""
	if dir != "." && dir != "" && dir != "/" {
		prefix = dir + "/"
	}
	data, ok := p.in.Sources[prefix+"vendor/modules.txt"]
	return data, ok
}

// goModuleAt is the directory of file's go.mod.
func goModuleAt(file string, p *goPass) (string, string) {
	dir := path.Dir(file)
	for {
		if module := p.modules[dir]; module != "" {
			return dir, module
		}
		if dir == "." {
			return "", ""
		}
		dir = path.Dir(dir)
	}
}

// workspace resolves a library's version in a go.work (GT-21): the
// highest version the used modules require, when every used module is in
// the repository with pruning and neither the go.work nor a used go.mod
// replaces or excludes the library, and file's module is one of them.
func (p *goPass) workspace(work, data, base, modulePath string) (version string, ok, replaced bool) {
	w := parseGoMod(data)
	if w.replaced[modulePath] {
		return "", false, true
	}
	dir := path.Dir(work)
	uses := goWorkUses(data)
	best, member := "", false
	for _, u := range uses {
		if strings.HasPrefix(u, "/") || strings.Contains(u, "\\") {
			return "", false, false
		}
		d := path.Clean(path.Join(dir, u))
		if d == ".." || strings.HasPrefix(d, "../") {
			return "", false, false
		}
		gomod := "go.mod"
		if d != "." {
			gomod = d + "/go.mod"
		}
		data, ok := p.in.Sources[gomod]
		if !ok {
			return "", false, false
		}
		if goSupplies(p.modules[d], modulePath) {
			// A used module carrying the library's path: the workspace
			// builds the library from it (VF2 A4).
			return "", false, true
		}
		m := parseGoMod(string(data))
		if m.replaced[modulePath] {
			return "", false, true
		}
		if !m.pruned() || m.excluded[modulePath] {
			return "", false, false
		}
		if v, ok := m.require[modulePath]; ok && (best == "" || goSemverCompare(v, best) > 0) {
			best = v
		}
		member = member || d == base
	}
	if !member || best == "" {
		return "", false, false
	}
	return best, true, false
}

// goVendorAgrees reports a vendor/modules.txt that lists the library at
// the required version, marked explicit, without a replacement (GT-22).
func goVendorAgrees(data, modulePath, version string) bool {
	lines := strings.Split(data, "\n")
	for i, line := range lines {
		words := strings.Fields(line)
		if len(words) < 3 || words[0] != "#" || words[1] != modulePath {
			continue
		}
		if words[2] != version || len(words) > 3 {
			// Another version, or a replacement ("=> ...").
			return false
		}
		for _, next := range lines[i+1:] {
			next = strings.TrimSpace(next)
			if !strings.HasPrefix(next, "##") {
				break
			}
			if strings.Contains(next, "explicit") {
				return true
			}
		}
		return false
	}
	return false
}

// goAdmitOutside reports a version outside every audited line.
func goAdmitOutside(module, version string) bool {
	status, _ := goAdmit(module, version)
	return status == goOutside
}

// GoAdmission reports how the Go rows admit a selected version of a
// library module: "admitted" (an audited release), "line" (inside an
// audited line, not read: EA-2, with the release it reads) or "outside".
func GoAdmission(module, version string) (status, read string) {
	st, r := goAdmit(module, version)
	switch st {
	case goAdmitted:
		return "admitted", r
	case goInLine:
		return "line", r
	}
	return "outside", r
}

// goWorkUses lists the use directives of a go.work, as written.
func goWorkUses(data string) []string {
	var uses []string
	block := false
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		words := strings.Fields(line)
		switch {
		case len(words) == 0:
		case block && words[0] == ")":
			block = false
		case block:
			uses = append(uses, strings.Trim(words[0], "\""))
		case words[0] == "use" && len(words) == 2 && words[1] == "(":
			block = true
		case words[0] == "use" && len(words) == 2:
			uses = append(uses, strings.Trim(words[1], "\""))
		}
	}
	return uses
}

// goSupplies reports a module path that provides a library's packages
// itself: the library's module path, or a path the library's lies under
// (the go command resolves an import to the module of the build list
// whose path is its longest prefix; T104 verification VF2, A4).
func goSupplies(module, library string) bool {
	return module != "" && (module == library || strings.HasPrefix(library, module+"/"))
}

// goWorkAt returns the go.work that applies to the module at base: the
// nearest one in its directory or above, inside the repository (GT-21).
func (p *goPass) goWorkAt(base string) (work string, data []byte, ok bool) {
	for dir := base; ; dir = path.Dir(dir) {
		work := "go.work"
		if dir != "." && dir != "/" && dir != "" {
			work = dir + "/go.work"
		}
		if data, ok := p.in.Sources[work]; ok {
			return work, data, true
		}
		if dir == "." || dir == "/" || dir == "" {
			return "", nil, false
		}
	}
}

// goLocalDir resolves a replacement or use path relative to dir to a
// directory of the repository: false for a module path, an absolute path
// or a directory outside the repository.
func goLocalDir(dir, target string) (string, bool) {
	if !(strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || target == "." || target == "..") {
		return "", false
	}
	d := path.Clean(path.Join(dir, target))
	if d == ".." || strings.HasPrefix(d, "../") {
		return "", false
	}
	return d, true
}

// goUseDir resolves a go.work use path (a directory, relative to the
// go.work's) to a directory of the repository.
func goUseDir(dir, use string) (string, bool) {
	if strings.HasPrefix(use, "/") || strings.Contains(use, "\\") {
		return "", false
	}
	d := path.Clean(path.Join(dir, use))
	if d == ".." || strings.HasPrefix(d, "../") {
		return "", false
	}
	return d, true
}

// buildModules lists the modules of the repository (their directories)
// whose code the build of the module at base compiles, base included
// (T104 verification VF2, A3): in workspace mode every module the go.work
// uses and every module a replace of the go.work or of a used go.mod
// names by a directory of the repository; otherwise every module a
// replace of the main go.mod names so. A module reached through a
// requirement alone is downloaded (its code is outside the repository).
// Each is a candidate: the pass does not prove that the program imports
// it, so a module listed here counts as part of the build.
func (p *goPass) buildModules(base string) []string {
	seen := map[string]bool{base: true}
	out := []string{base}
	add := func(d string) {
		if !seen[d] && p.modules[d] != "" {
			seen[d] = true
			out = append(out, d)
		}
	}
	replaces := func(dir string, data []byte) {
		m := parseGoMod(string(data))
		for _, list := range m.replaces {
			for _, r := range list {
				if d, ok := goLocalDir(dir, r.path); ok {
					add(d)
				}
			}
		}
	}
	gomod := func(d string) string {
		if d == "." {
			return "go.mod"
		}
		return d + "/go.mod"
	}
	if work, data, ok := p.goWorkAt(base); ok {
		dir := path.Dir(work)
		replaces(dir, data)
		for _, u := range goWorkUses(string(data)) {
			if d, ok := goUseDir(dir, u); ok {
				add(d)
				if mod, ok := p.in.Sources[gomod(d)]; ok {
					replaces(d, mod)
				}
			}
		}
		return out
	}
	if mod, ok := p.in.Sources[gomod(base)]; ok {
		replaces(base, mod)
	}
	return out
}

// librarySupplied reports a library module whose code a module of the
// build supplies (T104 verification VF2, A4; GT-21): the main module, or
// in workspace mode a module the go.work uses, carries the library's path
// (a checkout of the library developed beside the program, a fork named
// like it). The go command then builds that module's code whatever the
// requirements say, so no release the audit read is selected: the
// version is unknown, and the library code is the repository's, which no
// audited release names (no record rests on it).
func (p *goPass) librarySupplied(file, modulePath string) bool {
	base, module := goModuleAt(file, p)
	if goSupplies(module, modulePath) {
		return true
	}
	work, data, ok := p.goWorkAt(base)
	if !ok {
		return false
	}
	for _, u := range goWorkUses(string(data)) {
		if d, ok := goUseDir(path.Dir(work), u); ok && goSupplies(p.modules[d], modulePath) {
			return true
		}
	}
	return false
}
