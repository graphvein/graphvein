package server

import (
	"cmp"
	"context"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
)

// This file holds what the Decisions section shows beside the list: the code
// named by most records (row DL-10) and the text of one record (row DL-11).

const (
	decisionsNamedPath = "/api/v0/decisions/named"

	namedDefaultLimit = 5
	namedMaxLimit     = 200
)

// decisionsNamedResponse answers GET /api/v0/decisions/named.
type decisionsNamedResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	// IDE is null when known is false.
	IDE *ideStatus `json:"ide"`
	// Known and Reason are row DL-1.
	Known  bool        `json:"known"`
	Reason *string     `json:"reason"`
	Total  int         `json:"total"`
	Limit  int         `json:"limit"`
	Named  []namedCode `json:"named"`
}

// namedCode is a file, route or service with the number of records that name
// it.
type namedCode struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	File  string `json:"file"`
	Line  *int   `json:"line"`
	// Records counts each record once; Inferred are those of them that name
	// it only by a form that needs an assumption (rows DR-N2, DR-N5 to DR-N7).
	Records  int            `json:"records"`
	Inferred int            `json:"inferred"`
	IDE      *query.IDELink `json:"ide"`
}

// proseExtensions are files that hold text for readers, not code.
var proseExtensions = []string{".md", ".markdown", ".mdx", ".adoc", ".asciidoc", ".rst", ".txt", ".org"}

func computeDecisionsNamed(h *apiHandler, q url.Values) (readFunc, error) {
	limit, err := numberParam(q, "limit", namedDefaultLimit, 1, namedMaxLimit)
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		out := decisionsNamedResponse{Repository: h.opt.Repository, Index: indexOf(runs), Limit: limit, Named: []namedCode{}}
		known, reason := decisionsKnown(out.Index)
		if out.Known = known; !known {
			out.Reason = &reason
			return out, nil
		}
		edges, err := rd.s.EdgesOfKind(rd.ctx, rd.repo, decision.EdgeNames)
		if err != nil {
			return nil, err
		}
		// There is one edge per record and target, however often it is named.
		at := map[string]int{}
		var all []namedCode
		var ids []string
		for _, e := range edges {
			i, ok := at[e.Target]
			if !ok {
				i = len(all)
				at[e.Target] = i
				all = append(all, namedCode{ID: e.Target})
				ids = append(ids, e.Target)
			}
			all[i].Records++
			if e.Provenance != "fact" {
				all[i].Inferred++
			}
		}
		nodes, err := rd.byIdentity(ids)
		if err != nil {
			return nil, err
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		out.IDE = &p.ide
		all = slices.DeleteFunc(all, func(c namedCode) bool {
			n, ok := nodes[c.ID]
			return !ok || n.Kind == decision.KindRecord || n.Kind == "file" && slices.Contains(proseExtensions, strings.ToLower(path.Ext(n.File)))
		})
		slices.SortFunc(all, func(a, b namedCode) int {
			return cmp.Or(cmp.Compare(b.Records, a.Records), cmp.Compare(a.ID, b.ID))
		})
		out.Total = len(all)
		for _, c := range all[:min(limit, len(all))] {
			n := nodes[c.ID]
			c.Label, c.File, c.Line, c.IDE = n.Name, n.File, lineOf(n), p.node(n).IDE
			switch n.Kind {
			case "file":
				c.Kind, c.Label = "file", n.File
			case "route":
				c.Kind = "route"
			default:
				c.Kind = "service"
			}
			out.Named = append(out.Named, c)
		}
		return out, nil
	}, nil
}

// decisionText is the text of a record as its file is now. State is empty
// when the file is the one the index read, changed when it is another version
// of it, and a state of the source view when it cannot be read.
type decisionText struct {
	State string `json:"state,omitempty"`
	Text  string `json:"text"`
	// Truncated says that only the first lines, up to maxDecisionText bytes, are here.
	Truncated bool `json:"truncated,omitempty"`
}

// maxDecisionText bounds a record's text in an answer.
const maxDecisionText = 1 << 20

func readDecisionText(ctx context.Context, opt Options, file string, hashes map[string]string) *decisionText {
	files := &confinedReader{root: opt.Root, hashes: hashes, reads: map[string]fileRead{}}
	r := files.read(file)
	if r.state != "" {
		return &decisionText{State: r.state}
	}
	out := &decisionText{}
	hash := contract.ContentHash(r.data)
	if hash != hashes[file] {
		out.State = sourceChanged
	}
	lines := newSourceText(r.data).lines
	size := 0
	for i, l := range lines {
		if size += len(l) + 1; size > maxDecisionText {
			lines, out.Truncated = lines[:i], true
			break
		}
	}
	view := hiddenOf(opt.Store, opt.Repository).view(ctx, file, hash, secretplaces.Text(r.data))
	// Credentials are shown as "*", as in the source view (ADR 0122).
	out.Text = strings.Join(view.Lines(1, len(lines)), "\n")
	return out
}
