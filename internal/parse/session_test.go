package parse

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	ctx := context.Background()
	options := Options{CacheDir: filepath.Join(t.TempDir(), "cache")}
	s := NewSession(options)
	defer s.Close()
	jobs := []Job{{"typescript", []byte("const a = f(1)\n")}, {"javascript", []byte("g(")}, {"typescript", []byte("export default { a }\n")}}
	want, err := Batch(ctx, jobs, options)
	if err != nil {
		t.Fatal(err)
	}
	var kept *instance
	for i, job := range jobs {
		got := s.Parse(ctx, job)
		if got.Err != nil || got.SyntaxError != want[i].SyntaxError {
			t.Fatalf("job %d: %+v", i, got)
		}
		if d := treeDifference(got.Root, want[i].Root); d != "" {
			t.Errorf("job %d: %s", i, d)
		}
		if i == 0 {
			kept = s.w.instances["typescript"]
		}
	}
	if s.w.instances["typescript"] != kept {
		t.Error("the parser was not kept")
	}
	// A failed parse gives up its parser, not the session.
	parseHook = func(ctx context.Context, _ []byte) { <-ctx.Done() }
	t.Cleanup(func() { parseHook = nil })
	s.options.Timeout = 20 * time.Millisecond
	if got := s.Parse(ctx, jobs[0]); !errors.Is(got.Err, context.DeadlineExceeded) {
		t.Fatal(got.Err)
	}
	parseHook, s.options.Timeout = nil, 5*time.Second
	if got := s.Parse(ctx, jobs[0]); got.Err != nil {
		t.Fatal(got.Err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := s.Parse(ctx, jobs[1]); got.Err != nil {
		t.Fatalf("after Close: %v", got.Err)
	}
}
