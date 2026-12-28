package server

import (
	"path"
	"strconv"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/query"
)

// placeDoc is how a client looks at a place in the code: with the source
// endpoint and in the editor.
type placeDoc struct {
	// Source is the id GET /api/v0/source takes, with the place's line; ""
	// for a file the latest index does not hold, whose text is not served.
	Source string         `json:"source"`
	IDE    *query.IDELink `json:"ide"`
}

// placeFinder makes the placeDoc of files and lines the server names itself.
type placeFinder struct {
	p      *presenter
	hashes map[string]string
}

func (h *apiHandler) placeFinder(hashes map[string]string, editor *editorChoice) placeFinder {
	return h.placeFinderNoting(hashes, editor, nil)
}

// placeFinderNoting is placeFinder that notes the files it reads.
func (h *apiHandler) placeFinderNoting(hashes map[string]string, editor *editorChoice, noted *filesRead) placeFinder {
	files := &confinedReader{root: h.opt.Root, hashes: hashes, reads: map[string]fileRead{}, noted: noted}
	return placeFinder{p: h.newPresenterReading(hashes, editor, files.bytes), hashes: hashes}
}

func (f placeFinder) at(file string, line *int) placeDoc {
	if !contract.ValidPath(file, false) {
		return placeDoc{}
	}
	n := max(derefLine(line), 1)
	out := placeDoc{IDE: f.p.node(contract.Node{File: file, Span: &contract.Span{StartLine: n, EndLine: n}}).IDE}
	if !f.p.noCheckout {
		out.Source = storedFileID(file, f.hashes)
	}
	return out
}

// storedFileID is the identity of a stored file, "" for any other.
func storedFileID(file string, hashes map[string]string) string {
	if _, ok := hashes[file]; !ok {
		return ""
	}
	id, err := contract.Identity("file", file, file)
	if err != nil {
		return ""
	}
	return id
}

// storedFileNode is the node of a stored file that has none in the store,
// such as a configuration file: its identity names a stored file, so the
// source endpoint may read it.
func storedFileNode(id string, hashes map[string]string) (contract.Node, bool) {
	kind, file, qualified, err := contract.ParseIdentity(id)
	if err != nil || kind != "file" || qualified != file || storedFileID(file, hashes) != id {
		return contract.Node{}, false
	}
	return contract.Node{Type: "node", Identity: id, Kind: "file", Level: 3, Name: path.Base(file), QualifiedName: file, File: file,
		Span: &contract.Span{StartLine: 1, EndLine: 1}, ContentHash: hashes[file], Attributes: map[string]any{}}, true
}

// placeKey names a place in a response's places.
func placeKey(file string, line *int) string {
	if line == nil {
		return file
	}
	return file + ":" + strconv.Itoa(*line)
}

// questionPlaces are the places the questions and their answers rest on.
func questionPlaces(f placeFinder, list []helpkind.Question) map[string]placeDoc {
	out := map[string]placeDoc{}
	add := func(evidence []helpkind.Evidence) {
		for _, e := range evidence {
			key := placeKey(e.File, e.Line)
			if _, seen := out[key]; !seen {
				out[key] = f.at(e.File, e.Line)
			}
		}
	}
	for _, q := range list {
		if q.Kind == helpkind.IncludeFolder && q.Declared == nil {
			// It names a folder: folder_files has its files.
			continue
		}
		add(q.Evidence)
		for _, p := range q.Presets {
			add(p.Evidence)
		}
	}
	return out
}
