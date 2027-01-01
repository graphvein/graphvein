package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// A flight is one answer being made. The first request after a start reads
// much of the index from the disk, which can take longer than the page, or a
// reload of it, waits. So the answer is made apart from the request that
// asked: it is finished although that request is gone, and a request that
// comes meanwhile waits for the same answer instead of starting again
// (ADR 0149).

// maxLeft is how many answers nobody waits for any more are still finished;
// beyond it the one left first is stopped.
const maxLeft = 4

// flights are the answers being made for one index.
type flights struct {
	mu      sync.Mutex
	running map[string]*flight
	// left are the flights without a waiting request, oldest first.
	left    []*flight
	stopped bool
	wg      sync.WaitGroup
}

type flight struct {
	key    string
	cancel context.CancelCauseFunc
	// done closes when rec holds the answer.
	done chan struct{}
	rec  *captureWriter
	// files are the files of the checkout the answer was made from.
	files *filesRead
	// waiting counts the requests waiting for it (under flights.mu).
	waiting int
}

func newFlights() *flights { return &flights{running: map[string]*flight{}} }

// join returns the flight of key, starting run when none is running. joined reports a flight started by another
// request; ok is false when the index is being closed.
func (fs *flights) join(r *http.Request, key string, run http.Handler) (f *flight, joined, ok bool) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fs.stopped {
		return nil, false, false
	}
	if f := fs.running[key]; f != nil {
		f.waiting++
		fs.keep(f)
		return f, true, true
	}
	// The values of the request without its end.
	ctx, cancel := context.WithCancelCause(context.WithoutCancel(r.Context()))
	f = &flight{key: key, cancel: cancel, done: make(chan struct{}), files: &filesRead{}, waiting: 1,
		rec: &captureWriter{header: http.Header{}, status: http.StatusOK}}
	fs.running[key] = f
	req := r.Clone(context.WithValue(ctx, filesReadKey{}, f.files))
	fs.wg.Add(1)
	go func() {
		defer fs.wg.Done()
		defer cancel(nil)
		func() {
			// net/http recovers a handler's panic only in its own goroutine.
			defer func() {
				if v := recover(); v != nil {
					f.rec = &captureWriter{header: http.Header{}, status: http.StatusOK}
					writeError(f.rec, http.StatusInternalServerError, "internal", fmt.Sprintf("internal error: %v", v))
				}
			}()
			run.ServeHTTP(f.rec, req)
		}()
		fs.mu.Lock()
		if fs.running[key] == f {
			delete(fs.running, key)
		}
		fs.keep(f)
		fs.mu.Unlock()
		close(f.done)
	}()
	return f, false, true
}

// keep takes f off the list of flights nobody waits for.
func (fs *flights) keep(f *flight) {
	for i, l := range fs.left {
		if l == f {
			fs.left = append(fs.left[:i:i], fs.left[i+1:]...)
			return
		}
	}
}

// wait waits for f's answer; false means ctx ended first and the request
// left the flight.
func (fs *flights) wait(ctx context.Context, f *flight) bool {
	select {
	case <-f.done:
		return true
	case <-ctx.Done():
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if f.waiting--; f.waiting > 0 {
		return false
	}
	select {
	case <-f.done:
		return false
	default:
	}
	fs.left = append(fs.left, f)
	if len(fs.left) > maxLeft {
		old := fs.left[0]
		fs.left = fs.left[1:]
		if fs.running[old.key] == old {
			delete(fs.running, old.key)
		}
		old.cancel(context.Canceled)
	}
	return false
}

// shutdown stops every flight and waits until none reads the store.
func (fs *flights) shutdown() {
	fs.mu.Lock()
	fs.stopped = true
	for _, f := range fs.running {
		f.cancel(errStopping)
	}
	for _, f := range fs.left {
		f.cancel(errStopping)
	}
	fs.mu.Unlock()
	fs.wg.Wait()
}

// answerWriteTime bounds how long the client may take to read an answer.
// Making it has no limit: the server's own write limit would cut an answer
// off that took long to make.
const answerWriteTime = 2 * time.Minute

// writeTo writes the recorded answer, with the cache header when it is set.
func (c *captureWriter) writeTo(w http.ResponseWriter, cache string) {
	for k, v := range c.header {
		w.Header()[k] = v
	}
	if cache != "" {
		w.Header().Set(cacheHeader, cache)
	}
	limitWrite(w)
	w.WriteHeader(c.status)
	w.Write(c.body.Bytes())
}

// limitWrite starts the time an answer may take to be read. A writer without
// a connection (a test's, a recorded answer) has no limit.
func limitWrite(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(answerWriteTime))
}
