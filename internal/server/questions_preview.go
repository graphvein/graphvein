package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
	"go.yaml.in/yaml/v3"
)

// POST /api/v0/questions/preview (rows HR-9, HR-10, HR-18, HR-23, HR-26):
// one answer's preview and the file text the confirm writes, never a
// write. The confirm goes through the guarded edits: POST /api/v0/config
// with the text for graphvein.yaml (ADR 0088), POST /api/v0/ignore for
// .graphveinignore (the same guards), so there is one writer per file.

// previewRequest is one answer: a preset id, or a value typed in Other.
type previewRequest struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Preset string `json:"preset"`
	Value  string `json:"value"`
	// Environment names the environment a typed base holds in
	// (production when empty).
	Environment string `json:"environment"`
	// Prefix is the text a function puts in front of the path, beside a
	// preset of a client wrapper question (row HR-25).
	Prefix string `json:"prefix"`
	// Action is "remove" to remove the question's declaration (row
	// HR-36); empty to answer (or change the answer).
	Action string `json:"action"`
}

// previewItem is one record or link the answer changes.
type previewItem struct {
	Change string     `json:"change"`
	Record string     `json:"record"`
	Name   string     `json:"name"`
	File   string     `json:"file"`
	Line   *int       `json:"line"`
	Before *linkState `json:"before"`
	After  *linkState `json:"after"`
}

type linkState struct {
	Status     string   `json:"status"`
	Target     *string  `json:"target"`
	Confidence *float64 `json:"confidence"`
	Assumes    []string `json:"assumes"`
	// host is the external system of an external outcome (compared, not
	// listed).
	host string
}

type previewResponse struct {
	APIVersion int    `json:"api_version"`
	Kind       string `json:"kind"`
	Key        string `json:"key"`
	Value      string `json:"value"`
	// Source is preset or other; InIndex is false for a typed value the
	// index does not know, with Note saying so (it is still previewed).
	Source  string  `json:"source"`
	InIndex bool    `json:"in_index"`
	Note    *string `json:"note"`
	// Refused is set (and Text empty) when the answer cannot be written.
	Refused *string `json:"refused"`
	// File, BaseHash and Text are the confirm's edit.
	File     string                  `json:"file"`
	BaseHash string                  `json:"base_hash"`
	Text     *string                 `json:"text"`
	Diff     string                  `json:"diff"`
	Class    string                  `json:"class"`
	Summary  map[string]int          `json:"summary"`
	Items    unreadList[previewItem] `json:"items"`
	Checks   []string                `json:"checks"`
	NotRun   []string                `json:"not_checked"`
	// Next says what only the next index run shows, "" when nothing is
	// left to say.
	Next    string `json:"next"`
	Applies string `json:"applies"`
}

type questionsPreviewHandler struct{ opt Options }

func (h questionsPreviewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h.post(w, r)
	answer(w, r, h.opt, body, err)
}

func (h questionsPreviewHandler) post(w http.ResponseWriter, r *http.Request) (any, error) {
	if r.Method != http.MethodPost {
		return nil, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "POST " + questionsPreviewPath + " previews an answer"}
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return nil, &apiError{http.StatusUnsupportedMediaType, "unsupported_media_type", "POST " + r.URL.Path + " needs Content-Type: application/json"}
	}
	if h.opt.noCheckout {
		return nil, h.opt.noCheckoutError("previewing an answer")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		return nil, &apiError{http.StatusRequestEntityTooLarge, "too_large", "an answer is at most 64 KiB"}
	}
	var req previewRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return nil, badRequest("invalid body: one JSON object with kind, key and a preset or a value expected")
	}
	if req.Prefix != "" && req.Kind != helpkind.ClientWrapper {
		return nil, badRequest("prefix is for a client_wrapper answer")
	}
	if _, ok := helpkind.KindByID(req.Kind); !ok {
		return nil, badRequest("kind must be one of the kind table's ids, not %q", req.Kind)
	}
	switch req.Action {
	case "":
		if (req.Preset == "") == (req.Value == "") {
			return nil, badRequest("an answer is a preset id or a typed value, exactly one")
		}
	case "remove":
		if req.Preset != "" || req.Value != "" {
			return nil, badRequest("a removal takes no preset or value")
		}
	default:
		return nil, badRequest("action is remove, or absent")
	}
	ah := &apiHandler{opt: h.opt}
	out, err := ah.consistent(r.Context(), func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		return previewAnswer(ctx, h.opt, rd, runs, req)
	})
	return out, err
}

func previewAnswer(ctx context.Context, opt Options, rd *reader, runs []store.Run, req previewRequest) (previewResponse, error) {
	out := previewResponse{Kind: req.Kind, Key: req.Key, Summary: map[string]int{}, Items: listOf[previewItem](nil, 50), Checks: []string{}, NotRun: []string{"how the program behaves when it runs"}, Applies: helpkind.AppliesNextIndexRun}
	if indexOf(runs) == nil {
		return out, &apiError{http.StatusConflict, "not_indexed", "nothing is indexed yet"}
	}
	d, err := loadHelpData(ctx, opt, rd)
	if err != nil {
		return out, err
	}
	if d.cfgErr != nil {
		return out, &apiError{http.StatusConflict, "invalid_config", config.File + " does not load; fix it in the Settings YAML view first: " + d.cfgErr.Error()}
	}
	var list []helpkind.Question
	switch req.Kind {
	case helpkind.RoutePrefix:
		list = d.routePrefixQuestions()
	case helpkind.EnvBase, helpkind.Unplaced:
		list = d.mergeBaseQuestions(d.envBaseQuestions(), d.unplacedQuestions(rd))
	case helpkind.ClientWrapper:
		if list, err = d.wrapperQuestions(rd); err != nil {
			return out, err
		}
	case helpkind.IgnoreFolder:
		if list, err = d.ignoreQuestions(rd); err != nil {
			return out, err
		}
	case helpkind.DecisionFolder:
		if list, err = d.decisionFolderQuestions(rd); err != nil {
			return out, err
		}
	case helpkind.IncludeFolder:
		if list, err = d.includeQuestions(opt, rd, indexOf(runs)); err != nil {
			return out, err
		}
	}
	var q *helpkind.Question
	for i := range list {
		if list[i].Kind != req.Kind {
			continue
		}
		if list[i].Key == req.Key && list[i].Declared == nil || list[i].Key == req.Key && q == nil {
			q = &list[i]
		}
	}
	if q == nil && req.Kind == helpkind.ClientWrapper {
		// Row HR-49: a function the user chose.
		if q, err = d.chosenHelper(rd, req.Key); err != nil {
			return out, err
		}
	}
	if q == nil {
		return out, &apiError{http.StatusNotFound, "question_not_found", "no open question has this kind and key in the latest index (row HR-3: the key may have changed); reload the questions"}
	}
	out.Checks = append(out.Checks, "the code this question asks about is in the latest index")
	if req.Action == "remove" {
		if err := d.previewRemove(opt, &out, q); err != nil {
			return out, err
		}
		d.finishPreview(&out)
		return out, nil
	}
	var preset *helpkind.Preset
	if req.Preset != "" {
		for i := range q.Presets {
			if q.Presets[i].ID == req.Preset {
				preset = &q.Presets[i]
			}
		}
		if preset == nil {
			return out, badRequest("the question has no preset %q", req.Preset)
		}
		out.Value, out.Source, out.InIndex = preset.Value, "preset", true
	} else {
		if !q.Answer.Other {
			return out, badRequest("this question is answered by choosing one of its presets")
		}
		out.Value, out.Source = strings.TrimSpace(req.Value), "other"
		// A typed value the index knows is its preset (row HR-7).
		for i := range q.Presets {
			if q.Presets[i].Value == out.Value && (req.Environment == "" || req.Environment == q.Presets[i].Environment) {
				preset = &q.Presets[i]
				out.Source, out.InIndex = "preset", true
				break
			}
		}
		if preset == nil {
			note := "the index does not suggest this value: it is used exactly as you typed it"
			out.Note = &note
		}
	}
	switch req.Kind {
	case helpkind.RoutePrefix:
		err = d.previewRoutePrefix(&out, q)
	case helpkind.EnvBase:
		u, merged := d.mergedUnplaced[q.Key]
		outboundAnswer := merged && (out.Value == "external" || config.ValidServiceValue(out.Value))
		// Row HR-44: a merged base has one answer. Changing it from a
		// value to a service or external (or back) removes the other
		// declaration in the same edit.
		restore := d.cfgText
		if merged {
			if e := d.mergedEnv[q.Key]; outboundAnswer && e.Declared != nil {
				d.cfgText, err = config.RemoveDeclaration(d.cfgText, config.EnvBasesInputKey, func(n *yaml.Node) bool { return config.EntryField(n, "expression") == e.Key })
			} else if !outboundAnswer && u.Declared != nil {
				d.cfgText, err = removeOutbound(d.cfgText, u.Key, u.Declared.Value)
				// The value replaces the outbound answer: its calls are
				// placed as if that declaration were gone (row HR-44).
				d.replacing = u.Key
			}
			if err != nil {
				d.cfgText = restore
				refuse(&out, err.Error())
				break
			}
		}
		if outboundAnswer {
			// Row HR-39: a service or external preset of a merged base
			// question writes the outbound declaration.
			err = d.previewUnplaced(&out, &u)
		} else {
			err = d.previewEnvBase(&out, q, preset, req.Environment)
		}
		d.cfgText, d.replacing = restore, ""
	case helpkind.ClientWrapper:
		err = d.previewWrapper(rd, &out, q, preset, strings.TrimSpace(req.Prefix))
	case helpkind.Unplaced:
		err = d.previewUnplaced(&out, q)
	case helpkind.IgnoreFolder:
		err = d.previewIgnore(opt, rd, &out, q)
	case helpkind.DecisionFolder:
		d.previewDecisionFolder(&out, q)
	case helpkind.IncludeFolder:
		err = d.previewInclude(opt, &out, q)
	}
	if err != nil {
		return out, err
	}
	d.finishPreview(&out)
	return out, nil
}

// finishPreview adds the edit's base hash and diff and validates it.
func (d *helpData) finishPreview(out *previewResponse) {
	if out.Text != nil && out.File == config.File {
		out.BaseHash = editHash(d.cfgText)
		out.Diff = unifiedDiff(config.File, string(d.cfgText), *out.Text)
		if _, perr := config.Parse(config.File, []byte(*out.Text)); perr != nil {
			msg := "the edited " + config.File + " does not validate: " + perr.Error()
			out.Refused, out.Text = &msg, nil
		} else {
			out.Checks = append(out.Checks, config.File+" stays valid with this answer")
		}
	}
}

func refuse(out *previewResponse, reason string) {
	out.Refused, out.Text = &reason, nil
}

func (d *helpData) previewRoutePrefix(out *previewResponse, q *helpkind.Question) error {
	if !config.ValidPrefixValue(out.Value) {
		refuse(out, "a prefix is / or a path starting with /, without a trailing /, a query or template syntax")
		return nil
	}
	out.Checks = append(out.Checks, "the answer is a valid path")
	var mount *openapi.Mount
	for i, m := range d.doc.Mounts {
		if m.Key == q.Key {
			mount = &d.doc.Mounts[i]
		}
	}
	if mount == nil {
		refuse(out, "the hop is not in the latest index")
		return nil
	}
	if mount.Covers == routepaths.MountCoversNothing && out.Value != "/" {
		refuse(out, routepaths.DeclaredPrefixReasonText(routepaths.PrefixAddsNothing))
		return nil
	}
	out.Checks = append(out.Checks, "the latest index has the line that adds this path")
	decl := config.RoutePrefix{Hop: q.Key, Value: out.Value, Registration: mount.Registration}
	if d.marks.Hides(mount.File) {
		decl.Registration = routepaths.ShownRegistration(mount.Key, mount.Hop)
	}
	text, err := config.SetRoutePrefix(d.cfgText, decl)
	if err == nil {
		text, err = d.marks.Renew(text, d.cfg, d.doc.Mounts)
	}
	if err != nil {
		refuse(out, err.Error())
		return nil
	}
	s := string(text)
	out.File, out.Text, out.Class = config.File, &s, helpkind.PreviewExact
	out.Summary["routes_placed"] = q.Gain.Parts["routes_placed"]
	d.linkPreview(out, []config.RoutePrefix{decl}, nil, q.Key)
	out.Checks = append(out.Checks, "every call in the index was matched to the routes again with this path")
	return nil
}

func (d *helpData) previewEnvBase(out *previewResponse, q *helpkind.Question, preset *helpkind.Preset, environment string) error {
	if !config.ValidEnvBaseValue(out.Value) {
		refuse(out, "a base is a path starting with / or an http(s) origin, without user information, a query or a fragment")
		return nil
	}
	for _, v := range helpkind.EnvVariables(q.Key) {
		if out.Source == "other" && secretclass.KeyWithheld(v, out.Value) {
			// Section 6 rule 5: environment overrides hold bases and ports.
			// The key rules (SEC-1, SEC-6) withhold the value unless it is
			// a service address (SEC-7).
			refuse(out, v+" looks like a secret by its name (SEC-1, SEC-6): a base is never declared for it")
			return nil
		}
	}
	out.Checks = append(out.Checks, "the answer is a valid path or server address", "the variable's name does not look like a secret")
	use := environment
	if preset != nil && preset.Environment != "" {
		use = preset.Environment
	}
	if use == "" {
		use = "production"
	}
	b := config.EnvBase{Expression: q.Key, Use: use}
	seen := map[string]bool{}
	for _, p := range q.Presets {
		if p.Environment == "" || seen[p.Environment] {
			continue
		}
		seen[p.Environment] = true
		v := p.Value
		if p.Environment == use {
			v = out.Value
		}
		b.Environments = append(b.Environments, config.EnvValue{Name: p.Environment, Value: v})
	}
	if !seen[use] {
		b.Environments = append(b.Environments, config.EnvValue{Name: use, Value: out.Value})
	}
	sort.Slice(b.Environments, func(i, j int) bool { return b.Environments[i].Name < b.Environments[j].Name })
	text, err := config.SetEnvBase(d.cfgText, b)
	if err != nil {
		refuse(out, err.Error())
		return nil
	}
	s := string(text)
	out.File, out.Text, out.Class = config.File, &s, helpkind.PreviewExact
	var mine []contract.Node
	for _, c := range d.calls {
		if e, _ := c.Attributes["base_expression"].(string); e == q.Key && production(c) {
			mine = append(mine, c)
		}
	}
	server, browser := callSides(mine)
	// Rows HR-41, HR-23: the note says the rule of each side's calls.
	var notes []string
	if server > 0 {
		// Server-side calls are placed by the value's host and port (row
		// SI-D4), never by its path.
		notes = append(notes, "calls made on a server link only to routes of the service at this host and port; an answer without a host links none of them")
	}
	if browser > 0 && !config.ValidPrefixValue(out.Value) {
		// Row HR-23: an origin is used by try-it, and links use the path
		// part it implies ("/" when it has none).
		if path := config.EnvBaseLinkPath(out.Value); path == "" && server == 0 {
			note := "this server address has no path, so it changes no link; Try it can use it"
			out.Note = &note
			return nil
		} else if path == "" {
			notes = append(notes, "this server address has no path, so it changes no link of a call made in the browser; Try it can use it")
		} else {
			notes = append(notes, "links use the path after the host ("+path+"); Try it uses the whole address")
		}
	}
	if server > 0 && browser > 0 && len(notes) > 0 {
		notes[0] = fmt.Sprintf("%d %s: %s", server, pluralWord(server, "server-side call", "server-side calls"), notes[0])
		if len(notes) > 1 {
			notes[1] = fmt.Sprintf("%d %s: %s", browser, pluralWord(browser, "browser call", "browser calls"), notes[1])
		}
	}
	if len(notes) > 0 {
		note := strings.Join(notes, ". ")
		out.Note = &note
	}
	d.linkPreview(out, nil, []config.EnvBase{b}, "")
	if server > 0 {
		out.Checks = append(out.Checks, "every call in the index that a server makes to this address was matched again with this answer")
	}
	if browser > 0 || server == 0 {
		out.Checks = append(out.Checks, "every call in the index was matched to the routes again with this answer")
	}
	return nil
}

func (d *helpData) previewWrapper(rd *reader, out *previewResponse, q *helpkind.Question, preset *helpkind.Preset, prefix string) error {
	if preset == nil || preset.Source != "parameter" {
		refuse(out, "nothing to write: the function's calls stay listed as Graphvein reads them")
		return nil
	}
	info, found := d.wrappers[q.Key]
	w, known := info.answers[preset.ID]
	if !found || !known {
		refuse(out, "the function's request is not in the latest index")
		return nil
	}
	if prefix != "" {
		w.Prefix = strings.TrimRight(prefix, "/")
		if !config.ValidPrefixValue(w.Prefix) {
			refuse(out, fmt.Sprintf("%s is not a path. Enter the text in front of the path as in /api/v1.", prefix))
			return nil
		}
	}
	// One entry names the function: the first there is keeps its place, any
	// other one is removed (row UD-C3).
	data := d.cfgText
	for i, o := range d.named[q.Key] {
		if i == 0 {
			w.Module, w.Function = o.Module, o.Function
			continue
		}
		next, err := config.RemoveDeclaration(data, config.WrappersInputKey, func(n *yaml.Node) bool {
			return config.EntryField(n, "module") == o.Module && config.EntryField(n, "function") == o.Function
		})
		if err != nil {
			refuse(out, err.Error())
			return nil
		}
		data = next
	}
	text, err := config.SetClientWrapper(data, w)
	if err != nil {
		refuse(out, err.Error())
		return nil
	}
	s := string(text)
	out.File, out.Text, out.Class = config.File, &s, helpkind.PreviewEstimated
	out.Summary["calls_added"] = q.Gain.Parts["calls_added"]
	name, _, _ := strings.Cut(strings.TrimPrefix(q.Evidence[0].Text, "parameter "), " ")
	var items []previewItem
	if v := info.view; v != nil {
		items = v.previewItems(d, rd, w, preset.ID)
	} else {
		for _, e := range q.Evidence[2:] {
			items = append(items, previewItem{Change: "added", Name: "a call of " + name, File: e.File, Line: e.Line})
		}
	}
	out.Items = listOf(items, 50)
	out.Checks = append(out.Checks, "the function is exported and its request uses the parameter")
	if info.view != nil {
		out.Checks[len(out.Checks)-1] = "the function is exported, has the parameter and does not change it"
	}
	out.NotRun = append(out.NotRun, "which routes the new calls link to; Graphvein reads their URLs when you index again")
	return nil
}

func (d *helpData) previewUnplaced(out *previewResponse, q *helpkind.Question) error {
	// external, example and yes (a helper) write their key list; a
	// project service is a consumes entry of the project manifest.
	key, ok := map[string]string{"external": config.ExternalBasesInputKey, "example": config.ExampleBasesInputKey, "yes": config.RequestHelpersKey}[out.Value]
	service := config.ValidServiceValue(out.Value)
	if !ok && !service {
		refuse(out, "nothing to write here: a service of the local port is declared with a consumes entry of the project manifest, and no or not sure writes nothing")
		return nil
	}
	var text []byte
	var err error
	if service {
		// Row HR-38: "this base is our service X".
		text, err = config.SetServiceBase(d.cfgText, config.ServiceBase{Base: q.Key, Service: out.Value})
	} else {
		text, err = config.SetListKey(d.cfgText, key, q.Key)
	}
	if err != nil {
		refuse(out, err.Error())
		return nil
	}
	s := string(text)
	out.File, out.Text, out.Class = config.File, &s, helpkind.PreviewEstimated
	g := d.unplaced[q.Key]
	if g == nil {
		// A question built outside the list (tests): the stored count.
		out.Summary["calls_relabelled"] = q.Records
		return nil
	}
	// The same computation as the question's gain (effectOf).
	e := effectOfChoices(out.Value, g, d.routes, d.siteCounter, d.services)
	for k, v := range e.parts {
		out.Summary[k] = v
	}
	if e.exact {
		out.Class = helpkind.PreviewExact
		out.Checks = append(out.Checks, "every call to this address was matched to the routes again with this answer")
	}
	out.Items = listOf(e.items, 50)
	out.NotRun = append(out.NotRun, e.notRun...)
	return nil
}

func (d *helpData) previewIgnore(opt Options, rd *reader, out *previewResponse, q *helpkind.Question) error {
	noun := "folder"
	if !strings.HasSuffix(q.Key, "/") {
		noun = "file"
	}
	if out.Value != "yes" {
		refuse(out, "nothing to write: the "+noun+" stays in the index")
		return nil
	}
	folder := q.Key
	// Section 2.6 check 4: an ignored folder must not hold a file a
	// declaration anchors to.
	for _, w := range d.cfg.Clients.Wrappers {
		if strings.HasPrefix(w.Module, folder) {
			refuse(out, "clients.wrappers declares a function in "+w.Module+", inside this "+noun)
			return nil
		}
	}
	data, err := readEditFile(ignoreFilePath(opt))
	if err != nil {
		return err
	}
	line := ignoreLine(folder)
	text := string(data)
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == line || strings.TrimSpace(l) == strings.TrimSuffix(line, "/") {
			refuse(out, ignoreFile+" already has "+line)
			return nil
		}
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += line + "\n"
	out.File, out.Text, out.Class = ignoreFile, &text, helpkind.PreviewEstimated
	out.BaseHash = editHash(data)
	out.Diff = unifiedDiff(ignoreFile, string(data), text)
	out.Summary["records_left_out"] = q.Records
	out.Summary["files"] = q.Gain.Parts["files"]
	var items []previewItem
	for _, e := range q.Evidence {
		items = append(items, previewItem{Change: "removed", Name: e.File, File: e.File})
	}
	out.Items = listOf(items, 50)
	out.Checks = append(out.Checks, "no call in this "+noun+" links to a route", "none of your earlier answers is about "+map[string]string{"folder": "a file in this folder", "file": "this file"}[noun])
	out.NotRun = append(out.NotRun, "the exact number of records left out, which is known when you index again")
	return nil
}

// linkPreview reruns the matcher over every stored call twice, with the
// stored routes and with the declaration added in memory, and lists each
// call alternative whose outcome changes (rows HR-9, HR-19, HR-22).
func (d *helpData) linkPreview(out *previewResponse, prefixes []config.RoutePrefix, bases []config.EnvBase, dropHop string) {
	counts, items := d.linkChanges(prefixes, bases, dropHop)
	for k, v := range counts {
		out.Summary[k] = v
	}
	out.Items = listOf(items, 50)
}

// linkChanges is linkPreview's counts and items.
func (d *helpData) linkChanges(prefixes []config.RoutePrefix, bases []config.EnvBase, dropHop string) (map[string]int, []previewItem) {
	if len(prefixes) == 0 && dropHop == "" {
		// The routes stay as stored: one matcher serves both sides (each
		// value preset of a question runs this).
		if d.storedMatcher == nil {
			m := clients.NewStoredRouteMatcher(d.routes)
			d.storedMatcher = &m
		}
		return d.linkCounts(*d.storedMatcher, *d.storedMatcher, bases)
	}
	after := make([]contract.Node, len(d.routes))
	for i, r := range d.routes {
		n := r
		n.Attributes = map[string]any{}
		for k, v := range r.Attributes {
			n.Attributes[k] = v
		}
		if dropHop != "" {
			var kept []any
			for _, p := range objects(r.Attributes["paths"]) {
				if p["declared_prefix"] != dropHop {
					kept = append(kept, p)
				}
			}
			if kept == nil {
				kept = []any{}
			}
			n.Attributes["paths"] = kept
		}
		after[i] = n
	}
	routepaths.ApplyDeclaredPrefixes(after, prefixes)
	// The stored attributes decode as []any; ApplyDeclaredPrefixes stores
	// []map[string]any. The matcher reads both.
	return d.linkCounts(clients.NewStoredRouteMatcher(d.routes), clients.NewStoredRouteMatcher(after), bases)
}

// linkCounts reruns the matcher (and, for server-side calls, row SI-D4)
// over every stored production call, before and after.
func (d *helpData) linkCounts(before, changed clients.RouteMatcher, bases []config.EnvBase) (map[string]int, []previewItem) {
	var items []previewItem
	counts := map[string]int{}
	for _, c := range d.calls {
		if !production(c) {
			continue
		}
		if serverSide(c) {
			// Row HR-45: a server-side call is never matched by its path
			// alone; a declared value places it by its host and port as
			// the outbound passes do (row SI-D4).
			for _, b := range bases {
				v := outbound.DeclaredValue{Expression: b.Expression, Environment: b.Use, Value: b.UsedValue()}
				before, after, changed := d.serverValue(c, v)
				if !changed {
					continue
				}
				change := serverChange(before, after)
				counts["links_"+change]++
				items = append(items, previewItem{Change: change, Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c), Before: before, After: after})
			}
			continue
		}
		attrs := c.Attributes
		if len(bases) > 0 {
			attrs = clients.ApplyEnvBaseStored(c.Attributes, bases)
		}
		old := objects(c.Attributes["paths"])
		for i, p := range objectList(attrs["paths"]) {
			reqAfter, ok := callRequest(attrs, p)
			if !ok || i >= len(old) {
				continue
			}
			reqBefore, _ := callRequest(c.Attributes, old[i])
			b, a := before.Call(reqBefore), changed.Call(reqAfter)
			if a.Status == b.Status && first(a.Candidates) == first(b.Candidates) && a.Confidence == b.Confidence {
				continue
			}
			change := "changed"
			switch {
			case a.Status == "linked" && b.Status != "linked":
				change = "added"
			case b.Status == "linked" && a.Status != "linked":
				change = "removed"
			}
			counts["links_"+change]++
			items = append(items, previewItem{Change: change, Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c), Before: state(b), After: state(a)})
		}
	}
	for _, k := range []string{"links_added", "links_changed", "links_removed"} {
		counts[k] += 0
	}
	return counts, items
}

func objectList(v any) []map[string]any {
	switch l := v.(type) {
	case []map[string]any:
		return l
	}
	return objects(v)
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func state(r clients.CallResult) *linkState {
	s := &linkState{Status: r.Status, Assumes: append([]string{}, r.Assumes...)}
	if r.Status == "linked" && len(r.Candidates) > 0 {
		t, c := r.Candidates[0], r.Confidence
		s.Target, s.Confidence = &t, &c
	}
	return s
}

// changesNothing marks the removal of a declaration that placed nothing
// (row HR-46): the index keeps every record as it is.
func changesNothing(out *previewResponse) {
	note := "this answer changed nothing in the latest index, so removing it changes nothing"
	out.Note = &note
	out.Class = helpkind.PreviewExact
	out.Checks = append(out.Checks, "no call in the index depends on this answer")
}

// removeOutbound removes an outbound declaration (clients.external_bases,
// clients.example_bases, clients.request_helpers or clients.service_bases)
// of key from text.
func removeOutbound(text []byte, key, value string) ([]byte, error) {
	if config.ValidServiceValue(value) {
		return config.RemoveDeclaration(text, config.ServiceBasesInputKey, func(n *yaml.Node) bool { return config.EntryField(n, "base") == key })
	}
	list := map[string]string{"external": config.ExternalBasesInputKey, "example": config.ExampleBasesInputKey, "yes": config.RequestHelpersKey}[value]
	return config.RemoveDeclaration(text, list, func(n *yaml.Node) bool { return config.EntryField(n, "") == key })
}

// serverSide reports a call an outbound pass decided (Python, Go, Rust,
// or a TypeScript call row OB-TS5 proves server-side).
func serverSide(c contract.Node) bool {
	_, ok := c.Attributes["language"].(string)
	return ok
}

// serverValue previews row SI-D4 for one stored server-side call whose
// base expression is v's: the call as read (an unplaced call, or one a
// declaration of the expression was applied to at the last index run,
// whose stored outcome is before) is placed with v by the identity layer
// (identity.Model.DeclaredValue) and linked by the endpoint linker, the
// same code the outbound passes run at the next index run (rows HR-42,
// HR-45). changed is false when the declaration does not apply or the
// outcome stays the same.
func (d *helpData) serverValue(c contract.Node, v outbound.DeclaredValue) (before, after *linkState, changed bool) {
	return d.serverPreview(c, v.Expression, &v)
}

// serverRemoval previews removing the declaration of expression for one
// stored server-side call: a call the declaration placed returns to
// unplaced (SI-D4 applies only where no SI row places the call), so its
// link or external system is removed (row HR-46).
func (d *helpData) serverRemoval(c contract.Node, expression string) (before, after *linkState, changed bool) {
	return d.serverPreview(c, expression, nil)
}

func (d *helpData) serverPreview(c contract.Node, expression string, v *outbound.DeclaredValue) (before, after *linkState, changed bool) {
	e, _ := c.Attributes["base_expression"].(string)
	// The call as read was unplaced: it is stored unplaced, or a
	// declaration of the expression placed it (row SI-D4 applies only
	// where no SI row places the call). A call an SI row placed keeps that
	// placement whatever the declaration says.
	si, _ := c.Attributes["service_identity"].(map[string]any)
	applied := declaredValueOf(c) == expression && si != nil && si["row"] == outbound.RowDeclaredValue
	if e != expression || !applied && statusOf(c) != outbound.CallStatusUnplaced || d.identity == nil {
		return nil, nil, false
	}
	if d.baseKeyDeclared(c) {
		// A declaration of the call's base key (rows SI-D to SI-D3)
		// decides before SI-D4, in the passes and here.
		return nil, nil, false
	}
	template := readPath(c)
	if template == "" {
		return nil, nil, false
	}
	before = &linkState{Status: outbound.CallStatusUnplaced, Assumes: []string{}}
	if applied {
		before = storedState(c)
	}
	after = &linkState{Status: outbound.CallStatusUnplaced, Assumes: []string{}}
	if v != nil {
		method, _ := c.Attributes["method"].(string)
		p, applies := d.identity.DeclaredValue(c.File, *v, template)
		id := identity.FromPlacement(p)
		switch {
		case !applies:
		case id.Placed:
			full := outbound.JoinPath(id.BasePath, template, outbound.JoinText)
			if id.GatewayPath != "" {
				full = id.GatewayPath
			}
			if d.endpoints == nil {
				d.endpoints = outboundlink.New(d.routes)
			}
			r := d.endpoints.Link(id, method, full, false, false)
			after = &linkState{Status: r.Status, Assumes: append([]string{}, id.Assumes...)}
			if r.Status == "linked" {
				t, conf := r.Candidates[0], r.Confidence
				after.Target, after.Confidence = &t, &conf
			}
		case id.ExternalHost != "":
			conf := id.Confidence
			after = &linkState{Status: outbound.CallStatusExternal, Confidence: &conf, Assumes: append([]string{}, id.Assumes...), host: strings.ToLower(id.ExternalHost)}
		}
	}
	return before, after, after.Status != before.Status || deref(after.Target) != deref(before.Target) || after.host != before.host
}

// serverChange names a server-side outcome change as the preview counts
// it: a link added, a link or external system removed (the re-index
// drops its edge), else changed (another target, a call made external, a
// call placed without a route).
func serverChange(before, after *linkState) string {
	switch {
	case after.Status == "linked" && before.Status != "linked":
		return "added"
	case before.Status == "linked" && after.Status != "linked",
		before.Status == outbound.CallStatusExternal && after.Status != outbound.CallStatusExternal:
		return "removed"
	}
	return "changed"
}

// declaredValueOf is the expression of the clients.env_bases declaration
// the last index run applied to a call ("" when none).
func declaredValueOf(c contract.Node) string {
	m, _ := c.Attributes["declared_env_base"].(map[string]any)
	e, _ := m["expression"].(string)
	return e
}

// readPath is the path of a stored server-side call as the pass read it
// (its first path entry's template; a declared value does not change it).
func readPath(c contract.Node) string {
	for _, e := range anyList(c.Attributes["paths"]) {
		if m, ok := e.(map[string]any); ok {
			t, _ := m["template"].(string)
			return t
		}
	}
	return ""
}

// storedState is a stored call's outcome: its status, and the route it
// links to or the external host it calls, with the confidence and the
// assumptions of its placement.
func storedState(c contract.Node) *linkState {
	s := &linkState{Status: statusOf(c), Assumes: []string{}}
	if si, _ := c.Attributes["service_identity"].(map[string]any); si != nil {
		s.Assumes = append(s.Assumes, stringList(si["assumes"])...)
	}
	var entry map[string]any
	for _, e := range anyList(c.Attributes["paths"]) {
		if m, ok := e.(map[string]any); ok {
			entry = m
			break
		}
	}
	switch s.Status {
	case "linked":
		if cands := stringList(entry["candidates"]); len(cands) > 0 {
			t := cands[0]
			s.Target = &t
		}
		if conf, ok := entry["confidence"].(float64); ok {
			s.Confidence = &conf
		}
	case outbound.CallStatusExternal:
		s.host, _ = c.Attributes["external_host"].(string)
		if conf, ok := entry["confidence"].(float64); ok {
			s.Confidence = &conf
		} else if conf, ok := c.Attributes["confidence"].(float64); ok {
			s.Confidence = &conf
		}
	}
	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// baseKeyDeclared reports a stored call whose base key graphvein.yaml
// declares external, an example or a service (rows SI-D to SI-D3).
func (d *helpData) baseKeyDeclared(c contract.Node) bool {
	if k, _ := c.Attributes["declared_base"].(string); k != "" && k != d.replacing {
		return true
	}
	entry := map[string]any{}
	for _, e := range anyList(c.Attributes["paths"]) {
		if m, ok := e.(map[string]any); ok {
			entry = m
			break
		}
	}
	key := outbound.BaseKey(c.Attributes, entry)
	if key == "" || key == d.replacing {
		return false
	}
	if slices.Contains(d.cfg.Clients.ExternalBases, key) || slices.Contains(d.cfg.Clients.ExampleBases, key) {
		return true
	}
	for _, b := range d.cfg.Clients.ServiceBases {
		if b.Base == key {
			return true
		}
	}
	return false
}

// callRequest is one stored alternative as the matcher reads it.
func callRequest(attrs, p map[string]any) (clients.CallRequest, bool) {
	template, ok := p["template"].(string)
	method, mok := attrs["method"].(string)
	if !ok || !mok {
		return clients.CallRequest{}, false
	}
	base, _ := p["base"].(string)
	if base == "" {
		base, _ = attrs["base"].(string)
	}
	scope, _ := attrs["scope"].(string)
	origin, _ := p["origin"].(string)
	slash, _ := p["trailing_slash"].(bool)
	return clients.CallRequest{Method: method, Template: template, Scope: scope, Base: base, Origin: origin, OriginUnresolved: p["origin_resolution"] == "unresolved", TrailingSlash: slash, LeftOut: clients.StoredBase(p), BaseNotDropped: p["base_not_dropped"] == true}, true
}

// POST /api/v0/ignore: the guarded edit of the root .graphveinignore
// (rows HR-10, HR-29): the guards of POST /api/v0/config (loopback peer,
// the session token, base hash, preview then apply with the result hash,
// an atomic write, the same lock).

type ignoreEditRequest struct {
	BaseHash   string `json:"base_hash"`
	Text       string `json:"text"`
	Apply      bool   `json:"apply"`
	ResultHash string `json:"result_hash"`
}

type ignoreEditResponse struct {
	APIVersion int    `json:"api_version"`
	Applied    bool   `json:"applied"`
	BaseHash   string `json:"base_hash"`
	ResultHash string `json:"result_hash"`
	Diff       string `json:"diff"`
	// ReindexNeeded is always true: the scanner reads the file at the
	// next index run.
	ReindexNeeded bool `json:"reindex_needed"`
}

// ignoreHandler shares the configuration handler's token.
type ignoreHandler struct{ cfg configHandler }

func (h ignoreHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h.post(w, r)
	answer(w, r, h.cfg.opt, body, err)
}

func (h ignoreHandler) post(w http.ResponseWriter, r *http.Request) (any, error) {
	if r.Method != http.MethodPost {
		return nil, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "POST " + ignorePath + " edits " + ignoreFile}
	}
	if !loopbackPeer(r) {
		return nil, &apiError{http.StatusForbidden, "not_loopback", "edits are accepted only from this machine"}
	}
	got := r.Header.Values(tokenHeader)
	if len(got) != 1 || subtle.ConstantTimeCompare([]byte(got[0]), []byte(h.cfg.token)) != 1 {
		return nil, &apiError{http.StatusForbidden, "token_required", "an edit needs this server's session token in " + tokenHeader + " (from GET " + configPath + ")"}
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return nil, &apiError{http.StatusUnsupportedMediaType, "unsupported_media_type", "POST " + r.URL.Path + " needs Content-Type: application/json"}
	}
	if h.cfg.opt.noCheckout {
		return nil, h.cfg.opt.noCheckoutError("editing its " + ignoreFile)
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxConfigEditBody))
	if err != nil {
		return nil, &apiError{http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("an edit is at most %d KiB", maxConfigEditBody>>10)}
	}
	var req ignoreEditRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return nil, badRequest("invalid body: one JSON object with base_hash, text, apply and result_hash expected")
	}
	if req.Apply != (req.ResultHash != "") {
		return nil, badRequest("apply needs result_hash (the result_hash of the preview being confirmed), and only apply takes it")
	}
	if len(req.Text) > maxManifestSize || strings.ContainsRune(req.Text, 0) {
		return nil, badRequest("%s text is at most %d KiB of text", ignoreFile, maxManifestSize>>10)
	}
	explorerEditMu.Lock()
	defer explorerEditMu.Unlock()
	path := ignoreFilePath(h.cfg.opt)
	data, err := readEditFile(path)
	if err != nil {
		return nil, err
	}
	base := editHash(data)
	if req.BaseHash != base {
		return nil, &apiError{http.StatusConflict, "ignore_changed", ignoreFile + " changed on disk since this edit was prepared; preview the answer again"}
	}
	next := []byte(req.Text)
	out := ignoreEditResponse{BaseHash: base, ResultHash: editHash(next), Diff: unifiedDiff(ignoreFile, string(data), req.Text), ReindexNeeded: true}
	if !req.Apply {
		return out, nil
	}
	switch {
	case req.ResultHash != out.ResultHash:
		return nil, &apiError{http.StatusConflict, "preview_changed", "the edit no longer gives the previewed file; preview it again"}
	case out.Diff == "":
		return nil, badRequest("the edit changes nothing")
	}
	if err := saveConfig(path, next); err != nil {
		return nil, err
	}
	out.Applied = true
	h.cfg.opt.logger().Info(ignoreFile+" edited from Help Graphvein read more", "repository", h.cfg.opt.Repository)
	return out, nil
}

const ignorePath = "/api/v0/ignore"

// previewRemove previews removing a question's declaration (row HR-36):
// the same guarded edit, and the records that lose it.
func (d *helpData) previewRemove(opt Options, out *previewResponse, q *helpkind.Question) error {
	out.Source = "remove"
	if q.Declared == nil {
		refuse(out, "the question has no declaration to remove")
		return nil
	}
	out.Value = q.Declared.Value
	if u, merged := d.mergedUnplaced[q.Key]; merged && q.Kind == helpkind.EnvBase {
		// Row HR-44: removing a merged base's answer removes the
		// declaration that holds it (both when both are written).
		e := d.mergedEnv[q.Key]
		restore := d.cfgText
		defer func() { d.cfgText = restore }()
		summary := map[string]int{}
		var items []previewItem
		var notRun []string
		for _, side := range []*helpkind.Question{&e, &u} {
			if side.Declared == nil {
				continue
			}
			part := previewResponse{Summary: map[string]int{}, Items: listOf[previewItem](nil, 50), Checks: []string{}, NotRun: []string{}}
			if err := d.previewRemoveOne(opt, &part, side); err != nil {
				return err
			}
			if part.Refused != nil {
				out.Refused, out.Text = part.Refused, nil
				return nil
			}
			d.cfgText = []byte(*part.Text)
			for k, v := range part.Summary {
				summary[k] += v
			}
			items = append(items, part.Items.Items...)
			notRun = append(notRun, part.NotRun...)
			out.Class, out.Note = part.Class, part.Note
		}
		t := string(d.cfgText)
		out.File, out.Text, out.Summary = config.File, &t, summary
		out.Items = listOf(items, 50)
		out.NotRun = append(out.NotRun, notRun...)
		return nil
	}
	return d.previewRemoveOne(opt, out, q)
}

// previewRemoveOne previews the removal of one question's declaration.
func (d *helpData) previewRemoveOne(opt Options, out *previewResponse, q *helpkind.Question) error {
	out.Source, out.Value = "remove", q.Declared.Value
	var text []byte
	var err error
	switch q.Kind {
	case helpkind.RoutePrefix:
		text, err = config.RemoveDeclaration(d.cfgText, config.RoutePrefixesInputKey, func(n *yaml.Node) bool { return config.EntryField(n, "hop") == q.Key })
		if err == nil {
			out.Class = helpkind.PreviewExact
			d.linkPreview(out, nil, nil, q.Key)
			out.Checks = append(out.Checks, "every call in the index was matched to the routes again without this path")
		}
	case helpkind.EnvBase:
		text, err = config.RemoveDeclaration(d.cfgText, config.EnvBasesInputKey, func(n *yaml.Node) bool { return config.EntryField(n, "expression") == q.Key })
		if err == nil {
			out.Class = helpkind.PreviewEstimated
			var items []previewItem
			browser := 0
			for _, k := range []string{"links_added", "links_changed", "links_removed"} {
				out.Summary[k] = 0
			}
			for _, c := range d.calls {
				if declaredValueOf(c) != q.Key {
					continue
				}
				if serverSide(c) {
					// Only a call the declaration placed (row SI-D4)
					// changes when it is removed (row HR-46): it returns
					// to unplaced, and its link or external system is
					// removed (row HR-45: the re-link code).
					before, after, changed := d.serverRemoval(c, q.Key)
					if !changed {
						continue
					}
					change := serverChange(before, after)
					out.Summary["links_"+change]++
					items = append(items, previewItem{Change: change, Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c), Before: before, After: after})
					continue
				}
				browser++
				items = append(items, previewItem{Change: "changed", Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c)})
			}
			out.Summary["calls_lose_declared_base"] = len(items)
			out.Items = listOf(items, 50)
			switch {
			case len(items) == 0:
				changesNothing(out)
			case browser == 0:
				out.Class = helpkind.PreviewExact
				out.Checks = append(out.Checks, "every call a server makes to this address was matched again without this answer")
			default:
				out.NotRun = append(out.NotRun, "the links of the browser calls after the next index run (they return to what the code proves: exact after that run)")
			}
		}
	case helpkind.ClientWrapper:
		// The entries that name the function, also through a re-export.
		entries := d.named[q.Key]
		if len(entries) == 0 {
			entries = []config.ClientWrapper{{Module: d.wrappers[q.Key].module, Function: d.wrappers[q.Key].function}}
		}
		names := func(module, function string) bool {
			return slices.ContainsFunc(entries, func(w config.ClientWrapper) bool { return w.Module == module && w.Function == function })
		}
		text, err = config.RemoveDeclaration(d.cfgText, config.WrappersInputKey, func(n *yaml.Node) bool {
			return names(config.EntryField(n, "module"), config.EntryField(n, "function"))
		})
		if err == nil {
			out.Class = helpkind.PreviewEstimated
			var items []previewItem
			for _, c := range d.calls {
				m, _ := c.Attributes["declared_wrapper"].(map[string]any)
				module, _ := m["module"].(string)
				function, _ := m["function"].(string)
				if m != nil && names(module, function) {
					items = append(items, previewItem{Change: "removed", Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c)})
				}
			}
			out.Summary["calls_removed"] = len(items)
			out.Items = listOf(items, 50)
			out.NotRun = append(out.NotRun, "the calls leave the index at the next index run")
		}
	case helpkind.Unplaced:
		key := map[string]string{"external": config.ExternalBasesInputKey, "example": config.ExampleBasesInputKey, "yes": config.RequestHelpersKey}[q.Declared.Value]
		if config.ValidServiceValue(q.Declared.Value) {
			text, err = config.RemoveDeclaration(d.cfgText, config.ServiceBasesInputKey, func(n *yaml.Node) bool { return config.EntryField(n, "base") == q.Key })
		} else {
			text, err = config.RemoveDeclaration(d.cfgText, key, func(n *yaml.Node) bool { return config.EntryField(n, "") == q.Key })
		}
		out.Class = helpkind.PreviewEstimated
		// The calls the declaration made return to unplaced (a helper's
		// call sites leave the index) at the next index run.
		var items []previewItem
		applied := false
		for _, c := range d.calls {
			if !declaredBy(c, q.Key) {
				continue
			}
			applied = true
			if statusOf(c) == outbound.CallStatusUnplaced {
				// The declaration placed nothing for this call (row
				// HR-46): removing it changes nothing.
				continue
			}
			items = append(items, previewItem{Change: "changed", Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c), Before: &linkState{Status: statusOf(c), Assumes: []string{}}, After: &linkState{Status: outbound.CallStatusUnplaced, Assumes: []string{}}})
		}
		switch {
		case len(items) > 0:
			out.Summary["calls_relabelled"] = len(items)
			out.Items = listOf(items, 50)
			out.NotRun = append(out.NotRun, "the calls are read without the declaration at the next index run")
		case applied || q.Declared.Reason != nil:
			out.Summary["calls_relabelled"] = 0
			changesNothing(out)
		default:
			// Not read by an index run yet: the calls it would change.
			out.Summary["calls_relabelled"] = q.Records
			out.NotRun = append(out.NotRun, "the calls are read without the declaration at the next index run")
		}
	case helpkind.DecisionFolder:
		text, err = config.RemoveDeclaration(d.cfgText, config.AcceptedFoldersKey, func(n *yaml.Node) bool { return config.EntryField(n, "") == q.Declared.Value })
		out.Class = helpkind.PreviewEstimated
		out.Summary["records_not_read"] = q.Gain.Parts["records_accepted"]
	case helpkind.IgnoreFolder, helpkind.IncludeFolder:
		data, rerr := readEditFile(ignoreFilePath(opt))
		if rerr != nil {
			return rerr
		}
		line := ignoreLine(q.Key)
		if q.Kind == helpkind.IncludeFolder {
			line = q.Declared.Value
		}
		var kept []string
		found := false
		for _, l := range strings.SplitAfter(string(data), "\n") {
			if t := strings.TrimSpace(l); t == line || t == strings.TrimSuffix(line, "/") {
				found = true
				continue
			}
			kept = append(kept, l)
		}
		if !found {
			refuse(out, ignoreFile+" has no line "+line)
			return nil
		}
		next := strings.Join(kept, "")
		out.File, out.Text, out.Class = ignoreFile, &next, helpkind.PreviewEstimated
		out.BaseHash = editHash(data)
		out.Diff = unifiedDiff(ignoreFile, string(data), next)
		if q.Kind == helpkind.IncludeFolder {
			out.Next = "The next index run decides by the folder's name again whether it is read."
		} else {
			out.Next = "The next index run reads the folder's files again."
			if !strings.HasSuffix(q.Key, "/") {
				out.Next = "The next index run reads the file again."
			}
		}
		// The folder need not be in the latest index, and nothing here
		// depends on the running program.
		out.Checks, out.NotRun = []string{ignoreFile + " has this line"}, []string{}
		return nil
	}
	if err != nil {
		refuse(out, err.Error())
		return nil
	}
	t := string(text)
	out.File, out.Text = config.File, &t
	return nil
}
