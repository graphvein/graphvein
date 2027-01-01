package server

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds the hashes graphvein.yaml keeps of a text of the code: that
// of a function marked as a login check, and of the route or the place a path
// value was set for. Such a hash stands in the file, in its preview and in the
// answer of an edit, so for a text with a hidden part it is the hash of the text
// as it may be shown (HM-7). The plain hash, which v0.4.4 wrote, still fits.

// TextMarks makes these hashes for one repository.
type TextMarks struct {
	ctx        context.Context
	store      store.Store
	repository string
	files      *confinedReader
	hidden     *hiddenFiles
}

// NewTextMarks reads the files below root, "" where there is no checkout.
func NewTextMarks(ctx context.Context, s store.Store, repository, root string) (*TextMarks, error) {
	hashes, err := s.FileHashes(ctx, repository)
	if err != nil {
		return nil, fmt.Errorf("reading file hashes: %w", err)
	}
	return &TextMarks{ctx: ctx, store: s, repository: repository, hidden: hiddenOf(s, repository),
		files: &confinedReader{root: root, hashes: hashes, reads: map[string]fileRead{}}}, nil
}

// file is the text of a file with its hidden ranges; ok is false when the file
// is not the one the index read.
func (m *TextMarks) file(file string) (data []byte, ranges []secretplaces.Range, ok bool) {
	if m.files.root == "" || m.files.hashes[file] == "" {
		return nil, nil, false
	}
	r := m.files.read(file)
	if r.state != "" {
		return nil, nil, false
	}
	data = normalized(r.data)
	hash := contract.ContentHash(data)
	if hash != m.files.hashes[file] {
		return nil, nil, false
	}
	return data, m.hidden.ranges(m.ctx, file, hash, secretplaces.Text(data)), true
}

// Hides reports a file with a hidden part, and one that can't be read now.
func (m *TextMarks) Hides(file string) bool {
	_, ranges, ok := m.file(file)
	return !ok || len(ranges) > 0
}

// Of is the hash graphvein.yaml may hold for a node; ok is false when its file
// can't be read as the index read it.
func (m *TextMarks) Of(n contract.Node) (hash string, ok bool) {
	data, ranges, ok := m.file(n.File)
	if !ok || n.Span == nil {
		return "", false
	}
	if len(ranges) == 0 {
		return n.ContentHash, true
	}
	start, end, ok := spanOffsets(data, *n.Span)
	if !ok {
		return "", false
	}
	masked := data[:len(data)-len(secretplaces.Text(data))]
	masked = append(append([]byte{}, masked...), secretplaces.Masked(secretplaces.Text(data), ranges)...)
	// A hash of more than the span may cover a hidden text of the rest.
	if whole := contract.ContentHash(data[start:end]) == n.ContentHash; whole && bytes.Equal(masked[start:end], data[start:end]) {
		return n.ContentHash, true
	}
	return contract.ContentHash(masked[start:end]), true
}

func spanOffsets(data []byte, s contract.Span) (start, end int, ok bool) {
	at := func(line, column int) int {
		from := 0
		for ; line > 1; line-- {
			k := bytes.IndexByte(data[from:], '\n')
			if k < 0 {
				return -1
			}
			from += k + 1
		}
		return from + column
	}
	start, end = at(s.StartLine, s.StartColumn), at(s.EndLine, s.EndColumn)
	return start, end, start >= 0 && start <= end && end <= len(data)
}

// Fits reports a kept hash that stands for the text of the node.
func (m *TextMarks) Fits(kept string, n contract.Node) bool {
	if kept == n.ContentHash {
		return true
	}
	hash, ok := m.Of(n)
	return ok && hash == kept
}

// markedFunction is the node of a marked function, or false.
func (m *TextMarks) markedFunction(c config.AccessCheck) (contract.Node, bool, error) {
	var ids []string
	for _, kind := range []string{"function", "method"} {
		if id, err := contract.Identity(kind, c.File, c.Function); err == nil {
			ids = append(ids, id)
		}
	}
	nodes, err := m.store.NodesByIdentity(m.ctx, m.repository, ids)
	if err != nil || len(nodes) == 0 {
		return contract.Node{}, false, err
	}
	return nodes[0], true, nil
}

// Access are the marks with the plain hash wherever the kept one fits, for a
// comparison with the index. They go into no answer.
func (m *TextMarks) Access(a config.Access) (config.Access, error) {
	checks := append([]config.AccessCheck(nil), a.Checks...)
	for i, c := range checks {
		if c.Hash == "" {
			continue
		}
		n, found, err := m.markedFunction(c)
		if err != nil {
			return a, err
		}
		if found && m.Fits(c.Hash, n) {
			checks[i].Hash = n.ContentHash
		}
	}
	a.Checks = checks
	return a, nil
}

// Document gives the input of the OpenAPI document what it needs to compare the
// kept hashes of path values.
func (m *TextMarks) Document(in *openapi.Input) error {
	in.Hides = m.Hides
	in.PathValues = append([]config.PathValue(nil), in.PathValues...)
	for i, v := range in.PathValues {
		if v.Registration == "" || !strings.HasPrefix(v.Key, config.PathValueRoutePrefix) {
			continue
		}
		nodes, err := m.store.NodesByIdentity(m.ctx, m.repository, []string{v.Key})
		if err != nil {
			return fmt.Errorf("reading route %s: %w", v.Key, err)
		}
		if len(nodes) != 1 {
			continue
		}
		if hash, ok := m.Of(nodes[0]); ok && hash != nodes[0].ContentHash {
			if in.Shown == nil {
				in.Shown = map[string]string{}
			}
			in.Shown[v.Key] = hash
			if v.Registration == nodes[0].ContentHash {
				in.PathValues[i].Registration = hash // the document shows it
			}
		}
	}
	return nil
}

// Renew writes the kept plain hashes of texts with a hidden part anew, for an
// edit of graphvein.yaml.
func (m *TextMarks) Renew(data []byte, cfg config.Config, mounts []openapi.Mount) ([]byte, error) {
	for _, c := range cfg.Access.Checks {
		n, found, err := m.markedFunction(c)
		if err != nil {
			return nil, err
		}
		if !found || c.Hash != n.ContentHash {
			continue
		}
		if c.Hash, _ = m.Of(n); c.Hash == "" || c.Hash == n.ContentHash {
			continue
		}
		if data, err = config.SetAccessCheck(data, c); err != nil {
			return nil, err
		}
	}
	hop := func(key, kept string) string {
		for _, mt := range mounts {
			if mt.Key == key && mt.Registration == kept && m.Hides(mt.File) {
				return routes.ShownRegistration(mt.Key, mt.Hop)
			}
		}
		return ""
	}
	for _, v := range cfg.Explorer.PathValues {
		hash := ""
		if strings.HasPrefix(v.Key, config.PathValueMountPrefix) {
			hash = hop(v.Key, v.Registration)
		} else if strings.HasPrefix(v.Key, config.PathValueRoutePrefix) {
			nodes, err := m.store.NodesByIdentity(m.ctx, m.repository, []string{v.Key})
			if err != nil {
				return nil, err
			}
			if len(nodes) == 1 && nodes[0].ContentHash == v.Registration {
				if hash, _ = m.Of(nodes[0]); hash == v.Registration {
					hash = ""
				}
			}
		}
		if hash == "" {
			continue
		}
		var err error
		if data, err = config.SetExplorerPathValue(data, v.Key, v.Value, hash); err != nil {
			return nil, err
		}
	}
	for _, p := range cfg.Routes.Prefixes {
		if hash := hop(p.Hop, p.Registration); hash != "" {
			p.Registration = hash
			var err error
			if data, err = config.SetRoutePrefix(data, p); err != nil {
				return nil, err
			}
		}
	}
	return data, nil
}
