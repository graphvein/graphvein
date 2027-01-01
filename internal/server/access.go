package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/store"
)

// This file answers which login check each route has (ADR 0131,
// docs/contract/claims/login-checks.md): GET /api/v0/access and
// POST /api/v0/access/preview, which shows what a mark changes. The confirm
// goes through the guarded edit of graphvein.yaml, POST /api/v0/config with
// the preview's text and base_hash.

const (
	accessPath        = "/api/v0/access"
	accessPreviewPath = "/api/v0/access/preview"
)

type accessResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	access.Report
	// Across is what the answer reads beside the repository: "project" when
	// login checks and callers are followed to the project's other members,
	// else "repository".
	Across string `json:"across"`
	// Total counts the routes before the filter.
	Total int `json:"total"`
	// ConfigError is set when graphvein.yaml does not load: the user's
	// marks are not applied then.
	ConfigError *string `json:"config_error,omitempty"`
}

// accessOptions are the options with which this server reads login checks:
// the user's marks, and the links of the project it serves.
func (o Options) accessOptions(ctx context.Context, marks config.Access) (access.Options, error) {
	out := access.Options{Access: marks}
	if len(marks.Checks) > 0 {
		m, err := NewTextMarks(ctx, o.Store, o.Repository, o.Root)
		if err != nil {
			return out, err
		}
		if out.Access, err = m.Access(marks); err != nil {
			return out, err
		}
	}
	if o.project == nil {
		return out, nil
	}
	v, err := o.project.view(ctx)
	if err != nil {
		return out, err
	}
	out.Across = access.AcrossOf(o.project.project.Name, v)
	return out, nil
}

func acrossOf(opt access.Options) string {
	if opt.Across.Project != "" {
		return "project"
	}
	return "repository"
}

func computeAccess(h *apiHandler, q url.Values) (readFunc, error) {
	var states []logincheck.State
	for _, v := range q["state"] {
		for _, s := range strings.Split(v, ",") {
			st, ok := access.ParseState(s)
			if !ok {
				return nil, badRequest("state must be seen, declared, none_seen or not_known, not %q", s)
			}
			states = append(states, st)
		}
	}
	open := true
	switch v := q.Get("open"); v {
	case "", "true":
	case "false":
		open = false
	default:
		return nil, badRequest("open must be true or false, not %q", v)
	}
	behind := false
	switch v := q.Get("only_behind_checks"); v {
	case "", "false":
	case "true":
		behind = true
	default:
		return nil, badRequest("only_behind_checks must be true or false, not %q", v)
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		out := accessResponse{Repository: h.opt.Repository, Index: indexOf(runs)}
		cfg, err := h.opt.loadConfig()
		if err != nil {
			t := err.Error()
			out.ConfigError = &t
		}
		opt, err := h.opt.accessOptions(ctx, cfg.Access)
		if err != nil {
			return nil, err
		}
		out.Across = acrossOf(opt)
		opt.Tables, opt.Front = true, true
		out.Report, err = access.Read(ctx, rd.s, h.opt.Repository, opt)
		if err != nil {
			return nil, err
		}
		out.Total = len(out.Rows)
		out.Filter(states, open, behind)
		return out, nil
	}, nil
}

// accessPreviewRequest is one mark: op mark or unmark with a function and
// its file, or open or close with a route ("POST /api/send") and, for open,
// a reason.
type accessPreviewRequest struct {
	Op       string `json:"op"`
	Function string `json:"function"`
	File     string `json:"file"`
	Route    string `json:"route"`
	Reason   string `json:"reason"`
}

// accessChange is one route a mark changes.
type accessChange struct {
	ID     string           `json:"id"`
	Method string           `json:"method"`
	Path   string           `json:"path"`
	Before logincheck.State `json:"before"`
	After  logincheck.State `json:"after"`
}

type accessPreviewResponse struct {
	APIVersion int    `json:"api_version"`
	File       string `json:"file"`
	BaseHash   string `json:"base_hash"`
	// Text is the file after the edit: the confirm sends it with
	// base_hash to POST /api/v0/config.
	Text string `json:"text"`
	Diff string `json:"diff"`
	// Changes are the routes whose state changes, Routes their number.
	Changes []accessChange `json:"changes"`
	Routes  int            `json:"routes"`
}

type accessPreviewHandler struct{ opt Options }

func (h accessPreviewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h.post(w, r)
	answer(w, r, h.opt, body, err)
}

func (h accessPreviewHandler) post(w http.ResponseWriter, r *http.Request) (any, error) {
	if r.Method != http.MethodPost {
		return nil, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "POST " + accessPreviewPath + " previews a mark"}
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return nil, &apiError{http.StatusUnsupportedMediaType, "unsupported_media_type", "POST " + r.URL.Path + " needs Content-Type: application/json"}
	}
	if h.opt.noCheckout {
		return nil, h.opt.noCheckoutError("marking a login check")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err != nil {
		return nil, &apiError{http.StatusRequestEntityTooLarge, "too_large", "a mark is at most 16 KiB"}
	}
	var req accessPreviewRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return nil, badRequest("invalid body: one JSON object with op and a function with its file, or a route, expected")
	}
	ah := &apiHandler{opt: h.opt}
	return ah.consistent(r.Context(), func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		return h.preview(ctx, rd, req)
	})
}

func (h accessPreviewHandler) preview(ctx context.Context, rd *reader, req accessPreviewRequest) (accessPreviewResponse, error) {
	out := accessPreviewResponse{File: config.File, Changes: []accessChange{}}
	data, _, err := explorerValuesHandler{opt: h.opt}.readConfig()
	if err != nil {
		return out, err
	}
	before, err := config.Parse(config.File, data)
	if err != nil && len(data) > 0 {
		return out, &apiError{http.StatusConflict, "invalid_config", config.File + " does not load; fix it in the Settings YAML view first: " + err.Error()}
	}
	marks, err := NewTextMarks(ctx, rd.s, h.opt.Repository, h.opt.Root)
	if err != nil {
		return out, err
	}
	next := data
	switch req.Op {
	case "mark":
		c := config.AccessCheck{Function: req.Function, File: req.File}
		if err := config.CheckAccessCheck(c); err != nil {
			return out, badRequest("%v", err)
		}
		var ids []string
		for _, kind := range []string{"function", "method"} {
			if id, err := contract.Identity(kind, req.File, req.Function); err == nil {
				ids = append(ids, id)
			}
		}
		nodes, err := rd.s.NodesByIdentity(ctx, h.opt.Repository, ids)
		if err != nil {
			return out, err
		}
		if len(nodes) == 0 {
			return out, &apiError{http.StatusNotFound, "function_not_found", "the index has no function " + req.Function + " in " + req.File}
		}
		var ok bool
		if c.Hash, ok = marks.Of(nodes[0]); !ok {
			return out, &apiError{http.StatusConflict, "file_changed", req.File + " changed since the last index. Index again, then mark the function."}
		}
		next, err = config.SetAccessCheck(data, c)
		if err != nil {
			return out, badRequest("%v", err)
		}
	case "unmark":
		if next, err = config.RemoveAccessCheck(data, req.File, req.Function); err != nil {
			return out, badRequest("%v", err)
		}
	case "open":
		if next, err = config.SetAccessOpen(data, config.AccessOpen{Route: req.Route, Reason: req.Reason}); err != nil {
			return out, badRequest("%v", err)
		}
	case "close":
		if next, err = config.RemoveAccessOpen(data, req.Route); err != nil {
			return out, badRequest("%v", err)
		}
	default:
		return out, badRequest("op must be mark, unmark, open or close, not %q", req.Op)
	}
	mounts := []openapi.Mount{}
	if len(before.Routes.Prefixes) > 0 || len(before.Explorer.PathValues) > 0 {
		doc, err := generateDocument(ctx, h.opt)
		if err != nil {
			return out, err
		}
		mounts = doc.Mounts
	}
	if next, err = marks.Renew(next, stillThere(before, next), mounts); err != nil {
		return out, err
	}
	after, err := config.Parse(config.File, next)
	if err != nil {
		return out, badRequest("the mark is refused: %v", err)
	}
	opt, err := h.opt.accessOptions(ctx, before.Access)
	if err != nil {
		return out, err
	}
	a, err := access.Read(ctx, rd.s, h.opt.Repository, opt)
	if err != nil {
		return out, err
	}
	if opt.Access, err = marks.Access(after.Access); err != nil {
		return out, err
	}
	b, err := access.Read(ctx, rd.s, h.opt.Repository, opt)
	if err != nil {
		return out, err
	}
	if req.Op == "open" {
		found := false
		for _, row := range b.Rows {
			found = found || row.OpenByYou != nil && row.OpenByYou.Route == req.Route
		}
		if !found {
			return out, &apiError{http.StatusNotFound, "route_not_found", "the index has no route " + req.Route}
		}
	}
	for i := range a.Rows {
		x, y := &a.Rows[i], &b.Rows[i]
		if x.State != y.State || (x.OpenByYou == nil) != (y.OpenByYou == nil) {
			out.Changes = append(out.Changes, accessChange{ID: x.ID, Method: x.Method, Path: x.Path, Before: x.State, After: y.State})
		}
	}
	out.Routes = len(out.Changes)
	out.BaseHash, out.Text = manifestHash(data), string(next)
	out.Diff = unifiedDiff(config.File, string(data), string(next))
	return out, nil
}

// stillThere is the edited configuration, or the one before when the edit does
// not load, which the caller refuses then.
func stillThere(before config.Config, next []byte) config.Config {
	if after, err := config.Parse(config.File, next); err == nil {
		return after
	}
	return before
}

// addLoginChecks adds the login check of each route, action or procedure to
// its row and returns the texts the rows refer to; nil when they refer to
// none, and for rows that have none.
func (h *apiHandler) addLoginChecks(ctx context.Context, rd *reader, rows any, routes []contract.Node) (*access.Stated, error) {
	type row struct {
		id string
		to **access.Brief
	}
	var list []row
	switch rows := rows.(type) {
	case []routeRow:
		for i := range rows {
			list = append(list, row{rows[i].ID, &rows[i].LoginCheck})
		}
	case []actionRow:
		for i := range rows {
			list = append(list, row{rows[i].ID, &rows[i].LoginCheck})
		}
	case []procedureRow:
		for i := range rows {
			list = append(list, row{rows[i].ID, &rows[i].LoginCheck})
		}
	}
	if len(list) == 0 {
		return nil, nil
	}
	cfg, err := h.opt.loadConfig()
	if err != nil {
		// The file's error is shown by the settings; the marks don't apply.
		cfg = config.Config{}
	}
	opt, err := h.opt.accessOptions(ctx, cfg.Access)
	if err != nil {
		return nil, err
	}
	opt.Front = true
	checks, stated, err := access.Of(ctx, rd.s, h.opt.Repository, routes, opt)
	if err != nil {
		return nil, err
	}
	// Only what a listed row refers to: the list may leave routes out.
	named := map[string]bool{}
	for _, l := range list {
		if r, ok := checks[l.id]; ok {
			b := r.Brief()
			*l.to = &b
			named[b.ReasonID] = true
			for _, id := range b.AssumptionIDs {
				named[id] = true
			}
		}
	}
	return stated.Named(named), nil
}
