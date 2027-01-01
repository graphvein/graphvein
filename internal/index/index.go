// Package index produces complete contract snapshots from per-file cached facts.
package index

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
	"github.com/graphvein/graphvein/internal/extract/actions"
	"github.com/graphvein/graphvein/internal/extract/angular"
	"github.com/graphvein/graphvein/internal/extract/angularjs"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/clientsnotread"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/effectrpc"
	"github.com/graphvein/graphvein/internal/extract/electron"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/listeners"
	"github.com/graphvein/graphvein/internal/extract/localdeps"
	"github.com/graphvein/graphvein/internal/extract/models/diesel"
	"github.com/graphvein/graphvein/internal/extract/models/drizzle"
	"github.com/graphvein/graphvein/internal/extract/models/gorm"
	"github.com/graphvein/graphvein/internal/extract/models/prisma"
	"github.com/graphvein/graphvein/internal/extract/models/sequelize"
	"github.com/graphvein/graphvein/internal/extract/models/sqlalchemy"
	"github.com/graphvein/graphvein/internal/extract/models/sqlmodel"
	"github.com/graphvein/graphvein/internal/extract/models/supabasetypes"
	"github.com/graphvein/graphvein/internal/extract/models/typeorm"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/extract/openapi"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundgo"
	"github.com/graphvein/graphvein/internal/extract/outboundrs"
	"github.com/graphvein/graphvein/internal/extract/outboundts"
	"github.com/graphvein/graphvein/internal/extract/packages"
	"github.com/graphvein/graphvein/internal/extract/pycalls"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/extract/schema"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/extract/supabase"
	"github.com/graphvein/graphvein/internal/extract/tableaccess"
	"github.com/graphvein/graphvein/internal/extract/tauri"
	"github.com/graphvein/graphvein/internal/extract/testcode"
	"github.com/graphvein/graphvein/internal/extract/trpc"
	"github.com/graphvein/graphvein/internal/lang/besteffort"
	"github.com/graphvein/graphvein/internal/lang/csharp"
	"github.com/graphvein/graphvein/internal/lang/dart"
	langfacts "github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
	"github.com/graphvein/graphvein/internal/lang/java"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/lang/rust"
	"github.com/graphvein/graphvein/internal/lang/template"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/outside"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/precision"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/secretmask"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Version invalidates cached facts when any language or asset semantics change.
const Version = "extractors-73"

func supported(language string) bool {
	return language == "typescript" || language == "tsx" || language == "javascript" || language == "go" || language == "python" || language == "rust" || language == "html" || bestEffort(language)
}

// Reads reports whether the built-in indexer parses files of language
// with a reader of its own. The couldn't-read page (ADR 0089) lists a file
// as "no fact stored" only when its language has no reader; other passes
// (packages, deploy files, OpenAPI specs) may still store facts from it.
func Reads(language string) bool { return supported(language) }

// ReadsPath reports whether a file at p would be parsed by a built-in
// reader judging by its name alone (the scanner's extension rule; a file
// without a known extension is not). The couldn't-read page uses it to
// put a source file that was not read first (row CR-36).
func ReadsPath(p string) bool { return supported(scan.Language(p, nil)) }

// CountsUnresolvedCalls reports whether the built-in reader of language
// counts the calls it could not resolve (the unresolved_calls diagnostic
// and the file node attributes unresolved_calls_external and
// unresolved_calls_unknown). Every file node carries both attributes, so a
// zero means "none" only for these languages.
func CountsUnresolvedCalls(language string) bool {
	switch language {
	case "typescript", "tsx", "javascript", "go", "python", "rust":
		return true
	}
	return false
}

// bestEffort reports the languages of the best-effort tier (T021, ADR 0067)
// that are extracted: their recovered trees claim nothing (row BE-2).
func bestEffort(language string) bool {
	return language == "java" || language == "c_sharp" || language == "dart"
}

// Options records resource bounds and a logical identity shared across checkouts.
type Options struct {
	Repository       string
	Parser           parse.Options
	MaxFileSize      int64
	GeneratedAt      string
	ExtractorVersion string
	// CacheFallback, when set, is a repository whose fact cache is read
	// before Repository's own. A ref run (ADR 0056) reads the main
	// repository's cache this way, so only files that differ from the
	// indexed working tree are parsed; it still writes only its own cache.
	CacheFallback string
	// ConfigRoot, when set, is the directory graphvein.yaml is read from
	// instead of root. A ref run whose commit has no graphvein.yaml uses the
	// working tree's file without adding it to the ref's files.
	ConfigRoot string
	// ShapeDepth, when nonzero, overrides graphvein.yaml index.shape_depth
	// (graphvein index --shape-depth). It must be within
	// routeshape.MinDepth..routeshape.MaxDepthLimit. It changes link
	// output only: no cached syntax depends on it.
	ShapeDepth int
	// Progress, when set, is called on the emitting goroutine as Emit enters
	// each phase and, in the countable phases, after each file. It must
	// return quickly. It never changes the output.
	Progress func(Progress)
	// Unchanged, when set, is asked after the scan whether the run whose
	// record it holds read the same inputs; when it says so, Emit ends with
	// ErrUnchanged and writes nothing.
	Unchanged func(now Inputs, files []scan.File) bool
}

// Emit's phases, in order. Linking runs until Emit returns, so it also
// covers saving the fact cache and writing the snapshot.
const (
	PhaseScanning = "scanning"
	PhaseCache    = "cache"
	PhaseParsing  = "parsing"
	PhaseLinking  = "linking"
)

// Progress is one report from Emit. Done and Total are both counted by the
// run itself, in files, and only when Counted is true (the cache and
// parsing phases); every other phase has no known total, and a consumer
// must not invent one (ADR 0052).
type Progress struct {
	Phase       string
	Done, Total int
	Counted     bool
}

// Summary distinguishes parser work from snapshot size and exposes phase timings.
type Summary struct {
	Languages                                                 map[string]int
	Files, Nodes, Edges, Diagnostics, Parsed, Reused, Dropped int
	Scan, Parse, Total                                        time.Duration
	// OpenAPI measures the link-time spec pass, including discovery and parsing.
	OpenAPI time.Duration
	// Schema measures the link-time migration pass (ADR 0047).
	Schema time.Duration
	// ShapeDepth is the call-following depth limit the run's route shape
	// extractors used (routeshape rows SM-21, SM-23): Options.ShapeDepth
	// when set, else graphvein.yaml index.shape_depth, else the default.
	// The extractors store it on every shape they write.
	ShapeDepth int
	// ParseFailed counts the files this run could not parse (parse_failed
	// diagnostics), after the serial retry; ParseTimedOut is those of them
	// whose parse ran past its deadline even when retried alone. Retried
	// counts the files the serial retry parsed again, Recovered those it
	// read (T074).
	ParseFailed, ParseTimedOut, Retried, Recovered int
	// Settings are the graphvein.yaml index inputs the run read, from the
	// same bytes as its configuration, with ShapeDepth as the shape depth
	// (ADR 0088, row ST-41). The run stores their record with its row.
	Settings config.IndexInputs
	// LeftOut are the folders outside test code left out because of their
	// name, NotChecked the names met while Git did not answer (ADR 0144).
	LeftOut    []scan.LeftOutFolder
	NotChecked []string
	// IncludedEmpty are folders .graphveinignore includes in which Git tracks
	// no file.
	IncludedEmpty []string
	// Inputs is what the run read, for the next run's Options.Unchanged. nil
	// when a run with the same inputs may read more: a file could not be
	// parsed, or a time limit cut a pass short.
	Inputs *Inputs
}

// unparsedFiles are the files with a diagnostic that says the index did not
// parse or extract them.
func unparsedFiles(diagnostics []contract.Diagnostic) map[string]bool {
	out := map[string]bool{}
	for _, d := range diagnostics {
		switch d.Code {
		case "file_too_large", "parse_failed", "extract_failed":
			out[d.File] = true
		}
	}
	return out
}

// Emit replays cache entries and relinks them into the unchanged v1 transport.
func Emit(ctx context.Context, root string, s store.Store, output io.Writer, options Options) (summary Summary, err error) {
	return emit(ctx, root, s, output, options, extractFile)
}

// The extractor argument permits fault injection in tests without a runtime switch.
func emit(ctx context.Context, root string, s store.Store, output io.Writer, options Options, extract func(string, []byte, *parse.Node, string) (typescript.Facts, error)) (summary Summary, err error) {
	return emitWithPipeline(ctx, root, s, output, options, extract, parse.Consume)
}

func emitWithPipeline(ctx context.Context, root string, s store.Store, output io.Writer, options Options, extract func(string, []byte, *parse.Node, string) (typescript.Facts, error), pipeline func(context.Context, []parse.Job, parse.Options, func(int, parse.Result)) error) (summary Summary, err error) {
	started := time.Now()
	configRoot := root
	if options.ConfigRoot != "" {
		configRoot = options.ConfigRoot
	}
	// Read before the configuration: a change between the two reads leaves
	// the older text in the record, so the next run reads everything again.
	configText := configDigest(configRoot)
	beside := outside.Record(root)
	defer beside.Stop()
	settled := true
	parseAll := pipeline
	pipeline = func(ctx context.Context, jobs []parse.Job, o parse.Options, consume func(int, parse.Result)) error {
		return parseAll(ctx, jobs, o, func(i int, r parse.Result) {
			settled = settled && r.Err == nil
			consume(i, r)
		})
	}
	cfg, inputs, err := config.LoadIndexInputs(configRoot)
	if err != nil {
		return summary, err
	}
	summary.Languages = map[string]int{}
	summary.ShapeDepth = cfg.Index.ShapeDepth
	if options.ShapeDepth != 0 {
		if !routeshape.ValidDepth(options.ShapeDepth) {
			return summary, fmt.Errorf("shape depth %d is outside %d..%d", options.ShapeDepth, routeshape.MinDepth, routeshape.MaxDepthLimit)
		}
		summary.ShapeDepth = options.ShapeDepth
	}
	summary.Settings = inputs.WithShapeDepth(summary.ShapeDepth)
	if options.Repository == "" {
		return summary, fmt.Errorf("repository identifier is required")
	}
	if options.MaxFileSize <= 0 {
		options.MaxFileSize = 2 << 20
	}
	if options.ExtractorVersion == "" {
		options.ExtractorVersion = Version
	}
	version := fmt.Sprintf("%s/max=%d", options.ExtractorVersion, options.MaxFileSize)
	report := func(p Progress) {
		if options.Progress != nil {
			options.Progress(p)
		}
	}
	report(Progress{Phase: PhaseScanning})
	profileBoundary("scan")
	scanned, err := scan.Walk(ctx, root)
	summary.Scan = time.Since(started)
	if err != nil {
		return summary, err
	}
	summary.NotChecked, summary.IncludedEmpty = scanned.NotChecked, scanned.AddsNothing
	for _, f := range scanned.LeftOut {
		if testscope.ClassifyFolder(f.Path, cfg.Tests) != testscope.Test {
			summary.LeftOut = append(summary.LeftOut, f)
		}
	}
	now := newInputs(configText, summary.ShapeDepth, version, scanned)
	if options.Unchanged != nil && options.Unchanged(now, scanned.Files) {
		summary.Files = len(scanned.Files)
		summary.Total = time.Since(started)
		if options.CacheFallback == "" {
			// An older index has no ranges, or those of older rules.
			if before, err := keptRanges(ctx, s, options.Repository); err == nil && before == nil {
				keepHiddenRanges(ctx, s, options.Repository, scanned.Files)
			}
		}
		return summary, ErrUnchanged
	}
	facts := map[string]typescript.Facts{}
	templates := map[string]template.Facts{}
	templateSyntax := map[string]typescript.TemplateSyntax{}
	declarations := map[string]typescript.DeclarationSyntax{}
	injections := map[string]typescript.InjectionSyntax{}
	routers := map[string]typescript.RouterSyntax{}
	modelPayloads := map[string]*typescript.ModelSyntax{}
	diagnostics := scanned.Diagnostics
	fresh := map[string]bool{}
	// replayed marks the files whose facts came from the fact cache, servedBy
	// the repository whose cache it was; a staged file is its own's.
	replayed := map[string]bool{}
	servedBy := map[string]string{}
	// deferred maps a replayed file whose entry point payload was left out
	// of its facts (splitMark) to the repository whose fact cache holds it.
	deferred := map[string]string{}
	dropped := map[string]contract.Diagnostic{}
	drop := func(file string, record any, err error) {
		if _, exists := dropped[file]; !exists {
			dropped[file] = contract.Diagnostic{Type: "diagnostic", File: file, Severity: "error", Code: "extract_invalid_record", Message: fmt.Sprintf("%s: %s: %s", file, recordLabel(record), boundedText(err.Error()))}
			summary.Dropped++
		}
		delete(facts, file)
	}
	var jobs []parse.Job
	var pending []int
	// Rust files row RS-F4 may read (rust.PatternAttributes), and their
	// indexes in scanned.Files.
	var rustRecoveries []*rust.Recovery
	var rustRecovered []int
	report(Progress{Phase: PhaseCache, Total: len(scanned.Files), Counted: true})
	// Cached entries are read in file order on this goroutine and decoded
	// on a few others (decodeCached is pure), then applied in file order,
	// so the run's state is what one goroutine reading and decoding each
	// file in turn would make. At most cacheWindow entries wait to be
	// decoded at a time, so the raw bytes never all sit in memory at once.
	lookups := make([]*cacheLookup, len(scanned.Files))
	decoder := newCacheDecoder()
	defer decoder.stop()
	for i, f := range scanned.Files {
		if i > 0 {
			report(Progress{Phase: PhaseCache, Done: i, Total: len(scanned.Files), Counted: true})
		}
		summary.Files++
		summary.Languages[f.Record.Language]++
		facts[f.Record.Path] = typescript.Facts{Exports: map[string]string{}}
		if !supported(f.Record.Language) {
			continue
		}
		if f.Record.Size > options.MaxFileSize {
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "warning", Code: "file_too_large", Message: fmt.Sprintf("the file is larger than %d bytes, the limit for reading a file", options.MaxFileSize)})
			if isTypeScript(f.Record.Language) {
				facts[f.Record.Path] = typescript.NotParsed()
			}
			continue
		}
		var data []byte
		var e error
		from := options.CacheFallback
		if options.CacheFallback != "" {
			data, e = s.FactCache(ctx, options.CacheFallback, f.Record.Path, f.Record.ContentHash, version)
		}
		if e == nil && len(data) == 0 {
			from = options.Repository
			data, e = s.FactCache(ctx, options.Repository, f.Record.Path, f.Record.ContentHash, version)
		}
		if e != nil {
			return summary, fmt.Errorf("reading fact cache for %s: %w", f.Record.Path, e)
		}
		lookups[i] = decoder.decode(f, data, from)
	}
	for i, f := range scanned.Files {
		lookup := lookups[i]
		if lookup == nil {
			continue
		}
		lookups[i] = nil
		decoded := lookup.wait()
		reused := false
		switch {
		case decoded.template != nil:
			templates[f.Record.Path] = *decoded.template
			reused = true
		case decoded.payload != nil:
			payload := decoded.payload
			facts[f.Record.Path] = payload.Facts
			templateSyntax[f.Record.Path] = *payload.TemplateSyntax
			declarations[f.Record.Path] = *payload.Declarations
			injections[f.Record.Path] = *payload.Injections
			routers[f.Record.Path] = *payload.Router
			if payload.Models != nil {
				modelPayloads[f.Record.Path] = payload.Models
			}
			reused = true
		case decoded.invalid != nil:
			// Preserve per-file rejection of malformed graph records even
			// when additive syntax fields require a cache miss.
			drop(f.Record.Path, decoded.record, decoded.invalid)
			continue
		case decoded.facts != nil:
			facts[f.Record.Path] = *decoded.facts
			reused = true
		}
		if reused && decoded.deferred {
			deferred[f.Record.Path] = lookup.servedBy
		}
		if reused {
			replayed[f.Record.Path] = true
			servedBy[f.Record.Path] = lookup.servedBy
			summary.Reused++
			profileCacheHit(f.Record.Path)
			continue
		}
		pending = append(pending, i)
		language := f.Record.Language
		if language == "html" {
			language = "angular"
		}
		jobs = append(jobs, parse.Job{Language: language, Source: f.Source})
	}
	report(Progress{Phase: PhaseCache, Done: len(scanned.Files), Total: len(scanned.Files), Counted: true})
	profileBoundary("parse+extract")
	parseStarted := time.Now()
	report(Progress{Phase: PhaseParsing, Total: len(jobs), Counted: true})
	// staged marks the parsed files whose facts wait in the fact cache
	// under the staging version (staging.go) until they are read back.
	staged := map[string]bool{}
	// stagedPayloads marks the staged files whose entry point payload was
	// left out of their facts when they were read back (entryCache.restore
	// reads it from the staged row).
	stagedPayloads := map[string]bool{}
	var st *stager
	if stageFacts && len(jobs) > 0 {
		st = newStager(ctx, s, options.Repository, stagedVersion(version))
		defer st.finish()
	}
	// stage hands a parsed file's cache entry to the stager and drops it
	// from memory. A TypeScript file with an inline template that
	// captureInline still parses, and a Rust file row RS-F4 may read again,
	// change after their callback and stay in memory, as before.
	stage := func(f scan.File) {
		if st == nil {
			return
		}
		p := f.Record.Path
		var value any
		switch {
		case f.Record.Language == "html":
			value = templates[p]
			delete(templates, p)
		case isTypeScript(f.Record.Language):
			syntax := templateSyntax[p]
			for _, in := range syntax.Inline {
				if in.Reason == "" {
					return
				}
			}
			d := declarations[p]
			injection := injections[p]
			router := routers[p]
			value = typescript.CachedFacts{Facts: facts[p], TemplateSyntax: &syntax, Declarations: &d, Injections: &injection, Router: &router, Models: modelPayloads[p]}
			delete(templateSyntax, p)
			delete(declarations, p)
			delete(injections, p)
			delete(routers, p)
			delete(modelPayloads, p)
			delete(facts, p)
		default:
			value = facts[p]
			delete(facts, p)
		}
		staged[p] = true
		servedBy[p] = options.Repository
		st.stage(p, f.Record.ContentHash, f.Source, value)
	}
	paths := make([]string, len(scanned.Files))
	for i, f := range scanned.Files {
		paths[i] = f.Record.Path
	}
	electronTrees := electron.NewTrees(paths, func(i int) []byte { return scanned.Files[i].Source })
	if len(jobs) > 0 {
		e := pipeline(ctx, jobs, options.Parser, func(i int, result parse.Result) {
			f := scanned.Files[pending[i]]
			summary.Parsed++
			defer report(Progress{Phase: PhaseParsing, Done: summary.Parsed, Total: len(jobs), Counted: true})
			if result.Retried {
				summary.Retried++
				if result.Err == nil {
					summary.Recovered++
				}
			}
			if result.Err != nil {
				message := fmt.Sprintf("parsing %s: %v", f.Record.Path, result.Err)
				summary.ParseFailed++
				var timeout *parse.TimeoutError
				if errors.As(result.Err, &timeout) {
					summary.ParseTimedOut++
					if result.Retried {
						message += fmt.Sprintf(" (also when parsed again alone with a %s deadline)", timeout.Deadline)
					}
				}
				diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "error", Code: "parse_failed", Message: message})
				if isTypeScript(f.Record.Language) {
					facts[f.Record.Path] = typescript.NotParsed()
				}
				return
			}
			electronTrees.Add(f.Record.Path, f.Record.Language, result.Root)
			if f.Record.Language == "html" {
				captured, e := captureHTML(f.Source, result.Root)
				if e != nil {
					diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "error", Code: "extract_failed", Message: e.Error()})
					return
				}
				templates[f.Record.Path] = captured
				fresh[f.Record.Path] = true
				stage(f)
				return
			}
			extracted, e := safeExtract(extract, f.Record.Path, f.Source, result.Root, f.Record.Language)
			if e != nil {
				diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "error", Code: "extract_failed", Message: e.Error()})
				if isTypeScript(f.Record.Language) {
					facts[f.Record.Path] = typescript.NotParsed()
				}
				return
			}
			if f.Record.Language == "go" && f.LoneCR {
				// Row GS-F3: the text Graphvein parsed is not the text Go reads.
				extracted = golang.RefuseLoneCR(extracted)
			}
			recovering := false
			if f.Record.Language == "rust" && (f.LoneCR || result.SyntaxError) {
				// Rows RS-F2, RS-F3: a file tree-sitter recovered, or whose
				// text Rust reads differently, claims nothing beyond its file.
				extracted = rust.Refuse(extracted, f.LoneCR)
				if !f.LoneCR {
					// Row RS-F4 may still read it, after this pass.
					if rec := rust.PatternAttributes(result.Root, f.Source); rec != nil {
						rustRecoveries = append(rustRecoveries, rec)
						rustRecovered = append(rustRecovered, pending[i])
						recovering = true
					}
				}
			}
			if result.SyntaxError {
				extracted.Diagnostics = append(extracted.Diagnostics, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "warning", Code: "syntax_error", Message: "Graphvein can't read some of this file's syntax yet"})
				if isTypeScript(f.Record.Language) {
					// Row TS-F2 (O-S3-1 (a)): nothing beyond the file node.
					extracted = typescript.RefuseSyntaxError(extracted)
					// Row PW-10: a hidden missing token may hide a write.
					typescript.RefuseRecoveredParameters(extracted.Routes)
				}
				if f.Record.Language == "python" {
					// Row PS-F2 of docs/lang/python-structure.md.
					extracted = python.RefuseSyntaxError(extracted, f.Record.Path)
				}
				if bestEffort(f.Record.Language) {
					// Row BE-2: the parser also reports MISSING tokens the
					// detached tree cannot show.
					extracted = besteffort.Refuse(extracted, refusedScope(f.Record.Language, f.Source))
				}
			}
			facts[f.Record.Path] = extracted
			if isTypeScript(f.Record.Language) {
				captured, e := captureTypeScript(result.Root, extracted.Nodes)
				if e != nil {
					// Metadata capture must not invalidate successfully extracted host facts.
					diagnostics = append(diagnostics, syntaxCaptureDiagnostic(f.Record.Path, e))
					return
				}
				templateSyntax[f.Record.Path] = captured
				declarationSyntax, e := captureDeclarationSyntax(result.Root, extracted, captured)
				if e != nil {
					diagnostics = append(diagnostics, syntaxCaptureDiagnostic(f.Record.Path, e))
					return
				}
				declarations[f.Record.Path] = declarationSyntax
				injectionSyntax, e := captureInjectionSyntax(result.Root, extracted)
				if e != nil {
					diagnostics = append(diagnostics, syntaxCaptureDiagnostic(f.Record.Path, e))
					return
				}
				injections[f.Record.Path] = injectionSyntax
				routerSyntax, e := captureRouterSyntax(result.Root, extracted, declarationSyntax)
				if e != nil {
					diagnostics = append(diagnostics, syntaxCaptureDiagnostic(f.Record.Path, e))
					return
				}
				routers[f.Record.Path] = routerSyntax
				modelSyntax, e := captureModelSyntax(f.Record.Path, result.Root, extracted)
				if e != nil {
					// One file's model capture failure keeps its other facts
					// and every other file; the file is not cached, so the
					// next run tries again.
					diagnostics = append(diagnostics, modelCaptureDiagnostic(f.Record.Path, e))
					return
				}
				if modelSyntax != nil {
					modelPayloads[f.Record.Path] = modelSyntax
				}
			}
			fresh[f.Record.Path] = true
			if !recovering {
				stage(f)
			}
		})
		if e != nil {
			return summary, e
		}
	}
	if st != nil {
		if e := st.finish(); e != nil {
			return summary, e
		}
	}
	// Row RS-F4: Rust files whose only syntax errors are attributes on
	// struct pattern fields are parsed again with those attributes blanked,
	// after every first tree is released; a file the checks pass replaces
	// its RS-F2 refusal with the facts of the clean tree.
	if e := rust.Recover(ctx, rustRecoveries, func(ctx context.Context, jobs []parse.Job, consume func(int, parse.Result)) error {
		return pipeline(ctx, jobs, options.Parser, consume)
	}, func(i int, root *parse.Node) {
		f := scanned.Files[rustRecovered[i]]
		extracted, e := safeExtract(extract, f.Record.Path, f.Source, root, f.Record.Language)
		if e != nil {
			// The RS-F2 facts stay; the failure is the file's own.
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "error", Code: "extract_failed", Message: e.Error()})
			return
		}
		facts[f.Record.Path] = extracted
	}); e != nil {
		return summary, e
	}
	// All host roots have been released and workers joined before any guest
	// parse. Only byte ranges and ordinary facts cross this phase boundary.
	if e := captureInline(ctx, scanned.Files, templateSyntax, fresh, options.Parser, pipeline); e != nil {
		return summary, e
	}
	// The parsers are closed: the staged files' facts are read back, in
	// file order, and decoded on a few goroutines, as the cache phase does.
	if len(staged) > 0 {
		reload := make([]*cacheLookup, len(scanned.Files))
		for i, f := range scanned.Files {
			if !staged[f.Record.Path] {
				continue
			}
			data, e := s.FactCache(ctx, options.Repository, f.Record.Path, f.Record.ContentHash, stagedVersion(version))
			if e != nil {
				return summary, fmt.Errorf("reading staged facts for %s: %w", f.Record.Path, e)
			}
			reload[i] = decoder.decodeWith(f, data, options.Repository, decodeStaged)
		}
		for i, f := range scanned.Files {
			lookup := reload[i]
			if lookup == nil {
				continue
			}
			reload[i] = nil
			decoded := lookup.wait()
			switch {
			case decoded.invalid != nil:
				return summary, decoded.invalid
			case decoded.template != nil:
				templates[f.Record.Path] = *decoded.template
			case decoded.payload != nil:
				payload := decoded.payload
				facts[f.Record.Path] = payload.Facts
				templateSyntax[f.Record.Path] = *payload.TemplateSyntax
				declarations[f.Record.Path] = *payload.Declarations
				injections[f.Record.Path] = *payload.Injections
				routers[f.Record.Path] = *payload.Router
				if payload.Models != nil {
					modelPayloads[f.Record.Path] = payload.Models
				}
			case decoded.facts != nil:
				facts[f.Record.Path] = *decoded.facts
			}
			if decoded.deferred {
				deferred[f.Record.Path] = options.Repository
				stagedPayloads[f.Record.Path] = true
			}
		}
	}
	profileBoundary("local-validation")
	summary.Parse = time.Since(parseStarted)
	report(Progress{Phase: PhaseLinking})
	type rejection struct {
		record any
		err    error
	}
	rejections := make([]rejection, len(scanned.Files))
	eachFile := inParallel
	if profilingReplays() {
		eachFile = inSequence // the profile measures one file at a time
	}
	eachFile(len(scanned.Files), 8, func(i int) {
		f := scanned.Files[i]
		finish := profileReplayValidation(f.Record.Path)
		rejections[i].record, rejections[i].err = validateLocal(f, facts[f.Record.Path])
		if finish != nil {
			finish()
		}
	})
	for i, f := range scanned.Files {
		if r := rejections[i]; r.err != nil {
			drop(f.Record.Path, r.record, r.err)
		}
	}
	// A file of a precise language whose structure claims nothing gets the
	// default label before its file node is built (ADR 0068, T020 S1L).
	for i := range scanned.Files {
		f := &scanned.Files[i]
		_, bad := dropped[f.Record.Path]
		if refusedStructure(*f, facts[f.Record.Path], bad) {
			f.Record.Precision = string(precision.BestEffort)
		}
	}
	profileBoundary("link")
	var external []contract.Node
	var edges []contract.Edge
	var linkedDiagnostics []contract.Diagnostic
	var angularAttributes map[string]map[string]any
	var clientsNotRead map[string][]clientsnotread.Record
	var unlistedRoutes map[string]routes.Unlisted
	var baseClassAddresses map[string][]any
	var roleSigns map[string]map[string]any
	var entryPointTables map[string][]effectrpc.Table
	var secretFiles map[string]secretplaces.File
	var tableAccessAttributes map[string]map[string]any
	// linkedValid reports that the last link pass found every linked node
	// and edge valid.
	linkedValid := false
	// records masks the credentials of the source in every record (ADR
	// 0122), once all links are made.
	var records *secretmask.Records
	fileNodes := map[string]contract.Node{}
	scannedPaths := map[string]bool{}
	for _, f := range scanned.Files {
		scannedPaths[f.Record.Path] = true
	}
	// The entry point passes' cache (ADR 0006 Revision 1) keys each pass
	// on the digests of the files it reads: a file's facts are the
	// extraction of its content when they were parsed now or replayed.
	digests := make(map[string]entry.FileDigest, len(scanned.Files))
	retained := make(map[string][]byte, len(scanned.Files))
	for _, f := range scanned.Files {
		retained[f.Record.Path] = f.Source
		digests[f.Record.Path] = entry.FileDigest{Language: f.Record.Language, Hash: f.Record.ContentHash,
			Extracted: fresh[f.Record.Path] || replayed[f.Record.Path]}
	}
	linkCache := &entryCache{ctx: ctx, store: s, repository: options.Repository, fallback: options.CacheFallback, version: version,
		deferred: deferred, staged: stagedPayloads, hashes: digests, sources: retained}
	released := &routeSyntax{cache: linkCache, servedBy: servedBy, staged: staged, files: map[string]bool{}}
	// SvelteKit's configuration files are read once for every link pass
	// (rows SK-1..SK-6 of docs/lang/typescript-sveltekit.md).
	svelteKit, err := readSvelteKit(ctx, scanned.Files, dropped, options.Parser, pipeline, linkCache)
	if err != nil {
		return summary, err
	}
	// The bundler configurations of the workspace packages (rows WS-1 and
	// WS-2 of docs/lang/typescript-structure.md) likewise.
	buildConfigs, err := readBuildConfigs(ctx, scanned.Files, dropped, options.Parser, pipeline, linkCache)
	if err != nil {
		return summary, err
	}
	for {
		// A repeated pass (a file was dropped) reads the route syntax again.
		if err := released.reload(facts); err != nil {
			return summary, err
		}

		tsFiles := map[string]typescript.Facts{}
		goFiles := map[string]typescript.Facts{}
		pyFiles := map[string]typescript.Facts{}
		rsFiles := map[string]typescript.Facts{}
		javaFiles := map[string]typescript.Facts{}
		csFiles := map[string]typescript.Facts{}
		dartFiles := map[string]typescript.Facts{}
		sources := map[string][]byte{}
		for _, f := range scanned.Files {
			if _, bad := dropped[f.Record.Path]; bad {
				continue
			}
			sources[f.Record.Path] = f.Source
			// TS relative imports may point at visible, file-level assets such as JSON.
			tsFiles[f.Record.Path] = typescript.Facts{Exports: map[string]string{}}
			switch f.Record.Language {
			case "go":
				goFiles[f.Record.Path] = facts[f.Record.Path]
			case "python":
				pyFiles[f.Record.Path] = facts[f.Record.Path]
			case "rust":
				rsFiles[f.Record.Path] = facts[f.Record.Path]
			case "java":
				javaFiles[f.Record.Path] = facts[f.Record.Path]
			case "c_sharp":
				csFiles[f.Record.Path] = facts[f.Record.Path]
			case "dart":
				dartFiles[f.Record.Path] = facts[f.Record.Path]
			case "typescript", "tsx", "javascript":
				tsFiles[f.Record.Path] = facts[f.Record.Path]
			}
		}
		// A dropped file is on disk but unread, as the scanner's skipped
		// entries: a require that Node would resolve to one of them before
		// a scanned file gives no value (row CJ-U1).
		unreadPaths := append([]string(nil), scanned.Skipped...)
		for file := range dropped {
			unreadPaths = append(unreadPaths, file)
		}
		moduleResolver := typescript.NewModuleResolver(tsFiles, sources, typescript.WithSvelteKit(svelteKit, unreadPaths), typescript.WithBuildConfigs(buildConfigs)).WithUnread(unreadPaths)
		external, edges, linkedDiagnostics = typescript.LinkWithResolver(tsFiles, moduleResolver)
		// The files that the repository itself shows to be test code, before any
		// pass asks whether one is.
		var testFiles []testcode.File
		testNodes, _, testDiagnostics := linkGuarded("test code", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			testFiles = testcode.Find(testcode.Input{Sources: sources, Edges: edges, Go: goFiles, GoModules: golang.ModulePaths(sources), Tests: cfg.Tests})
			if n, ok := testcode.Node(testFiles); ok {
				return []contract.Node{n}, nil, nil
			}
			return nil, nil, nil
		})
		tests := cfg.Tests.WithFiles(testcode.Paths(testFiles))
		external = append(external, testNodes...)
		linkedDiagnostics = append(linkedDiagnostics, testDiagnostics...)
		// The places of passwords, tokens and private keys (ADR 0142): name,
		// form and line, never a value. Read anew from the retained sources
		// on every link pass, so nothing of it is cached. It needs nothing
		// else and gives nothing to another pass, so it runs beside the first
		// ones; no pass changes sources.
		var secretDiagnostics []contract.Diagnostic
		secretsRead := make(chan struct{})
		go func() {
			defer close(secretsRead)
			secretFiles, secretDiagnostics = secretplaces.Link(sources, tests, cfg.Docs)
		}()
		routeNodes, routeEdges, routeDiagnostics := routes.LinkWithResolver(tsFiles, moduleResolver, tests)
		external = append(external, routeNodes...)
		edges = append(edges, routeEdges...)
		linkedDiagnostics = append(linkedDiagnostics, routeDiagnostics...)
		// Next.js route handlers and Pages Router API files (ADR 0077) join
		// before any HTTP consumer reads the node list.
		nextNodes, nextEdges, nextDiagnostics := routes.LinkNext(tsFiles, moduleResolver, sources, tests)
		// Express and Pages Router API request and response shape (T029
		// SH-E) attaches to the route nodes before anything reads them.
		linkedDiagnostics = append(linkedDiagnostics, routes.LinkShapes(routeNodes, tsFiles, moduleResolver, summary.ShapeDepth, tests)...)
		linkedDiagnostics = append(linkedDiagnostics, routes.LinkShapes(nextNodes, tsFiles, moduleResolver, summary.ShapeDepth, tests)...)
		external = append(external, nextNodes...)
		edges = append(edges, nextEdges...)
		linkedDiagnostics = append(linkedDiagnostics, nextDiagnostics...)
		// The routes of Effect servers (ADR 0153).
		effectRoutes, effectRouteEdges, effectRouteDiagnostics := linkGuarded("Effect routes", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return effectrpc.Routes(effectrpc.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests, Routes: nextNodes})
		})
		external = append(external, effectRoutes...)
		edges = append(edges, effectRouteEdges...)
		linkedDiagnostics = append(linkedDiagnostics, effectRouteDiagnostics...)
		vendorFiles := goVendorFiles(root, sources)
		goExternal, goEdges, goDiagnostics := golang.Link(goFiles, golang.ModulePaths(sources), golang.Repository{Unread: unreadPaths, Sources: sources, Vendor: vendorFiles})
		// Go routes (ADR 0076) read the cached router payload and go.mod.
		var goRouteForms map[string]map[string]int
		goRoutes, goRouteEdges, goRouteDiagnostics := linkGuarded("Go routes", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			nodes, edges, diagnostics, forms := routes.LinkGoCounted(goFiles, sources, vendorFiles, summary.ShapeDepth, tests)
			goRouteForms = forms
			return nodes, edges, diagnostics
		})
		goExternal = append(goExternal, goRoutes...)
		goEdges = append(goEdges, goRouteEdges...)
		goDiagnostics = append(goDiagnostics, goRouteDiagnostics...)
		pythonResolver := python.NewModuleResolver(pyFiles, sources).WithSkipped(unreadPaths).WithDirectories(scanned.Dirs)
		pyExternal, pyEdges, pyDiagnostics := python.LinkWithResolver(pyFiles, pythonResolver)
		pyRoutes, pyRouteEdges, pyRouteDiagnostics := routes.LinkFastAPI(pyFiles, sources, pythonResolver, summary.ShapeDepth, tests)
		pyExternal = append(pyExternal, pyRoutes...)
		pyEdges = append(pyEdges, pyRouteEdges...)
		pyDiagnostics = append(pyDiagnostics, pyRouteDiagnostics...)
		// T109 Revisions 5 and 6: a package with no workspace manifest
		// above it owns its lockfile only when the indexed root is a
		// repository root (a `.git` directory; a submodule's `.git` file
		// is not), and cargo configurations are read from disk whatever
		// the ignore rules (for this check only).
		gitInfo, gitErr := outside.Lstat(root, ".git")
		rustResolver := rust.NewModuleResolver(rsFiles, sources).WithRepositoryRoot(gitErr == nil && gitInfo.IsDir())
		for _, dir := range rust.CargoConfigDirs(sources) {
			for _, name := range []string{"config", "config.toml"} {
				file := path.Join(dir, ".cargo", name)
				if _, err := outside.Lstat(root, file); err != nil {
					continue
				}
				content, err := outside.ReadFile(root, file)
				rustResolver.WithCargoConfig(dir, string(content), err == nil)
			}
		}
		rsExternal, rsEdges, rsDiagnostics := rust.LinkWithResolver(rsFiles, rustResolver)
		rsDiagnostics = append(rsDiagnostics, labelUnrooted(scanned.Files, rsFiles, rustResolver)...)
		rsRoutes, rsRouteEdges, rsRouteDiagnostics := routes.LinkAxumShapes(rsFiles, rustResolver, sources, summary.ShapeDepth, tests)
		rsExternal = append(rsExternal, rsRoutes...)
		rsEdges = append(rsEdges, rsRouteEdges...)
		rsDiagnostics = append(rsDiagnostics, rsRouteDiagnostics...)
		external = append(append(external, goExternal...), pyExternal...)
		external = append(external, rsExternal...)
		// Service identity facts (ADR 0107, docs/extract/service-identity.md):
		// Compose environments after Compose's precedence, env files
		// (local ones read from the working tree, never stored), Dockerfile
		// ENV, Kubernetes manifests and Helm charts, reduced to what the
		// secret classifier keeps. Cached in the shared re-index cache.
		identityNodes, identityDiagnostics := identity.Link(identity.Input{Sources: sources, Local: localEnvReader(root, sources), Cache: linkCache, Version: version})
		linkedDiagnostics = append(linkedDiagnostics, identityDiagnostics...)
		// Java (T021, best effort) links imports; the annotated Spring MVC
		// controllers become routes (ADR 0118).
		javaExternal, javaEdges, javaDiagnostics := java.Link(javaFiles)
		springNodes, springEdges, springDiagnostics := linkGuarded("Spring routes", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return routes.LinkSpring(javaFiles, sources, identityNodes, summary.ShapeDepth, tests)
		})
		javaExternal = append(javaExternal, springNodes...)
		javaEdges = append(javaEdges, springEdges...)
		javaDiagnostics = append(javaDiagnostics, springDiagnostics...)
		external = append(external, javaExternal...)
		// C# (T021, best effort) links usings only (never file edges).
		csExternal, csEdges, csDiagnostics := csharp.Link(csFiles)
		external = append(external, csExternal...)
		// Dart (T021, best effort) links directives only; pubspec.yaml
		// names are read anew on every link, like go.mod module lines.
		dartExternal, dartEdges, dartDiagnostics := dart.Link(dartFiles, dart.PackageNames(sources))
		external = append(external, dartExternal...)
		// Package manifests (T026, ADR 0079) are read from the retained
		// sources and the cached Python and Go facts; no linker reads them.
		// They join the node list after every other linker has read it.
		packageNodes, packageDiagnostics := packages.Link(packages.Input{Sources: sources, Python: pyFiles, Go: goFiles})
		linkedDiagnostics = append(linkedDiagnostics, packageDiagnostics...)
		// Frameworks a manifest declares and no reader reads (T084, ADR
		// 0095): counts only, stored on the manifest's file node below.
		notReadDiagnostics, notReadEntries, notReadPartials := notread.Link(sources)
		linkedDiagnostics = append(linkedDiagnostics, notReadDiagnostics...)
		// Servlets and JSP pages are found in the code, not in a manifest.
		codeDiagnostics, codeEntries := notread.LinkCode(routes.Servlets(javaFiles, sources), sources)
		linkedDiagnostics = append(linkedDiagnostics, codeDiagnostics...)
		// The files that import such a library: every linker has made its
		// `imports` edges by now.
		// The messages between the windows and the main process of Electron
		// apps (ADR 0155) are read before, so that only the files with a
		// channel that is not read are named there.
		var electronRead map[string]bool
		hashes := make(map[string]string, len(digests))
		for file, d := range digests {
			hashes[file] = fmt.Sprintf("%s %t", d.Hash, d.Extracted)
		}
		electronNodes, electronEdges, electronDiagnostics := linkGuarded("Electron", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			r := electron.Link(electron.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests, Cache: linkCache, Hashes: hashes, Trees: electronTrees})
			electronRead = r.Read
			return r.Nodes, r.Edges, r.Diagnostics
		})
		importDiagnostics, importEntries := notread.LinkImports(notread.ImportInput{Sources: sources, Python: pyFiles, MessagesRead: electronRead,
			Edges: [][]contract.Edge{edges, goEdges, pyEdges, rsEdges, javaEdges}})
		linkedDiagnostics = append(linkedDiagnostics, importDiagnostics...)
		for _, more := range []map[string][]notread.Entry{codeEntries, importEntries} {
			for file, entries := range more {
				notReadEntries[file] = append(notReadEntries[file], entries...)
			}
		}
		roleSigns = packages.Signs(sources)
		<-secretsRead
		linkedDiagnostics = append(linkedDiagnostics, secretDiagnostics...)
		// Deploy configuration (T026, ADR 0079) is read per file
		// from the retained sources; like package nodes, its nodes join the
		// list after every other linker has read it.
		deployNodes, deployDiagnostics := deploy.Link(sources)
		linkedDiagnostics = append(linkedDiagnostics, deployDiagnostics...)
		// Declared route prefixes (ADR 0108): after every route linker,
		// before any HTTP consumer reads the routes.
		_, prefixDiagnostics := routes.ApplyDeclaredPrefixes(external, cfg.Routes.Prefixes)
		linkedDiagnostics = append(linkedDiagnostics, prefixDiagnostics...)
		// graphvein.yaml's answers about server-side calls, with the
		// services it names on the folders the identity facts leave them.
		indexed := make([]string, 0, len(digests))
		for p := range digests {
			indexed = append(indexed, p)
		}
		declared := OutboundDeclarations(cfg, identityNodes, indexed).WithTests(tests)
		// The ports the code listens on, before any pass places a call.
		identityNodes = append(identityNodes, listeners.Link(listeners.Input{TypeScript: tsFiles, Go: goFiles, Python: pycalls.Listeners(pyFiles, pythonResolver),
			Folders: identity.AppFolders(sources), Tests: tests})...)
		goModules := golang.ModulePaths(sources)
		goPrograms := golang.Programs(goFiles, goModules, golang.ModuleReplaces(sources, goModules))
		// What the route readers could not read of the program's own servers.
		unreadRoutes := routes.UnreadRoutes(tests, linkedDiagnostics, goDiagnostics, pyDiagnostics, rsDiagnostics, javaDiagnostics)
		openapiStarted := time.Now()
		specNodes, specEdges, specDiagnostics := openapi.Link(sources, cfg.OpenAPI, tests, openapi.LinkOptions{Matcher: clients.NewRouteMatcher(tsFiles, moduleResolver, external), BasePaths: cfg.OpenAPIBasePaths,
			// Mapped shape items from linked committed operations (T029
			// SH-O) join the route shapes every framework stored above.
			Routes: external, ShapeDepth: summary.ShapeDepth, Programs: clients.NewOpenRoutes(external, sources, goPrograms, unreadRoutes),
			Files: indexed, Listeners: openapi.ListenerFiles(identityNodes)})
		summary.OpenAPI += time.Since(openapiStarted)
		external = append(external, specNodes...)
		edges = append(edges, specEdges...)
		linkedDiagnostics = append(linkedDiagnostics, specDiagnostics...)
		// JSX renders, passed functions and react-router routes (T026)
		// read the cached bridge syntax through the module resolver; the
		// client pass reads which component an element shows (row HP-3).
		bridgeNodes, bridgeEdges, bridgeDiagnostics := typescript.LinkBridges(tsFiles, moduleResolver)
		linkedDiagnostics = append(linkedDiagnostics, bridgeDiagnostics...)
		// The requests of Effect's HTTP client (ADR 0153): clients and
		// requests are values there, so its own reader finds them.
		var effectRequests map[string]clients.EffectRequest
		_, _, effectRequestDiagnostics := linkGuarded("Effect requests", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			effectRequests = effectrpc.Requests(effectrpc.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests})
			return nil, nil, nil
		})
		linkedDiagnostics = append(linkedDiagnostics, effectRequestDiagnostics...)
		clientNodes, clientEdges, clientDiagnostics := clients.LinkWithRoot(tsFiles, moduleResolver, external, edges, clients.Options{BasePaths: cfg.Clients.BasePaths, LinkGeneratedOutput: cfg.Clients.LinkGeneratedOutput, Wrappers: cfg.Clients.Wrappers, WrapperProblems: cfg.Clients.WrapperProblems, EnvBases: cfg.Clients.EnvBases, GoPrograms: goPrograms, UnreadRoutes: unreadRoutes, Unparsed: unparsedFiles(diagnostics), Bridges: bridgeEdges, Effect: effectRequests}, sources, root, tests)
		linkedDiagnostics = append(linkedDiagnostics, clientDiagnostics...)
		// What a call provably sends (T029 W4, rows SD-1..SD-5 of
		// docs/contract/claims/shape-differences.md); the server compares
		// it with the linked route's shape.
		linkedDiagnostics = append(linkedDiagnostics, routes.LinkClientSends(clientNodes, tsFiles, moduleResolver)...)
		// Server-side TypeScript calls (ADR 0107 plan step 9, row OB-TS5 of
		// docs/contract/claims/outbound-http.md): the calls that provably
		// run in Node.js are placed by the identity layer and linked only to
		// the routes of the endpoint their base names, as Python and Go
		// calls; browser code keeps the client pass's result. Cached in the
		// shared re-index cache (pass outbound-ts).
		tsServer := outboundts.Link(outboundts.Input{TypeScript: tsFiles, Calls: clientNodes, Edges: clientEdges,
			Nodes: append(append([]contract.Node{}, external...), identityNodes...), Cache: linkCache, Version: version,
			Modules: moduleResolver, Sources: sources, Declared: declared, Resolver: identity.NewResolver(identity.NewModel(identityNodes).Declare(declared))})
		clientNodes, clientEdges = tsServer.Calls, tsServer.Edges
		linkedDiagnostics = append(linkedDiagnostics, clients.BasePathSuggestions(clientNodes, sources)...)
		// AngularJS `$http` calls (ADR 0113, docs/extract/angularjs-http.md):
		// linked only through the nginx service that serves their page.
		inline, e := inlineAngularJS(sources, func(jobs []parse.Job, consume func(int, parse.Result)) error {
			return pipeline(ctx, jobs, options.Parser, consume)
		})
		if e != nil {
			return summary, e
		}
		pageCalls, pageEdges := angularjs.Link(angularjs.Input{Scripts: tsFiles, Sources: sources, Inline: inline, Calls: clientNodes,
			Nodes: append(append([]contract.Node{}, external...), identityNodes...), Tests: tests, Declared: declared})
		clientNodes, clientEdges = append(clientNodes, pageCalls...), append(clientEdges, pageEdges...)
		external = append(external, tsServer.External...)
		external = append(external, clientNodes...)
		edges = append(edges, clientEdges...)
		// Python outbound HTTP calls (ADR 0107, docs/contract/claims/outbound-http.md):
		// requests, httpx, aiohttp and urllib calls from the cached
		// outbound syntax, placed by the identity pass's model and linked
		// only to the routes of the endpoint their base names. Cached in
		// the shared re-index cache (pass outbound).
		pyCallNodes, pyCallEdges, pyCallDiagnostics := pycalls.Link(pycalls.Input{Python: pyFiles, Modules: pythonResolver,
			Nodes: append(append([]contract.Node{}, external...), identityNodes...), Tests: tests, Digests: digests, Cache: linkCache, Version: version,
			Declared: declared, Source: indexedSource(root, digests)})
		external = append(external, pyCallNodes...)
		edges = append(edges, pyCallEdges...)
		linkedDiagnostics = append(linkedDiagnostics, pyCallDiagnostics...)
		attrs, angularNodes, angularEdges, angularDiagnostics := angular.Link(tsFiles, moduleResolver, templateSyntax, declarations, templates, sources, edges, root, tests, injections, routers)
		angularAttributes = attrs
		edges = append(edges, angularEdges...)
		linkedDiagnostics = append(linkedDiagnostics, angularDiagnostics...)
		orvalNodes, orvalEdges, orvalDiagnostics := clients.LinkOrval(tsFiles, moduleResolver, sources, specNodes, external, root, goPrograms, unreadRoutes, edges, tests)
		external = append(external, orvalNodes...)
		// ui_route nodes join after every HTTP consumer has read the node list.
		external = append(external, angularNodes...)
		external = append(external, bridgeNodes...)
		edges = append(edges, bridgeEdges...)
		edges = append(edges, orvalEdges...)
		linkedDiagnostics = append(linkedDiagnostics, orvalDiagnostics...)
		linkedDiagnostics = append(linkedDiagnostics, clients.GeneratedMissing(sources, clients.ModelledClients(orvalDiagnostics))...)
		// Tauri IPC nodes are a separate transport; no HTTP consumer reads them.
		tauriNodes, tauriEdges, tauriDiagnostics := tauri.Link(tauri.Input{Rust: rsFiles, Resolver: rustResolver, TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests})
		external = append(external, tauriNodes...)
		edges = append(edges, tauriEdges...)
		linkedDiagnostics = append(linkedDiagnostics, tauriDiagnostics...)
		external = append(external, electronNodes...)
		edges = append(edges, electronEdges...)
		linkedDiagnostics = append(linkedDiagnostics, electronDiagnostics...)
		// Server actions (T024b, ADR 0077) are a third transport; no HTTP
		// consumer reads them.
		actionNodes, actionEdges, actionDiagnostics := actions.Link(actions.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests})
		// Server action arguments and results (T029 SH-N27..SH-N29) use the
		// route shape model on the server_action node.
		actionDiagnostics = append(actionDiagnostics, routes.LinkShapes(actionNodes, tsFiles, moduleResolver, summary.ShapeDepth, tests)...)
		external = append(external, actionNodes...)
		edges = append(edges, actionEdges...)
		linkedDiagnostics = append(linkedDiagnostics, actionDiagnostics...)
		// tRPC procedures and their calls (ADR 0104) are one more transport;
		// no HTTP consumer reads them.
		procedureNodes, procedureEdges, procedureDiagnostics := linkGuarded("tRPC", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			r := trpc.Read(trpc.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests})
			// Their login checks follow what the reader found of the builders
			// and the adapters (row LC-13).
			return r.Nodes, r.Edges, append(r.Diagnostics, routes.LinkProcedureLogins(r.Nodes, r.Procedures, external, tsFiles, moduleResolver, tests)...)
		})
		external = append(external, procedureNodes...)
		edges = append(edges, procedureEdges...)
		linkedDiagnostics = append(linkedDiagnostics, procedureDiagnostics...)
		// Effect RPC procedures, handlers and calls (ADR 0137) are records of
		// the same transport.
		effectNodes, effectEdges, effectDiagnostics := linkGuarded("Effect RPC", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return effectrpc.Link(effectrpc.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests})
		})
		external = append(external, effectNodes...)
		edges = append(edges, effectEdges...)
		linkedDiagnostics = append(linkedDiagnostics, effectDiagnostics...)
		// The constant objects whose keys are these entry points (ADR 0154),
		// for a table of permissions that graphvein.yaml names.
		_, _, tableDiagnostics := linkGuarded("entry point tables", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			entryPointTables = effectrpc.Tables(effectrpc.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests}, effectrpc.EntryPoints(external))
			return nil, nil, nil
		})
		linkedDiagnostics = append(linkedDiagnostics, tableDiagnostics...)
		// The entry point passes run after every other linker (below); their
		// edges and diagnostics take this place in the lists.
		entryEdgesAt, entryDiagnosticsAt := len(edges), len(linkedDiagnostics)
		// Schema records come from migration sources; no other linker reads them.
		schemaStarted := time.Now()
		schemaPython := map[string]*langfacts.PythonFacts{}
		for p, f := range pyFiles {
			if f.Python != nil {
				schemaPython[p] = f.Python
			}
		}
		schemaNodes, schemaEdges, schemaDiagnostics := schema.Link(schema.Input{Sources: sources, Root: root, Tests: tests, Python: schemaPython, PyModules: pythonResolver,
			Dropped: func(file string) bool { _, bad := dropped[file]; return bad }})
		summary.Schema += time.Since(schemaStarted)
		external = append(external, schemaNodes...)
		edges = append(edges, schemaEdges...)
		linkedDiagnostics = append(linkedDiagnostics, schemaDiagnostics...)
		// SQLAlchemy declarative and Core tables (ADR 0110) read the same
		// cached Python model payloads; the SQLModel front end leaves the
		// classes and Table calls they read out of its "found, not read"
		// markers.
		// Models an Alembic revision defines for itself are the revision's
		// own copies, not tables of today's schema (row SA-R1).
		modelFiles, revisionModels := schema.WithoutRevisionModels(sources, pyFiles)
		linkedDiagnostics = append(linkedDiagnostics, revisionModels...)
		saResult := sqlalchemy.Link(sqlalchemy.Input{Python: modelFiles, Resolver: pythonResolver, Sources: sources, Tests: tests, Migrations: schemaNodes, Edges: schemaEdges})
		external = append(external, saResult.Nodes...)
		edges = append(edges, saResult.Edges...)
		linkedDiagnostics = append(linkedDiagnostics, saResult.Diagnostics...)
		// Model tables (ADR 0054) compare with, never merge into, migration sets.
		modelNodes, modelEdges, modelDiagnostics := sqlmodel.Link(sqlmodel.Input{Python: modelFiles, Resolver: pythonResolver, Sources: sources, Tests: tests, Migrations: schemaNodes, Edges: schemaEdges,
			ReadElsewhere: func(file string, line int) bool { return saResult.Read[sqlalchemy.ReadKey(file, line)] }})
		external = append(external, modelNodes...)
		edges = append(edges, modelEdges...)
		linkedDiagnostics = append(linkedDiagnostics, modelDiagnostics...)
		// Prisma models (ADR 0057) read the retained .prisma, package.json,
		// lockfile and config sources; like SQLModel they never merge into
		// migration sets.
		prismaNodes, prismaEdges, prismaDiagnostics := prisma.Link(prisma.Input{Sources: sources, Migrations: schemaNodes, Edges: schemaEdges})
		external = append(external, prismaNodes...)
		edges = append(edges, prismaEdges...)
		linkedDiagnostics = append(linkedDiagnostics, prismaDiagnostics...)
		// Drizzle models (ADR 0059) read the cached TypeScript model
		// payloads through the module resolver, never re-parsing a file.
		drizzleNodes, drizzleEdges, drizzleDiagnostics := drizzle.Link(drizzle.Input{TypeScript: tsFiles, Models: modelPayloads, Resolver: moduleResolver, Sources: sources, Migrations: schemaNodes, Edges: schemaEdges})
		external = append(external, drizzleNodes...)
		edges = append(edges, drizzleEdges...)
		linkedDiagnostics = append(linkedDiagnostics, drizzleDiagnostics...)
		// Sequelize models (ADR 0061) read the same cached payloads and the
		// retained package.json, lockfile and config sources.
		sequelizeNodes, sequelizeEdges, sequelizeDiagnostics := sequelize.Link(sequelize.Input{TypeScript: tsFiles, Models: modelPayloads, Resolver: moduleResolver, Sources: sources, Tests: tests, Migrations: schemaNodes, Edges: schemaEdges})
		external = append(external, sequelizeNodes...)
		edges = append(edges, sequelizeEdges...)
		linkedDiagnostics = append(linkedDiagnostics, sequelizeDiagnostics...)
		// Diesel models (ADR 0062) read the retained diesel.toml, Cargo and
		// schema.rs sources at link time; like the others they never merge
		// into migration sets.
		dieselNodes, dieselEdges, dieselDiagnostics := safeDiesel(diesel.Input{Sources: sources, Migrations: schemaNodes, Edges: schemaEdges})
		external = append(external, dieselNodes...)
		edges = append(edges, dieselEdges...)
		linkedDiagnostics = append(linkedDiagnostics, dieselDiagnostics...)
		// GORM models (ADR 0063) read the cached Go model payloads and the
		// retained go.mod sources, never re-parsing a file.
		gormNodes, gormEdges, gormDiagnostics := safeGorm(gorm.Input{Files: goFiles, Sources: sources, Migrations: schemaNodes, Edges: schemaEdges})
		external = append(external, gormNodes...)
		edges = append(edges, gormEdges...)
		linkedDiagnostics = append(linkedDiagnostics, gormDiagnostics...)
		// TypeORM entities (ADR 0064) read the same cached payloads, the
		// resolver's tsconfig chain and the retained package.json and
		// lockfile sources.
		// A panic outside its own isolated steps becomes a diagnostic
		// (Revision 4 C1).
		typeormNodes, typeormEdges, typeormDiagnostics := linkGuarded("TypeORM", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return typeorm.Link(typeorm.Input{TypeScript: tsFiles, Models: modelPayloads, Resolver: moduleResolver, Sources: sources, Tests: tests, Migrations: schemaNodes, Edges: schemaEdges})
		})
		external = append(external, typeormNodes...)
		edges = append(edges, typeormEdges...)
		linkedDiagnostics = append(linkedDiagnostics, typeormDiagnostics...)
		// Supabase generated types (T024c3, ADR 0077) read the retained .ts
		// sources; a package with a Supabase migration set keeps the set as
		// its schema source and the types are only compared with it.
		typesNodes, typesEdges, typesDiagnostics := linkGuarded("Supabase generated types", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return supabasetypes.Link(supabasetypes.Input{Sources: sources, Migrations: schemaNodes, Edges: schemaEdges})
		})
		external = append(external, typesNodes...)
		edges = append(edges, typesEdges...)
		linkedDiagnostics = append(linkedDiagnostics, typesDiagnostics...)
		// Code-to-table links (T018h, ADR 0060) read the cached query
		// payloads and the schema records. Edges are plain v1 edges; the
		// per-edge data and the unknown sites are owner-node attributes.
		withheld := typescript.RejectedOwners(tsFiles)
		// Supabase projects (ADR 0130): edge functions and the buckets of
		// config.toml, with the functions and buckets the migration sets
		// hold. The code-to-table pass links client calls to them.
		var supabaseProjects []*supabase.Project
		supabaseNodes, supabaseEdges, supabaseDiagnostics := linkGuarded("Supabase projects", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			r := supabase.Link(supabase.Input{Sources: sources, TypeScript: tsFiles, Modules: moduleResolver, Schema: schemaNodes, Tests: tests, Withheld: withheld})
			supabaseProjects = r.Projects
			return r.Nodes, r.Edges, r.Diagnostics
		})
		external = append(external, supabaseNodes...)
		edges = append(edges, supabaseEdges...)
		linkedDiagnostics = append(linkedDiagnostics, supabaseDiagnostics...)
		tableAccess := safeTableAccess(tableaccess.Input{Owners: withheld, Rust: rsFiles, Python: pyFiles, Resolver: pythonResolver, Sources: sources, Schema: schemaNodes, SchemaEdges: schemaEdges, Models: append(append([]contract.Node(nil), saResult.Nodes...), modelNodes...), TypeScript: tsFiles, Prisma: prismaNodes, Drizzle: drizzleNodes, DrizzleModels: modelPayloads, Modules: moduleResolver, SupabaseTypes: typesNodes, Supabase: supabaseProjects, Tests: tests})
		// A package whose Prisma calls are read through another package's
		// client misses no schema.
		linkedDiagnostics = slices.DeleteFunc(linkedDiagnostics, func(d contract.Diagnostic) bool {
			return d.Code == "schema_model_not_proven" && path.Base(d.File) == "package.json" && slices.Contains(tableAccess.PrismaClients, path.Dir(d.File)) && strings.Contains(d.Message, "no Prisma schema is proven")
		})
		// SQL files that create tables and that no reader above read.
		migrationDiagnostics, migrationEntries := notread.LinkMigrations(sources, foldersOf(schemaNodes, "migration"))
		linkedDiagnostics = append(linkedDiagnostics, migrationDiagnostics...)
		for file, entries := range migrationEntries {
			notReadEntries[file] = append(notReadEntries[file], entries...)
		}
		edges = append(edges, tableAccess.Edges...)
		tableAccessAttributes = tableAccess.Attributes
		linkedDiagnostics = append(linkedDiagnostics, tableAccess.Diagnostics...)
		edges = reanchorWithheld(edges, withheld)
		external = append(external, packageNodes...)
		external = append(external, deployNodes...)
		external = append(external, identityNodes...)
		// Go outbound HTTP calls (T119, ADR 0107) read the cached outbound
		// payload, the Go route nodes (the mounts of a reverse proxy), the
		// identity facts (identity.Resolver places each base) and, for a
		// placed call, the routes of every framework under its endpoint
		// folder (row PL-L8 inside the repository).
		outboundResolver := identity.NewResolver(identity.NewModel(identityNodes).Declare(declared))
		outboundNodes, outboundEdges, outboundDiagnostics := linkGuarded("Go outbound HTTP", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return outboundgo.Link(outboundgo.Input{Files: goFiles, Unread: unreadPaths, Modules: golang.ModulePaths(sources), Routes: goRoutes,
				Resolver: outboundResolver, AllRoutes: routeKinds(external), Tests: tests, Declared: declared})
		})
		external = append(external, outboundNodes...)
		edges = append(edges, outboundEdges...)
		linkedDiagnostics = append(linkedDiagnostics, outboundDiagnostics...)
		// Rust outbound HTTP calls (T119, ADR 0107): reqwest, ureq and
		// hyper requests from the cached outbound payload, their crates
		// proven by the Rust module resolver, placed by the identity facts
		// and matched only against the routes of their endpoint.
		rsOutNodes, rsOutEdges, rsOutDiagnostics := linkGuarded("Rust outbound HTTP", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return outboundrs.Link(outboundrs.Input{Files: rsFiles, Modules: rustResolver,
				Resolver: outboundResolver, AllRoutes: routeKinds(external), Tests: tests, Declared: declared})
		})
		external = append(external, rsOutNodes...)
		edges = append(edges, rsOutEdges...)
		linkedDiagnostics = append(linkedDiagnostics, rsOutDiagnostics...)
		// The listed addresses that link no call, with the reason.
		linkedDiagnostics = append(linkedDiagnostics, identity.NewModel(identityNodes).Declare(declared).AddressDiagnostics(cfg.ServiceFolders, func(folder string) bool { return routeservice.HasFiles(folder, indexed) }, external)...)
		// Addresses that a class hands to its base class, which sends the
		// requests (rows SO-26 and SO-27 of the security overview).
		baseClassNodes, baseClassEdges, baseClassDiagnostics := linkGuarded("base class addresses", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			list := clients.BaseClassAddresses(tsFiles, moduleResolver, sources, unparsedFiles(diagnostics), tests)
			if len(list) == 0 {
				baseClassAddresses = nil
				return nil, nil, nil
			}
			classes := declarationNodes(scanned.Files, facts, dropped)
			records, nodes, edges := clients.BaseClassRecords(list, func(id string) bool { return classes[id] != nil })
			baseClassAddresses = records
			return nodes, edges, nil
		})
		external = append(external, baseClassNodes...)
		edges = append(edges, baseClassEdges...)
		linkedDiagnostics = append(linkedDiagnostics, baseClassDiagnostics...)
		// Registrations behind a router, app or function of the project: no
		// reader lists them, so their number is stored on the file that makes
		// them (rows UR-1 to UR-D of docs/extract/routes.md).
		unlistedDiagnostics, unlisted := routes.LinkUnlisted(routes.UnlistedInput{Scripts: tsFiles, Go: goFiles, Sources: sources, Nodes: external, Edges: [][]contract.Edge{edges, goEdges, pyEdges, rsEdges}, Tests: cfg.Tests})
		unlistedRoutes = unlisted
		linkedDiagnostics = append(linkedDiagnostics, unlistedDiagnostics...)
		// Model-type edges (T029 W2, docs/contract/claims/route-model-types.md):
		// a route's model uses whose declaration node is emitted become
		// uses_model edges; the others are dropped from the route.
		edges = append(edges, routeshape.LinkModelUses(external, declarationNodes(scanned.Files, facts, dropped))...)
		// One external_system record per host, whichever language passes
		// name it (ADR 0107, row CE9 of the architecture graph).
		external = dedupeExternalSystems(external)
		// Assumption texts that name a file or profile of the linked route's
		// path (Spring MVC, ADR 0118).
		clients.FillAssumptionTexts(external, edges)
		// Documentation examples (T124, ADR 0109, row DS-L1): calls in a
		// documentation file get the scope "documentation" after every
		// linker matched them as production calls, so links stay as they
		// are and production answers can leave them out.
		labelDocumentationCalls(external, cfg.Docs, tests)
		sort.Slice(external, func(i, j int) bool { return external[i].Identity < external[j].Identity })
		edges = append(append(edges, goEdges...), pyEdges...)
		edges = append(edges, rsEdges...)
		edges = append(edges, javaEdges...)
		edges = append(edges, csEdges...)
		edges = append(edges, dartEdges...)
		// A dependency that a manifest takes from a folder of the repository
		// is no package from outside. The passes above read the edge as the
		// name of the library, which a local copy keeps.
		var localDiagnostics []contract.Diagnostic
		external, edges, entryEdgesAt, localDiagnostics = localdeps.Drop(sources, external, edges, entryEdgesAt)
		linkedDiagnostics = append(linkedDiagnostics, localDiagnostics...)
		// HTTP client code no pass above reads (ADR 0114): after every pass
		// that makes client calls, so a request one of them read is left
		// out. Stored on the file nodes below and on the request helpers.
		clientsUnread, clientsUnreadDiagnostics := clientsnotread.Link(clientsnotread.Input{TypeScript: tsFiles, Sources: sources, Calls: external, Edges: edges,
			Tests: tests, Docs: cfg.Docs, Evidence: testscope.DocEvidenceOf(external, tests)})
		clientsNotRead = clientsUnread
		linkedDiagnostics = append(linkedDiagnostics, clientsUnreadDiagnostics...)
		// CLI commands and MCP tools (T104, ADR 0103) are two more
		// transports without a caller side; each language family's pass
		// reads its own cached syntax and the package nodes' entry targets.
		// They come last: they read no route syntax, the largest part of the
		// TypeScript facts, and hold the entry point payloads of the files
		// in their view, so the route syntax makes room for them (ADR 0094
		// Revision 3). Nothing below may read facts.RouteFacts.
		// The commands and tools of Effect programs are read from the route syntax.
		var effectCommands []entry.EffectCommand
		var effectTools []entry.EffectTool
		var effectUnlisted, effectUnserved []entry.EffectUnlisted
		_, _, effectCommandDiagnostics := linkGuarded("Effect commands and tools", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			effectIn := effectrpc.Input{TypeScript: tsFiles, Modules: moduleResolver, Sources: sources, Tests: tests}
			effectCommands, effectUnlisted = effectrpc.Commands(effectIn)
			effectTools, effectUnserved = effectrpc.Tools(effectIn)
			return nil, nil, nil
		})
		linkedDiagnostics = append(linkedDiagnostics, effectCommandDiagnostics...)
		released.release(facts)
		entryNodes, entryEdges, entryDiagnostics := entry.Link(entry.Input{TypeScript: tsFiles, Modules: moduleResolver, Python: pyFiles, PyModules: pythonResolver,
			Go: goFiles, Rust: rsFiles, RustModules: rustResolver, Sources: sources, Packages: packageNodes, Tests: tests, EffectCommands: effectCommands, EffectUnlisted: effectUnlisted, EffectTools: effectTools, EffectUnserved: effectUnserved,
			GoVendor: vendorFiles, Unread: unreadPaths, Dirs: scanned.Dirs, Digests: digests, Version: version, Cache: linkCache, Restore: linkCache.restore, PyEntry: linkCache.pyEntry})
		if linkCache.err != nil {
			return summary, linkCache.err
		}
		external = append(external, entryNodes...)
		// Decision records (ADR 0138) name files, routes and services, so
		// they are read after every pass that makes one.
		decisionNodes, decisionEdges, decisionDiagnostics := linkGuarded("decision records", func() ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
			return decision.Link(decision.LinkInput{Files: scanned.Files, Skipped: scanned.Skipped, Nodes: external, Accepted: cfg.AcceptedFolders,
				Dropped: func(file string) bool { _, bad := dropped[file]; return bad }})
		})
		settled = settled && !decision.CutShort(decisionNodes)
		external = append(external, decisionNodes...)
		sort.Slice(external, func(i, j int) bool { return external[i].Identity < external[j].Identity })
		edges = slices.Insert(edges, entryEdgesAt, entryEdges...)
		edges = append(edges, decisionEdges...)
		// Every record of a registration is there: a function written in
		// place of one gives its calls to that record.
		edges = typescript.InPlaceCallers(tsFiles, external, edges)
		linkedDiagnostics = slices.Insert(linkedDiagnostics, entryDiagnosticsAt, entryDiagnostics...)
		sort.Slice(edges, func(i, j int) bool {
			a, b := edges[i], edges[j]
			if a.Kind != b.Kind {
				return a.Kind < b.Kind
			}
			if a.Source != b.Source {
				return a.Source < b.Source
			}
			return a.Target < b.Target
		})
		linkedDiagnostics = append(linkedDiagnostics, decisionDiagnostics...)
		linkedDiagnostics = append(append(linkedDiagnostics, goDiagnostics...), pyDiagnostics...)
		linkedDiagnostics = append(linkedDiagnostics, rsDiagnostics...)
		linkedDiagnostics = append(linkedDiagnostics, javaDiagnostics...)
		linkedDiagnostics = append(linkedDiagnostics, csDiagnostics...)
		linkedDiagnostics = append(linkedDiagnostics, dartDiagnostics...)
		before := len(dropped)
		records = maskIdentities(external, edges, scanned.Files, facts, dropped)
		identities := map[string]bool{}
		unresolvedCalls := map[string]contract.Diagnostic{}
		for _, d := range linkedDiagnostics {
			if d.Code == "unresolved_calls" {
				unresolvedCalls[d.File] = d
			}
		}
		readers := []map[string]typescript.Facts{tsFiles, goFiles, pyFiles, rsFiles}
		names := make([]map[string]bool, len(readers))
		for i, inventory := range readers {
			names[i] = langfacts.CallableNames(inventory)
		}
		for _, f := range scanned.Files {
			if _, bad := dropped[f.Record.Path]; bad {
				continue
			}

			fileNode := typescript.FileNode(f.Record, f.Source)
			ext, unknown := 0, 0
			if d, ok := unresolvedCalls[f.Record.Path]; ok {
				var total int
				fmt.Sscanf(d.Message, "%d calls could not be resolved without a type checker (external=%d, unknown=%d)", &total, &ext, &unknown)
			}
			sites := []langfacts.UnknownSite{}
			notLinked := 0
			for i, inventory := range readers {
				own := inventory[f.Record.Path].UnknownSites
				sites = append(sites, own...)
				for _, site := range own {
					if site.Name == nil || names[i][*site.Name] {
						notLinked++
					}
				}
			}
			sort.SliceStable(sites, func(i, j int) bool {
				a, b := sites[i].Span, sites[j].Span
				if a.StartLine != b.StartLine {
					return a.StartLine < b.StartLine
				}
				return a.StartColumn < b.StartColumn
			})
			fileNode.Attributes["unresolved_unknown_call_sites"] = sites
			fileNode.Attributes["unresolved_calls_external"] = ext
			fileNode.Attributes["unresolved_calls_unknown"] = unknown
			if notLinked > 0 {
				fileNode.Attributes[langfacts.CallsNotLinkedAttribute] = notLinked
			}
			// What the functions it hands over as a value are handed to.
			for _, inventory := range []map[string]langfacts.Facts{tsFiles, goFiles} {
				if list := inventory[f.Record.Path].HandedOver; len(list) > 0 {
					fileNode.Attributes[langfacts.HandedOverAttribute] = list
				}
			}
			// Calls in code no row reads: callers may be missing.
			if n := facts[f.Record.Path].CallsNotRead; n > 0 {
				fileNode.Attributes[langfacts.CallsNotReadAttribute] = n
			}
			// What its inferred imports and calls edges rest on (rows MA-3,
			// WS-3 and WS-4, and row PS-I8 of Python), by the lines of
			// their sites.
			for _, inventory := range []map[string]langfacts.Facts{tsFiles, pyFiles} {
				if list := inventory[f.Record.Path].EdgeAssumptions; len(list) > 0 {
					fileNode.Attributes[langfacts.EdgeAssumptionsAttribute] = list
				}
			}
			// The counts of the file's go_routes_unread diagnostic, from the
			// linker result itself (couldn't-read row CR-38).
			if forms := goRouteForms[f.Record.Path]; len(forms) > 0 {
				fileNode.Attributes["go_route_forms_outside_contract"] = forms
			}
			// The frameworks the manifest declares and no reader reads, or
			// the servlet or JSP page the file holds: the structured form of its framework_not_read diagnostic (T084).
			if entries := notReadEntries[f.Record.Path]; len(entries) > 0 {
				fileNode.Attributes[notread.Attribute] = notread.Value(entries)
			}
			// What a workspace or Wrangler file does for its folder's role.
			if signs := roleSigns[f.Record.Path]; len(signs) > 0 {
				fileNode.Attributes[packages.SignsAttribute] = signs
			}
			// The registrations its own router or function hides.
			if u, ok := unlistedRoutes[f.Record.Path]; ok {
				fileNode.Attributes[routes.UnlistedAttribute] = routes.UnlistedValue(u)
			}
			// The file's HTTP client code no pass reads (ADR 0114).
			if records := clientsNotRead[f.Record.Path]; len(records) > 0 {
				fileNode.Attributes[clientsnotread.Attribute] = clientsnotread.Value(records)
			}
			// The addresses its classes hand to their base classes.
			if records := baseClassAddresses[f.Record.Path]; len(records) > 0 {
				fileNode.Attributes[clients.BaseClassAttribute] = records
			}
			if tables := entryPointTables[f.Record.Path]; len(tables) > 0 {
				fileNode.Attributes[effectrpc.TableAttribute] = tables
			}
			// Where the file holds a password, a token or a private key
			// (ADR 0142).
			if held, ok := secretFiles[f.Record.Path]; ok {
				fileNode.Attributes[secretplaces.Attribute] = secretplaces.Value(held)
			}
			// A build manifest read only in part (row FN-P): what it did
			// not read, so no answer presents its list as complete.
			if partial := notReadPartials[f.Record.Path]; partial != nil {
				fileNode.Attributes[notread.PartialAttribute] = notread.PartialValue(partial)
			}
			fileNodes[f.Record.Path] = fileNode
			identities[fileNode.Identity] = true
			for _, n := range emittedNodes(f, facts[f.Record.Path]) {
				identities[records.Rename(n.Identity)] = true
			}
			if e := validateRecord(fileNode); e != nil {
				drop(f.Record.Path, fileNode, e)
			}
		}
		// Linker-created nodes belong to each source file referencing them.
		linkedValid = true
		invalid := make([]error, len(external)+len(edges))
		inParallel(len(invalid), 64, func(i int) {
			if i < len(external) {
				invalid[i] = validateRecord(external[i])
			} else {
				invalid[i] = validateRecord(edges[i-len(external)])
			}
		})
		for i, n := range external {
			identities[n.Identity] = true
			if e := invalid[i]; e != nil {
				linkedValid = false
				for _, edge := range edges {
					if edge.Target == n.Identity || edge.Source == n.Identity {
						for _, evidence := range edge.Evidence {
							drop(evidence.File, n, e)
						}
					}
				}
				if len(dropped) == before {
					return summary, fmt.Errorf("linking synthetic node %s: %w", n.Identity, e)
				}
			}
		}
		for i, edge := range edges {
			e := invalid[len(external)+i]
			if e == nil && (!identities[edge.Source] || !identities[edge.Target]) {
				e = fmt.Errorf("linked edge endpoints must reference emitted nodes")
			}
			if e != nil {
				linkedValid = false
				for _, evidence := range edge.Evidence {
					drop(evidence.File, edge, e)
				}
				if len(edge.Evidence) == 0 {
					_, file, _, _ := contract.ParseIdentity(edge.Source)
					drop(file, edge, e)
				}
			}
		}
		for _, d := range linkedDiagnostics {
			// A linker diagnostic the contract rejects drops the file it names,
			// but only a scanned file: a path outside the inventory (".", "",
			// absolute) has nothing to drop, and checkedDiagnostic replaces
			// the diagnostic itself at emission so it never aborts the run.
			if e := validateRecord(d); e != nil && scannedPaths[d.File] {
				drop(d.File, d, e)
			}
		}
		if len(dropped) == before {
			break
		}
	}
	profileBoundary("cache-save")
	// Only validated, successfully linked files are eligible for replay: a
	// staged file's entry is promoted, the few others are encoded now.
	var promote []store.FactCacheKey
	for _, f := range scanned.Files {
		if !fresh[f.Record.Path] {
			continue
		}
		if _, bad := dropped[f.Record.Path]; bad {
			continue
		}
		if staged[f.Record.Path] {
			promote = append(promote, store.FactCacheKey{Path: f.Record.Path, ContentHash: f.Record.ContentHash})
			if stagedPayloads[f.Record.Path] {
				promote = append(promote, store.FactCacheKey{Path: store.EntryCachePath(f.Record.Path), ContentHash: f.Record.ContentHash})
			}
			continue
		}
		var cached any = facts[f.Record.Path]
		if f.Record.Language == "html" {
			cached = templates[f.Record.Path]
		} else if isTypeScript(f.Record.Language) {
			syntax := templateSyntax[f.Record.Path]
			d := declarations[f.Record.Path]
			injection := injections[f.Record.Path]
			router := routers[f.Record.Path]
			cached = typescript.CachedFacts{Facts: facts[f.Record.Path], TemplateSyntax: &syntax, Declarations: &d, Injections: &injection, Router: &router, Models: modelPayloads[f.Record.Path]}
		}
		if e := saveFacts(ctx, s, options.Repository, f.Record.Path, f.Record.ContentHash, version, cached, f.Source); e != nil {
			return summary, e
		}
	}
	if e := s.PromoteFactCache(ctx, options.Repository, stagedVersion(version), version, promote); e != nil {
		return summary, e
	}
	// Only the facts and the link output are read from here on; each
	// file's facts are released once its records are written.
	templates, templateSyntax, declarations, injections, routers, modelPayloads = nil, nil, nil, nil, nil, nil

	if e := linkCache.flush(records); e != nil {
		return summary, e
	}
	if options.CacheFallback == "" {
		keepHiddenRanges(ctx, s, options.Repository, scanned.Files)
	}

	diagnostics = append(diagnostics, linkedDiagnostics...)
	profileBoundary("wire-emit")
	writer := contract.NewWriter(output)
	if options.GeneratedAt == "" {
		options.GeneratedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if err := writer.Write(contract.Header{Type: "header", ContractVersion: contract.Version, Indexer: contract.Indexer{Name: "graphvein", Version: options.ExtractorVersion}, Repository: options.Repository, GeneratedAt: options.GeneratedAt}); err != nil {
		return summary, err
	}
	writer.Mask = records.Line
	for _, f := range scanned.Files {
		d, bad := dropped[f.Record.Path]
		if refusedStructure(f, facts[f.Record.Path], bad) {
			// Dropped while linking: only the record is written.
			f.Record.Precision = string(precision.BestEffort)
		}
		if err := writer.Write(f.Record); err != nil {
			return summary, err
		}
		if bad {
			diagnostics = append(diagnostics, d)
			continue
		}
		fileNode := fileNodes[f.Record.Path]
		nodes := append([]contract.Node{fileNode}, emittedNodes(f, facts[f.Record.Path])...)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].Identity < nodes[j].Identity })
		for _, n := range nodes {
			original := n.Identity
			n = records.Node(n)
			angularAttrs, angularOK := angularAttributes[original]
			accessAttrs, accessOK := tableAccessAttributes[original]
			if angularOK || accessOK {
				copy := map[string]any{}
				for key, value := range n.Attributes {
					copy[key] = value
				}
				if angularOK {
					copy["angular"] = angularAttrs
				}
				for key, value := range accessAttrs {
					copy[key] = value
				}
				n.Attributes = copy
			}
			if err := writer.Write(n); err != nil {
				return summary, err
			}
			summary.Nodes++
		}
		diagnostics = append(diagnostics, facts[f.Record.Path].Diagnostics...)
		delete(facts, f.Record.Path)
	}
	// The last link pass validated these very records.
	write := writer.Write
	if linkedValid {
		write = writer.WriteValidated
	}
	for _, n := range external {
		if err := write(n); err != nil {
			return summary, err
		}
		summary.Nodes++
	}
	for _, e := range edges {
		if err := write(e); err != nil {
			return summary, err
		}
		summary.Edges++
	}
	for i := range diagnostics {
		diagnostics[i] = checkedDiagnostic(diagnostics[i])
	}
	sort.SliceStable(diagnostics, func(i, j int) bool {
		if diagnostics[i].File != diagnostics[j].File {
			return diagnostics[i].File < diagnostics[j].File
		}
		return diagnostics[i].Code < diagnostics[j].Code
	})
	for _, d := range diagnostics {
		if err := writer.Write(d); err != nil {
			return summary, err
		}
		summary.Diagnostics++
	}
	err = writer.Close()
	if settled && now.Build != "" {
		now.Beside, now.BesideDigest = beside.Probes()
		summary.Inputs = &now
	}
	summary.Total = time.Since(started)
	return summary, err
}

// maskIdentities gives the linked nodes and edges, in place, the
// identities they are stored under (secretmask.Records) and returns the
// masker for the rest of the run's records. Links are made on the source's
// own text before it runs, so masking changes none.
func maskIdentities(external []contract.Node, edges []contract.Edge, files []scan.File, facts map[string]typescript.Facts, dropped map[string]contract.Diagnostic) *secretmask.Records {
	nodes := append([]contract.Node(nil), external...)
	for _, f := range files {
		if _, bad := dropped[f.Record.Path]; !bad {
			nodes = append(nodes, facts[f.Record.Path].Nodes...)
		}
	}
	records := secretmask.NewRecords(nodes)
	for i := range external {
		external[i] = records.Node(external[i])
	}
	for i := range edges {
		edges[i] = records.Edge(edges[i])
	}
	return records
}

// gormLink is gorm.Link; tests replace it to check the recover guard in
// safeGorm.
var gormLink = gorm.Link

// goVendorFiles reads the vendor/modules.txt next to each go.mod of the
// sources (the scanner skips vendor directories; the Go entry rows and the
// Go route row GR-P3 read whether a module builds from vendored copies,
// toolchain row GT-22).
func goVendorFiles(root string, sources map[string][]byte) map[string][]byte {
	out := map[string][]byte{}
	for file := range sources {
		if path.Base(file) != "go.mod" && path.Base(file) != "go.work" {
			// A module's vendor/ next to its go.mod, or a workspace's
			// next to its go.work (`go work vendor`, T104 VF A3).
			continue
		}
		dir := path.Dir(file)
		data, err := outside.ReadFile(root, path.Join(dir, "vendor", "modules.txt"))
		if err == nil {
			out[dir] = data
		}
	}
	return out
}

// safeGorm runs the GORM model pass so that a failure outside its
// per-module and per-table guards drops only the GORM records, as one
// diagnostic, never the index run (T018g5 Revision 2, C1).
func safeGorm(in gorm.Input) (nodes []contract.Node, edges []contract.Edge, diags []contract.Diagnostic) {
	defer func() {
		if v := recover(); v != nil {
			nodes, edges = nil, nil
			diags = []contract.Diagnostic{{Type: "diagnostic", Severity: "warning", Code: "schema_model_internal_error",
				Message: fmt.Sprintf("GORM models could not be linked: %v", v)}}
		}
	}()
	return gormLink(in)
}

// tableAccessLink is tableaccess.Link; tests replace it to check the
// recover guard in safeTableAccess.
var tableAccessLink = tableaccess.Link

// safeTableAccess runs the code-to-table link pass so that a failure outside
// its per-file guards (a group or aggregation step) drops only its edges and
// attributes, as one diagnostic, never the index run (R5-B3).
func safeTableAccess(in tableaccess.Input) (out tableaccess.Output) {
	defer func() {
		if v := recover(); v != nil {
			out = tableaccess.Output{Diagnostics: []contract.Diagnostic{{Type: "diagnostic", Severity: "warning", Code: tableaccess.InternalErrorCode,
				Message: fmt.Sprintf("table access could not be linked: %v", v)}}}
		}
	}()
	return tableAccessLink(in)
}

// dieselLink is the Diesel model pass; a test swaps it to check the
// recover guard in safeDiesel.
var dieselLink = diesel.Link

// safeDiesel runs the Diesel model pass so that a failure outside its own
// per-step guards drops only its records, as one diagnostic, never the
// index run (ADR 0062 Revision 2, C).
func safeDiesel(in diesel.Input) (nodes []contract.Node, edges []contract.Edge, diags []contract.Diagnostic) {
	defer func() {
		if v := recover(); v != nil {
			nodes, edges = nil, nil
			diags = []contract.Diagnostic{{Type: "diagnostic", Severity: "warning", Code: "schema_model_internal_error",
				Message: fmt.Sprintf("Diesel models could not be linked: %v", v)}}
		}
	}()
	return dieselLink(in)
}

func safeExtract(extract func(string, []byte, *parse.Node, string) (typescript.Facts, error), file string, source []byte, root *parse.Node, language string) (facts typescript.Facts, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("extracting %s: %v", file, v)
		}
	}()
	return extract(file, source, root, language)
}

// refusedScope is the BE-8 scope of a best-effort file refused for the
// parser's syntax flag, read from its text by the language's scanner.
func refusedScope(language string, source []byte) besteffort.Scope {
	switch language {
	case "java":
		return java.RefusedScope(source)
	case "c_sharp":
		return csharp.RefusedScope(source)
	}
	return besteffort.Scope{}
}

func extractFile(file string, source []byte, root *parse.Node, language string) (facts typescript.Facts, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("extracting %s: %v", file, v)
		}
	}()
	switch language {
	case "go":
		facts = golang.Extract(file, source, root)
	case "python":
		facts = python.Extract(file, source, root)
	case "rust":
		facts = rust.Extract(file, source, root)
	case "java":
		facts = java.Extract(file, source, root)
	case "c_sharp":
		facts = csharp.Extract(file, source, root)
	case "dart":
		facts = dart.Extract(file, source, root)
	default:
		facts = typescript.Extract(file, source, root)
	}
	return facts, nil
}

// linkGuarded runs one model front end's Link and turns a panic that
// escapes the front end's own isolated steps into a
// schema_model_internal_error diagnostic, so that front end's failure
// never stops the index or the other linkers (AGENTS.md: a failure while
// processing one part must not stop the others).
func linkGuarded(tool string, link func() ([]contract.Node, []contract.Edge, []contract.Diagnostic)) (nodes []contract.Node, edges []contract.Edge, diags []contract.Diagnostic) {
	defer func() {
		if r := recover(); r != nil {
			nodes, edges = nil, nil
			diags = []contract.Diagnostic{{Type: "diagnostic", File: ".", Severity: "warning", Code: "schema_model_internal_error", Message: fmt.Sprintf("the %s model front end could not be linked: %v", tool, r)}}
		}
	}()
	return link()
}

// dedupeExternalSystems keeps the first external_system node of each
// identity: every language pass builds it with outbound.ExternalSystemNode,
// so two passes naming one host give the same record.
func dedupeExternalSystems(nodes []contract.Node) []contract.Node {
	seen := map[string]bool{}
	out := nodes[:0]
	for _, n := range nodes {
		if n.Kind == outbound.KindExternalSystem {
			if seen[n.Identity] {
				continue
			}
			seen[n.Identity] = true
		}
		out = append(out, n)
	}
	return out
}

// routeKinds are the route nodes among nodes.
func routeKinds(nodes []contract.Node) []contract.Node {
	var out []contract.Node
	for _, n := range nodes {
		if n.Kind == "route" {
			out = append(out, n)
		}
	}
	return out
}

// declarationNodes maps the identity of every emitted source node of a
// kind a model declaration can have to its node (row MT-3).
func declarationNodes(files []scan.File, payloads map[string]typescript.Facts, dropped map[string]contract.Diagnostic) map[string]*contract.Node {
	out := map[string]*contract.Node{}
	for _, f := range files {
		if _, bad := dropped[f.Record.Path]; bad {
			continue
		}
		nodes := emittedNodes(f, payloads[f.Record.Path])
		for i := range nodes {
			if routeshape.DeclarationKind(nodes[i].Kind) {
				out[nodes[i].Identity] = &nodes[i]
			}
		}
	}
	return out
}

// emittedNodes are the declaration nodes a file's facts claim: none for a
// TypeScript or JavaScript file tree-sitter rejects (row TS-F2), whose
// facts the family extractors still read.
func emittedNodes(f scan.File, payload typescript.Facts) []contract.Node {
	if isTypeScript(f.Record.Language) && typescript.Rejected(payload) {
		return nil
	}
	return payload.Nodes
}

// reanchorWithheld applies row TS-F2 to the edges the family linkers
// built over a rejected file's facts: withheld maps each declaration the
// indexer does not emit to its file node (typescript.RejectedOwners). An
// edge from such a declaration (an owner relation: a client call it
// contains, a table it reads) is the file's; an edge to one (a handler, an
// injected class) cannot be restated for the file and is not emitted.
// Edges that become one (kind, source, target) merge their evidence, the
// strongest provenance and confidence kept.
func reanchorWithheld(edges []contract.Edge, withheld map[string]string) []contract.Edge {
	if len(withheld) == 0 {
		return edges
	}
	out := make([]contract.Edge, 0, len(edges))
	merged := map[[3]string]int{}
	for _, e := range edges {
		if _, ok := withheld[e.Target]; ok {
			continue
		}
		to, ok := withheld[e.Source]
		if !ok {
			if _, seen := merged[[3]string{e.Kind, e.Source, e.Target}]; !seen {
				merged[[3]string{e.Kind, e.Source, e.Target}] = len(out)
			}
			out = append(out, e)
			continue
		}
		e.Source = to
		key := [3]string{e.Kind, e.Source, e.Target}
		i, seen := merged[key]
		if !seen {
			merged[key] = len(out)
			out = append(out, e)
			continue
		}
		m := &out[i]
		m.Evidence = mergeEvidence(m.Evidence, e.Evidence)
		if e.Provenance == "fact" {
			m.Provenance = "fact"
		}
		if e.Confidence > m.Confidence {
			m.Confidence = e.Confidence
		}
	}
	return out
}

// mergeEvidence joins two evidence lists in source order without repeats.
func mergeEvidence(a, b []contract.Evidence) []contract.Evidence {
	all := append(append([]contract.Evidence(nil), a...), b...)
	sort.SliceStable(all, func(i, j int) bool {
		x, y := all[i], all[j]
		if x.File != y.File {
			return x.File < y.File
		}
		if x.Span.StartLine != y.Span.StartLine {
			return x.Span.StartLine < y.Span.StartLine
		}
		return x.Span.StartColumn < y.Span.StartColumn
	})
	out := all[:0]
	for i, e := range all {
		if i == 0 || e != all[i-1] {
			out = append(out, e)
		}
	}
	return out
}

// refusedStructure reports whether a file the scanner labelled precise
// (its language has a PL-L row of the precision rule table) claims no
// structure in this run, so its stored label must fall to best_effort: a
// file label promises the language's claim contract for the file, and a
// file whose structure was refused has nothing that contract covers. The
// server serves such a label with reason structure_refused.
//
// For Go (row PL-L1): a file dropped by validation, a file without a Go
// payload (not parsed: too large or a parse failure; not extracted; the
// payload capture failed), a file go/parser rejects (GS-F2) or a file with
// a lone CR (GS-F3). For Python (row PL-L2): a file dropped by
// validation, a file without a Python payload (not parsed or not
// extracted) or a file the reference Python rejects (PS-F2). For
// TypeScript, TSX and JavaScript (row PL-L3): a file dropped by
// validation, a file tree-sitter rejects (TS-F2) or one not parsed (over
// the size limit, a parse failure, an extraction failure; TS-F3). For Rust
// (row PL-L4): a file dropped by validation, a file without a Rust payload
// (not parsed or not extracted), a file in which tree-sitter reports a
// syntax error (RS-F2) or with a lone CR (RS-F3); labelUnrooted adds Rust
// files reached from no crate root.
func refusedStructure(f scan.File, payload typescript.Facts, dropped bool) bool {
	if f.Record.Precision != string(precision.Precise) {
		return false
	}
	if dropped {
		return true
	}
	switch f.Record.Language {
	case "go":
		return payload.Go == nil || payload.Go.Rejected || payload.Go.LoneCR
	case "python":
		return payload.Python == nil || payload.Python.Rejected
	case "rust":
		return payload.Rust == nil || payload.Rust.Rejected || payload.Rust.LoneCR
	}
	if isTypeScript(f.Record.Language) {
		// Row PL-L3: a file tree-sitter rejects (TS-F2) or one not parsed
		// or extracted (TS-F3).
		return typescript.Rejected(payload) || typescript.Unparsed(payload)
	}
	return false
}

// labelUnrooted lowers to best_effort the label of every Rust file of a
// precise language (row PL-L4) whose structure is claimed but which no
// crate root of a read Cargo.toml reaches, and returns one info diagnostic
// structure_unrooted per such file, which the server reads to serve the
// label with that reason (ADR 0071, T020 S4L). Such a file's declarations
// are claimed, but its imports are not resolved as a crate member and no
// oracle configuration compiles it, so its file label promises nothing the
// evidence covers. It runs on every pass of the link loop, before the file
// nodes are built, and depends only on that pass's inventory, so a later
// pass (more dropped files) recomputes the same diagnostics.
func labelUnrooted(files []scan.File, rsFiles map[string]typescript.Facts, r *rust.ModuleResolver) []contract.Diagnostic {
	if precision.FileLabel("rust") != string(precision.Precise) {
		return nil
	}
	var out []contract.Diagnostic
	for i := range files {
		f := &files[i]
		payload, ok := rsFiles[f.Record.Path]
		if f.Record.Language != "rust" || !ok || payload.Rust == nil || payload.Rust.Rejected || payload.Rust.LoneCR || !r.Unrooted(f.Record.Path) {
			continue
		}
		f.Record.Precision = string(precision.BestEffort)
		out = append(out, contract.Diagnostic{Type: "diagnostic", File: f.Record.Path, Severity: "info", Code: "structure_unrooted", Message: "no crate root of a read Cargo.toml reaches this file: its declarations are read, its imports are not resolved as a crate member, and its file label is best_effort (precision row PL-L4)"})
	}
	return out
}

// labelDocumentationCalls applies row DS-L1 to the linker-created call
// nodes: a client or IPC call in a documentation file that test scope did
// not label is labelled scope "documentation", unless the index holds
// production evidence for it (row DS-P). Nothing else changes.
func labelDocumentationCalls(nodes []contract.Node, rules, tests testscope.Rules) {
	evidence := testscope.DocEvidenceOf(nodes, tests)
	for i := range nodes {
		switch nodes[i].Kind {
		case "client_call", "ipc_call":
		default:
			continue
		}
		if nodes[i].Attributes == nil {
			nodes[i].Attributes = map[string]any{}
		}
		testscope.LabelDocs(nodes[i].Attributes, nodes[i].File, rules, evidence)
	}
}

// foldersOf are the folders that hold the files of the nodes of a kind.
func foldersOf(nodes []contract.Node, kind string) map[string]bool {
	out := map[string]bool{}
	for _, n := range nodes {
		if n.Kind == kind {
			out[path.Dir(n.File)] = true
		}
	}
	return out
}
