package secretplaces

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// This file keeps the ranges of files, so that they are found once for each
// content. An index run finds them for the files it read; a program that shows
// a file it has no ranges for finds them itself.

// Kept are ranges by Key. They hold positions and nothing of a text.
type Kept map[string][]Range

// Key names a file with one content: the ranges depend on both.
func Key(file, contentHash string) string {
	sum := sha256.Sum256([]byte(file + "\x00" + contentHash))
	return hex.EncodeToString(sum[:12])
}

// Source is a file whose ranges are kept.
type Source struct {
	File, ContentHash string
	Data              []byte
}

// Keep are the ranges of the files: those of before where it has them, and new
// ones for the others, made side by side. It ends early with ctx.
func Keep(ctx context.Context, files []Source, before Kept) (kept Kept, made int) {
	kept = make(Kept, len(files))
	var next, count atomic.Int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range max(1, runtime.GOMAXPROCS(0)) {
		wg.Go(func() {
			var f finder
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(files) {
					return
				}
				key := Key(files[i].File, files[i].ContentHash)
				ranges, ok := before[key]
				if !ok {
					ranges = f.ranges(files[i].File, Text(files[i].Data))
					count.Add(1)
				}
				mu.Lock()
				kept[key] = ranges
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return kept, int(count.Load())
}

// Encode writes the ranges as text: a line for each file, with the distance
// of each range from the end of the one before and its length.
func (k Kept) Encode() []byte {
	var b bytes.Buffer
	for key, ranges := range k {
		b.WriteString(key)
		at := 0
		for _, r := range ranges {
			b.WriteByte(' ')
			b.WriteString(strconv.Itoa(r.Start - at))
			b.WriteByte('+')
			b.WriteString(strconv.Itoa(r.End - r.Start))
			at = r.End
		}
		b.WriteByte('\n')
	}
	b.WriteString(sumLine + sumOf(b.Bytes()) + "\n")
	return b.Bytes()
}

// sumLine starts the last line, the sum of the lines before it. A cut or
// changed row would open what it hides.
const sumLine = "sum "

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// DecodeKept reads what Encode wrote.
func DecodeKept(data []byte) (Kept, error) {
	out := Kept{}
	body, end, ok := bytes.Cut(data, []byte(sumLine))
	if !ok || strings.TrimSpace(string(end)) != sumOf(body) {
		return nil, errors.New("reading the hidden ranges: the row is damaged")
	}
	data = body
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		key, rest, _ := strings.Cut(lines.Text(), " ")
		var ranges []Range
		at := 0
		for _, part := range strings.Fields(rest) {
			gap, length, ok := strings.Cut(part, "+")
			g, err := strconv.Atoi(gap)
			n, err2 := strconv.Atoi(length)
			if !ok || err != nil || err2 != nil || g < 0 || n < 1 {
				return nil, fmt.Errorf("reading the hidden ranges: %q is no range", part)
			}
			ranges = append(ranges, Range{at + g, at + g + n})
			at += g + n
		}
		out[key] = ranges
	}
	return out, lines.Err()
}
