package parse

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// Session parses files one after the other on the calling goroutine and
// keeps its parsers between them. Batch opens and closes a parser per call,
// which costs far more than parsing one small file; a caller that learns
// only from one file which to read next uses a Session. It is not safe for
// concurrent use.
type Session struct {
	options Options
	w       *worker
}

// NewSession returns a session; its first Parse opens a parser. Options.Workers
// is not used.
func NewSession(options Options) *Session {
	if options.Timeout <= 0 {
		options.Timeout = 5 * time.Second
	}
	if options.CacheDir == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			options.CacheDir = filepath.Join(dir, "graphvein", "wazero")
		}
	}
	return &Session{options: options}
}

// Parse reads one file as Batch does.
func (s *Session) Parse(ctx context.Context, job Job) Result {
	if s.w == nil {
		e, err := getEngine(ctx, s.options.CacheDir)
		if err != nil {
			return Result{Err: err}
		}
		s.w = &worker{e, map[string]*instance{}}
	}
	root, syntax, err := s.w.parse(ctx, FileTimeout(s.options.Timeout, len(job.Source)), job.Language, job.Source)
	return Result{Root: root, SyntaxError: syntax, Err: err}
}

// Close releases the parsers and the guest memory they hold. The session can
// be used again and then opens new ones.
func (s *Session) Close() error {
	var err error
	if s.w != nil {
		for _, i := range s.w.instances {
			if e := i.close(); err == nil {
				err = e
			}
		}
		s.w = nil
	}
	return err
}
