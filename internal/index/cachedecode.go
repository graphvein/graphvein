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

// splitMark records whether a cached file has an entry point payload
// (TypeScriptFacts.Entry, GoFacts.Entry, PythonFacts.Entry, RustFacts.Entry),
// which is in a row of its own (store.EntryCachePath): only the entry point
// passes read the payload, and on a re-index whose passes are replayed
// (entry.Cache) they do not run. entryCache.restore and pyEntry read it when a
// pass runs; the TypeScript and Python passes check it (EntryValid) as the cache
// phase did, and a file whose payload the check refuses holds the same payload
// when parsed again, so replaying it changes nothing.
type splitMark struct{ elsewhere, inline bool }

// UnmarshalJSON implements json.Unmarshaler. A payload inside the file's row
// is the layout before ADR 0006 Revisions 3 and 4: a cache miss.
func (m *splitMark) UnmarshalJSON(data []byte) error {
	m.elsewhere = string(data) == "true"
	m.inline = !m.elsewhere && string(data) != "null"
	return nil
}

// The lazy types decode a fact cache entry with the entry point payload
// left out: their Entry field shadows the embedded one (encoding/json
// prefers the shallower field), as their TypeScript and Go fields shadow
// those of the embedded facts. Routes is shadowed for facts.CachedRoutes.
type lazyTSFacts struct {
	facts.TypeScriptFacts
	Entry splitMark `json:",omitempty"`
}

type lazyGoFacts struct {
	facts.GoFacts
	Entry splitMark `json:",omitempty"`
}

type lazyPyFacts struct {
	facts.PythonFacts
	Entry splitMark `json:",omitempty"`
}

// The split types encode a file's facts without its entry point payload; their
// fields shadow the embedded ones, as those of the lazy types do.
type splitFacts struct {
	facts.Facts
	TypeScript *splitTSFacts       `json:",omitempty"`
	Go         *splitGoFacts       `json:",omitempty"`
	Python     *splitPyFacts       `json:",omitempty"`
	Rust       *splitRustFacts     `json:",omitempty"`
	Routes     *facts.CachedRoutes `json:",omitempty"`
}

type splitCachedFacts struct {
	typescript.CachedFacts
	TypeScript *splitTSFacts       `json:",omitempty"`
	Routes     *facts.CachedRoutes `json:",omitempty"`
}

type splitTSFacts struct {
	facts.TypeScriptFacts
	Entry bool `json:",omitempty"`
}

type splitGoFacts struct {
	facts.GoFacts
	Entry bool `json:",omitempty"`
}

type splitPyFacts struct {
	facts.PythonFacts
	Entry bool `json:",omitempty"`
}

type splitRustFacts struct {
	facts.RustFacts
	Entry bool `json:",omitempty"`
}

// split is a cache entry to encode without its entry point payload, and the
// payload, nil when it has none.
func split(value any) (without, payload any, err error) {
	cached := func(r *facts.RouteFacts) (*facts.CachedRoutes, error) {
		if r == nil {
			return nil, nil
		}
		return r.Cached()
	}
	switch v := value.(type) {
	case typescript.CachedFacts:
		out := splitCachedFacts{CachedFacts: v}
		if out.Routes, err = cached(v.Facts.Routes); err != nil {
			return nil, nil, err
		}
		if t := v.Facts.TypeScript; t != nil {
			out.TypeScript = &splitTSFacts{TypeScriptFacts: *t, Entry: t.Entry != nil}
			if t.Entry != nil {
				return out, t.Entry, nil
			}
		}
		return out, nil, nil
	case facts.Facts:
		out := splitFacts{Facts: v}
		if out.Routes, err = cached(v.Routes); err != nil {
			return nil, nil, err
		}
		if v.TypeScript != nil {
			out.TypeScript = &splitTSFacts{TypeScriptFacts: *v.TypeScript}
		}
		if v.Go != nil {
			out.Go = &splitGoFacts{GoFacts: *v.Go}
		}
		if v.Python != nil {
			out.Python = &splitPyFacts{PythonFacts: *v.Python}
		}
		if v.Rust != nil {
			out.Rust = &splitRustFacts{RustFacts: *v.Rust}
		}
		// A file is of one language, so it has one payload.
		switch {
		case v.Go != nil && v.Go.Entry != nil:
			out.Go.Entry = true
			return out, v.Go.Entry, nil
		case v.Python != nil && v.Python.Entry != nil:
			out.Python.Entry = true
			return out, v.Python.Entry, nil
		case v.Rust != nil && v.Rust.Entry != nil:
			out.Rust.Entry = true
			return out, v.Rust.Entry, nil
		}
		return out, nil, nil
	}
	return value, nil, nil
}

type lazyRustFacts struct {
	facts.RustFacts
	Entry splitMark `json:",omitempty"`
}

type lazyCachedFacts struct {
	typescript.CachedFacts
	TypeScript *lazyTSFacts        `json:",omitempty"`
	Go         *lazyGoFacts        `json:",omitempty"`
	Routes     *facts.CachedRoutes `json:",omitempty"`
}

type lazyFacts struct {
	facts.Facts
	TypeScript *lazyTSFacts        `json:",omitempty"`
	Go         *lazyGoFacts        `json:",omitempty"`
	Python     *lazyPyFacts        `json:",omitempty"`
	Rust       *lazyRustFacts      `json:",omitempty"`
	Routes     *facts.CachedRoutes `json:",omitempty"`
}

// plain returns the decoded facts without the payload, and whether the
// entry held one.
func (l *lazyTSFacts) plain() (*facts.TypeScriptFacts, bool) {
	if l == nil {
		return nil, false
	}
	return &l.TypeScriptFacts, l.Entry.elsewhere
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
	return &l.GoFacts, l.Entry.elsewhere
}

func (l *lazyRustFacts) plain() (*facts.RustFacts, bool) {
	if l == nil {
		return nil, false
	}
	return &l.RustFacts, l.Entry.elsewhere
}

// decodeCached decodes and validates one cached entry for f, leaving its
// entry point payload out (splitMark). It reads nothing but its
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
		if json.Unmarshal(data, &lazy) != nil || lazy.TypeScript != nil && lazy.TypeScript.Entry.inline || lazy.Go != nil && lazy.Go.Entry.inline {
			return out
		}
		payload := lazy.CachedFacts
		if payload.Facts.Routes, err = lazy.Routes.Read(); err != nil {
			return out
		}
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
	if json.Unmarshal(data, &lazy) != nil || lazy.TypeScript != nil && lazy.TypeScript.Entry.inline || lazy.Go != nil && lazy.Go.Entry.inline ||
		lazy.Python != nil && lazy.Python.Entry.inline || lazy.Rust != nil && lazy.Rust.Entry.inline {
		return out
	}
	cached := lazy.Facts
	if cached.Routes, err = lazy.Routes.Read(); err != nil {
		return out
	}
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
