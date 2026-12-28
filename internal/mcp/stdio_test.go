package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/store"
)

// TestAnswersBeforeTheEnd: a client that closes its input right after its
// last request still gets every answer.
func TestAnswersBeforeTheEnd(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyFixtureTest(t, "../../testdata/fixtures/text-search", nil)
		indexRepository(t, root, w, "text")
		requests := strings.Join([]string{
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_text","arguments":{"text":"orders.created"}}}`,
			`{"jsonrpc":"2.0","id":"three","method":"tools/call","params":{"name":"status","arguments":{}}}`,
		}, "\n")
		for i := range 20 {
			// With and without a line end after the last request.
			in := requests + strings.Repeat("\n", i%2)
			var out bytes.Buffer
			server := New(Options{Root: root, Repository: "text", Store: s, Version: "test", Now: fixedNow})
			if err := server.Serve(t.Context(), strings.NewReader(in), &out); err != nil {
				t.Fatal(err)
			}
			server.Close()
			answered := map[string]bool{}
			dec := json.NewDecoder(&out)
			for {
				var m struct {
					ID     any             `json:"id"`
					Result json.RawMessage `json:"result"`
				}
				if err := dec.Decode(&m); err != nil {
					break
				}
				raw, _ := json.Marshal(m.ID)
				answered[string(raw)] = m.Result != nil
			}
			if !answered["1"] || !answered["2"] || !answered[`"three"`] {
				t.Fatalf("try %d: answers %v", i, answered)
			}
		}
	})
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, errors.New("closed") }

// TestInputEnd: what ends the wait at the end of the input, and what does not.
func TestInputEnd(t *testing.T) {
	const request = `{"jsonrpc":"2.0","id":7,"method":"tools/call"}` + "\n"
	for _, c := range []struct {
		name, in, answer string
		out              io.Writer
		waits            bool
	}{
		{"no request", `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n", "", io.Discard, false},
		{"not answered", request, "", io.Discard, true},
		{"answered", request, `{"jsonrpc":"2.0","id":7,"result":{}}` + "\n", io.Discard, false},
		{"another one answered", request, `{"jsonrpc":"2.0","id":"7","result":{}}` + "\n", io.Discard, true},
		{"half a batch answered", "[" + strings.TrimSpace(request) + `,{"jsonrpc":"2.0","id":8,"method":"tools/call"}]`, `[{"jsonrpc":"2.0","id":7,"result":{}}]`, io.Discard, true},
		{"cancelled", request + `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7.0}}` + "\n", "", io.Discard, false},
		{"broken output", request, "{}\n", brokenOutput{}, false},
		{"no JSON", "hello\n", "", io.Discard, false},
	} {
		const wait = 50 * time.Millisecond
		s := newStdio(strings.NewReader(c.in), c.out, wait)
		buffer := make([]byte, 16)
		read := 0
		for read < len(c.in) {
			n, err := s.Read(buffer)
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			read += n
		}
		if c.answer != "" {
			_, _ = stdout{s}.Write([]byte(c.answer))
		}
		started := time.Now()
		if _, err := s.Read(buffer); !errors.Is(err, io.EOF) {
			t.Errorf("%s: %v", c.name, err)
		}
		if waited := time.Since(started) >= wait; waited != c.waits {
			t.Errorf("%s: waited %v, want %v", c.name, waited, c.waits)
		}
	}
}
