// Package secretmask keeps the credentials written in source code out of
// the index (ADR 0122): out of the cached facts (Facts, Restore) and out of
// the records (Records). The rules are secretclass's; this package applies
// them to whole payloads.
package secretmask

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// A masked piece of a cached payload is the marker "<~start:length~>": where
// the piece stands in the file's normalized source. encoding/json writes
// every "<" as an escape, so no payload holds the marker by itself.
const (
	markerOpen  = "<~"
	markerClose = "~>"
)

// ErrRestore reports a cached payload whose markers do not fit the source.
var ErrRestore = errors.New("a masked fact cache entry does not fit its source")

// Facts returns a file's encoded facts (JSON as encoding/json writes it)
// with every literal of the source that may be a secret replaced by its
// position. The cache is only read together with the source of the same
// content hash, so Restore gives back the same bytes: no fact, link or
// count depends on the masking, and the store holds no secret.
func Facts(data, source []byte) []byte {
	text := string(source)
	return mask(data, text, secretclass.SourceLiterals(text))
}

func mask(data []byte, text string, literals []secretclass.Literal) []byte {
	if len(literals) == 0 {
		return data
	}
	// The strong pieces first: a literal that holds one is then masked
	// inside, and the rest of the literals follow.
	for _, strong := range []bool{true, false} {
		data = replace(data, text, literals, strong)
	}
	return replaceCut(data, text, literals)
}

// Checked masks each payload of one file as Facts does, with the proof that
// Restore gives the same bytes back. The error is a fault of this package:
// no source can cause it.
func Checked(source []byte, payloads ...[]byte) ([][]byte, error) {
	text := string(source)
	literals := secretclass.SourceLiterals(text)
	out := make([][]byte, len(payloads))
	for i, data := range payloads {
		out[i] = mask(data, text, literals)
		rest := data
		if err := restore(out[i], source, func(part []byte) error {
			if !bytes.HasPrefix(rest, part) {
				return errors.New("the masked facts do not read back")
			}
			rest = rest[len(part):]
			return nil
		}); err != nil {
			return nil, err
		}
		if len(rest) > 0 {
			return nil, errors.New("the masked facts do not read back")
		}
	}
	return out, nil
}

// cutPrefix is the shortest beginning of a literal replaceCut looks for.
const cutPrefix = 6

// replaceCut replaces what is left of a literal in a text the extractor
// shortened: its beginning.
func replaceCut(data []byte, source string, literals []secretclass.Literal) []byte {
	starts := map[[cutPrefix]byte]secretclass.Literal{}
	// begins has a bit for the first four bytes of each prefix (beginBit):
	// it rules out nearly every position of the payload without the map.
	var begins [1 << 10]uint64
	for _, l := range literals {
		old := source[l.Start:l.End]
		if len(old) <= cutPrefix || quoted(old) != old || !l.Strong && strings.ContainsAny(old, " /") {
			continue
		}
		prefix := [cutPrefix]byte([]byte(old[:cutPrefix]))
		starts[prefix] = l
		word, bit := beginBit(prefix[:])
		begins[word] |= bit
	}
	if len(starts) == 0 {
		return data
	}
	var out bytes.Buffer
	last := 0
	for i := 0; i+cutPrefix <= len(data); i++ {
		if data[i] == markerOpen[0] {
			// Only a marker holds "<" (encoding/json escapes it).
			i += bytes.Index(data[i:], []byte(markerClose)) + len(markerClose) - 1
			continue
		}
		if word, bit := beginBit(data[i:]); begins[word]&bit == 0 {
			continue
		}
		l, ok := starts[[cutPrefix]byte(data[i:i+cutPrefix])]
		if !ok {
			continue
		}
		n := cutPrefix
		for n < l.End-l.Start && i+n < len(data) && data[i+n] == source[l.Start+n] {
			n++
		}
		for n > 0 && l.Start+n < len(source) && !utf8.RuneStart(source[l.Start+n]) {
			n--
		}
		if n < cutPrefix {
			continue
		}
		if last == 0 {
			out.Grow(len(data) + len(data)/8)
		}
		out.Write(data[last:i])
		out.WriteString(marker(l.Start, n))
		last = i + n
		i = last - 1
	}
	if last == 0 {
		return data
	}
	out.Write(data[last:])
	return out.Bytes()
}

// beginBit is the place of a text's first four bytes in replaceCut's set of
// 65,536 bits.
func beginBit(text []byte) (word uint32, bit uint64) {
	h := binary.LittleEndian.Uint32(text) * 2654435761 >> 16
	return h >> 6, 1 << (h & 63)
}

func marker(start, length int) string {
	return markerOpen + strconv.Itoa(start) + ":" + strconv.Itoa(length) + markerClose
}

func replace(data []byte, source string, literals []secretclass.Literal, strong bool) []byte {
	type pair struct{ old, marker string }
	seen := map[string]bool{}
	var pairs []pair
	for _, l := range literals {
		if l.Strong != strong {
			continue
		}
		old := quoted(source[l.Start:l.End])
		if seen[old] {
			continue
		}
		seen[old] = true
		pairs = append(pairs, pair{old, marker(l.Start, l.End-l.Start)})
	}
	if len(pairs) == 0 {
		return data
	}
	sort.SliceStable(pairs, func(i, j int) bool { return len(pairs[i].old) > len(pairs[j].old) })
	list := make([]string, 0, 2*len(pairs))
	for _, p := range pairs {
		list = append(list, p.old, p.marker)
	}
	replacer := strings.NewReplacer(list...)
	var out bytes.Buffer
	out.Grow(len(data) + len(data)/8)
	// The markers of an earlier pass are left alone.
	for len(data) > 0 {
		i := bytes.Index(data, []byte(markerOpen))
		if i < 0 {
			replacer.WriteString(&out, string(data)) // a Buffer gives no error
			break
		}
		replacer.WriteString(&out, string(data[:i]))
		end := i + bytes.Index(data[i:], []byte(markerClose)) + len(markerClose)
		out.Write(data[i:end])
		data = data[end:]
	}
	return out.Bytes()
}

// quoted is a text as encoding/json writes it inside a string.
func quoted(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return s
	}
	return string(b[1 : len(b)-1])
}

// Restore undoes Facts with the same source.
func Restore(data, source []byte) ([]byte, error) {
	if !bytes.Contains(data, []byte(markerOpen)) {
		return data, nil
	}
	var out bytes.Buffer
	out.Grow(len(data) + len(data)/8)
	if err := restore(data, source, func(part []byte) error {
		_, err := out.Write(part)
		return err
	}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// restore gives the parts of what Restore returns, one after the other.
func restore(data, source []byte, give func([]byte) error) error {
	for {
		i := bytes.Index(data, []byte(markerOpen))
		if i < 0 {
			return give(data)
		}
		if err := give(data[:i]); err != nil {
			return err
		}
		data = data[i+len(markerOpen):]
		end := bytes.Index(data, []byte(markerClose))
		if end < 0 {
			return ErrRestore
		}
		from, length, ok := strings.Cut(string(data[:end]), ":")
		start, err1 := strconv.Atoi(from)
		n, err2 := strconv.Atoi(length)
		if !ok || err1 != nil || err2 != nil || start < 0 || n < 0 || start > len(source) || n > len(source)-start {
			return fmt.Errorf("%w (position %s)", ErrRestore, data[:end])
		}
		if err := give([]byte(quoted(string(source[start : start+n])))); err != nil {
			return err
		}
		data = data[end+len(markerClose):]
	}
}
