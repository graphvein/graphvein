package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"sync"
	"time"
)

// The SDK ends a session as soon as its input ends: it cancels the calls it
// is still answering and writes none of their answers. A client that writes
// its requests and closes standard input at once (a script, a pipe) would
// lose them. stdio therefore reports the end of the input only when every
// request read from it is answered.

// answerWait is how long the end of the input waits for the answers at most.
// It is longer than any tool takes; it ends a session whose answer never
// comes.
const answerWait = 2 * time.Minute

// stdio follows the requests and answers of one session as its input and
// output pass through reader and writer.
type stdio struct {
	in   io.Reader
	out  io.Writer
	wait time.Duration

	// unread holds input that is not a whole message yet. Only Read, which
	// one goroutine calls, uses it.
	unread []byte

	mu sync.Mutex
	// open are the requests read and not answered, by id.
	open map[string]bool
	// broken is set when the output fails: no answer can be written then.
	broken bool
	// changed is signalled when open or broken changes.
	changed chan struct{}
}

func newStdio(in io.Reader, out io.Writer, wait time.Duration) *stdio {
	return &stdio{in: in, out: out, wait: wait, open: map[string]bool{}, changed: make(chan struct{}, 1)}
}

// Read passes the input on and holds its end back until every request read
// is answered.
func (s *stdio) Read(p []byte) (int, error) {
	n, err := s.in.Read(p)
	if n > 0 || err != nil {
		s.unread = append(s.unread, p[:n]...)
		if err != nil || bytes.IndexByte(p[:n], '\n') >= 0 {
			s.unread = s.follow(s.unread, func(m message, cancelled string) {
				if m.Method != "" && m.ID != nil {
					s.open[idKey(m.ID)] = true
				}
				// Whoever cancels a request does not wait for its answer, and
				// the SDK may write none.
				delete(s.open, cancelled)
			})
		}
	}
	if !errors.Is(err, io.EOF) {
		return n, err
	}
	if n > 0 {
		// The end is reported by the next call, after these bytes.
		return n, nil
	}
	timeout := time.NewTimer(s.wait)
	defer timeout.Stop()
	for !s.done() {
		select {
		case <-s.changed:
		case <-timeout.C:
			return 0, err
		}
	}
	return 0, err
}

// Close leaves the input open: it is the caller's.
func (s *stdio) Close() error { return nil }

func (s *stdio) done() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.broken || len(s.open) == 0
}

// message is what stdio reads of a JSON-RPC message.
type message struct {
	ID     any    `json:"id"`
	Method string `json:"method"`
	Params struct {
		RequestID any `json:"requestId"`
	} `json:"params"`
}

// follow gives every whole message of data to note, a batch one by one, and
// returns the rest. What is no JSON is dropped: the SDK ends the session on
// it.
func (s *stdio) follow(data []byte, note func(m message, cancelled string)) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		dec := json.NewDecoder(bytes.NewReader(data))
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return data
			}
			return nil
		}
		data = data[dec.InputOffset():]
		batch := []json.RawMessage{raw}
		if raw[0] == '[' {
			batch = nil
			_ = json.Unmarshal(raw, &batch)
		}
		for _, one := range batch {
			var m message
			d := json.NewDecoder(bytes.NewReader(one))
			d.UseNumber()
			// A field of another type is left empty; the rest is still read.
			_ = d.Decode(&m)
			cancelled := ""
			if m.Method == "notifications/cancelled" {
				cancelled = idKey(m.Params.RequestID)
			}
			note(m, cancelled)
		}
	}
}

// idKey is a request id as a map key: 1 and "1" are two ids, 1 and 1.0 one.
func idKey(id any) string {
	switch id := id.(type) {
	case string:
		return "s" + id
	case json.Number:
		if f, err := id.Float64(); err == nil && f == float64(int64(f)) {
			if _, err := id.Int64(); err != nil {
				return "n" + strconv.FormatInt(int64(f), 10)
			}
		}
		return "n" + id.String()
	}
	return ""
}

// stdout is the writer side of stdio.
type stdout struct{ s *stdio }

// Write passes one message on; an answer closes its request.
func (o stdout) Write(p []byte) (int, error) {
	n, err := o.s.out.Write(p)
	if err != nil {
		o.s.mu.Lock()
		o.s.broken = true
		o.s.mu.Unlock()
	} else {
		o.s.follow(p, func(m message, _ string) {
			if m.Method == "" {
				delete(o.s.open, idKey(m.ID))
			}
		})
	}
	select {
	case o.s.changed <- struct{}{}:
	default:
	}
	return n, err
}

// Close leaves the output open, as the SDK's own standard transport does.
func (stdout) Close() error { return nil }
