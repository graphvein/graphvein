package parse

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestLexerErrorLoopEndsAtDeadline parses the inputs that made tree-sitter's
// own stop useless (ADR 0115): in the error state its lexer skips a
// character no token starts with and lets the external scanner read ahead
// again, all inside one parser operation. Dart's scanner reads to the end of
// the line, so a run of such characters takes time quadratic in its length
// without one look at the flag or the clock.
func TestLexerErrorLoopEndsAtDeadline(t *testing.T) {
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
	good := []byte("class A { int b() => 1; }\n")
	if _, _, err := w.parse(context.Background(), 0, "dart", good); err != nil {
		t.Fatal(err)
	}
	const deadline = 300 * time.Millisecond
	for name, source := range map[string]string{"U+007F": strings.Repeat("\x7f", 32<<10), "é": strings.Repeat("é", 16<<10)} {
		before := w.instances["dart"]
		stop, longest := make(chan struct{}), make(chan time.Duration)
		go func() {
			var most time.Duration
			for {
				select {
				case <-stop:
					longest <- most
					return
				case <-time.After(5 * time.Millisecond):
					started := time.Now()
					runtime.GC()
					most = max(most, time.Since(started))
				}
			}
		}()
		started := time.Now()
		_, _, err := w.parse(context.Background(), deadline, "dart", []byte(source))
		took := time.Since(started)
		close(stop)
		if collection := <-longest; collection > 2*time.Second {
			t.Errorf("%s: a collection waited %v", name, collection)
		}
		if !IsTimeout(err) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: %v after %v, want the deadline", name, err, took)
		}
		if took > deadline+2*time.Second {
			t.Errorf("%s: stopped after %v with a deadline of %v", name, took, deadline)
		}
		// The stopped instance is given up; the next file gets a new one.
		if _, _, err := w.parse(context.Background(), 0, "dart", good); err != nil {
			t.Errorf("%s: the next file: %v", name, err)
		}
		if w.instances["dart"] == before && IsTimeout(err) {
			t.Errorf("%s: the stopped instance was used again", name)
		}
	}
}

// TestTrappedInstanceIsNotReused ends a C# parse with a trap in the guest,
// which leaves its memory damaged, and checks that no later file sees it.
func TestTrappedInstanceIsNotReused(t *testing.T) {
	engine, err := getEngine(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := worker{engine, map[string]*instance{}}
	good := []byte("class A { int B() { return 1; } }\n")
	if _, _, err := w.parse(context.Background(), 0, "c_sharp", good); err != nil {
		t.Fatal(err)
	}
	before := w.instances["c_sharp"]
	_, _, err = w.parse(context.Background(), 0, "c_sharp", []byte(strings.Repeat(">\"[", 16<<10/3)))
	if err == nil || IsTimeout(err) {
		t.Fatalf("the parse did not trap: %v", err)
	}
	if w.instances["c_sharp"] != nil {
		t.Fatal("the trapped instance was kept")
	}
	if !before.module.IsClosed() {
		t.Error("the trapped module is still open")
	}
	root, syntaxError, err := w.parse(context.Background(), 0, "c_sharp", good)
	if err != nil || syntaxError || root.Children[0].Kind != "class_declaration" {
		t.Fatalf("the next file: %v %v", err, syntaxError)
	}
	w.instances["c_sharp"].close()
}
