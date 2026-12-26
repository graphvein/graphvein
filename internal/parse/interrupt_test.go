package parse

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zema1/wasitter"
)

// TestDeadlineStopsRunningParse checks, for each grammar, that a deadline
// ends a parse that is running (ADR 0115: tree-sitter looks at the flag and
// the clock itself) and that a garbage collection does not wait for the
// parse to end.
func TestDeadlineStopsRunningParse(t *testing.T) {
	engine, err := getEngine(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := worker{engine, map[string]*instance{}}
	defer func() {
		for _, i := range w.instances {
			i.close()
		}
	}()
	// The statement of each grammar, repeated to a file that parses for
	// a good part of a second.
	for language, statement := range map[string]string{
		"go":         "func f() { a(b, 1); c = d + 2 }\n",
		"python":     "x = [a, 'b', f(c)]\n",
		"typescript": "const a: T = b(`c${d}`, 1)\n",
	} {
		header := map[string]string{"go": "package p\n"}[language]
		source := []byte(header + strings.Repeat(statement, 1<<18/len(statement)))
		started := time.Now()
		done := make(chan struct{})
		collected := make(chan time.Duration, 1)
		go func() {
			time.Sleep(20 * time.Millisecond)
			runtime.GC()
			collected <- time.Since(started)
			close(done)
		}()
		if _, _, err := w.parse(context.Background(), 0, language, source); err != nil {
			t.Fatalf("%s: %v", language, err)
		}
		whole := time.Since(started)
		<-done
		if c := <-collected; c > whole*3/4 {
			t.Errorf("%s: a collection ended after %v, the parse after %v", language, c, whole)
		}
		started = time.Now()
		_, _, err := w.parse(context.Background(), whole/20, language, source)
		if !IsTimeout(err) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: deadline returned %v", language, err)
		}
		if stopped := time.Since(started); stopped > whole/2 {
			t.Errorf("%s: a deadline of %v stopped the parse after %v (the whole parse: %v)", language, whole/20, stopped, whole)
		}
	}
}

// TestParserClockStopsParse covers the parser's own clock, which stops a
// parse whose context was not served in time.
func TestParserClockStopsParse(t *testing.T) {
	engine, err := getEngine(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := worker{engine, map[string]*instance{}}
	if _, _, err := w.parse(context.Background(), 0, "go", []byte("package p\n")); err != nil {
		t.Fatal(err)
	}
	i := w.instances["go"]
	defer i.close()
	if err := i.parser.SetTimeoutMicros(1000); err != nil {
		t.Fatal(err)
	}
	source := []byte("package p\n" + strings.Repeat("var a = b(1)\n", 1<<18))
	if tree, err := i.parser.ParseContext(context.Background(), source, nil); !errors.Is(err, wasitter.ErrOperationLimit) {
		if tree != nil {
			tree.Close()
		}
		t.Fatalf("the parser's clock did not stop it: %v", err)
	}
}
