package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/store"
)

// The answers of the Overview are saved with the index at the end of a run,
// so that the first page after a start doesn't wait for the whole index to be
// read from the disk (ADR 0149, part 2). They are kept in the parse cache,
// under the fingerprint the answer cache uses and the program that made them:
// a saved answer is served only where the answer cache would serve one it
// made itself, and a store without them makes them anew.

// savedRequests are the cached requests of the Overview, as the web UI sends
// them (testdata/overview-requests.json, which
// web/src/sections/overview/requests.test.ts holds against the page).
var savedRequests = []string{
	"/api/v0/architecture?scope=production",
	"/api/v0/api/endpoints?scope=production&tier=all&transport=all",
	"/api/v0/schema/summary",
	"/api/v0/security",
	"/api/v0/unread/causes?limit=1&scope=production",
}

// answersFromSize is the size of the index from which on its answers are
// saved. Making them costs every run that found a change about what they save
// at one start, and without them the first Overview of an index of 60 MB is
// there after 2.5 s even from a disk that gives 50 MB a second (ADR 0149,
// part 2).
const answersFromSize = 64 << 20

// savedAnswer is one saved answer.
type savedAnswer struct {
	Type string          `json:"type"`
	Body json.RawMessage `json:"body"`
	// Files are the files of the checkout it was made from.
	Files []savedFile `json:"files,omitempty"`
}

type savedFile struct {
	File     string `json:"file"`
	Confined bool   `json:"confined,omitempty"`
	Sum      string `json:"sum"`
}

// answerKey is the key of a request in the answer cache. wait only decides
// whether the answer has to be newer than the files (answerCache.serve).
func answerKey(r *http.Request) string {
	q := r.URL.Query()
	q.Del("wait")
	return r.URL.Path + "?" + q.Encode()
}

func savedPath(key string) string { return store.LinkCachePath("answer" + key) }

// savedVersion names what besides the fingerprint decides an answer: the
// program, and the folder, which editor links name. "" when the program can't
// be told from another build; then nothing is saved or read.
func (o Options) savedVersion() string {
	program := o.Version
	if program == "" || program == "dev" || strings.HasSuffix(program, "+dirty") {
		build, ok := entrypoint.BuildDigest()
		if !ok {
			return ""
		}
		program = build
	}
	root, err := filepath.EvalSymlinks(o.Root)
	if err != nil {
		return ""
	}
	return "answers/" + program + "/" + digest(root)
}

// keepsAnswers reports whether the answers of opt's index are saved: those of
// a repository with its checkout. A project's depend on every member. Only a
// store in a file of this computer has them (store.Store.LocalSize): they name
// its folders, which a shared database must not hold.
func (o Options) keepsAnswers() bool { return o.Project == nil && o.project == nil && !o.noCheckout }

// SaveAnswers makes the answers of the Overview for the latest run of opt's
// repository and saves them through w, the writer store of that run. opt.Store
// may be w. A failure leaves the index as it is: the page then makes its
// answers itself.
func SaveAnswers(ctx context.Context, opt Options, w store.Store) error {
	if !opt.keepsAnswers() {
		return nil
	}
	size, local, err := w.LocalSize(ctx)
	if err != nil || !local {
		return err
	}
	from := opt.answersFrom
	if from == 0 {
		from = answersFromSize
	}
	version := opt.savedVersion()
	if version == "" || size < from {
		// None of an earlier run either: they would never be read again.
		paths := make([]string, 0, len(savedKeys))
		for key := range savedKeys {
			paths = append(paths, savedPath(key))
		}
		return w.DropFactCache(ctx, opt.Repository, paths)
	}
	ih := newIndexHandler(opt)
	defer ih.shutdown()
	ih.cache = newAnswerCache(ih, &cacheBudget{limit: cacheTotalLimit})
	fp, err := ih.fingerprint(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, request := range savedRequests {
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, request, nil)
		if err != nil {
			return err
		}
		ih.serve(&captureWriter{header: http.Header{}, status: http.StatusOK}, r)
		if err := ctx.Err(); err != nil {
			return err
		}
		key := answerKey(r)
		a := ih.cache.entries[key]
		if a == nil || a.fingerprint != fp {
			errs = append(errs, fmt.Errorf("no answer to keep for %s", request))
			continue
		}
		data, err := json.Marshal(a.saved())
		if err == nil {
			err = w.SaveFactCache(ctx, opt.Repository, savedPath(key), fp, version, data)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("saving the answer of %s: %w", request, err))
		}
	}
	return errors.Join(errs...)
}

// saveAnswers is SaveAnswers as a run calls it (indexrun.Options.Finish): the
// answers are made from the writer store itself.
func (o Options) saveAnswers(ctx context.Context, w store.Store) {
	o.Store = w
	if err := SaveAnswers(ctx, o, w); err != nil && ctx.Err() == nil {
		o.logger().Warn("saving the Overview answers failed; the first page after a restart loads slower", "error", err)
	}
}

func (a *cachedAnswer) saved() savedAnswer {
	out := savedAnswer{Type: a.header.Get("Content-Type"), Body: a.body}
	if a.files != nil {
		for at, sum := range a.files.seen {
			out.Files = append(out.Files, savedFile{File: at.file, Confined: at.confined, Sum: sum})
		}
		sort.Slice(out.Files, func(i, j int) bool {
			a, b := out.Files[i], out.Files[j]
			return a.File < b.File || a.File == b.File && !a.Confined && b.Confined
		})
	}
	return out
}

// load puts the saved answer of key into the cache and returns it; nil when
// there is none for fingerprint fp or, with wait, a file it was made from has
// changed.
func (c *answerCache) load(ctx context.Context, key, fp string, gen uint64, wait bool) *cachedAnswer {
	opt := c.ih.opt
	if !savedKeys[key] || !opt.keepsAnswers() {
		return nil
	}
	if _, local, err := opt.Store.LocalSize(ctx); err != nil || !local {
		return nil
	}
	version := opt.savedVersion()
	if version == "" {
		return nil
	}
	data, err := opt.Store.FactCache(ctx, opt.Repository, savedPath(key), fp, version)
	var s savedAnswer
	if err != nil || len(data) == 0 || json.Unmarshal(data, &s) != nil {
		return nil
	}
	files := &filesRead{seen: map[checkoutFile]string{}}
	for _, f := range s.Files {
		files.seen[checkoutFile{opt.Root, f.File, f.Confined}] = f.Sum
	}
	if wait && !files.unchanged() {
		return nil
	}
	header := http.Header{"Content-Type": {s.Type}, "Cache-Control": {"no-store"}}
	// The encoder of the API ends an answer with a line end.
	a := &cachedAnswer{fingerprint: fp, header: header, body: append([]byte(s.Body), '\n'), files: files}
	c.put(key, fp, gen, header, a.body, files)
	return a
}

var savedKeys = func() map[string]bool {
	out := map[string]bool{}
	for _, request := range savedRequests {
		if r, err := http.NewRequest(http.MethodGet, request, nil); err == nil {
			out[answerKey(r)] = true
		}
	}
	return out
}()
