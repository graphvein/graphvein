package entry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"os"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Cache keeps the output of each pass between index runs (ADR 0006
// Revision 2): a re-index whose pass reads exactly what the previous run
// read replays the records, edges and diagnostics that run stored instead
// of running the pass again. internal/index implements it on the store's
// fact cache.
//
// Load returns the output stored for the pass under key, if any; Save
// stores it, replacing the pass's previous entry. A pass has one entry per
// repository: the key is a digest of everything the pass reads, so an
// entry is reused only when its output would be the same.
type Cache interface {
	Load(pass, key string) ([]byte, bool)
	Save(pass, key string, data []byte)
}

// FileDigest is what a retained file's facts and source are a function
// of, as the index knows it: the file's language and content hash, and
// whether its facts are the extraction of that content (false when the
// file was not parsed: too large, a parse failure or timeout, an
// extraction that failed; such a file holds placeholder facts that a
// later run may replace without the content changing).
type FileDigest struct {
	Language  string
	Hash      string
	Extracted bool
}

// cacheFormat changes when the stored output or the key's layout changes.
const cacheFormat = "entry-cache-1"

// cachedOutput is one pass's stored output.
type cachedOutput struct {
	Nodes       []contract.Node       `json:"nodes"`
	Edges       []contract.Edge       `json:"edges"`
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
}

// tsBlankLanguages are the languages of files whose bytes no TypeScript
// row reads beyond GTS-41's text search (listensUncaught): the code of the
// other language families and the documents, styles, SQL, TOML and shell
// files no row names (the rows read package.json, lockfiles, the
// package manager, compiler and bundler configurations, workflows,
// Dockerfiles, Procfiles and the program's own modules: closed lists 3c to
// 3f and the GTS rows). Their bytes, and those of the Go module files, are
// left out of the TypeScript pass's view (tsView); their paths stay.
var tsBlankLanguages = map[string]bool{"go": true, "python": true, "rust": true, "java": true, "c_sharp": true, "dart": true,
	"html": true, "css": true, "markdown": true, "sql": true, "toml": true, "shell": true}

// tsUncaughtMarkers are the texts listensUncaught searches every source
// for (GTS-41). A source tsView would leave blank that holds one stays in
// the view, so the search reads the same answer.
var tsUncaughtMarkers = [][]byte{[]byte("uncaughtException"), []byte("unhandledRejection"), []byte("UncaughtExceptionCapture")}

// tsView is what the TypeScript pass reads: the TypeScript facts of every
// file (the module resolver and the payloads), the resolver and its
// unread paths, every source path (resolution and existence checks), the
// bytes of every source but those of tsBlankLanguages and the Go module
// files (GTS-41 reads only whether they hold tsUncaughtMarkers) and the
// test rules.
func tsView(in Input) (Input, map[string]bool) {
	sources := make(map[string][]byte, len(in.Sources))
	blank := map[string]bool{}
	for file, src := range in.Sources {
		if d, ok := in.Digests[file]; ok && (tsBlankLanguages[d.Language] || goToolchainFile(file) || path.Base(file) == "go.sum") && !tsHoldsMarker(src) {
			sources[file] = nil
			blank[file] = true
			continue
		}
		sources[file] = src
	}
	return Input{TypeScript: in.TypeScript, Modules: in.Modules, Sources: sources, Tests: in.Tests, Unread: in.Unread,
		Digests: in.Digests, Version: in.Version, Cache: in.Cache, PyEntry: in.PyEntry}, blank
}

func tsHoldsMarker(src []byte) bool {
	for _, m := range tsUncaughtMarkers {
		if bytes.Contains(src, m) {
			return true
		}
	}
	return false
}

// goView is what the Go pass reads: the Go facts, the go.mod, go.work and
// vendor/modules.txt sources (the toolchain and version rows), the
// vendor files next to each go.mod or go.work and the test rules.
func goView(in Input) (Input, map[string]bool) {
	sources := map[string][]byte{}
	for file, src := range in.Sources {
		if goToolchainFile(file) {
			sources[file] = src
		}
	}
	return Input{Go: in.Go, Sources: sources, GoVendor: in.GoVendor, Tests: in.Tests, Digests: in.Digests, Version: in.Version, Cache: in.Cache}, nil
}

func goToolchainFile(file string) bool {
	base := path.Base(file)
	return base == "go.mod" || base == "go.work" || file == "vendor/modules.txt" || strings.HasSuffix(file, "/vendor/modules.txt")
}

// pyReadFile reports a source whose bytes the Python pass reads: Python
// sources (the hash of a registration's span), the project manifests
// (pyproject.toml; setup.py and setup.cfg make a module root) and uv.lock
// (the version rows GPY-22..GPY-31).
func pyReadFile(file string) bool {
	switch path.Base(file) {
	case "pyproject.toml", "uv.lock", "setup.py", "setup.cfg":
		return true
	}
	return strings.HasSuffix(file, ".py") || strings.HasSuffix(file, ".pyi")
}

// pyView is what the Python pass reads: the Python facts of every file
// (the payloads and the module resolver's scopes), the module resolver
// and what it is built from (every source path, the bytes of the
// pyproject.toml files, the unread paths and every directory the scan
// walked: an empty directory is a namespace package), the bytes of the
// sources pyReadFile names and the test rules. The bytes of every other
// source are left out (blank); their paths stay.
func pyView(in Input) (Input, map[string]bool) {
	sources := make(map[string][]byte, len(in.Sources))
	blank := map[string]bool{}
	for file, src := range in.Sources {
		if !pyReadFile(file) {
			sources[file] = nil
			blank[file] = true
			continue
		}
		sources[file] = src
	}
	return Input{Python: in.Python, PyModules: in.PyModules, Sources: sources, Tests: in.Tests, Unread: in.Unread, Dirs: in.Dirs,
		Digests: in.Digests, Version: in.Version, Cache: in.Cache, PyEntry: in.PyEntry}, blank
}

// pyCacheData names the Python pass's own data versions: the entry
// payload, the inferred tier table with its bands, the standing
// assumptions and the fact tier switch, and the audit tables the pass
// reads (members, runtime).
func pyCacheData() []string {
	members := sha256.Sum256([]byte(pyMemberData))
	runtime := sha256.Sum256([]byte(pyRuntimeData))
	return []string{fmt.Sprintf("payload=%d", facts.PyEntryVersion), fmt.Sprintf("inferred=%v", PythonInferred),
		fmt.Sprintf("standing=%v", PythonStanding), fmt.Sprintf("factTier=%v", PythonFactTier()),
		"members=" + hex.EncodeToString(members[:]), "runtime=" + hex.EncodeToString(runtime[:])}
}

// rsView is what the Rust pass reads (docs/contract/claims/entry-rust.md,
// section "Re-index cache"): the Rust facts of every file (the module
// resolver is built from them), the resolver and what it read from disk
// (ResolverKey), the bytes of the Rust sources (registration hashes), the
// manifests, lockfiles and cargo configurations (versions, targets,
// features, runners) and toolchain files, every other source's path
// (blank), and the test rules.
func rsView(in Input) (Input, map[string]bool) {
	sources := make(map[string][]byte, len(in.Sources))
	blank := map[string]bool{}
	for file, src := range in.Sources {
		if d, ok := in.Digests[file]; ok && d.Language == "rust" || rsToolchainFile(file) {
			sources[file] = src
			continue
		}
		sources[file] = nil
		blank[file] = true
	}
	return Input{Rust: in.Rust, RustModules: in.RustModules, ResolverKey: rsViewKey(in), Sources: sources, Tests: in.Tests,
		Digests: in.Digests, Version: in.Version, Cache: in.Cache}, blank
}

// rsViewKey returns the resolver's own inputs for the key (a variable so
// that the cache test can change them).
var rsViewKey = func(in Input) string {
	if in.RustModules == nil {
		return ""
	}
	return in.RustModules.EntryKey()
}

// rsToolchainFile reports a file whose bytes the Rust pass or its
// resolver reads: Cargo.toml, Cargo.lock, a `.cargo/config` or
// `.cargo/config.toml`, `rust-toolchain` or `rust-toolchain.toml`.
func rsToolchainFile(file string) bool {
	switch base := path.Base(file); base {
	case "Cargo.toml", "Cargo.lock", "rust-toolchain", "rust-toolchain.toml":
		return true
	case "config", "config.toml":
		return path.Base(path.Dir(file)) == ".cargo"
	}
	return false
}

// rsCacheData names the Rust pass's own data versions: the entry payload,
// the admitted releases, the API audit table, the tokio-macros releases
// row ECL-A1 reads and the inferred tier table.
func rsCacheData() []string {
	sum := sha256.Sum256([]byte(rsAPIData))
	return []string{fmt.Sprintf("payload=%d", facts.RsEntryVersion), fmt.Sprintf("admitted=%v", rsAdmitted),
		"api=" + hex.EncodeToString(sum[:]), fmt.Sprintf("tokio=%v", rsTokioMacrosRead), fmt.Sprintf("inferred=%v", RustInferred)}
}

// tsCacheData names the TypeScript pass's own data versions: the entry
// payload and the inferred tier table with its bands.
func tsCacheData() []string {
	return []string{fmt.Sprintf("payload=%d", facts.TSEntryVersion), fmt.Sprintf("inferred=%v", TypeScriptInferred),
		fmt.Sprintf("standing=%v", TypeScriptStanding), fmt.Sprintf("factTier=%v", TypeScriptFactTier())}
}

// goCacheData names the Go pass's own data versions: the entry payload
// (carried by the Go facts), the library audit table and the inferred
// tier table with its bands.
func goCacheData() []string {
	sum := sha256.Sum256([]byte(goDepsText))
	return []string{fmt.Sprintf("payload=%d", facts.GoModelsVersion), "deps=" + hex.EncodeToString(sum[:]), fmt.Sprintf("inferred=%v", GoInferred)}
}

// cacheKey returns the digest of everything p reads from view, and false
// when it cannot be computed exactly (no cache then): a test hook is set,
// the build cannot be identified, or the index gave no file digests.
func cacheKey(p pass, view Input, blank map[string]bool) (string, bool) {
	if tagHook != nil || apiHook != nil || tsTrace != nil || pyTrace != nil || view.Digests == nil || view.Version == "" {
		return "", false
	}
	build, ok := buildDigest()
	if !ok {
		return "", false
	}
	h := sha256.New()
	field := func(name string, values ...string) {
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(values))
		for _, v := range values {
			fmt.Fprintf(h, "%d:%s\x00", len(v), v)
		}
	}
	field("format", cacheFormat)
	field("build", build)
	field("version", view.Version)
	field("pass", p.name)
	field("data", p.data()...)
	o := inferredOverride.Load()
	field("switches", fmt.Sprintf("factOnly=%v", factOnly.Load()), "override="+overrideValue(o))
	field("tests", fmt.Sprintf("%#v", view.Tests))
	digestFacts(h, "typescript", view.TypeScript, view.Digests)
	digestFacts(h, "python", view.Python, view.Digests)
	digestFacts(h, "go", view.Go, view.Digests)
	digestFacts(h, "rust", view.Rust, view.Digests)
	field("resolvers", fmt.Sprintf("ts=%v", view.Modules != nil), fmt.Sprintf("py=%v", view.PyModules != nil), fmt.Sprintf("rust=%v", view.RustModules != nil))
	field("resolver key", view.ResolverKey)
	unread := append([]string(nil), view.Unread...)
	sort.Strings(unread)
	field("unread", unread...)
	if view.Dirs != nil {
		dirs := append([]string(nil), view.Dirs...)
		sort.Strings(dirs)
		field("dirs", dirs...)
	}
	files := make([]string, 0, len(view.Sources))
	for file := range view.Sources {
		files = append(files, file)
	}
	sort.Strings(files)
	fmt.Fprintf(h, "sources\x00%d\x00", len(files))
	for _, file := range files {
		switch d, ok := view.Digests[file]; {
		case blank[file]:
			fmt.Fprintf(h, "%s\x00blank\x00", file)
		case ok:
			fmt.Fprintf(h, "%s\x00%s\x00", file, d.Hash)
		default:
			// A source the index gave no digest of: hash its bytes.
			sum := sha256.Sum256(view.Sources[file])
			fmt.Fprintf(h, "%s\x00bytes %x\x00", file, sum)
		}
	}
	dirs := make([]string, 0, len(view.GoVendor))
	for dir := range view.GoVendor {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	fmt.Fprintf(h, "vendor\x00%d\x00", len(dirs))
	for _, dir := range dirs {
		sum := sha256.Sum256(view.GoVendor[dir])
		fmt.Fprintf(h, "%s\x00%x\x00", dir, sum)
	}
	if view.Packages != nil {
		data, err := json.Marshal(view.Packages)
		if err != nil {
			return "", false
		}
		fmt.Fprintf(h, "packages\x00%d\x00", len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

func overrideValue(o *float64) string {
	if o == nil {
		return ""
	}
	return fmt.Sprintf("%v", *o)
}

// digestFacts writes one family's facts map: every path, and the digest
// of each file of the family's languages. The index puts placeholder facts
// (no record) in the TypeScript map for every file of another language, so
// such a file contributes its path only.
func digestFacts(h hash.Hash, family string, files map[string]facts.Facts, digests map[string]FileDigest) {
	paths := make([]string, 0, len(files))
	for file := range files {
		paths = append(paths, file)
	}
	sort.Strings(paths)
	fmt.Fprintf(h, "facts %s\x00%d\x00", family, len(paths))
	for _, file := range paths {
		d := digests[file]
		own := false
		for _, l := range familyLanguages[family] {
			own = own || d.Language == l
		}
		switch {
		case !own:
			fmt.Fprintf(h, "%s\x00-\x00", file)
		default:
			fmt.Fprintf(h, "%s\x00%s %s %v\x00", file, d.Language, d.Hash, d.Extracted)
		}
	}
}

var (
	buildOnce sync.Once
	buildSum  string
)

// buildDigest identifies the running program by the digest of its
// executable, so a pass whose code changed never replays what an earlier
// build stored, whether or not the extractor version was bumped. False
// when the executable cannot be read.
func buildDigest() (string, bool) {
	buildOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			slog.Debug("entry point cache off: executable not found", "error", err)
			return
		}
		f, err := os.Open(exe)
		if err != nil {
			slog.Debug("entry point cache off: executable not readable", "error", err)
			return
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			slog.Debug("entry point cache off: executable not readable", "error", err)
			return
		}
		buildSum = hex.EncodeToString(h.Sum(nil))
	})
	return buildSum, buildSum != ""
}

// loadCached returns the stored output of a pass, false on a miss or an
// entry that does not decode.
func loadCached(c Cache, name, key string) (cachedOutput, bool) {
	data, ok := c.Load(name, key)
	if !ok || len(data) == 0 {
		return cachedOutput{}, false
	}
	var out cachedOutput
	if err := json.Unmarshal(data, &out); err != nil {
		slog.Debug("entry point cache entry unreadable", "pass", name, "error", err)
		return cachedOutput{}, false
	}
	return out, true
}

// saveCached stores a pass's output; an output that does not encode is
// not stored (the next run runs the pass again).
func saveCached(c Cache, name, key string, out cachedOutput) {
	data, err := json.Marshal(out)
	if err != nil {
		slog.Debug("entry point cache entry not stored", "pass", name, "error", err)
		return
	}
	c.Save(name, key, data)
}
