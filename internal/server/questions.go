package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
)

// This file serves GET /api/v0/questions, the "Help Graphvein read more"
// panel of the couldn't-read page (ADR 0108, claim contract
// docs/contract/claims/help-read-more.md, rows HR-1..HR-50 and HR-D):
// the unknowns with a deterministic answer, each with its evidence, the
// answer presets Graphvein found while indexing, an example built from
// this repository's data, its gain and the declaration already written;
// and the environments section. Every question is read from the stored
// index and the run's settings (row HR-2); the only files read are stored
// environment files and the stored span of a wrapper candidate, and only
// when their content hash is the stored one.

const (
	questionsPath        = "/api/v0/questions"
	questionsPreviewPath = "/api/v0/questions/preview"
	questionsMaxLimit    = 500
	questionsDefault     = 100
)

// helpRow is one row of the claim contract; helpRows and the document are
// kept 1:1 by TestHelpContractTable, and each row names its test.
type helpRow struct {
	ID    string
	Topic string
	Test  string
}

// helpRows is the claim contract in table order.
var helpRows = []helpRow{
	{"HR-1", "kinds", "TestHelpContractTable"},
	{"HR-2", "detection", "TestQuestionsFixture"},
	{"HR-3", "keys", "TestQuestionsFixture"},
	{"HR-4", "list", "TestQuestionsLimit"},
	{"HR-5", "ranking", "TestQuestionsRank"},
	{"HR-6", "question and example", "TestQuestionsFixture"},
	{"HR-7", "presets", "TestQuestionsFixture"},
	{"HR-8", "secrets", "TestQuestionsSecrets"},
	{"HR-9", "preview", "TestQuestionsPreview"},
	{"HR-10", "write", "TestQuestionsWrite"},
	{"HR-11", "declared layer", "TestDeclaredPrefixesAndEnvBases"},
	{"HR-12", "stale", "TestQuestionsStale"},
	{"HR-13", "refusals stand", "TestQuestionsFixture"},
	{"HR-14", "freshness", "TestQuestionsWrite"},
	{"HR-15", "route prefix: detection", "TestQuestionsFixture"},
	{"HR-16", "route prefix: presets", "TestQuestionsFixture"},
	{"HR-17", "route prefix: declaration", "TestQuestionsWrite"},
	{"HR-18", "route prefix: checks", "TestQuestionsPreview"},
	{"HR-19", "route prefix: records changed", "TestDeclaredPrefixesAndEnvBases"},
	{"HR-20", "environment base: detection", "TestQuestionsFixture"},
	{"HR-21", "environment base: presets and use", "TestQuestionsFixture"},
	{"HR-22", "environment base: declaration", "TestDeclaredPrefixesAndEnvBases"},
	{"HR-23", "environment base: origins", "TestQuestionsPreview"},
	{"HR-24", "client wrapper: detection", "TestQuestionsHelpers"},
	{"HR-25", "client wrapper: presets", "TestQuestionsHelpers"},
	{"HR-26", "client wrapper: preview", "TestQuestionsHelpers"},
	{"HR-27", "unplaced outbound: detection", "TestQuestionsUnplaced"},
	{"HR-28", "unplaced outbound: declaration", "TestQuestionsUnplaced"},
	{"HR-29", "leave out folder: detection", "TestQuestionsFixture"},
	{"HR-30", "leave out folder: never proposed", "TestQuestionsIgnoreRefused"},
	{"HR-31", "MCP", "TestMCPUnknowns"},
	{"HR-32", "environments: files", "TestQuestionsFixture"},
	{"HR-33", "environments: rows", "TestQuestionsFixture"},
	{"HR-34", "environments: values", "TestQuestionsSecrets"},
	{"HR-35", "in-process reader", "TestQuestionsReader"},
	{"HR-36", "change and remove", "TestQuestionsRevert"},
	{"HR-37", "unplaced outbound: reasons", "TestQuestionsUnplacedReasons"},
	{"HR-38", "unplaced outbound: our service", "TestQuestionsUnplacedServices"},
	{"HR-39", "one question per base", "TestQuestionsOneBaseOneQuestion"},
	{"HR-40", "environment base: server-side calls", "TestQuestionsServerSideBases"},
	{"HR-41", "environment base: server-side values", "TestQuestionsServerSideBases"},
	{"HR-42", "presets that place", "TestQuestionsPresetsThatPlace"},
	{"HR-43", "declared but not placed", "TestQuestionsDeclaredNotPlaced"},
	{"HR-44", "one question after an answer", "TestQuestionsMergedAfterAnswer"},
	{"HR-45", "preview and re-link", "TestQuestionsServerSideBases"},
	{"HR-46", "removing what placed nothing", "TestQuestionsDeclaredNotPlaced"},
	{"HR-47", "unplaced outbound: a service you named", "TestQuestionsNamedService"},
	{"HR-48", "add a helper: the list", "TestQuestionsHelpers"},
	{"HR-49", "add a helper: the question", "TestQuestionsHelpers"},
	{"HR-50", "add a helper: no claim", "TestQuestionsHelpers"},
	{"HR-51", "decision folder: detection", "TestQuestionsDecisionFolder"},
	{"HR-52", "decision folder: declaration", "TestQuestionsDecisionFolder"},
	{"HR-53", "read a folder", "TestQuestionsIncludeFolder"},
	{"HR-54", "questions by cause", "TestQuestionCauses"},
	{"HR-55", "one answer is enough", "TestQuestionCauses"},
	{"HR-D", "default", "TestHelpContractTable"},
}

// questionsResponse is the panel's body.
type questionsResponse struct {
	APIVersion int    `json:"api_version"`
	Repository string `json:"repository"`
	// Available is false (with Reason) when nothing is indexed or the
	// latest run is not a built-in run.
	Available   bool      `json:"available"`
	Reason      *string   `json:"reason"`
	ConfigError *string   `json:"config_error"`
	Index       *lastRun  `json:"index"`
	Kinds       []kindDoc `json:"kinds"`
	// Gain sums the open questions' gains per unit (never across units,
	// CR-31).
	Gain         map[string]int                `json:"gain"`
	Questions    unreadList[helpkind.Question] `json:"questions"`
	Environments environmentsDoc               `json:"environments"`
	Stale        unreadList[helpkind.Question] `json:"stale"`
	// Causes groups the questions by the cause of the page they help with
	// (row HR-54).
	Causes     []questionCause   `json:"causes"`
	ConfigHash string            `json:"config_hash"`
	IgnoreHash string            `json:"ignore_hash"`
	Settings   *indexSettingsDoc `json:"settings"`
	// Helpers says that the repository has TypeScript or JavaScript files,
	// whose functions "Add a helper" lists (row HR-48).
	Helpers bool `json:"helpers"`
	// Places are the places the questions name, by "file:line" (or the file
	// alone), and FolderFiles the first files Git tracks in each folder that
	// was left out, by the question's key.
	Places      map[string]placeDoc `json:"places"`
	FolderFiles map[string][]string `json:"folder_files"`
}

type kindDoc struct {
	helpkind.Kind
	Count int `json:"count"`
}

type environmentsDoc struct {
	Files []helpkind.EnvFileDoc `json:"files"`
	Rows  []helpkind.EnvRow     `json:"rows"`
	// Use is the environment links use when a base is declared.
	Use string `json:"use"`
}

// indexSettingsDoc says whether graphvein.yaml changed since the index
// (row HR-14).
type indexSettingsDoc struct {
	State       string   `json:"state"`
	ChangedKeys []string `json:"changed_keys"`
}

type questionsRequest struct {
	limit  int
	kind   string
	editor *editorChoice
}

func parseQuestions(q url.Values) (questionsRequest, error) {
	out := questionsRequest{limit: questionsDefault}
	if v, present, err := param(q, "limit"); err != nil {
		return out, err
	} else if present {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > questionsMaxLimit {
			return out, badRequest("limit must be an integer from 1 to %d, not %q", questionsMaxLimit, v)
		}
		out.limit = n
	}
	if v, present, err := param(q, "kind"); err != nil {
		return out, err
	} else if present {
		if _, ok := helpkind.KindByID(v); !ok {
			return out, badRequest("kind must be one of the kind table's ids, not %q", v)
		}
		out.kind = v
	}
	var err error
	out.editor, err = editorParam(q)
	return out, err
}

// questionsHandler answers GET /api/v0/questions.
type questionsHandler struct{ opt Options }

func (h questionsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, err := parseQuestions(r.URL.Query())
	var body any
	if err == nil {
		var out questionsResponse
		out, err = computeQuestions(r.Context(), h.opt, req)
		body = out
	}
	answer(w, r, h.opt, body, err)
}

// helpData is what the detectors read, once per request.
type helpData struct {
	cfg      config.Config
	cfgErr   error
	cfgText  []byte
	marks    *TextMarks
	hashes   map[string]string
	routes   []contract.Node
	calls    []contract.Node
	files    []contract.File
	doc      *openapi.Document
	envFiles map[string][]helpkind.EnvEntry
	envDocs  []helpkind.EnvFileDoc
	read     *confinedReader
	// wrappers holds each wrapper question's function, request and
	// parameters, for its preview.
	wrappers map[string]wrapperInfo
	// offers are the requests followed from a function's parameter, and
	// requestAt the stored calls by place (questions_follow.go).
	offers    map[string]helperOffer
	requestAt map[helperSite]contract.Node
	// notAsked are the functions no one answer describes (row HR-24).
	notAsked map[string]bool
	// named are the entries of clients.wrappers by the function they name.
	named map[string][]config.ClientWrapper
	// ignoreText is the root .graphveinignore (nil: none).
	ignoreText []byte
	// unplaced are the unplaced questions' groups by key, for their
	// preview.
	unplaced map[string]*unplacedGroup
	// siteCounter counts a function's call sites from the stored calls
	// edges (a declared helper's preview).
	siteCounter func(string) int
	// mergedUnplaced are the outbound questions merged into an
	// environment base question, by its key (mergeBaseQuestions), and
	// mergedEnv the environment base questions they merged with.
	mergedUnplaced map[string]helpkind.Question
	mergedEnv      map[string]helpkind.Question
	// services are the "our service X" choices of an unplaced question
	// (row HR-38): the identity layer's Compose services and Kubernetes
	// Services, then the other project members.
	services []serviceChoice
	// identity is the stored identity facts as the outbound passes read
	// them: a preview places a declared service or value with the same
	// code as the next index run (rows HR-42, HR-45).
	identity *identity.Model
	// endpoints is the endpoint linker over the stored routes, built on
	// first use (serverValue).
	endpoints *outboundlink.Linker
	// storedMatcher is the link pass's matcher over the stored routes,
	// built on first use (linkChanges without declared prefixes).
	storedMatcher *clients.RouteMatcher
	// replacing is the base key whose outbound declaration a value answer
	// replaces (a merged base, row HR-44): serverValue places its calls as
	// if that declaration were gone.
	replacing string
	// envPresets are each environment base question's value presets
	// before the server-side filter (row HR-42), for a merged question
	// whose outbound answer a value would replace.
	envPresets map[string][]helpkind.Preset
	// below are the routes below each hop, by the hop's key.
	below map[string][]string
	// includable are the folders the questions of the kind include_folder
	// ask about, by the question's key.
	includable map[string]leftOutFolder
	// syntax and records are the kept syntax of the files read for a
	// question about a function, and the stored files by path (storedFacts).
	syntax  map[string]*typescript.Facts
	records map[string]contract.File
}

// serviceChoice is one "this base is our service X" preset: the
// clients.service_bases value, its label, the folder whose routes the
// calls would be matched against ("" for a member, whose routes are in
// its own index), and the evidence (where the service is declared).
type serviceChoice struct {
	value, label, folder string
	evidence             helpkind.Evidence
}

// loadServices reads the service choices from the stored identity
// records and the project's members.
func (d *helpData) loadServices(opt Options, rd *reader) error {
	var stored []contract.Node
	for _, kind := range identity.ModelKinds {
		list, err := rd.nodes(kind)
		if err != nil {
			return err
		}
		stored = append(stored, list...)
	}
	d.identity = identity.NewModel(stored)
	compose, err := rd.nodes("compose_identity")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, n := range compose {
		name, _ := n.Attributes["service"].(string)
		folder, _ := n.Attributes["folder"].(string)
		if name == "" || folder == "" || n.Attributes["gateway"] != nil || seen["compose:"+name] {
			continue
		}
		seen["compose:"+name] = true
		d.services = append(d.services, serviceChoice{value: "compose:" + name, label: "Our service " + name + " (Compose service, built from " + folder + "/)", folder: folder,
			evidence: helpkind.Evidence{File: n.File, Line: lineOf(n), Text: "service " + name}})
	}
	k8s, err := rd.nodes("kubernetes_service")
	if err != nil {
		return err
	}
	for _, n := range k8s {
		name, _ := n.Attributes["name"].(string)
		ns, _ := n.Attributes["namespace"].(string)
		if ns == "" {
			ns = "default"
		}
		v := "kubernetes:" + ns + "/" + name
		if name == "" || seen[v] {
			continue
		}
		seen[v] = true
		d.services = append(d.services, serviceChoice{value: v, label: "Our service " + name + " (Kubernetes Service, namespace " + ns + ")",
			evidence: helpkind.Evidence{File: n.File, Line: lineOf(n), Text: "Service " + name}})
	}
	// Row HR-47: the services the user named, whose folder no deployment
	// file gives.
	named := routeservice.Named(compose, d.cfg.ServiceFolders)
	d.identity.Declare(outbound.Declarations{Named: named, Tests: d.cfg.Tests})
	for _, s := range named {
		v := s.Reference
		if !config.ValidServiceValue(v) {
			v = config.ServiceNamed + v
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		evidence := helpkind.Evidence{File: config.File, Text: "services.folders"}
		for _, f := range d.cfg.ServiceFolders {
			if f.Service == s.Reference {
				evidence.Line = intPtr(f.Line)
				break
			}
		}
		d.services = append(d.services, serviceChoice{value: v, label: "Our service " + s.Name + " (code in " + strings.Join(s.Folders, "/, ") + "/, named by you)", folder: s.Folders[0], evidence: evidence})
	}
	if opt.project != nil {
		for _, m := range opt.project.names {
			if m == opt.Repository {
				continue
			}
			d.services = append(d.services, serviceChoice{value: "member:" + m, label: "Project member " + m,
				evidence: helpkind.Evidence{File: config.ProjectFile, Text: "member " + m}})
		}
	}
	sort.SliceStable(d.services, func(i, j int) bool { return d.services[i].value < d.services[j].value })
	return nil
}

// wrapperInfo is what a client wrapper question's answers write: the file and
// the exported name, and the entry of clients.wrappers for each preset.
type wrapperInfo struct {
	module, function string
	answers          map[string]config.ClientWrapper
	// view is the function as it was read, nil when only its text was.
	view *helperView
}

func computeQuestions(ctx context.Context, opt Options, req questionsRequest) (questionsResponse, error) {
	h := &apiHandler{opt: opt}
	body, err := h.consistent(ctx, func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		return readQuestions(ctx, opt, rd, runs, req)
	})
	if err != nil {
		return questionsResponse{}, err
	}
	return body.(questionsResponse), nil
}

func emptyQuestions(opt Options, limit int) questionsResponse {
	return questionsResponse{Repository: opt.Repository, Kinds: []kindDoc{}, Gain: map[string]int{helpkind.UnitReadsMore: 0, helpkind.UnitLeftOut: 0, helpkind.UnitFilesRead: 0}, Causes: []questionCause{}, Places: map[string]placeDoc{}, FolderFiles: map[string][]string{},
		Questions: listOf[helpkind.Question](nil, limit), Stale: listOf[helpkind.Question](nil, limit),
		Environments: environmentsDoc{Files: []helpkind.EnvFileDoc{}, Rows: []helpkind.EnvRow{}, Use: "production"}}
}

// loadHelpData reads the stored records every detector needs.
func loadHelpData(ctx context.Context, opt Options, rd *reader) (*helpData, error) {
	d := &helpData{}
	var err error
	if d.hashes, err = rd.fileHashes(); err != nil {
		return nil, err
	}
	d.read = &confinedReader{root: opt.Root, hashes: d.hashes, reads: map[string]fileRead{}}
	if d.marks, err = NewTextMarks(ctx, rd.s, opt.Repository, opt.Root); err != nil {
		return nil, err
	}
	if opt.noCheckout {
		d.cfg = config.Defaults()
	} else {
		data, rerr := readEditFile(configFilePath(opt))
		if rerr != nil {
			return nil, rerr
		}
		d.cfgText = data
		d.cfg, d.cfgErr = opt.loadConfig()
	}
	if d.cfg.Tests, err = rd.testRules(d.cfg.Tests); err != nil {
		return nil, err
	}
	if d.routes, err = rd.nodes("route"); err != nil {
		return nil, err
	}
	if d.calls, err = rd.nodes("client_call"); err != nil {
		return nil, err
	}
	if d.files, err = rd.s.Files(rd.ctx, rd.repo); err != nil {
		return nil, fmt.Errorf("reading files: %w", err)
	}
	if d.cfgErr == nil {
		doc, derr := generateDocument(ctx, opt)
		var ae *apiError
		switch {
		case errors.As(derr, &ae):
		case derr != nil:
			return nil, derr
		default:
			d.doc = doc
		}
	}
	d.readEnvFiles(opt)
	if err = d.loadServices(opt, rd); err != nil {
		return nil, err
	}
	if !opt.noCheckout {
		if d.ignoreText, err = readEditFile(ignoreFilePath(opt)); err != nil {
			return nil, err
		}
	}
	return d, nil
}

func configFilePath(opt Options) string { return filepath.Join(opt.Root, config.File) }

func ignoreFilePath(opt Options) string { return filepath.Join(opt.Root, ignoreFile) }

// readEnvFiles reads the stored environment files whose checkout content
// is the stored content (row HR-32).
func (d *helpData) readEnvFiles(opt Options) {
	d.envFiles = map[string][]helpkind.EnvEntry{}
	d.envDocs = []helpkind.EnvFileDoc{}
	for _, f := range d.files {
		if !helpkind.EnvFile(f.Path) {
			continue
		}
		env, label, example := helpkind.EnvironmentOf(f.Path)
		doc := helpkind.EnvFileDoc{File: f.Path, Environment: env, Label: label, Example: example, State: "read"}
		if opt.noCheckout {
			doc.State = "missing"
			d.envDocs = append(d.envDocs, doc)
			continue
		}
		r := d.read.read(f.Path)
		switch {
		case r.state != "":
			doc.State = "missing"
		case contract.ContentHash(r.data) != d.hashes[f.Path]:
			doc.State = "changed"
		default:
			entries := helpkind.ParseEnv(string(r.data))
			d.envFiles[f.Path] = entries
			doc.Keys = len(entries)
		}
		d.envDocs = append(d.envDocs, doc)
	}
}

func readQuestions(ctx context.Context, opt Options, rd *reader, runs []store.Run, req questionsRequest) (any, error) {
	out := emptyQuestions(opt, req.limit)
	out.Index = indexOf(runs)
	if out.Index == nil {
		reason := reasonNotIndexed
		out.Reason = &reason
		out.Kinds = kindDocs(nil)
		return out, nil
	}
	if out.Index.Indexer.Name != builtinIndexer {
		reason := reasonExternalIndexer
		out.Reason = &reason
		out.Kinds = kindDocs(nil)
		return out, nil
	}
	out.Available = true
	d, err := loadHelpData(ctx, opt, rd)
	if err != nil {
		return nil, err
	}
	if d.cfgErr != nil {
		msg := d.cfgErr.Error()
		out.ConfigError = &msg
	}
	out.ConfigHash = editHash(d.cfgText)
	out.Helpers = !opt.noCheckout && slices.ContainsFunc(d.files, func(f contract.File) bool { return scriptLanguage(f.Language) })
	if !opt.noCheckout {
		ignore, err := readEditFile(ignoreFilePath(opt))
		if err != nil {
			return nil, err
		}
		out.IgnoreHash = editHash(ignore)
	}
	if st := latestStoreRun(runs); st != nil && !opt.noCheckout && d.cfgErr == nil {
		s := config.IndexSettingsAt(st.Settings, opt.Root)
		out.Settings = &indexSettingsDoc{State: s.State, ChangedKeys: append([]string{}, s.ChangedKeys...)}
	}
	var list []helpkind.Question
	list = append(list, d.routePrefixQuestions()...)
	wrappers, err := d.wrapperQuestions(rd)
	if err != nil {
		return nil, err
	}
	list = append(list, wrappers...)
	list = append(list, d.mergeBaseQuestions(d.envBaseQuestions(), d.unplacedQuestions(rd))...)
	ignored, err := d.ignoreQuestions(rd)
	if err != nil {
		return nil, err
	}
	list = append(list, ignored...)
	folders, err := d.decisionFolderQuestions(rd)
	if err != nil {
		return nil, err
	}
	list = append(list, folders...)
	include, err := d.includeQuestions(opt, rd, out.Index)
	if err != nil {
		return nil, err
	}
	list = append(list, include...)
	d.previewGains(list)
	helpkind.Rank(list)
	var open, stale []helpkind.Question
	for _, q := range list {
		if req.kind != "" && q.Kind != req.kind {
			continue
		}
		if q.Declared != nil && !q.Declared.Used {
			stale = append(stale, q)
		}
		open = append(open, q)
		if q.Declared == nil {
			out.Gain[q.Gain.Unit] += q.Gain.Total
		}
	}
	out.Causes = d.questionCauses(open, waitingCauses(out.Settings, open))
	out.Kinds = kindDocs(list)
	out.Questions = listOf(open, req.limit)
	out.Stale = listOf(stale, req.limit)
	out.Environments = d.environments()
	places := (&apiHandler{opt: opt}).placeFinder(d.hashes, req.editor)
	out.Places = questionPlaces(places, out.Questions.Items)
	if out.FolderFiles, err = d.folderFiles(ctx, opt); err != nil {
		return nil, err
	}
	for _, files := range out.FolderFiles {
		for _, f := range files {
			out.Places[f] = places.at(f, nil)
		}
	}
	return out, nil
}

// previewGains replaces the estimated link counts of the route prefix
// questions by the preview of their first path preset (the matcher
// rerun), so the ranking and the preview agree (row HR-5); the method id
// says which. Environment base questions carry the preview of their best
// value preset already (valuePresets).
func (d *helpData) previewGains(list []helpkind.Question) {
	for i := range list {
		q := &list[i]
		if q.Declared != nil || len(q.Presets) == 0 {
			continue
		}
		var counts map[string]int
		switch q.Kind {
		case helpkind.RoutePrefix:
			reg := ""
			for _, m := range d.doc.Mounts {
				if m.Key == q.Key {
					reg = m.Registration
				}
			}
			counts, _ = d.linkChanges([]config.RoutePrefix{{Hop: q.Key, Value: q.Presets[0].Value, Registration: reg}}, nil, q.Key)
		default:
			continue
		}
		links := counts["links_added"] + counts["links_changed"]
		g := links
		q.Presets[0].Gain = &g
		delete(q.Gain.Parts, "links_changed")
		delete(q.Gain.Parts, "linked_suffix")
		q.Gain.Parts["links_added"], q.Gain.Parts["links_changed"], q.Gain.Parts["links_removed"] = counts["links_added"], counts["links_changed"], counts["links_removed"]
		q.Gain.Total = q.Gain.Parts["routes_placed"] + links
		q.Gain.Method = q.Kind + ".preview_of_first_preset"
	}
}

func kindDocs(list []helpkind.Question) []kindDoc {
	out := []kindDoc{}
	for _, k := range helpkind.Kinds {
		n := 0
		for _, q := range list {
			if q.Kind == k.ID && q.Declared == nil {
				n++
			}
		}
		out = append(out, kindDoc{Kind: k, Count: n})
	}
	return out
}

// production reports a stored record outside test scope.
func production(n contract.Node) bool { return n.Attributes["scope"] != "test" }

func intPtr(i int) *int { return &i }

// Route prefix (rows HR-15..HR-19).

// hopRoutes maps each unresolved_mounts key to the identities of the
// stored routes below it.
func hopRoutes(routes []contract.Node) map[string][]string {
	out := map[string][]string{}
	for _, r := range routes {
		for _, m := range objects(r.Attributes[routepaths.MountAttribute]) {
			if k, _ := m["key"].(string); k != "" {
				out[k] = append(out[k], r.Identity)
			}
		}
	}
	return out
}

func (d *helpData) routePrefixQuestions() []helpkind.Question {
	if d.doc == nil {
		return nil
	}
	below := hopRoutes(d.routes)
	d.below = below
	routeByID := map[string]contract.Node{}
	for _, r := range d.routes {
		routeByID[r.Identity] = r
	}
	declared := map[string]config.RoutePrefix{}
	for _, p := range d.cfg.Routes.Prefixes {
		declared[p.Hop] = p
	}
	var out []helpkind.Question
	for _, m := range d.doc.Mounts {
		if m.Ambiguous {
			// Row HR-15: a hop with a byte-identical twin names no hop.
			continue
		}
		ids := map[string]bool{}
		for _, id := range below[m.Key] {
			ids[id] = true
		}
		q := helpkind.Question{Kind: helpkind.RoutePrefix, Key: m.Key, Records: m.Routes, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}}
		q.Evidence = []helpkind.Evidence{{File: m.File, Line: intPtr(m.Line), Text: m.Hop}}
		hop := hopCode(m.Hop)
		q.Question = fmt.Sprintf("What prefix does `%s` (%s:%d) add in front of its %d %s?", hop, m.File, m.Line, m.Routes, pluralWord(m.Routes, "route", "routes"))
		if m.Covers == openapi.MountCoversRoot && m.Setting == "" {
			// Something above the hop is not read either (row HR-15).
			q.Question = fmt.Sprintf("Which path stands in front of the %d %s below `%s` (%s:%d)?", m.Routes, pluralWord(m.Routes, "route", "routes"), hopCode(m.Hop), m.File, m.Line)
		}
		if m.Setting != "" {
			q.Question = fmt.Sprintf("What path does `%s` hold? The code puts it in front of %d %s (%s:%d).", shortHop(m.Setting), m.Routes, pluralWord(m.Routes, "route", "routes"), m.File, m.Line)
		}
		// Presets: the prefixes the calls linked through the unknown
		// prefix imply (UP-V1), the explorer's value set by you.
		presets := map[string]*helpkind.Preset{}
		links := 0
		for _, c := range d.calls {
			if !production(c) {
				continue
			}
			for _, p := range objects(c.Attributes["paths"]) {
				if p["status"] != "linked" || p["route_prefix"] != "unresolved" {
					continue
				}
				cands := stringList(p["candidates"])
				if len(cands) != 1 || !ids[cands[0]] {
					continue
				}
				links++
				template, _ := p["template"].(string)
				if v, ok := impliedPrefix(template, routeByID[cands[0]], m.Key); ok && c.Attributes["base"] != "unresolved" {
					pr := presets[v]
					if pr == nil {
						pr = &helpkind.Preset{ID: "calls:" + v, Value: v, Label: v, Source: "calls", Evidence: []helpkind.Evidence{}}
						presets[v] = pr
					}
					pr.Count++
					if len(pr.Evidence) < 3 {
						pr.Evidence = append(pr.Evidence, helpkind.Evidence{File: c.File, Line: lineOf(c), Text: c.Name})
					}
				}
			}
		}
		for _, pv := range d.cfg.Explorer.PathValues {
			if pv.Key == m.Key {
				pr := presets[pv.Value]
				if pr == nil {
					pr = &helpkind.Preset{ID: "path_value:" + pv.Value, Value: pv.Value, Label: pv.Value, Source: "path_value", Evidence: []helpkind.Evidence{}}
					presets[pv.Value] = pr
				}
				pr.Evidence = append(pr.Evidence, helpkind.Evidence{File: config.File, Text: "explorer.path_values: set by you in the Explorer"})
			}
		}
		for _, old := range earlierAnswers(m, d.cfg) {
			pr := presets[old.value]
			if pr == nil {
				pr = &helpkind.Preset{ID: "earlier:" + old.value, Value: old.value, Label: old.value + " · from your earlier answer", Source: "earlier", Evidence: []helpkind.Evidence{}}
				presets[old.value] = pr
			}
			pr.Evidence = append(pr.Evidence, old.evidence)
			if note := "This question changed. " + replacedNote(m); !slices.Contains(q.Notes, note) {
				q.Notes = append(q.Notes, note)
			}
		}
		for _, pr := range presets {
			if pr.Source == "calls" {
				pr.Label = fmt.Sprintf("%s · %d %s link with this prefix", pr.Value, pr.Count, pluralWord(pr.Count, "call", "calls"))
			}
			q.Presets = append(q.Presets, *pr)
		}
		helpkind.SortPresets(q.Presets)
		q.Answer = routePrefixAnswer(m, q.Presets, d.routes)
		if m.Covers == openapi.MountCoversRoot && m.Setting == "" {
			q.Answer.Hint = "Type the whole path in front of these routes."
		}
		if m.Covers == openapi.MountCoversNothing {
			q.Question = fmt.Sprintf("Does `%s` (%s:%d) pass its %d %s on unchanged?", hop, m.File, m.Line, m.Routes, pluralWord(m.Routes, "route", "routes"))
			q.Answer = helpkind.Answer{Form: "yes_no", Other: false, Hint: "Choose yes when the code adds nothing in front of these routes.", More: "Yes declares the prefix / (nothing added) in graphvein.yaml routes.prefixes; it applies at the next index run."}
			q.Presets = []helpkind.Preset{{ID: "yes", Value: "/", Label: "Yes: it adds no prefix", Source: "choice", Evidence: []helpkind.Evidence{}}}
		}
		if m.ShadowingNotChecked {
			q.Notes = append(q.Notes, shadowingNote)
		}
		q.Gain = helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "route_prefix.v1", Total: m.Routes + links, Parts: map[string]int{"routes_placed": m.Routes, "links_changed": links}}
		if p, ok := declared[m.Key]; ok {
			q.Declared = &helpkind.Declared{Value: p.Value, Line: p.Line, Used: true}
			if !routepaths.FitsRegistration(p.Registration, m.Registration, m.Key, m.Hop) {
				reason := routepaths.DeclaredPrefixReasonText(routepaths.PrefixChanged)
				q.Declared.Used, q.Declared.Reason = false, &reason
			}
		}
		out = append(out, q)
	}
	// Row HR-12: a declaration whose hop is gone is listed too.
	seen := map[string]bool{}
	for _, m := range d.doc.Mounts {
		seen[m.Key] = true
	}
	for _, p := range d.cfg.Routes.Prefixes {
		if seen[p.Hop] {
			continue
		}
		// Routes the declaration placed keep their hop: it is in use
		// when a stored route carries a path it declared.
		if declaredPathsOf(d.routes, p.Hop) > 0 {
			continue
		}
		reason := routepaths.DeclaredPrefixReasonText(routepaths.PrefixNoHop)
		question := "You said which path stands in front of the routes at `" + hopWords(p.Hop) + "`."
		for _, m := range d.doc.Mounts {
			if slices.ContainsFunc(m.Replaces, func(r openapi.MountReplaced) bool { return r.Key == p.Hop }) {
				reason = strings.TrimSuffix(replacedNote(m), ".")
				question = "This earlier answer is no longer used. " + replacedNote(m)
				break
			}
		}
		out = append(out, helpkind.Question{Kind: helpkind.RoutePrefix, Key: p.Hop, Question: question,
			Evidence: []helpkind.Evidence{{File: config.File, Line: intPtr(p.Line), Text: "routes.prefixes"}}, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
			Answer: helpkind.Answer{Form: "path", Hint: "Remove this declaration: nothing uses it."}, Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "route_prefix.v1", Parts: map[string]int{}},
			Declared: &helpkind.Declared{Value: p.Value, Line: p.Line, Reason: &reason}})
	}
	return d.withoutSettled(out)
}

// earlierAnswer is the answer of an older hop, as the hop that replaces it
// takes it.
type earlierAnswer struct {
	value    string
	evidence helpkind.Evidence
}

// earlierAnswers reads the answers graphvein.yaml still gives for hops m
// replaces: without the known part that is read now. One that does not end in
// it is left out, never guessed.
func earlierAnswers(m openapi.Mount, cfg config.Config) []earlierAnswer {
	var out []earlierAnswer
	add := func(value, known string, e helpkind.Evidence) {
		rest, ok := strings.CutSuffix(value, known)
		if !ok {
			return
		}
		if rest == "" {
			rest = "/"
		}
		out = append(out, earlierAnswer{rest, e})
	}
	for _, r := range m.Replaces {
		for _, p := range cfg.Routes.Prefixes {
			if p.Hop == r.Key {
				add(p.Value, r.KnownPart, helpkind.Evidence{File: config.File, Line: intPtr(p.Line), Text: "routes.prefixes: " + p.Value})
			}
		}
		for _, pv := range cfg.Explorer.PathValues {
			if pv.Key == r.Key {
				add(pv.Value, r.KnownPart, helpkind.Evidence{File: config.File, Text: "explorer.path_values: " + pv.Value})
			}
		}
	}
	return out
}

// replacedNote says how the question of a hop changed.
func replacedNote(m openapi.Mount) string {
	name := m.Setting
	if name == "" {
		name = hopCode(m.Hop)
	}
	var known []string
	for _, r := range m.Replaces {
		if part := "`" + r.KnownPart + "`"; r.KnownPart != "" && !slices.Contains(known, part) {
			known = append(known, part)
		}
	}
	if len(known) == 0 {
		return "Graphvein now asks for the value of `" + name + "`."
	}
	return "Graphvein now reads " + strings.Join(known, " and ") + " itself and asks for `" + name + "` alone."
}

// hopCode is a hop's code without the reason some hops store behind it.
func hopCode(hop string) string {
	if i := strings.Index(hop, " ("); i > 0 {
		hop = hop[:i]
	}
	return shortHop(hop)
}

func declaredPathsOf(routes []contract.Node, hop string) int {
	n := 0
	for _, r := range routes {
		for _, p := range objects(r.Attributes["paths"]) {
			if p["declared_prefix"] == hop {
				n++
				break
			}
		}
	}
	return n
}

// routePrefixAnswer is a route prefix question's answer: the hint, and an
// example from this repository (the first preset, else the first path
// part the repository's other served routes most often start with) with
// the path it serves. The example never repeats the first part of the
// path below the hop (no "/api/api/...").
func routePrefixAnswer(m openapi.Mount, presets []helpkind.Preset, routes []contract.Node) helpkind.Answer {
	a := helpkind.Answer{Form: "path", Other: true,
		Hint: "Type the path the code adds in front of these routes.",
		More: "A path starting with / and without a trailing / (for example /api/v2); / when the code adds nothing. It is written to graphvein.yaml routes.prefixes and places the routes at the next index run."}
	below := ""
	if len(m.Examples) > 0 {
		below = m.Examples[0].Path
	}
	example := ""
	if len(presets) > 0 {
		example = presets[0].Value
	} else {
		example = commonFirstPart(routes, firstPart(below))
	}
	a.Example = example
	if len(m.Examples) > 0 {
		e := m.Examples[0]
		a.Result = e.Method + " " + joinPath(strings.TrimSuffix(e.Above, "/"), prefixOrEmpty(example), e.Path)
	}
	return a
}

// firstPart is a path's first segment ("/api" for "/api/v2/x"), "" for
// none.
func firstPart(p string) string {
	if s := segmentsOf(p); len(s) > 0 {
		return "/" + s[0]
	}
	return ""
}

// commonFirstPart is the first segment the stored production routes'
// served paths most often start with, other than skip and parameters;
// "/api" when no route gives one.
func commonFirstPart(routes []contract.Node, skip string) string {
	counts := map[string]int{}
	for _, r := range routes {
		for _, sp := range ServedPaths(r) {
			f := firstPart(sp.Path)
			if sp.Scope != scopeProduction || f == "" || f == skip || paramSegment(strings.TrimPrefix(f, "/")) || strings.ContainsAny(f, "*:") {
				continue
			}
			counts[f]++
		}
	}
	best, n := "/api", 0
	for f, c := range counts {
		if c > n || c == n && f < best {
			best, n = f, c
		}
	}
	if best == skip {
		return "/v1"
	}
	return best
}

// joinPath joins path pieces with single slashes.
func joinPath(parts ...string) string {
	var segs []string
	for _, p := range parts {
		segs = append(segs, segmentsOf(p)...)
	}
	return "/" + strings.Join(segs, "/")
}

func prefixOrEmpty(v string) string {
	if v == "/" {
		return ""
	}
	return v
}

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// shortHop is a hop's text without the elided function body.
func shortHop(hop string) string {
	s := strings.ReplaceAll(hop, "func(...){...}", "…")
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return s
}

func segmentsOf(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '/' })
}

func paramSegment(s string) bool { return strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") }

// impliedPrefix is the prefix V a call linked through route's
// unknown-prefix entry under hop implies (its path minus the route's path
// below the hop and the known part above it); ok is false when V holds a
// parameter or the call does not end with the entry's path.
func impliedPrefix(call string, route contract.Node, hop string) (string, bool) {
	cs := segmentsOf(call)
	for _, e := range objects(route.Attributes[routepaths.UnknownPrefixAttribute]) {
		if e["hop"] != hop {
			continue
		}
		template, _ := e["template"].(string)
		above, _ := e["above"].(string)
		rs, as := segmentsOf(template), segmentsOf(above)
		if len(cs) < len(rs)+len(as) {
			continue
		}
		tail := cs[len(cs)-len(rs):]
		ok := true
		for i := range rs {
			if !paramSegment(rs[i]) && rs[i] != tail[i] || paramSegment(tail[i]) && !paramSegment(rs[i]) {
				ok = false
			}
		}
		head := cs[:len(cs)-len(rs)]
		for i := range as {
			if head[i] != as[i] {
				ok = false
			}
		}
		if !ok {
			continue
		}
		v := head[len(as):]
		for _, s := range v {
			if paramSegment(s) {
				ok = false
			}
		}
		if !ok {
			continue
		}
		if len(v) == 0 {
			return "/", true
		}
		return "/" + strings.Join(v, "/"), true
	}
	return "", false
}

// Environment base (rows HR-20..HR-23).

// baseExpressions maps each unresolved base expression of a production
// call to the calls built on it.
func baseExpressions(calls []contract.Node) (map[string][]contract.Node, []string) {
	out := map[string][]contract.Node{}
	for _, c := range calls {
		if !production(c) {
			continue
		}
		e, _ := c.Attributes["base_expression"].(string)
		if c.Attributes["base"] != "unresolved" || e == "" {
			continue
		}
		if _, server := c.Attributes["language"].(string); server && statusOf(c) != outbound.CallStatusUnplaced && c.Attributes["declared_env_base"] == nil {
			// Row HR-40: a server-side call an SI row placed (or made
			// external) is answered by the repository's own files.
			continue
		}
		out[e] = append(out[e], c)
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return out, keys
}

func (d *helpData) envBaseQuestions() []helpkind.Question {
	byExpr, keys := baseExpressions(d.calls)
	hopsOf := map[string][]string{}
	for hop, ids := range hopRoutes(d.routes) {
		for _, id := range ids {
			hopsOf[id] = append(hopsOf[id], hop)
		}
	}
	declared := map[string]config.EnvBase{}
	for _, b := range d.cfg.Clients.EnvBases {
		declared[b.Expression] = b
	}
	var out []helpkind.Question
	for _, e := range keys {
		calls := byExpr[e]
		q := helpkind.Question{Kind: helpkind.EnvBase, Key: e, Records: len(calls), Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}}
		vars := helpkind.EnvVariables(e)
		linked := 0
		for i, c := range calls {
			if statusOf(c) == "linked" {
				linked++
			}
			if i < 3 {
				q.Evidence = append(q.Evidence, helpkind.Evidence{File: c.File, Line: lineOf(c), Text: c.Name})
			}
		}
		// Calls linked through an unknown prefix need that hop's answer
		// too before a declared base links them exactly.
		for _, c := range calls {
			for _, p := range objects(c.Attributes["paths"]) {
				if p["route_prefix"] != "unresolved" {
					continue
				}
				for _, id := range stringList(p["candidates"]) {
					for _, hop := range hopsOf[id] {
						if !contains(q.DependsOn, hop) {
							q.DependsOn = append(q.DependsOn, hop)
						}
					}
				}
			}
		}
		if len(q.DependsOn) > 0 {
			sort.Strings(q.DependsOn)
			q.Notes = append(q.Notes, "These calls reach routes below a hop whose prefix is not known: they link exactly once that prefix is declared too.")
		}
		q.Question = fmt.Sprintf("What value does %s hold where the program runs? %d %s on it.", expressionWords(e), len(calls), pluralWord(len(calls), "call builds its URL", "calls build their URL"))
		for _, v := range vars {
			for _, p := range sortedEnvPaths(d.envFiles) {
				for _, entry := range d.envFiles[p] {
					if entry.Key != v {
						continue
					}
					env, label, example := helpkind.EnvironmentOf(p)
					value, hidden := helpkind.Classified(entry)
					if hidden != nil {
						q.Hidden = append(q.Hidden, helpkind.Hidden{Key: v, File: p, Line: entry.Line, Rule: *hidden, Text: *hidden})
						continue
					}
					if !config.ValidEnvBaseValue(*value) || secretclass.HasRedacted(*value) {
						// A masked value is shown, never offered as a
						// preset (row HR-8).
						continue
					}
					lbl := fmt.Sprintf("%s in %s", *value, label)
					if example {
						lbl += " (example file)"
					}
					q.Presets = append(q.Presets, helpkind.Preset{ID: "env:" + p + ":" + strconv.Itoa(entry.Line), Value: *value, Label: lbl, Source: "env_file", Environment: env, Count: len(calls),
						Evidence: []helpkind.Evidence{{File: p, Line: intPtr(entry.Line), Text: v}}})
				}
			}
		}
		// Presets with a path value first; an origin links by the path
		// part it implies (row HR-23).
		sort.SliceStable(q.Presets, func(i, j int) bool {
			a, b := config.ValidPrefixValue(q.Presets[i].Value), config.ValidPrefixValue(q.Presets[j].Value)
			if a != b {
				return a
			}
			if (q.Presets[i].Environment == "production") != (q.Presets[j].Environment == "production") {
				return q.Presets[i].Environment == "production"
			}
			return q.Presets[i].ID < q.Presets[j].ID
		})
		if d.envPresets == nil {
			d.envPresets = map[string][]helpkind.Preset{}
		}
		d.envPresets[e] = append([]helpkind.Preset(nil), q.Presets...)
		var best map[string]int
		q.Presets, best = d.valuePresets(e, calls, q.Presets)
		q.Answer = d.envBaseAnswer(e, calls, q.Presets)
		if len(vars) == 0 {
			q.Notes = append(q.Notes, "The expression names no environment variable Graphvein reads: no environment file can suggest its value.")
		}
		q.Gain = helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "env_base.v1", Total: len(calls), Parts: map[string]int{"calls": len(calls), "linked_suffix": linked}}
		if best != nil {
			q.Gain = valueGain(best)
		}
		if b, ok := declared[e]; ok {
			q.Declared = &helpkind.Declared{Value: b.UsedValue(), Line: b.Line, Used: true}
			if reason, placed := declaredValueState(b, calls); !placed {
				q.Declared.Used, q.Declared.Reason = false, &reason
			}
		}
		out = append(out, q)
	}
	// Declarations whose expression no stored call has any more: either
	// applied (the calls now have a configured base) or stale.
	applied := map[string]bool{}
	for _, c := range d.calls {
		if m, ok := c.Attributes["declared_env_base"].(map[string]any); ok {
			if e, _ := m["expression"].(string); e != "" {
				applied[e] = true
			}
		}
	}
	for _, b := range d.cfg.Clients.EnvBases {
		if _, open := byExpr[b.Expression]; open || applied[b.Expression] {
			if applied[b.Expression] && !open {
				n := 0
				for _, c := range d.calls {
					if m, ok := c.Attributes["declared_env_base"].(map[string]any); ok && m["expression"] == b.Expression {
						n++
					}
				}
				out = append(out, helpkind.Question{Kind: helpkind.EnvBase, Key: b.Expression, Question: fmt.Sprintf("%s holds %s in %s (declared by you).", b.Expression, b.UsedValue(), b.Use), Records: n,
					Evidence: []helpkind.Evidence{{File: config.File, Line: intPtr(b.Line), Text: "clients.env_bases"}}, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
					Answer: helpkind.Answer{Form: "base"}, Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "env_base.v1", Parts: map[string]int{"calls": n}},
					Declared: &helpkind.Declared{Value: b.UsedValue(), Line: b.Line, Used: true}})
			}
			continue
		}
		reason := "no call builds its address on it any more"
		out = append(out, helpkind.Question{Kind: helpkind.EnvBase, Key: b.Expression, Question: "You said where `" + b.Expression + "` points.",
			Evidence: []helpkind.Evidence{{File: config.File, Line: intPtr(b.Line), Text: "clients.env_bases"}}, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
			Answer: helpkind.Answer{Form: "base", Hint: "Remove this declaration: nothing uses it."}, Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "env_base.v1", Parts: map[string]int{}},
			Declared: &helpkind.Declared{Value: b.UsedValue(), Line: b.Line, Reason: &reason}})
	}
	return out
}

// valuePresets gives each value preset of an environment base question
// its preview's gain (rows HR-5, HR-42): the links the preview adds or
// changes, a call made external counted as a change, for server-side
// calls (placed by the value's host and port, row SI-D4) and browser calls
// (the path rule, rows HR-22, HR-23) alike. When the expression has
// server-side calls, a preset whose preview changes nothing is not offered
// (it cannot place them). best is the counts of the preset with the
// largest gain (the first of equal ones), nil when none is kept.
func (d *helpData) valuePresets(e string, calls []contract.Node, presets []helpkind.Preset) ([]helpkind.Preset, map[string]int) {
	server := false
	for _, c := range calls {
		if serverSide(c) {
			server = true
		}
	}
	kept := []helpkind.Preset{}
	var best map[string]int
	bestGain := -1
	for _, p := range presets {
		counts, items := d.valueEffect(e, p)
		if server && len(items) == 0 {
			continue
		}
		g := counts["links_added"] + counts["links_changed"]
		p.Gain = &g
		kept = append(kept, p)
		if g > bestGain {
			best, bestGain = counts, g
		}
	}
	return kept, best
}

// valueEffect is the preview of one value preset: the link changes the
// declaration of that value alone would make (linkChanges, the code of
// the preview and the next index run).
func (d *helpData) valueEffect(e string, p helpkind.Preset) (map[string]int, []previewItem) {
	env := p.Environment
	if env == "" {
		env = "production"
	}
	return d.linkChanges(nil, []config.EnvBase{{Expression: e, Environments: []config.EnvValue{{Name: env, Value: p.Value}}, Use: env}}, "")
}

// valueGain is an environment base question's gain: the preview of its
// best value preset (row HR-5).
func valueGain(counts map[string]int) helpkind.Gain {
	parts := map[string]int{"links_added": counts["links_added"], "links_changed": counts["links_changed"], "links_removed": counts["links_removed"]}
	return helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: helpkind.EnvBase + ".preview_of_best_preset", Total: parts["links_added"] + parts["links_changed"], Parts: parts}
}

// declaredValueState says whether a clients.env_bases declaration placed
// the calls of its expression (rows HR-22, HR-23, HR-43): placed when a
// browser call took its path, or a server-side call was placed by row
// SI-D4; else the reason, "declared but not placed: ...", from the calls
// the index read with the declaration (a server-side call needs a host:
// a path value places none). A declaration the index has not read yet is
// placed (pending: the next index run reads it).
func declaredValueState(b config.EnvBase, calls []contract.Node) (string, bool) {
	marked, reason := 0, ""
	for _, c := range calls {
		m, ok := c.Attributes["declared_env_base"].(map[string]any)
		if !ok || m["expression"] != b.Expression {
			continue
		}
		marked++
		if !serverSide(c) {
			return "", true
		}
		if si, _ := c.Attributes["service_identity"].(map[string]any); si != nil && si["row"] == outbound.RowDeclaredValue {
			return "", true
		}
		if r, _ := c.Attributes["unplaced_reason"].(string); r != "" && reason == "" {
			reason = r
		}
	}
	server := len(calls) > 0
	for _, c := range calls {
		if !serverSide(c) {
			server = false
		}
	}
	_, _, _, _, origin := (outbound.DeclaredValue{Value: b.UsedValue()}).Origin()
	switch {
	case server && !origin:
		return "declared but not placed: the value has no host, and a server-side call is placed by the host and port it reaches, never by a path alone; answer with the service's address (http://host:port) or choose the service", false
	case marked > 0:
		return declaredNotPlaced(reason), false
	case !server && b.LinkPath() == "":
		return "the used value implies no path for links", false
	}
	return "", true
}

// expressionWords names a base expression in a question: "the variable
// `base`" for a bare name, else the expression in code quotes.
func expressionWords(e string) string {
	if bareIdentifier.MatchString(e) {
		return "the variable `" + e + "`"
	}
	return "`" + e + "`"
}

// envBaseAnswer is an environment base question's answer: the hint, and
// an example from this repository with the URL a call would request.
// When the calls already carry the whole path of the routes they link to
// (or link to none), the base holds a server address: the example is an
// origin from the stored environment files (localhost first; another
// host's port is shown on localhost), else http://localhost. When a linked
// route's path is longer than the call's, the base holds the missing
// start of the path: the example is that start. A preset is the example
// when there is one. The example never doubles a path part.
func (d *helpData) envBaseAnswer(e string, calls []contract.Node, presets []helpkind.Preset) helpkind.Answer {
	name := "`" + e + "`"
	server, browser := callSides(calls)
	a := helpkind.Answer{Form: "base", Other: true, More: envBaseRule(server, browser)}
	template, missing := baseShape(calls, d.routes)
	if browser == 0 && server > 0 {
		// Server-side calls are placed by a server address only (row
		// HR-41): the example is one.
		missing = ""
		template = ""
		for _, p := range presets {
			if !config.ValidPrefixValue(p.Value) {
				a.Example = p.Value
				break
			}
		}
	}
	for _, p := range presets {
		if a.Example == "" && !doubles(p.Value, template) && (browser > 0 || !config.ValidPrefixValue(p.Value)) {
			a.Example = p.Value
			break
		}
	}
	switch {
	case a.Example != "":
	case missing != "":
		a.Example = missing
	default:
		a.Example = d.exampleOrigin()
	}
	if config.ValidPrefixValue(a.Example) {
		a.Hint = "Type the path that " + name + " puts in front of the calls' paths."
	} else {
		a.Hint = "Type the server address that " + name + " holds when the program runs."
	}
	if template != "" {
		a.Result = strings.TrimSuffix(a.Example, "/") + template
	}
	return a
}

// callSides counts an expression's server-side calls (decided by an
// outbound pass) and browser calls.
func callSides(calls []contract.Node) (server, browser int) {
	for _, c := range calls {
		if serverSide(c) {
			server++
		} else {
			browser++
		}
	}
	return server, browser
}

// Rule texts of an environment base question (rows HR-22, HR-23, HR-41):
// how a value places the calls, by their side.
const (
	serverRuleText  = "a server address (http:// or https://) places them by its host and port, and they link only to the routes of the service there; a path places none of them"
	browserRuleText = "a path starting with / (for example /api) is added in front of each call's path and makes the links exact at the next index run, and / says the calls already carry the whole path; a server address (http:// or https://) links them by the path it holds after the host (/ when it holds none)"
)

// envBaseRule is the answer's rule text for the calls' sides: server-side
// calls are placed by host and port (row HR-41), browser calls by the
// path (rows HR-22, HR-23); a question with both says each, with its
// count. Try it uses the whole address.
func envBaseRule(server, browser int) string {
	switch {
	case browser == 0 && server > 0:
		return fmt.Sprintf("%s on a server: %s. Try it uses the whole address.", pluralWord(server, "This call runs", "These calls run"), serverRuleText)
	case server == 0:
		return "A path starting with / (for example /api) is added in front of each call's path and makes the links exact at the next index run; / says the calls already carry the whole path. A server address (http:// or https://) is used by Try it, and links use the path it holds after the host (/ when it holds none)."
	}
	return fmt.Sprintf("%d %s on a server: %s. %d %s in the browser: %s. Try it uses the whole address.",
		server, pluralWord(server, "call runs", "calls run"), serverRuleText, browser, pluralWord(browser, "call runs", "calls run"), browserRuleText)
}

// doubles reports whether a path value would repeat the first part of
// template ("/api" in front of "/api/v2/x").
func doubles(value, template string) bool {
	if !config.ValidPrefixValue(value) || value == "/" {
		return false
	}
	return firstPart(template) != "" && firstPart(template) == lastPart(value)
}

// lastPart is a path's last segment ("/v2" for "/api/v2").
func lastPart(p string) string {
	if s := segmentsOf(p); len(s) > 0 {
		return "/" + s[len(s)-1]
	}
	return ""
}

// baseShape reads the calls on one base: the first call's path template
// (its path after the base), and the start of the path the base must hold
// when a linked route's served path is longer than the call's template
// ("" when every linked call already names the whole path, or none links).
func baseShape(calls []contract.Node, routes []contract.Node) (template, missing string) {
	byID := map[string]contract.Node{}
	for _, r := range routes {
		byID[r.Identity] = r
	}
	for _, c := range calls {
		for _, p := range objects(c.Attributes["paths"]) {
			t := clients.OwnAddress(p)
			if t == "" {
				continue
			}
			if template == "" {
				template = t
			}
			if missing != "" || p["status"] != "linked" {
				continue
			}
			for _, id := range stringList(p["candidates"]) {
				for _, sp := range ServedPaths(byID[id]) {
					if v, ok := pathStart(sp.Path, t); ok && v != "/" {
						missing = v
					}
				}
			}
		}
	}
	return template, missing
}

// pathStart is the part of route in front of template when route ends
// with template (parameters match parameters): "/api" for "/api/v2/x" and
// "/v2/x". ok is false when it does not end with it or the start holds a
// parameter.
func pathStart(route, template string) (string, bool) {
	rs, ts := segmentsOf(route), segmentsOf(template)
	if len(ts) > len(rs) {
		return "", false
	}
	tail := rs[len(rs)-len(ts):]
	for i := range ts {
		if paramSegment(ts[i]) != paramSegment(tail[i]) || !paramSegment(ts[i]) && ts[i] != tail[i] {
			return "", false
		}
	}
	head := rs[:len(rs)-len(ts)]
	for _, s := range head {
		if paramSegment(s) || strings.ContainsAny(s, "*:") {
			return "", false
		}
	}
	return "/" + strings.Join(head, "/"), true
}

// exampleOrigin is a server address from the stored environment files
// for an example: an http(s) origin on localhost first, else another
// origin's port on localhost, else http://localhost. Values the secret
// classifier withholds are never read.
func (d *helpData) exampleOrigin() string {
	port := ""
	for _, p := range sortedEnvPaths(d.envFiles) {
		for _, entry := range d.envFiles[p] {
			value, hidden := helpkind.Classified(entry)
			if hidden != nil || value == nil || secretclass.HasRedacted(*value) {
				continue
			}
			u, err := url.Parse(*value)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
				continue
			}
			if h := u.Hostname(); h == "localhost" || h == "127.0.0.1" {
				return u.Scheme + "://" + u.Host
			}
			if port == "" && u.Port() != "" {
				port = u.Port()
			}
		}
	}
	if port != "" {
		return "http://localhost:" + port
	}
	return "http://localhost"
}

func sortedEnvPaths(m map[string][]helpkind.EnvEntry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// environments builds the section (rows HR-32..HR-34).
func (d *helpData) environments() environmentsDoc {
	named := map[string]int{}
	byExpr, _ := baseExpressions(d.calls)
	for e, calls := range byExpr {
		for _, v := range helpkind.EnvVariables(e) {
			named[v] += len(calls)
		}
	}
	rows, notListed := helpkind.BuildRows(d.envFiles, named)
	// Never null: a repository without environment files answers [] (the
	// UI reads a list, and a null left the Help panel loading).
	docs := append([]helpkind.EnvFileDoc{}, d.envDocs...)
	for i := range docs {
		docs[i].NotListed = notListed[docs[i].File]
	}
	use := "production"
	for _, b := range d.cfg.Clients.EnvBases {
		use = b.Use
		break
	}
	return environmentsDoc{Files: docs, Rows: rows, Use: use}
}

// Client wrapper (rows HR-24..HR-26).

var bareIdentifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

func (d *helpData) wrapperQuestions(rd *reader) ([]helpkind.Question, error) {
	var candidates []contract.Node
	for _, c := range d.calls {
		e, _ := c.Attributes["url_expression"].(string)
		if production(c) && statusOf(c) == "dynamic" && bareIdentifier.MatchString(e) && c.Attributes["declared_wrapper"] == nil {
			candidates = append(candidates, c)
		}
	}
	ids := make([]string, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.Identity)
	}
	owners, err := rd.containers(ids)
	if err != nil {
		return nil, err
	}
	var fnIDs []string
	for _, e := range owners {
		fnIDs = append(fnIDs, e.Source)
	}
	fns, err := rd.byIdentity(fnIDs)
	if err != nil {
		return nil, err
	}
	callers, err := rd.edges(fnIDs, "calls", store.Incoming)
	if err != nil {
		return nil, err
	}
	sites := map[string][]helpkind.Evidence{}
	for _, e := range callers {
		for _, ev := range e.Evidence {
			if strings.Contains(ev.File, "test") {
				continue
			}
			l := ev.Span.StartLine
			sites[e.Target] = append(sites[e.Target], helpkind.Evidence{File: ev.File, Line: &l})
		}
	}
	declared := map[string]config.ClientWrapper{}
	for _, w := range d.cfg.Clients.Wrappers {
		declared[w.Module+"\x00"+w.Function] = w
	}
	declaredCalls := map[string]int{}
	for _, c := range d.calls {
		if m, ok := c.Attributes["declared_wrapper"].(map[string]any); ok {
			mod, _ := m["module"].(string)
			fn, _ := m["function"].(string)
			declaredCalls[mod+"\x00"+fn]++
		}
	}
	asked := map[string]bool{}
	var out []helpkind.Question
	done := map[string]bool{}
	// named are the entries by the function they resolve to: one may name it
	// through a re-export or by another of its names (row UD-C3).
	d.named = map[string][]config.ClientWrapper{}
	for _, w := range d.cfg.Clients.Wrappers {
		if id := d.declaredIdentity(rd, w.Module, w.Function, helperSteps); id != "" {
			d.named[id] = append(d.named[id], w)
		}
	}
	answered := func(q *helpkind.Question) {
		info := d.wrappers[q.Key]
		k := info.module + "\x00" + info.function
		w, ok := declared[k]
		if entries := d.named[q.Key]; len(entries) > 0 && !ok {
			w, ok = entries[0], true
			k = w.Module + "\x00" + w.Function
		}
		if ok && !asked[k] {
			for _, o := range d.named[q.Key] {
				asked[o.Module+"\x00"+o.Function] = true
			}
			asked[k] = true
			q.Declared = wrapperDeclared(w, declaredCalls[k])
		}
		if entries := d.named[q.Key]; len(entries) > 1 {
			q.Declared.Used = false
			q.Declared.Reason = strPtr(entriesDiffer(entries))
		}
		for _, p := range d.cfg.Clients.WrapperProblems {
			if p.Duplicate && q.Declared == nil && strings.HasPrefix(p.Message, info.function+" in "+info.module+" ") {
				q.Declared = &helpkind.Declared{Value: "more than one entry", Line: p.Line, Reason: strPtr(p.Message)}
			}
		}
	}
	partial, err := d.partialHelpers(rd)
	if err != nil {
		return nil, err
	}
	for _, v := range partial {
		done[v.fn.Identity] = true
		q := d.helperQuestion(v)
		answered(&q)
		out = append(out, q)
	}
	for _, c := range candidates {
		owner, ok := owners[c.Identity]
		if !ok || done[owner.Source] || d.notAsked[owner.Source] {
			continue
		}
		fn, ok := fns[owner.Source]
		if !ok || fn.Kind != "function" || fn.Attributes["exported"] != true {
			continue
		}
		done[owner.Source] = true
		urlName, _ := c.Attributes["url_expression"].(string)
		params, read := d.parameters(fn)
		if f := d.storedFacts(rd, fn.File); f != nil && len(f.Routes.Parameters[fn.Identity]) > 0 {
			if returnsRequest(f.Routes, fn.Identity) {
				continue
			}
			params, read = nil, true
			for _, p := range f.Routes.Parameters[fn.Identity] {
				params = append(params, p.Name)
			}
		}
		if read && !contains(params, urlName) {
			// Row HR-24: the URL is a local value, not something the
			// function is given; there is nothing to declare.
			continue
		}
		if d.wrappers == nil {
			d.wrappers = map[string]wrapperInfo{}
		}
		info := wrapperInfo{module: fn.File, function: fn.Name, answers: map[string]config.ClientWrapper{}}
		if f := d.storedFacts(rd, fn.File); f != nil {
			if name := exportName(f, fn); name != "" {
				info.function = name
			}
		}
		d.wrappers[fn.Identity] = info
		q := helpkind.Question{Kind: helpkind.ClientWrapper, Key: fn.Identity, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}}
		n := len(sites[fn.Identity])
		q.Records = n
		q.Evidence = []helpkind.Evidence{{File: fn.File, Line: lineOf(fn), Text: fn.Name}, {File: c.File, Line: lineOf(c), Text: c.Name}}
		q.Question = fmt.Sprintf("Does `%s` (%s:%d) send a request to the URL it is given? %d %s it; its request uses `%s`.", fn.Name, fn.File, derefLine(lineOf(fn)), n, pluralWord(n, "place calls", "places call"), urlName)
		read2 := wrapperMethodPreset(c, params)
		for i, p := range params {
			if p != urlName {
				continue
			}
			ev := []helpkind.Evidence{{File: fn.File, Line: lineOf(fn), Text: "parameter " + p}, {File: c.File, Line: lineOf(c), Text: c.Name}}
			for _, m := range wrapperMethodChoices(params, i, read2) {
				id := "argument:" + strconv.Itoa(i) + ":" + m.id
				info.answers[id] = config.ClientWrapper{Module: info.module, Function: info.function, URL: config.WrapperArgument{Argument: i}, Method: m.method}
				q.Presets = append(q.Presets, helpkind.Preset{ID: id, Value: strconv.Itoa(i), Label: fmt.Sprintf("Yes: the URL is argument %d (%s); method: %s", i+1, p, m.words), Source: "parameter", Count: n, Evidence: ev})
			}
		}
		q.Presets = append(q.Presets, helpkind.Preset{ID: "no", Value: "no", Label: "No: it does not send the request itself", Source: "choice", Evidence: []helpkind.Evidence{}})
		if !read {
			q.Notes = append(q.Notes, "Its parameters could not be read from the indexed file (it changed since the index): re-index to answer.")
		}
		q.Answer = helpkind.Answer{Form: "argument", Other: false, Hint: "Choose the argument that carries the URL, or no.",
			More:   "A yes is written to graphvein.yaml clients.wrappers (the function, the URL argument and the method); at the next index run each call of the function is read as a request to the URL it passes.",
			Prefix: &helpkind.PrefixAnswer{Hint: prefixHint}}
		for _, p := range q.Presets {
			if p.Source == "parameter" {
				i, _ := strconv.Atoi(p.Value)
				q.Answer.Example = fmt.Sprintf("argument %d (%s)", i+1, urlName)
				q.Answer.Result = fmt.Sprintf("%d %s of %s read as %s", n, pluralWord(n, "call", "calls"), fn.Name, pluralWord(n, "a request", "requests"))
				break
			}
		}
		for i, s := range sites[fn.Identity] {
			if i >= 3 {
				break
			}
			q.Evidence = append(q.Evidence, helpkind.Evidence{File: s.File, Line: s.Line, Text: "called here"})
		}
		q.Gain = helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "client_wrapper.v1", Total: n, Parts: map[string]int{"calls_added": n}}
		answered(&q)
		out = append(out, q)
	}
	// Declarations of functions that are no candidate: kept visible, so
	// they can be changed or removed (row HR-36).
	for _, w := range d.cfg.Clients.Wrappers {
		k := w.Module + "\x00" + w.Function
		if asked[k] {
			continue
		}
		known, err := d.declaredHelper(rd, w)
		if err != nil {
			return nil, err
		}
		if known != nil {
			answered(known)
			out = append(out, *known)
			continue
		}
		if d.wrappers == nil {
			d.wrappers = map[string]wrapperInfo{}
		}
		d.wrappers["function:"+w.Module+"#"+w.Function] = wrapperInfo{module: w.Module, function: w.Function}
		out = append(out, helpkind.Question{Kind: helpkind.ClientWrapper, Key: "function:" + w.Module + "#" + w.Function, Question: fmt.Sprintf("%s (%s) is declared an HTTP client wrapper.", w.Function, w.Module),
			Evidence: []helpkind.Evidence{{File: config.File, Line: intPtr(w.Line), Text: "clients.wrappers"}}, Records: declaredCalls[k], Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
			Answer: helpkind.Answer{Form: "argument"}, Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "client_wrapper.v1", Parts: map[string]int{"calls_added": declaredCalls[k]}},
			Declared: wrapperDeclared(w, declaredCalls[k])})
	}
	return out, nil
}

// entriesDiffer says that several entries name one function.
func entriesDiffer(entries []config.ClientWrapper) string {
	var places []string
	for _, w := range entries {
		places = append(places, fmt.Sprintf("line %d (%s in %s)", w.Line, w.Function, w.Module))
	}
	return "the entries at " + strings.Join(places, " and ") + " name the same function; keep one"
}

// declaredIdentity is the function an entry names, followed through
// re-exports; "" when the kept syntax does not say.
func (d *helpData) declaredIdentity(rd *reader, module, name string, steps int) string {
	f := d.storedFacts(rd, module)
	if f == nil || steps == 0 {
		return ""
	}
	id := f.Exports[name]
	if local := f.Routes.Exports[name]; id == "" && local != "" {
		id = "local:" + local
	}
	local, isLocal := strings.CutPrefix(id, "local:")
	if id != "" && !isLocal {
		return id
	}
	if isLocal {
		if own := facts.ID("function", module, local); len(f.Routes.Parameters[own]) > 0 {
			return own
		}
		for _, imp := range f.Imports {
			if from, ok := imp.Bindings[local]; ok {
				return d.declaredIdentity(rd, d.moduleFile(module, imp.Module), from, steps-1)
			}
		}
		return ""
	}
	for _, e := range f.ExportClauses {
		if e.Module != "" && !e.TypeOnly && !e.Namespace && (e.Star || e.Alias == name) {
			from := e.Name
			if e.Star {
				from = name
			}
			if id := d.declaredIdentity(rd, d.moduleFile(module, e.Module), from, steps-1); id != "" {
				return id
			}
		}
	}
	return ""
}

// moduleFile is the indexed file a relative import names, "" for any other.
func (d *helpData) moduleFile(from, specifier string) string {
	if !strings.HasPrefix(specifier, ".") {
		return ""
	}
	base := path.Join(path.Dir(from), specifier)
	stem := strings.TrimSuffix(strings.TrimSuffix(base, ".js"), ".jsx")
	for _, name := range []string{base, stem + ".ts", stem + ".tsx", base + ".ts", base + ".tsx", base + ".js", base + ".jsx", base + ".mjs", base + "/index.ts", base + "/index.tsx", base + "/index.js", base + "/index.jsx"} {
		if _, ok := d.hashes[name]; ok {
			return name
		}
	}
	return ""
}

// wrapperDeclared words a clients.wrappers entry as the answer it is.
func wrapperDeclared(w config.ClientWrapper, calls int) *helpkind.Declared {
	v := "the URL is " + argumentWords(w.URL)
	if w.Prefix != "" {
		v += ", behind " + w.Prefix
	}
	switch {
	case w.Method.Argument != nil && w.Method.Argument.Property == "":
		v += fmt.Sprintf("; method: %s, %s when absent", argumentWords(*w.Method.Argument), w.Method.Default)
	case w.Method.Argument != nil:
		v += fmt.Sprintf("; method: the %s property of argument %d, %s when absent", w.Method.Argument.Property, w.Method.Argument.Argument+1, w.Method.Default)
	default:
		v += "; method: " + w.Method.Fixed
	}
	d := &helpkind.Declared{Value: v, Line: w.Line, Used: true, Prefix: w.Prefix}
	if calls == 0 {
		reason := "no stored call rests on it yet (re-index, or the function is not found)"
		d.Reason = &reason
	}
	return d
}

// argumentWords names what an entry of clients.wrappers reads of a call.
func argumentWords(a config.WrapperArgument) string {
	switch {
	case a.Attribute != "":
		return "the attribute " + a.Attribute
	case a.Property != "":
		return fmt.Sprintf("the property %s of argument %d", a.Property, a.Argument+1)
	}
	return fmt.Sprintf("argument %d", a.Argument+1)
}

// prefixHint asks for the text in front of the path (row HR-25).
const prefixHint = "Enter the text the function puts in front of the path, for example /api/v1. Leave it empty if there is none."

func derefLine(l *int) int {
	if l == nil {
		return 0
	}
	return *l
}

// wrapperMethod is the method rule a confirm writes, and its words.
type wrapperMethod struct {
	id     string
	method config.WrapperMethod
	words  string
}

// wrapperMethodChoices are the method rules a wrapper preset offers: the
// one read from the stored request first, then the method property of
// each other parameter (GET when absent, as fetch), always GET, and not
// known.
func wrapperMethodChoices(params []string, urlArg int, read wrapperMethod) []wrapperMethod {
	out := []wrapperMethod{}
	seen := map[string]bool{}
	add := func(m wrapperMethod) {
		if !seen[m.id] {
			seen[m.id] = true
			out = append(out, m)
		}
	}
	if read.method.Fixed != config.MethodUnknown {
		add(read)
	}
	for j, p := range params {
		if j == urlArg || p == "" {
			continue
		}
		add(wrapperMethod{"method" + strconv.Itoa(j), config.WrapperMethod{Argument: &config.WrapperArgument{Argument: j, Property: "method"}, Default: "GET"}, fmt.Sprintf("the method property of argument %d (%s), GET when absent", j+1, p)})
	}
	add(wrapperMethod{"GET", config.WrapperMethod{Fixed: "GET"}, "always GET"})
	add(wrapperMethod{config.MethodUnknown, config.WrapperMethod{Fixed: config.MethodUnknown}, "not known (the calls are listed without a method)"})
	return out
}

// wrapperMethodByID finds the choice a preset id names.
func wrapperMethodByID(params []string, urlArg int, read wrapperMethod, id string) (wrapperMethod, bool) {
	for _, m := range wrapperMethodChoices(params, urlArg, read) {
		if m.id == id {
			return m, true
		}
	}
	return wrapperMethod{}, false
}

var methodMember = regexp.MustCompile(`^([A-Za-z_$][A-Za-z0-9_$]*)\??\.method$`)

// wrapperMethodPreset reads the method rule from the stored request: a
// literal method, an options parameter's method property (fetch's
// default GET when absent), else unknown.
func wrapperMethodPreset(c contract.Node, params []string) wrapperMethod {
	if m, ok := c.Attributes["method"].(string); ok && m != "" {
		return wrapperMethod{m, config.WrapperMethod{Fixed: m}, "always " + m}
	}
	expr, _ := c.Attributes["method_expression"].(string)
	if mm := methodMember.FindStringSubmatch(expr); mm != nil {
		for i, p := range params {
			if p == mm[1] {
				return wrapperMethod{"method" + strconv.Itoa(i), config.WrapperMethod{Argument: &config.WrapperArgument{Argument: i, Property: "method"}, Default: "GET"}, fmt.Sprintf("the method property of argument %d (%s), GET when absent", i+1, p)}
			}
		}
	}
	for i, p := range params {
		if p == expr {
			return wrapperMethod{"method" + strconv.Itoa(i), config.WrapperMethod{Argument: &config.WrapperArgument{Argument: i, Property: "method"}, Default: "GET"}, fmt.Sprintf("the method property of argument %d (%s), GET when absent", i+1, p)}
		}
	}
	return wrapperMethod{config.MethodUnknown, config.WrapperMethod{Fixed: config.MethodUnknown}, "not known (the calls are listed without a method)"}
}

var paramName = regexp.MustCompile(`^\s*(?:\.\.\.)?([A-Za-z_$][A-Za-z0-9_$]*)`)

// parameters reads a function's parameter names from its stored span in
// the indexed file (the file's content hash must be the stored one);
// read is false when the file changed or the list does not read.
func (d *helpData) parameters(fn contract.Node) ([]string, bool) {
	if fn.Span == nil {
		return nil, false
	}
	r := d.read.read(fn.File)
	if r.state != "" || contract.ContentHash(r.data) != d.hashes[fn.File] {
		return nil, false
	}
	lines := strings.Split(string(r.data), "\n")
	if fn.Span.StartLine < 1 || fn.Span.StartLine > len(lines) {
		return nil, false
	}
	end := fn.Span.StartLine + 5
	if end > len(lines) {
		end = len(lines)
	}
	text := strings.Join(lines[fn.Span.StartLine-1:end], "\n")
	open := strings.Index(text, "(")
	if open < 0 {
		return nil, false
	}
	depth, close := 0, -1
	for i := open; i < len(text) && close < 0; i++ {
		switch text[i] {
		case '(', '{', '[', '<':
			depth++
		case ')', '}', ']', '>':
			depth--
			if depth == 0 {
				close = i
			}
		}
	}
	if close < 0 {
		return nil, false
	}
	var out []string
	depth = 0
	start := open + 1
	for i := open + 1; i <= close; i++ {
		ch := text[i]
		switch {
		case ch == '(' || ch == '{' || ch == '[' || ch == '<':
			depth++
		case (ch == ')' || ch == '}' || ch == ']' || ch == '>') && depth > 0:
			depth--
		case ch == ',' && depth == 0 || i == close:
			part := text[start:i]
			start = i + 1
			if strings.TrimSpace(part) == "" {
				continue
			}
			m := paramName.FindStringSubmatch(part)
			if m == nil {
				out = append(out, "")
				continue
			}
			out = append(out, m[1])
		}
	}
	return out, true
}

// Unplaced outbound call (rows HR-27, HR-28, HR-37). The status
// unplaced, its reason and its details are written by the outbound
// passes (docs/contract/claims/outbound-http.md, "Unplaced reasons"):
// on the call when it has one request, on each path entry otherwise.

// unplacedFacts are one unplaced request's stored reason and details.
type unplacedFacts struct {
	reason, key, helper, origin, suggested string
	// param and function name the parameter that holds the whole URL
	// (url_from_parameter): function is the function's node identity,
	// functionName its name.
	param, function, functionName string
	// candidates are the services that listen on the local port
	// (local_port_not_unique).
	candidates []string
}

// unplacedOf reads a call's unplaced facts: the call's own attributes,
// else those of its first unplaced path entry.
func unplacedOf(c contract.Node) unplacedFacts {
	str := func(m map[string]any, k string) string {
		v, _ := m[k].(string)
		return v
	}
	var f unplacedFacts
	read := func(m map[string]any) {
		if f.reason == "" {
			f.reason = str(m, "unplaced_reason")
		}
		if f.key == "" {
			f.key = str(m, "base_env")
		}
		if f.key == "" {
			f.key = str(m, "base_expression")
		}
		if f.helper == "" {
			f.helper = str(m, "helper")
		}
		if f.origin == "" {
			f.origin = str(m, "origin")
		}
		if f.suggested == "" {
			f.suggested = str(m, "suggested_target")
		}
		if up, ok := m["url_parameter"].(map[string]any); ok && f.function == "" {
			f.param, f.function, f.functionName = str(up, "name"), str(up, "function"), str(up, "function_name")
		}
		if id, ok := m["service_identity"].(map[string]any); ok && len(f.candidates) == 0 {
			for _, v := range anyList(id["candidates"]) {
				if s, ok := v.(string); ok && s != "" {
					f.candidates = append(f.candidates, s)
				}
			}
		}
	}
	read(c.Attributes)
	for _, e := range anyList(c.Attributes["paths"]) {
		m, ok := e.(map[string]any)
		if !ok || str(m, "status") != "unplaced" {
			continue
		}
		read(m)
		break
	}
	return f
}

// anyList reads a stored list ([]any once stored, a typed slice in
// memory) as []any.
func anyList(v any) []any {
	switch l := v.(type) {
	case []any:
		return l
	case []string:
		out := make([]any, len(l))
		for i, s := range l {
			out[i] = s
		}
		return out
	case []map[string]any:
		out := make([]any, len(l))
		for i, m := range l {
			out[i] = m
		}
		return out
	}
	return nil
}

// unplacedReasonWords are the reasons in plain words, for the question's
// note.
var unplacedReasonWords = map[string]string{
	unplacedPlaceholder:    "the address is a placeholder or documentation name",
	unplacedHelper:         "the request is passed to a helper that may send it",
	unplacedParameter:      "the whole URL is a parameter of the function",
	unplacedLibraryNotRead: "the call uses a client library Graphvein does not read",
	unplacedClientNotRead:  "the request is sent by a client Graphvein cannot prove is an HTTP client",
	unplacedLocalPort:      "several services of the project, or none, listen on the local port",
}

// notPlacedWords are the outbound passes' unplaced reasons in plain
// words, for "declared but not placed: <reason>" (row HR-43).
var notPlacedWords = map[string]string{
	outbound.ReasonGatewayNotRead:        "the gateway's routing for it is not read",
	outbound.ReasonPageServerNotRead:     "the server the page is loaded from is not proven",
	outbound.ReasonPageRequestsChanged:   "the page's code can change its requests",
	outbound.ReasonIdentityAmbiguous:     "the deployment files name more than one service for it",
	outbound.ReasonHostNotAService:       "its host names no service of this project",
	outbound.ReasonServiceFolderUnknown:  "the service's code folder is not known (no Compose build, skaffold.yaml artifact or build command builds its image)",
	outbound.ReasonLoopbackHost:          "a loopback address in a deployment value is not read",
	outbound.ReasonLocalhostInContainer:  "localhost inside the caller's container is the caller itself, and it does not listen on that port",
	outbound.ReasonLocalPortNotUnique:    "no single service of the project is known to listen on that port",
	outbound.ReasonPlaceholderHost:       "the address is a placeholder or documentation name",
	outbound.ReasonURLFromParameter:      "the whole URL is a parameter of the function",
	outbound.ReasonLibraryNotRead:        "the call uses a client library Graphvein does not read",
	outbound.ReasonCallerNotInOneService: "the calling file is not in exactly one service's folder",
	outbound.ReasonEnvValueNotFound:      "no deployment file sets the variable",
	outbound.ReasonDotenvKeyUndefined:    "the .env file does not define the variable",
	outbound.ReasonEnvExampleOnly:        "only an example file sets the variable",
	outbound.ReasonHelmNotEvaluable:      "the Helm template that sets it is not evaluated",
	outbound.ReasonPortMismatch:          "the port is not one the service declares",
	outbound.ReasonValueWithheld:         "the value looks secret and is not read",
	outbound.ReasonBaseNotRead:           "the base is not read",
	outbound.ReasonRequestPassedToHelper: "the request is passed to a helper that may send it",
	outbound.ReasonClientNotRead:         "the request is sent by a client Graphvein cannot prove is an HTTP client",
	outbound.ReasonRelativeURL:           "a relative URL with no base reaches no server",
	outbound.ReasonPathDoubleSlash:       "the path has an empty segment",
	outbound.ReasonPathDotSegment:        "the path has a dot segment",
	outbound.ReasonDeclaredMember:        "the calls are linked by the project link pass",
}

// notPlaced is the plain words of a reason, the reason id when the table
// has none.
func notPlaced(reason string) string {
	if w, ok := notPlacedWords[reason]; ok {
		return w
	}
	return reason
}

// NotPlacedText is a stored unplaced_reason in plain words, for the MCP
// server's unresolved tool.
func NotPlacedText(reason string) string { return notPlaced(reason) }

// declaredNotPlaced is the Help panel's reason of a declaration that
// places none of its calls (row HR-43).
func declaredNotPlaced(reason string) string {
	return "declared but not placed: " + notPlaced(reason)
}

// suggestedRoute is a suggested target as the user sees routes: the
// method and shown path, the file and line; a route the index no longer
// holds is named by its identity's file only.
func suggestedRoute(id string, routes []contract.Node) *helpkind.Suggested {
	out := &helpkind.Suggested{Route: id}
	for _, r := range routes {
		if r.Identity != id {
			continue
		}
		if m := stringAttr(r, "method"); m != nil {
			out.Method = *m
		}
		out.Path = routeLabel(r, nil)
		out.File = r.File
		if r.Span != nil {
			out.Line = r.Span.StartLine
		}
		break
	}
	if out.File == "" {
		_, file, _, err := contract.ParseIdentity(id)
		if err != nil {
			return nil
		}
		out.File = file
	}
	where := out.File
	if out.Line > 0 {
		where += ":" + strconv.Itoa(out.Line)
	}
	out.Text = strings.TrimSpace(out.Method+" "+out.Path) + "  " + where
	if out.Path == "" {
		out.Text = where
	}
	return out
}

// unplacedGroup is one unplaced question's calls and facts.
type unplacedGroup struct {
	facts unplacedFacts
	calls []contract.Node
	// key is the question's key and model the stored identity facts: a
	// service answer is placed by the identity layer as the outbound
	// passes place it (row SI-D3), so the preview and the next index run
	// are one computation (rows HR-42, HR-45).
	key   string
	model *identity.Model
}

// unplacedEffect is what one answer of an unplaced question changes, as
// the preview and the question's gain both state it (row HR-37): the
// counts in the panel's units, the changed calls, and whether the count
// is exact.
type unplacedEffect struct {
	parts map[string]int
	total int
	items []previewItem
	exact bool
	// notRun says what the next index run decides (an estimated effect).
	notRun []string
	// unplacedReason is set when the answer places none of the calls
	// (a service whose folder the identity layer does not find): the
	// identity layer's reason. Such a preset is not offered (row HR-42).
	unplacedReason string
}

// effectOf computes an answer's effect on a group: external (row SI-D)
// changes every call to a call to an external system declared by you;
// example (row SI-D2) reads every call as a documentation example, linked
// by SI-7's in-repository rules over the stored routes (the pass's own
// matcher, so exact); yes (clients.request_helpers) reads a request
// passed to a Go helper as sent where it is built, or follows a Python
// function's URL parameter at its call sites (counted from the stored
// calls edges: an estimate, the pass binds each site's argument).
func effectOf(value string, g *unplacedGroup, routes []contract.Node, sites func(string) int) unplacedEffect {
	return effectOfChoices(value, g, routes, sites, nil)
}

func effectOfChoices(value string, g *unplacedGroup, routes []contract.Node, sites func(string) int, services []serviceChoice) unplacedEffect {
	out := unplacedEffect{parts: map[string]int{}, exact: true}
	n := len(g.calls)
	item := func(c contract.Node, after linkState) previewItem {
		return previewItem{Change: "changed", Record: c.Identity, Name: c.Name, File: c.File, Line: lineOf(c), Before: &linkState{Status: outbound.CallStatusUnplaced, Assumes: []string{}}, After: &after}
	}
	switch {
	case value == "external":
		out.parts["calls_external"], out.total = n, n
		for _, c := range g.calls {
			conf := outbound.DeclaredConfidence
			out.items = append(out.items, item(c, linkState{Status: outbound.CallStatusExternal, Confidence: &conf, Assumes: []string{outbound.AssumeDeclaredExternal}}))
		}
	case value == "example":
		l := outboundlink.New(routes)
		linked := 0
		for _, c := range g.calls {
			method, _ := c.Attributes["method"].(string)
			template, origin := unplacedPath(c)
			r := l.Example(method, template, origin, false, false)
			after := linkState{Status: r.Status, Assumes: append(append([]string{}, r.Assumes...), outbound.AssumeDeclaredExample)}
			if r.Status == "linked" {
				linked++
				target := r.Candidates[0]
				conf := r.Confidence
				if outbound.DeclaredConfidence < conf {
					conf = outbound.DeclaredConfidence
				}
				after.Target, after.Confidence = &target, &conf
			}
			out.items = append(out.items, item(c, after))
		}
		out.parts["calls_examples"], out.parts["links_added"], out.total = n, linked, n
	case strings.HasPrefix(value, "member:"):
		// Row HR-38: a member's routes are in its own index.
		out.parts["calls_declared"], out.total, out.exact = n, n, false
		for _, c := range g.calls {
			out.items = append(out.items, item(c, linkState{Status: "declared", Assumes: []string{outbound.AssumeDeclaredService}}))
		}
		out.notRun = append(out.notRun, "which routes of the other project member the calls link to; Graphvein finds them when it links the project again")
	case config.ValidServiceValue(value):
		// Rows HR-38, HR-42: the service is placed by the identity layer
		// (row SI-D3, Model.DeclaredService) and each call is linked by the
		// endpoint linker the outbound passes use, so the gain is the
		// next index run's links.
		model := g.model
		if model == nil {
			model = identity.NewModel(nil)
		}
		id := identity.NewResolver(model).DeclaredService(g.key, value)
		if !id.Placed {
			out.unplacedReason = id.Reason
			if out.unplacedReason == "" {
				out.unplacedReason = outbound.ReasonBaseNotRead
			}
			out.parts["calls_declared"] = 0
			break
		}
		l := outboundlink.New(routes)
		linked := 0
		for _, c := range g.calls {
			method, _ := c.Attributes["method"].(string)
			template, _ := unplacedPath(c)
			r := l.Link(id, method, outbound.JoinPath(id.BasePath, template, outbound.JoinText), false, false)
			after := linkState{Status: r.Status, Assumes: append([]string{}, id.Assumes...)}
			if r.Status == "linked" {
				linked++
				target := r.Candidates[0]
				conf := r.Confidence
				after.Target, after.Confidence = &target, &conf
			}
			out.items = append(out.items, item(c, after))
		}
		out.parts["calls_declared"], out.parts["links_added"], out.total = n, linked, linked
	case value == "yes" && g.facts.reason == unplacedHelper:
		out.parts["requests_followed"], out.total, out.exact = n, n, false
		for _, c := range g.calls {
			out.items = append(out.items, item(c, linkState{Status: "read as sent", Assumes: []string{outbound.AssumeDeclaredHelper}}))
		}
		out.notRun = append(out.notRun, "which service each request goes to; Graphvein finds it when you index again")
	case value == "yes" && g.facts.reason == unplacedParameter:
		m := 0
		if sites != nil {
			m = sites(g.facts.function)
		}
		out.parts["call_sites"], out.total, out.exact = m, m, false
		for _, c := range g.calls {
			out.items = append(out.items, item(c, linkState{Status: "wrapper", Assumes: []string{outbound.AssumeDeclaredHelper}}))
		}
		out.notRun = append(out.notRun, "the exact number of calls that pass a URL, and where they go; both are known when you index again")
	}
	return out
}

// unplacedQuestions are the unplaced questions with their groups kept
// for the preview; a declared helper's call sites are counted from the
// stored calls edges into the function.
func (d *helpData) unplacedQuestions(rd *reader) []helpkind.Question {
	sites := func(fn string) int {
		edges, err := rd.s.Edges(rd.ctx, rd.repo, []string{fn}, []string{"calls"}, store.Incoming)
		if err != nil {
			return 0
		}
		n := 0
		for _, e := range edges {
			if e.Target != fn {
				continue
			}
			n += max(len(e.Evidence), 1)
		}
		return n
	}
	list, groups := unplacedQuestionsChoices(d.calls, d.routes, d.cfg, sites, d.services, d.identity)
	d.unplaced, d.siteCounter = groups, sites
	return list
}

// hasBaseKey reports a stored production call whose base key (as the
// outbound passes and the Help questions group calls) is key.
func hasBaseKey(calls []contract.Node, key string) bool {
	for _, c := range calls {
		if !production(c) {
			continue
		}
		for _, e := range anyList(c.Attributes["paths"]) {
			if m, ok := e.(map[string]any); ok && outbound.BaseKey(c.Attributes, m) == key {
				return true
			}
		}
		if outbound.BaseKey(c.Attributes, map[string]any{}) == key {
			return true
		}
	}
	return false
}

// declaredBy reports a stored call a declaration of key made.
func declaredBy(c contract.Node, key string) bool {
	if c.Attributes["declared_base"] == key || c.Attributes["declared_request_helper"] == key {
		return true
	}
	for _, e := range anyList(c.Attributes["paths"]) {
		if m, ok := e.(map[string]any); ok && (m["declared_base"] == key || m["declared_request_helper"] == key) {
			return true
		}
	}
	return false
}

// unplacedPath is an unplaced call's stored path and literal origin: the
// call's own, else its first unplaced path entry's.
func unplacedPath(c contract.Node) (string, string) {
	for _, e := range anyList(c.Attributes["paths"]) {
		m, ok := e.(map[string]any)
		if !ok || m["status"] != outbound.CallStatusUnplaced {
			continue
		}
		t, _ := m["template"].(string)
		o, _ := m["origin"].(string)
		return t, o
	}
	return "", ""
}

// declaredUse counts, per declared key, the stored calls a declaration
// made (declared_base, declared_request_helper on the call or a path
// entry), and per Python helper the call sites its own request records.
func declaredUse(calls []contract.Node) (map[string]int, map[string]int) {
	used, sites := map[string]int{}, map[string]int{}
	for _, c := range calls {
		seen := map[string]bool{}
		read := func(m map[string]any) {
			for _, k := range []string{"declared_base", "declared_request_helper"} {
				if v, _ := m[k].(string); v != "" && !seen[v] {
					seen[v] = true
					used[v]++
				}
			}
		}
		read(c.Attributes)
		for _, e := range anyList(c.Attributes["paths"]) {
			if m, ok := e.(map[string]any); ok {
				read(m)
			}
		}
		if h, _ := c.Attributes["declared_request_helper"].(string); h != "" && statusOf(c) == "wrapper" {
			switch n := c.Attributes["request_helper_call_sites"].(type) {
			case float64:
				sites[h] += int(n)
			default:
				// Call-site counts are small; the bound keeps the conversion to
				// int exact on every platform.
				if v, ok := intValue(n); ok && v >= 0 && v <= math.MaxInt32 {
					sites[h] += int(v)
				}
			}
		}
	}
	return used, sites
}

func unplacedQuestions(calls, routes []contract.Node, cfg config.Config) []helpkind.Question {
	list, _ := unplacedQuestionsWith(calls, routes, cfg, nil)
	return list
}

func unplacedQuestionsWith(calls, routes []contract.Node, cfg config.Config, sites func(string) int) ([]helpkind.Question, map[string]*unplacedGroup) {
	return unplacedQuestionsChoices(calls, routes, cfg, sites, nil, nil)
}

func unplacedQuestionsChoices(calls, routes []contract.Node, cfg config.Config, sites func(string) int, services []serviceChoice, model *identity.Model) ([]helpkind.Question, map[string]*unplacedGroup) {
	// One question per base key (else the URL's origin), per helper for a
	// request passed to a helper, per function for a URL parameter; the
	// stored reasons pick the choices (rows HR-27, HR-28, HR-37).
	byKey := map[string]*unplacedGroup{}
	for _, c := range calls {
		if statusOf(c) != "unplaced" || !production(c) {
			continue
		}
		f := unplacedOf(c)
		if f.reason == unplacedDoubleSlash || f.reason == unplacedDotSegment {
			// Refusal group 3 (a form Graphvein cannot follow): no answer
			// changes where the path goes; listed on Couldn't read
			// (row CR-45), never asked.
			continue
		}
		key := f.key
		switch f.reason {
		case unplacedHelper:
			key = f.helper
		case unplacedParameter:
			key = f.function
		default:
			if key == "" {
				key = f.origin
			}
		}
		if key == "" || secretclass.HasRedacted(key) {
			continue
		}
		g := byKey[key]
		if g == nil {
			g = &unplacedGroup{facts: f, key: key, model: model}
			byKey[key] = g
		}
		for _, cand := range f.candidates {
			if !slices.Contains(g.facts.candidates, cand) {
				g.facts.candidates = append(g.facts.candidates, cand)
			}
		}
		if g.facts.suggested == "" {
			g.facts.suggested = f.suggested
		}
		g.calls = append(g.calls, c)
	}
	answers := map[string]string{}
	for _, k := range cfg.Clients.ExternalBases {
		answers[k] = "external"
	}
	for _, k := range cfg.Clients.ExampleBases {
		if answers[k] == "" {
			answers[k] = "example"
		}
	}
	for _, k := range cfg.Clients.RequestHelpers {
		answers[k] = "yes"
	}
	for _, b := range cfg.Clients.ServiceBases {
		if answers[b.Base] == "" {
			answers[b.Base] = b.Service
		}
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []helpkind.Question
	for _, k := range keys {
		g := byKey[k]
		list := g.calls
		q := helpkind.Question{Kind: helpkind.Unplaced, Key: k, Records: len(list), Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}}
		for i, c := range list {
			if i < 3 {
				q.Evidence = append(q.Evidence, helpkind.Evidence{File: c.File, Line: lineOf(c), Text: c.Name})
			}
		}
		n := len(list)
		if w, ok := unplacedReasonWords[g.facts.reason]; ok {
			q.Notes = append(q.Notes, "Not placed: "+w+" ("+g.facts.reason+").")
		}
		switch g.facts.reason {
		case unplacedHelper:
			q.Question = fmt.Sprintf("Does the helper `%s` send the request its caller passes it? %d %s a request to it.", k, n, pluralWord(n, "call passes", "calls pass"))
			q.Presets = append(q.Presets,
				helpkind.Preset{ID: "yes", Value: "yes", Label: "Yes: " + k + " sends the request it is passed", Source: "choice", Count: n, Evidence: []helpkind.Evidence{}},
				helpkind.Preset{ID: "no", Value: "no", Label: "No", Source: "choice", Evidence: []helpkind.Evidence{}})
			q.Answer = helpkind.Answer{Form: "yes_no", Hint: "Choose yes when the helper sends the request it is given.", More: "A yes is written to graphvein.yaml clients.request_helpers; at the next index run each request is read as sent where it is built, labelled declared by you."}
		case unplacedParameter:
			param := g.facts.param
			if param == "" {
				param = "its URL parameter"
			} else {
				param = "`" + param + "`"
			}
			name := g.facts.functionName
			if name == "" {
				name = k
			}
			q.Question = fmt.Sprintf("Does `%s` send a request to the URL its callers pass in %s? %d %s the URL from it.", name, param, n, pluralWord(n, "call takes", "calls take"))
			q.Presets = append(q.Presets,
				helpkind.Preset{ID: "yes", Value: "yes", Label: "Yes: " + name + " sends a request to the URL it is passed", Source: "choice", Count: n, Evidence: []helpkind.Evidence{}},
				helpkind.Preset{ID: "no", Value: "no", Label: "No", Source: "choice", Evidence: []helpkind.Evidence{}})
			q.Answer = helpkind.Answer{Form: "yes_no", Hint: "Choose yes when the function sends a request to the URL its callers give it; its callers then name the service.", More: "A yes is written to graphvein.yaml clients.request_helpers; at the next index run the URL each call site passes is read as a call there, labelled declared by you."}
		case unplacedPlaceholder:
			q.Question = fmt.Sprintf("`%s` holds a placeholder address. Which service does it stand for? %d %s it.", k, n, pluralWord(n, "call uses", "calls use"))
			q.Presets = append(q.Presets,
				helpkind.Preset{ID: "external", Value: "external", Label: "An external service, not in this project", Source: "choice", Count: n, Evidence: []helpkind.Evidence{}},
				helpkind.Preset{ID: "example", Value: "example", Label: "An example: no real service", Source: "choice", Count: n, Evidence: []helpkind.Evidence{}})
			q.Answer = helpkind.Answer{Form: "choice", Hint: "Choose what the address stands for.", More: "An external service is written to graphvein.yaml clients.external_bases, an example to clients.example_bases (read as a documentation example of this repository's own server); a service of the project is a consumes entry of the project manifest."}
			q.Notes = append(q.Notes, "A project service is declared with a consumes entry of the project manifest (graphvein project edit); this panel writes the other answers.")
		case unplacedLocalPort:
			q.Question = fmt.Sprintf("Which service answers `%s`? %d %s it, and the project's deployment files do not name one service on that port.", k, n, pluralWord(n, "call uses", "calls use"))
			sort.Strings(g.facts.candidates)
			for _, cand := range g.facts.candidates {
				q.Presets = append(q.Presets, helpkind.Preset{ID: "service:" + cand, Value: "service:" + cand, Label: "Service " + cand + " of this project", Source: "candidates", Count: n, Evidence: []helpkind.Evidence{}})
			}
			q.Presets = append(q.Presets, helpkind.Preset{ID: "external", Value: "external", Label: "An external service, not in this project", Source: "choice", Count: n, Evidence: []helpkind.Evidence{}})
			q.Answer = helpkind.Answer{Form: "choice", Hint: "Choose the service that listens there when the program runs.", More: "A service of the project is a consumes entry of the project manifest (graphvein project edit); an external service is written to graphvein.yaml clients.external_bases."}
			q.Notes = append(q.Notes, "The services listed are the ones the deployment files read for that port; a project service is declared with a consumes entry of the project manifest (graphvein project edit), which this panel does not write.")
		default:
			q.Question = fmt.Sprintf("Which service does `%s` point to? %d %s it as the start of their URL.", k, n, pluralWord(n, "call uses", "calls use"))
			// Row HR-38: "this base is our service X", one preset per
			// service of the deployment files and per other member; row
			// HR-42: only a service the identity layer places is offered.
			for _, sc := range services {
				if e := effectOfChoices(sc.value, g, routes, sites, services); e.unplacedReason != "" {
					continue
				}
				q.Presets = append(q.Presets, helpkind.Preset{ID: "service:" + sc.value, Value: sc.value, Label: sc.label, Source: "services", Count: n, Evidence: []helpkind.Evidence{sc.evidence}})
			}
			q.Presets = append(q.Presets, helpkind.Preset{ID: "external", Value: "external", Label: "An external service, not in this project", Source: "choice", Count: n, Evidence: []helpkind.Evidence{}})
			q.Answer = helpkind.Answer{Form: "choice", Hint: "Choose the project's service the calls go to, or external when they go to a service outside this project.", More: "Our service X is written to graphvein.yaml clients.service_bases (the next index run links the calls to that service's routes, labelled declared by you; a member is linked by the project link pass); an external service to clients.external_bases."}
		}
		if g.facts.suggested != "" {
			q.Suggested = suggestedRoute(g.facts.suggested, routes)
		}
		// The gain is the preview of the first preset that writes a
		// declaration (a service preset writes none), so the panel's
		// words and the preview's counts are one computation.
		q.Gain = helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "unplaced.preview_of_first_preset", Parts: map[string]int{}}
		first := true
		for i := range q.Presets {
			p := &q.Presets[i]
			if p.Value != "external" && p.Value != "example" && p.Value != "yes" && !config.ValidServiceValue(p.Value) {
				continue
			}
			e := effectOfChoices(p.Value, g, routes, sites, services)
			total := e.total
			p.Gain = &total
			if first {
				q.Gain.Parts, q.Gain.Total, first = e.parts, e.total, false
			}
		}
		if a, ok := answers[k]; ok {
			q.Declared = &helpkind.Declared{Value: a, Used: true}
			// Row HR-43: the index ran with the declaration and its calls
			// are still unplaced: the declaration placed nothing.
			applied := false
			for _, c := range list {
				if declaredBy(c, k) {
					applied = true
				}
			}
			if applied {
				reason := declaredNotPlaced(g.facts.reason)
				q.Declared.Used, q.Declared.Reason = false, &reason
				q.Notes = append(q.Notes, "Declared, but the next index run placed none of the calls: "+notPlaced(g.facts.reason)+".")
			} else {
				q.Notes = append(q.Notes, "Answered; the calls are read with the answer at the next index run.")
			}
		}
		out = append(out, q)
	}
	// Answers whose key no stored unplaced call has: the calls the
	// declaration changed (listed as answered, so they can be changed or
	// removed), or none (a declaration not used, row HR-12).
	used, helperSites := declaredUse(calls)
	var serviceKeys []string
	for _, b := range cfg.Clients.ServiceBases {
		serviceKeys = append(serviceKeys, b.Base)
	}
	for _, list := range [][2]any{{cfg.Clients.ExternalBases, "external"}, {cfg.Clients.ExampleBases, "example"}, {cfg.Clients.RequestHelpers, "yes"}, {serviceKeys, "service"}} {
		for _, k := range list[0].([]string) {
			value := list[1].(string)
			if value == "service" {
				value = answers[k]
			}
			if byKey[k] != nil || answers[k] != value {
				continue
			}
			q := helpkind.Question{Kind: helpkind.Unplaced, Key: k, Question: k + ": answered " + value + ".", Records: used[k], Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
				Evidence: []helpkind.Evidence{{File: config.File, Text: "clients"}},
				Answer:   helpkind.Answer{Form: "choice"}, Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "unplaced.v1", Parts: map[string]int{}},
				Declared: &helpkind.Declared{Value: value, Used: true}}
			switch {
			case used[k] == 0 && hasBaseKey(calls, k):
				// Row HR-43: the calls with this key are placed by the
				// repository's own files before any declaration.
				reason := "declared but not placed: the calls with this base are placed by the repository's deployment files, so the declaration changes nothing"
				q.Declared.Used, q.Declared.Reason = false, &reason
			case used[k] == 0:
				reason := "no call of the latest index has this key: the declaration changes nothing"
				q.Declared.Used, q.Declared.Reason = false, &reason
			case value == "yes" && helperSites[k] == 0 && strings.HasPrefix(k, "function:"):
				reason := "no call site of the function was followed: its callers do not name it as a module-level function, or their argument does not bind to the URL parameter"
				q.Declared.Used, q.Declared.Reason = false, &reason
			default:
				q.Question = fmt.Sprintf("`%s`: answered %s; %d %s declared by you.", k, value, used[k], pluralWord(used[k], "call is", "calls are"))
			}
			out = append(out, q)
		}
	}
	return out, byKey
}

// Unplaced reasons the outbound passes give that pick other choices
// (docs/contract/claims/outbound-http.md, "Unplaced reasons").
const (
	unplacedPlaceholder    = "placeholder_host"
	unplacedHelper         = "request_passed_to_helper"
	unplacedParameter      = "url_from_parameter"
	unplacedLibraryNotRead = "library_not_read"
	unplacedClientNotRead  = "client_not_read"
	unplacedLocalPort      = "local_port_not_unique"
	unplacedDoubleSlash    = "path_double_slash"
	unplacedDotSegment     = "path_dot_segment"
)

// Leave out folder (rows HR-29, HR-30): build output and copies only.

var bundleName = regexp.MustCompile(`(\.min\.js$|\.bundle\.js$|/chunks/(?:.*/)?[^/]+\.(?:[cm]?js|css|map)$|_next/static/|(^|/)versioned_docs/version-[^/]+/)`)

// What a file or folder looks like when it is offered to be left out. The
// second text is the one for a single file.
var (
	looksBundled   = [2]string{"bundled files (.min.js, chunks/, _next/static/)", "a bundled file (.min.js, chunks/, _next/static/)"}
	looksVersioned = [2]string{"a versioned copy of the documentation", "a versioned copy of the documentation"}
	looksGenerated = [2]string{"committed bundler output: their calls are recorded, not linked", "committed bundler output: its calls are recorded, not linked"}
)

// maxIgnoredFiles bounds the questions about a single file, the ones with most
// records first: each adds little.
const maxIgnoredFiles = 20

// leaveOut is a folder or a file to be left out, with every file that its line
// takes out of the index.
type leaveOut struct {
	// key is what the line names below its first "/": a folder ends in "/".
	key   string
	files []string
	looks [2]string
}

func (l leaveOut) folder() bool { return strings.HasSuffix(l.key, "/") }

// ignoreLine is the line of the root .graphveinignore that leaves out key and
// nothing else: the characters of a pattern are escaped ("web/[id]/").
func ignoreLine(key string) string {
	return "/" + strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(key)
}

// ignoredKey is the file or folder such a line names, "" for any other line.
func ignoredKey(line string) string {
	key, ok := strings.CutPrefix(line, "/")
	if !ok {
		return ""
	}
	if key = strings.NewReplacer(`\\`, `\`, `\*`, `*`, `\?`, `?`, `\[`, `[`).Replace(key); ignoreLine(key) != line {
		return ""
	}
	return key
}

// leaveOuts gives each file that looks like build output or a copy the
// lowest folder that holds only such files, all of them as far up as that is
// true, or the file itself (row HR-29).
func leaveOuts(files []string, looks map[string][2]string) []leaveOut {
	below, output := map[string]int{}, map[string]int{}
	above := func(p string, each func(dir string)) {
		for dir := path.Dir(p); dir != "." && dir != "/"; dir = path.Dir(dir) {
			each(dir)
		}
	}
	for _, p := range files {
		_, is := looks[p]
		above(p, func(dir string) {
			if below[dir]++; is {
				output[dir]++
			}
		})
	}
	by := map[string]*leaveOut{}
	for _, p := range files {
		l, is := looks[p]
		if !is {
			continue
		}
		key, count := p, 0
		above(p, func(dir string) {
			// A folder with no further file is the same folder one step up.
			if below[dir] == output[dir] && output[dir] > count {
				key, count = dir+"/", output[dir]
			}
		})
		if by[key] == nil {
			by[key] = &leaveOut{key: key, looks: l}
		}
		by[key].files = append(by[key].files, p)
	}
	out := make([]leaveOut, 0, len(by))
	for _, l := range by {
		sort.Strings(l.files)
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key < out[j].key })
	return out
}

func (d *helpData) ignoreQuestions(rd *reader) ([]helpkind.Question, error) {
	looks := map[string][2]string{}
	linked := map[string]bool{}
	for _, c := range d.calls {
		switch statusOf(c) {
		case "linked":
			linked[c.File] = true
		case "generated":
			looks[c.File] = looksGenerated
		}
	}
	files := make([]string, 0, len(d.files))
	for _, f := range d.files {
		files = append(files, f.Path)
		if _, ok := looks[f.Path]; !ok && bundleName.MatchString(f.Path) {
			looks[f.Path] = looksBundled
			if strings.Contains(f.Path, "versioned_docs/") {
				looks[f.Path] = looksVersioned
			}
		}
	}
	var asked []string
	for _, l := range strings.Split(string(d.ignoreText), "\n") {
		if f := includeLine(l); f != "" {
			asked = append(asked, f)
		}
	}
	var out, single []helpkind.Question
	for _, l := range leaveOuts(files, looks) {
		if slices.ContainsFunc(l.files, func(p string) bool { return linked[p] }) {
			// Row HR-30: code whose calls link is read on purpose.
			continue
		}
		f := strings.TrimSuffix(l.key, "/")
		if slices.ContainsFunc(asked, func(a string) bool { return a == f || strings.HasPrefix(f, a+"/") || strings.HasPrefix(a, f+"/") }) {
			// So is a folder the user asked to read (row HR-53).
			continue
		}
		records := 0
		for i, p := range l.files {
			if i >= 2000 {
				break
			}
			nodes, err := rd.s.Nodes(rd.ctx, rd.repo, store.Query{File: p})
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", p, err)
			}
			records += len(nodes)
		}
		n := len(l.files)
		q := helpkind.Question{Kind: helpkind.IgnoreFolder, Key: l.key, Records: records, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}}
		for i, p := range l.files {
			if i < 3 {
				q.Evidence = append(q.Evidence, helpkind.Evidence{File: p, Text: "indexed file"})
			}
		}
		q.Question = fmt.Sprintf("Should Graphvein leave out `%s`? Its %s files look like %s.", l.key, thousands(n), l.looks[0])
		if n == 1 {
			q.Question = fmt.Sprintf("Should Graphvein leave out `%s`? Its only file looks like %s.", l.key, l.looks[1])
		}
		q.Answer = helpkind.Answer{Form: "yes_no", Hint: "Choose yes when the folder is build output or a copy, not code to map.",
			Example: "yes", Result: fmt.Sprintf("the next index run skips the %s %s in %s", thousands(n), pluralWord(n, "file", "files"), l.key),
			More: "A yes writes the line " + ignoreLine(l.key) + " to .graphveinignore; the folder's records leave the map at the next index run."}
		if !l.folder() {
			q.Question = fmt.Sprintf("Should Graphvein leave out `%s`? It looks like %s.", l.key, l.looks[1])
			q.Answer.Hint = "Choose yes when the file is build output or a copy, not code to map."
			q.Answer.Result = "the next index run skips " + l.key + " and no other file"
			q.Answer.More = "A yes writes the line " + ignoreLine(l.key) + " to .graphveinignore; the file's records leave the map at the next index run."
		}
		q.Presets = []helpkind.Preset{{ID: "yes", Value: "yes", Label: "Yes: leave " + l.key + " out of the index", Source: "choice", Count: records, Evidence: []helpkind.Evidence{}},
			{ID: "no", Value: "no", Label: "No: it is part of the program", Source: "choice", Evidence: []helpkind.Evidence{}}}
		q.Gain = helpkind.Gain{Unit: helpkind.UnitLeftOut, Method: "ignore_folder.v2", Total: records, Parts: map[string]int{"records_left_out": records, "files": n}}
		for i, line := range strings.Split(string(d.ignoreText), "\n") {
			if t := strings.TrimSpace(line); t == ignoreLine(l.key) || t == ignoreLine(f) {
				reason := "written; the files leave the index at the next index run"
				q.Declared = &helpkind.Declared{Value: "yes", Line: i + 1, Used: true, Reason: &reason}
			}
		}
		if l.folder() || q.Declared != nil {
			out = append(out, q)
		} else {
			single = append(single, q)
		}
	}
	sort.SliceStable(single, func(i, j int) bool { return single[i].Records > single[j].Records })
	out = append(out, single[:min(len(single), maxIgnoredFiles)]...)
	// Answered: a root .graphveinignore line of the form the panel writes
	// (/<folder>/, or /<file> with the name of a bundle) under which no file is
	// stored (row HR-36), so the answer can be removed.
	stored := map[string]bool{}
	for _, f := range d.files {
		stored[f.Path] = true
		for dir := path.Dir(f.Path); dir != "." && dir != "/"; dir = path.Dir(dir) {
			stored[dir] = true
		}
	}
	for i, l := range strings.Split(string(d.ignoreText), "\n") {
		t := strings.TrimSpace(l)
		key := ignoredKey(t)
		if !strings.HasSuffix(key, "/") && !bundleName.MatchString(key) || len(key) < 2 {
			continue
		}
		if stored[strings.TrimSuffix(key, "/")] {
			continue
		}
		out = append(out, helpkind.Question{Kind: helpkind.IgnoreFolder, Key: key, Question: key + " is left out of the index (" + ignoreFile + ").",
			Evidence: []helpkind.Evidence{{File: ignoreFile, Line: intPtr(i + 1), Text: t}}, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{},
			Answer: helpkind.Answer{Form: "yes_no"}, Gain: helpkind.Gain{Unit: helpkind.UnitLeftOut, Method: "ignore_folder.v1", Parts: map[string]int{}},
			Declared: &helpkind.Declared{Value: "yes", Line: i + 1, Used: true}})
	}
	return out, nil
}

// clientsLinkAssumption keeps the clients import for the preview file.
var _ = clients.AssumeUserDeclaredEnvBase

// mergeBaseQuestions makes one question per base (row HR-39, developer
// decision 2026-12-13: answers are chosen from presets, one base gets one
// question): an open environment base question and an open unplaced
// outbound question about the same base (the same key, or calls in
// common) become one question of kind env_base whose presets are, by
// evidence, the project's services (identity services and members), the
// values the environment files hold, and an external service; Other takes
// a value with the repository's example. The preview and the declaration
// follow the chosen preset (clients.service_bases, clients.env_bases or
// clients.external_bases). d.mergedUnplaced keeps the outbound question
// of each merged key for that preview.
func (d *helpData) mergeBaseQuestions(env, unplaced []helpkind.Question) []helpkind.Question {
	d.mergedUnplaced = map[string]helpkind.Question{}
	byExpr, _ := baseExpressions(d.calls)
	callsOf := func(key string) map[string]bool {
		out := map[string]bool{}
		if g := d.unplaced[key]; g != nil {
			for _, c := range g.calls {
				out[c.Identity] = true
			}
		}
		return out
	}
	mergeable := func(u helpkind.Question) bool {
		// A declared question merges too (row HR-44): the base keeps one
		// question after a partial answer.
		if u.Answer.Form != "choice" {
			return false
		}
		for _, p := range u.Presets {
			if p.Value == "external" {
				return true
			}
		}
		return false
	}
	used := map[int]bool{}
	var out []helpkind.Question
	d.mergedEnv = map[string]helpkind.Question{}
	for _, e := range env {
		match := -1
		for i, u := range unplaced {
			if used[i] || !mergeable(u) {
				continue
			}
			if u.Key == e.Key {
				match = i
				break
			}
			calls := callsOf(u.Key)
			for _, c := range byExpr[e.Key] {
				if calls[c.Identity] {
					match = i
					break
				}
			}
			if match >= 0 {
				break
			}
		}
		if match < 0 {
			out = append(out, e)
			continue
		}
		used[match] = true
		u := unplaced[match]
		d.mergedUnplaced[e.Key], d.mergedEnv[e.Key] = u, e
		m := e
		replacing := ""
		if m.Declared == nil && u.Declared != nil {
			replacing = u.Key
			// The outbound declaration is the base's answer (row HR-44); a
			// value would replace it, so the values are offered as if it
			// were gone.
			m.Declared = u.Declared
			if all, ok := d.envPresets[e.Key]; ok {
				d.replacing = u.Key
				e.Presets, _ = d.valuePresets(e.Key, byExpr[e.Key], all)
				d.replacing = ""
			}
		}
		if u.Records > m.Records {
			m.Records = u.Records
		}
		m.Question = fmt.Sprintf("Where does %s point when the program runs? %d %s on it.", expressionWords(e.Key), m.Records, pluralWord(m.Records, "call builds its URL", "calls build their URL"))
		var services, external []helpkind.Preset
		for _, p := range u.Presets {
			if p.Value == "external" {
				external = append(external, p)
			} else {
				services = append(services, p)
			}
		}
		m.Presets = append(append(append([]helpkind.Preset{}, services...), e.Presets...), external...)
		m.Answer.Hint = "Choose the project's service, the value the program runs with, or an external service; or type the value."
		m.Answer.More += " Our service X is written to graphvein.yaml clients.service_bases, a value to clients.env_bases, an external service to clients.external_bases."
		m.Notes = append(append([]string{}, e.Notes...), u.Notes...)
		if m.Suggested == nil {
			m.Suggested = u.Suggested
		}
		// The question's gain is its best preset's preview (row HR-5): a
		// value's links, or a service's or external's effect.
		bestAt := -1
		for i, p := range m.Presets {
			if p.Gain != nil && (bestAt < 0 || *p.Gain > *m.Presets[bestAt].Gain) {
				bestAt = i
			}
		}
		if bestAt >= 0 {
			if p := m.Presets[bestAt]; p.Source == "env_file" {
				d.replacing = replacing
				counts, _ := d.valueEffect(e.Key, p)
				d.replacing = ""
				m.Gain = valueGain(counts)
			} else if g := d.unplaced[u.Key]; g != nil {
				eff := effectOfChoices(p.Value, g, d.routes, d.siteCounter, d.services)
				m.Gain = helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: helpkind.Unplaced + ".preview_of_best_preset", Total: eff.total, Parts: eff.parts}
			}
		}
		out = append(out, m)
	}
	for i, u := range unplaced {
		if !used[i] {
			out = append(out, u)
		}
	}
	return out
}
