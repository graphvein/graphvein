package index

import (
	"encoding/json"
	"fmt"
	"runtime"
	"runtime/debug"
	"sync"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/template"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/secretmask"
)

// cacheDecoded is what one fact cache entry decodes to: at most one of
// template, payload and facts when the entry is replayed; invalid (with
// the offending record) when a TypeScript entry's syntax fields miss but
// its graph records are malformed; all empty on a miss. deferred marks a
// replayed entry that holds an entry point payload, left undecoded.
type cacheDecoded struct {
	template *template.Facts
	payload  *typescript.CachedFacts
	facts    *typescript.Facts
	deferred bool
	record   any
	invalid  error
	// panicked holds a panic raised while decoding, raised again on the
	// emitting goroutine (wait), as if the decode had run there.
	panicked any
	stack    string
}

// entryMark records whether a cached entry holds an entry point payload
// (TypeScriptFacts.Entry, GoFacts.Entry, RustFacts.Entry) without decoding it: only the
// entry point passes read the payload, and on a re-index whose passes are
// replayed (entry.Cache) they do not run. entryCache.restore decodes it
// from the same fact cache row when a pass runs; the TypeScript and Python
// passes check it (EntryValid) as the cache phase did, and a file
// whose payload the check refuses holds the same payload when parsed
// again, so replaying it changes nothing.
type entryMark bool

// UnmarshalJSON implements json.Unmarshaler: it notes a value other than
// null and keeps none of it.
func (m *entryMark) UnmarshalJSON(data []byte) error {
	*m = entryMark(len(data) > 0 && string(data) != "null")
	return nil
}

// The lazy types decode a fact cache entry with the entry point payload
// left out: their Entry field shadows the embedded one (encoding/json
// prefers the shallower field), as their TypeScript and Go fields shadow
// those of the embedded facts.
type lazyTSFacts struct {
	facts.TypeScriptFacts
	Entry entryMark `json:",omitempty"`
}

type lazyGoFacts struct {
	facts.GoFacts
	Entry entryMark `json:",omitempty"`
}

type lazyPyFacts struct {
	facts.PythonFacts
	Entry splitMark `json:",omitempty"`
}

// splitMark reads the Entry of a cached Python file, whose payload is in a
// row of its own (store.EntryCachePath): true when there is one.
type splitMark struct{ elsewhere, inline bool }

// UnmarshalJSON implements json.Unmarshaler. A payload inside the file's row
// is the layout before ADR 0006 Revision 3: a cache miss.
func (m *splitMark) UnmarshalJSON(data []byte) error {
	m.elsewhere = string(data) == "true"
	m.inline = !m.elsewhere && string(data) != "null"
	return nil
}

// splitFacts and splitPyFacts encode a Python file's facts without its
// entry point payload; their fields shadow the embedded ones, as those of
// the lazy types do.
type splitFacts struct {
	facts.Facts
	Python *splitPyFacts `json:",omitempty"`
}

type splitPyFacts struct {
	facts.PythonFacts
	Entry bool `json:",omitempty"`
}

type lazyRustFacts struct {
	facts.RustFacts
	Entry entryMark `json:",omitempty"`
}

type lazyCachedFacts struct {
	typescript.CachedFacts
	TypeScript *lazyTSFacts `json:",omitempty"`
	Go         *lazyGoFacts `json:",omitempty"`
}

type lazyFacts struct {
	facts.Facts
	TypeScript *lazyTSFacts   `json:",omitempty"`
	Go         *lazyGoFacts   `json:",omitempty"`
	Python     *lazyPyFacts   `json:",omitempty"`
	Rust       *lazyRustFacts `json:",omitempty"`
}

// plain returns the decoded facts without the payload, and whether the
// entry held one.
func (l *lazyTSFacts) plain() (*facts.TypeScriptFacts, bool) {
	if l == nil {
		return nil, false
	}
	return &l.TypeScriptFacts, bool(l.Entry)
}

func (l *lazyPyFacts) plain() (*facts.PythonFacts, bool) {
	if l == nil {
		return nil, false
	}
	return &l.PythonFacts, l.Entry.elsewhere
}

func (l *lazyGoFacts) plain() (*facts.GoFacts, bool) {
	if l == nil {
		return nil, false
	}
	return &l.GoFacts, bool(l.Entry)
}

func (l *lazyRustFacts) plain() (*facts.RustFacts, bool) {
	if l == nil {
		return nil, false
	}
	return &l.RustFacts, bool(l.Entry)
}

// decodeCached decodes and validates one cached entry for f, leaving its
// entry point payload undecoded (entryMark). It reads nothing but its
// arguments, so entries decode in parallel.
func decodeCached(f scan.File, data []byte) (out cacheDecoded) {
	if len(data) == 0 {
		return out
	}
	data, err := secretmask.Restore(data, f.Source)
	if err != nil {
		// The entry does not fit the source: a miss.
		return out
	}
	if f.Record.Language == "html" {
		var cachedTemplate template.Facts
		if json.Unmarshal(data, &cachedTemplate) == nil && cachedTemplate.Valid() {
			out.template = &cachedTemplate
		}
		return out
	}
	if isTypeScript(f.Record.Language) {
		var lazy lazyCachedFacts
		if json.Unmarshal(data, &lazy) != nil {
			return out
		}
		payload := lazy.CachedFacts
		var tsEntry, goEntry bool
		payload.Facts.TypeScript, tsEntry = lazy.TypeScript.plain()
		payload.Facts.Go, goEntry = lazy.Go.plain()
		if payload.Exports != nil {
			// EntryValid checks the payload version here, the payload
			// itself when the pass reads it.
			if payload.TemplateSyntax.Valid() && payload.Declarations.Matches(payload.TemplateSyntax) && payload.Injections.Valid() && payload.Router.Valid() && (payload.Models == nil || payload.Models.Valid()) && payload.Facts.TypeScript.EntryValid() && payload.Facts.AngularJS.Valid() {
				out.payload, out.deferred = &payload, tsEntry || goEntry
			} else if record, e := validateLocal(f, payload.Facts); e != nil {
				out.record, out.invalid = record, e
			}
		}
		return out
	}
	var lazy lazyFacts
	if json.Unmarshal(data, &lazy) != nil || lazy.Python != nil && lazy.Python.Entry.inline {
		return out
	}
	cached := lazy.Facts
	var tsEntry, goEntry, pyEntry, rsEntry bool
	cached.TypeScript, tsEntry = lazy.TypeScript.plain()
	cached.Go, goEntry = lazy.Go.plain()
	cached.Python, pyEntry = lazy.Python.plain()
	cached.Rust, rsEntry = lazy.Rust.plain()
	// The Python and Rust payloads' versions are checked here
	// (EntryVersion), the payloads themselves (EntryValid) when their passes
	// read them.
	if cached.Exports != nil && cached.Tauri.Valid() && cached.AngularJS.Valid() && cached.Python.ModelsValid() && cached.Python.ShapeValid() && cached.Python.AlembicValid() && (f.Record.Language != "python" || cached.Python != nil && cached.Python.EntryVersion == facts.PyEntryVersion) && cached.Rust.QueriesValid() && cached.Rust.ShapeValid() && cached.Rust.OutboundValid() && cached.Go.ModelsValid() && (f.Record.Language != "go" || cached.Go != nil && cached.Go.LoneCR == f.LoneCR) && (f.Record.Language != "rust" || cached.Rust != nil && cached.Rust.LoneCR == f.LoneCR) && (f.Record.Language != "rust" || cached.Rust.EntryVersion == facts.RsEntryVersion) && (!bestEffort(f.Record.Language) || cached.BestEffort.Valid()) && (f.Record.Language != "java" || cached.Java.Valid()) {
		out.facts, out.deferred = &cached, tsEntry || goEntry || pyEntry || rsEntry
	}
	return out
}

// cacheLookup is one entry being decoded.
type cacheLookup struct {
	servedBy string
	done     chan struct{}
	result   cacheDecoded
}

// wait returns the decoded entry, raising a decode panic here.
func (l *cacheLookup) wait() cacheDecoded {
	<-l.done
	if l.result.panicked != nil {
		panic(fmt.Sprintf("%v\n(decoding a fact cache entry)\n%s", l.result.panicked, l.result.stack))
	}
	return l.result
}

// cacheWindow bounds the entries read and not yet decoded.
const cacheWindow = 64

// cacheDecoder decodes fact cache entries on GOMAXPROCS goroutines.
type cacheDecoder struct {
	window chan struct{}
	wg     sync.WaitGroup
	limit  chan struct{}
}

func newCacheDecoder() *cacheDecoder {
	return &cacheDecoder{window: make(chan struct{}, cacheWindow), limit: make(chan struct{}, runtime.GOMAXPROCS(0))}
}

// decode starts decoding data for f; it blocks while cacheWindow entries
// wait.
func (d *cacheDecoder) decode(f scan.File, data []byte, servedBy string) *cacheLookup {
	return d.decodeWith(f, data, servedBy, decodeCached)
}

// decodeWith is decode with another pure decoding function (decodeStaged).
func (d *cacheDecoder) decodeWith(f scan.File, data []byte, servedBy string, decodeEntry func(scan.File, []byte) cacheDecoded) *cacheLookup {
	l := &cacheLookup{servedBy: servedBy, done: make(chan struct{})}
	d.window <- struct{}{}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.limit <- struct{}{}
		defer func() {
			if r := recover(); r != nil {
				l.result = cacheDecoded{panicked: r, stack: string(debug.Stack())}
			}
			<-d.limit
			<-d.window
			close(l.done)
		}()
		l.result = decodeEntry(f, data)
	}()
	return l
}

// stop waits for every decode started, so none outlives the run.
func (d *cacheDecoder) stop() { d.wg.Wait() }
