package server

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/routeservice"
)

// This file holds the guarded environment edit (T029 row TI-30): a URL
// typed in the UI becomes an environment written to graphvein.yaml (or,
// in project mode, to the project manifest) the way the manifest edit of
// ADR 0075 writes: a preview with the unified diff, a write only of the
// previewed result onto the file it was based on (hash precondition), the
// session token and loopback peer, an atomic replace. An environment is
// dialable only once it is in a file; nothing typed is kept in memory as a
// destination.

// hashAbsent is the base hash of a file that does not exist yet.
const hashAbsent = "absent"

func editHash(data []byte) string {
	if data == nil {
		return hashAbsent
	}
	return manifestHash(data)
}

// editable refuses to edit a configuration file that is a symbolic link or
// read-only (row TI-30).
func editable(path string) error { return editError(config.Editable(path)) }

// saveConfig writes a configuration file; a refusal keeps its reason.
func saveConfig(path string, data []byte) error {
	return editError(config.WriteConfigFile(path, data))
}

func editError(err error) error {
	var ne *config.NotEditableError
	if errors.As(err, &ne) {
		return &apiError{http.StatusConflict, ne.Code, ne.Message}
	}
	return err
}

// readEditFile reads a file an edit may write; nil when it does not exist.
func readEditFile(path string) ([]byte, error) {
	data, err := readBounded(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if data == nil {
		data = []byte{}
	}
	return data, nil
}

// editTarget is the one file an edit for a target may write.
type editTarget struct {
	path     string
	writable bool
}

// editFile names the file of target for the request's repository:
// graphvein.yaml of the repository (the member's checkout in project
// mode), or the project manifest. No request names a path.
func (t *tryItState) editFile(s tryScope, target string) (editTarget, bool) {
	switch target {
	case sourceRepository:
		if s.opt.noCheckout || s.opt.Root == "" {
			return editTarget{path: "graphvein.yaml"}, true
		}
		return editTarget{path: filepath.Join(s.opt.Root, "graphvein.yaml"), writable: true}, true
	case sourceProject:
		if s.project == nil {
			return editTarget{}, false
		}
		return editTarget{path: filepath.Join(s.project.Dir, config.ProjectFile), writable: true}, true
	}
	return editTarget{}, false
}

type envEditRequest struct {
	Repository string `json:"repository"`
	// Target is "repository" (graphvein.yaml) or "project" (the manifest,
	// project mode only).
	Target      string     `json:"target"`
	BaseHash    string     `json:"base_hash"`
	Environment envEditDoc `json:"environment"`
	// Options, instead of Environment, replaces the options of the
	// existing environment Options.Name in the target file (row TI-48).
	Options *optionsEditDoc `json:"options"`
	// Apply writes the result; without it the answer is a preview.
	Apply bool `json:"apply"`
	// ResultHash is the preview's result_hash, required with apply.
	ResultHash string `json:"result_hash"`
}

type envEditDoc struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	BaseURL string `json:"base_url"`
	// Service, when set, writes the address (and the auth) for that
	// service only (base_urls, auths): a new environment, or one more
	// address of an existing one, which keeps its label. Target
	// "repository" only.
	Service string `json:"service"`
	// From, with Service, is an entry of base_urls that is no service's
	// now: the user confirms its address for Service, whose entry it
	// becomes (row TI-55).
	From string `json:"from"`
	// KeepAuth, with Service, keeps the entry's auth header at a changed
	// or confirmed address; without it the header is removed (row TI-56).
	KeepAuth bool `json:"keep_auth"`
	// Auth names a header and the variable holding its value; a value is
	// never written to a file.
	Auth *authEditDoc `json:"auth"`
}

// optionsEditDoc names an environment and the options it gets: tls,
// use_system_proxy and limits are replaced as a whole (null, false or a
// null limit removes them).
type optionsEditDoc struct {
	Name           string        `json:"name"`
	TLS            *tlsDoc       `json:"tls"`
	UseSystemProxy bool          `json:"use_system_proxy"`
	Limits         *limitsSetDoc `json:"limits"`
}

// environmentOptions validates d and returns the options it describes.
func (d optionsEditDoc) environmentOptions() (config.EnvironmentOptions, error) {
	o := config.EnvironmentOptions{UseSystemProxy: d.UseSystemProxy}
	if d.TLS != nil {
		o.TLS = &config.TLSOptions{}
		seen := map[config.Pin]bool{}
		for _, pd := range d.TLS.Pins {
			n, err := config.NormalizeFingerprint(pd.SHA256)
			if err != nil {
				return o, badRequest("%v", err)
			}
			pin := config.Pin{SHA256: n}
			if pd.Origin != nil {
				if pin.Origin, err = config.NormalizeOrigin(*pd.Origin); err != nil {
					return o, badRequest("pin origin: %v", err)
				}
			}
			if !seen[pin] {
				seen[pin] = true
				o.TLS.Pins = append(o.TLS.Pins, pin)
			}
		}
		if len(o.TLS.Pins) > config.MaxPins {
			return o, badRequest("at most %d pinned certificates", config.MaxPins)
		}
		if d.TLS.CAFile != nil {
			if p := config.CAFileProblem(*d.TLS.CAFile); p != "" {
				return o, badRequest("%s", p)
			}
			o.TLS.CAFile = *d.TLS.CAFile
		}
		if len(o.TLS.Pins) == 0 && o.TLS.CAFile == "" {
			o.TLS = nil
		}
	}
	if l := d.Limits; l != nil {
		check := func(name string, v, max int64) (int64, error) {
			if v < 1 || v > max {
				return 0, badRequest("limits.%s must be 1 to %d", name, max)
			}
			return v, nil
		}
		var err error
		if l.RequestBytes != nil {
			if o.Limits.RequestBytes, err = check("request_bytes", *l.RequestBytes, config.MaxRequestBytes); err != nil {
				return o, err
			}
		}
		if l.ResponseBytes != nil {
			if o.Limits.ResponseBytes, err = check("response_bytes", *l.ResponseBytes, config.MaxResponseBytes); err != nil {
				return o, err
			}
		}
		if l.TimeoutSeconds != nil {
			v, err := check("timeout_seconds", int64(*l.TimeoutSeconds), config.MaxTimeoutSeconds)
			if err != nil {
				return o, err
			}
			o.Limits.TimeoutSeconds = int(v)
		}
	}
	return o, nil
}

type authEditDoc struct {
	Header string `json:"header"`
	Env    string `json:"env"`
	Prefix string `json:"prefix"`
}

type envEditResponse struct {
	APIVersion int    `json:"api_version"`
	Applied    bool   `json:"applied"`
	Target     string `json:"target"`
	File       string `json:"file"`
	BaseHash   string `json:"base_hash"`
	ResultHash string `json:"result_hash"`
	// Diff is the unified diff of the file; Valid and Problems the
	// validation of the result, which is never written when invalid.
	Diff     string   `json:"diff"`
	Valid    bool     `json:"valid"`
	Problems []string `json:"problems"`
	Change   string   `json:"change"`
	// Environment is the id the new or changed environment has.
	Environment string `json:"environment"`
}

func (t *tryItState) editEndpoint(w http.ResponseWriter, r *http.Request) error {
	var req envEditRequest
	if err := t.checkPost(w, r, &req); err != nil {
		return err
	}
	if req.Apply != (req.ResultHash != "") {
		return badRequest("apply needs result_hash (the result_hash of the preview being confirmed), and only apply takes it")
	}
	s, err := t.scope(r.Context(), req.Repository)
	if err != nil {
		return err
	}
	f, ok := t.editFile(s, req.Target)
	if !ok {
		return badRequest("target must be %q, or %q on a project server", sourceRepository, sourceProject)
	}
	if !f.writable {
		return s.opt.noCheckoutError("writing its graphvein.yaml")
	}
	if req.Options != nil {
		if req.Environment != (envEditDoc{}) {
			return badRequest("an edit takes environment (add) or options (change an environment's options), not both")
		}
		return t.optionsEdit(w, s, f, req)
	}
	e := req.Environment
	if p := config.EnvironmentNameProblem(e.Name); p != "" {
		return badRequest("environment name %s", p)
	}
	base, err := config.ParseBaseURL(e.BaseURL)
	if err != nil {
		return badRequest("%v", err)
	}
	var auth *config.Auth
	if e.Auth != nil {
		auth = &config.Auth{Header: e.Auth.Header, Env: e.Auth.Env, Prefix: e.Auth.Prefix}
	}
	var owner routeservice.Owner
	if e.Service == "" && (e.From != "" || e.KeepAuth) {
		return badRequest("from and keep_auth need service")
	}
	if e.KeepAuth && e.Auth != nil {
		return badRequest("give auth or keep_auth, not both")
	}
	if e.Service != "" {
		if req.Target != sourceRepository {
			return badRequest("a service's address is written to the repository's graphvein.yaml: the project manifest holds one address per member")
		}
		if owner, ok = s.services.owner(e.Service); !ok {
			return s.services.unknownService(e.Service)
		}
		for _, o := range s.services.known() {
			if e.From != "" && o.ID == e.From {
				return &apiError{http.StatusConflict, "address_in_use", fmt.Sprintf("the address of %s belongs to %s; give %s an address of its own", e.From, o.Label, owner.Label)}
			}
		}
	}

	t.editMu.Lock()
	defer t.editMu.Unlock()
	if req.Target == sourceRepository {
		// graphvein.yaml is also written by the path value and Settings
		// edits, which hold explorerEditMu (ADR 0088).
		explorerEditMu.Lock()
		defer explorerEditMu.Unlock()
	}
	if err := editable(f.path); err != nil {
		return err
	}
	data, err := readEditFile(f.path)
	if err != nil {
		return err
	}
	baseHash := editHash(data)
	if req.BaseHash != baseHash {
		return &apiError{http.StatusConflict, "file_changed", filepath.Base(f.path) + " changed on disk since this edit was prepared; reload the environments and add it again"}
	}
	out := envEditResponse{Target: req.Target, File: filepath.Base(f.path), BaseHash: baseHash, Problems: []string{}}
	var next []byte
	var verr error
	switch req.Target {
	case sourceRepository:
		out.Environment = sourceRepository + ":" + e.Name
		if e.Service != "" {
			if next, out.Change, err = serviceAddressEdit(s, data, e, owner, base, auth); err != nil {
				return err
			}
			_, verr = config.Parse(f.path, next)
			break
		}
		if p := config.LabelProblem(e.Label); p != "" {
			return badRequest("environment label %s", p)
		}
		next, err = config.AddTryItEnvironment(data, config.Environment{Name: e.Name, Label: e.Label, BaseURL: base, Auth: auth})
		if err != nil {
			return &apiError{http.StatusBadRequest, "edit_refused", err.Error()}
		}
		out.Change = fmt.Sprintf("adds environment %s (label %s, %s) to graphvein.yaml of %s", e.Name, e.Label, base.Text, s.opt.Repository)
		_, verr = config.Parse(f.path, next)
	case sourceProject:
		var existing *config.ProjectEnvironment
		for i := range s.project.TryIt {
			if s.project.TryIt[i].Name == e.Name {
				existing = &s.project.TryIt[i]
			}
		}
		if existing != nil {
			if (e.Label != "" && e.Label != existing.Label) || auth != nil {
				return &apiError{http.StatusConflict, "environment_exists", fmt.Sprintf("project environment %s exists (label %s); adding a base URL for %s keeps its label and auth, so send neither", e.Name, existing.Label, s.opt.Repository)}
			}
			next, err = config.SetProjectTryItBaseURL(data, e.Name, s.opt.Repository, base)
			out.Change = fmt.Sprintf("sets the base URL of %s in project environment %s to %s", s.opt.Repository, e.Name, base.Text)
		} else {
			if p := config.LabelProblem(e.Label); p != "" {
				return badRequest("environment label %s", p)
			}
			next, err = config.AddProjectTryItEnvironment(data, config.ProjectEnvironment{Name: e.Name, Label: e.Label, Auth: auth,
				BaseURLs: []config.MemberBaseURL{{Repository: s.opt.Repository, BaseURL: base}}})
			out.Change = fmt.Sprintf("adds project environment %s (label %s) with %s at %s", e.Name, e.Label, s.opt.Repository, base.Text)
		}
		if err != nil {
			return &apiError{http.StatusBadRequest, "edit_refused", err.Error()}
		}
		out.Environment = sourceProject + ":" + e.Name
		local, lerr := readEditFile(filepath.Join(s.project.Dir, config.ProjectLocalFile))
		if lerr != nil {
			return lerr
		}
		_, verr = config.ParseProject(s.project.Dir, next, local)
	}
	return t.finishEdit(w, s, f, req, data, next, verr, out)
}

// serviceAddressEdit adds the address of one service: a new environment
// with base_urls, or one more address of an existing one (row TI-53).
func serviceAddressEdit(s tryScope, data []byte, e envEditDoc, o routeservice.Owner, base config.BaseURL, auth *config.Auth) ([]byte, string, error) {
	service := o.Label
	b := config.ServiceBaseURL{Service: o.ID, BaseURL: base, Auth: auth}
	var next []byte
	var change string
	var err error
	existing := -1
	for i := range s.envs {
		if s.envs[i].ID == sourceRepository+":"+e.Name {
			existing = i
		}
	}
	switch {
	case existing < 0 && e.From != "":
		return nil, "", &apiError{http.StatusNotFound, "unknown_environment", fmt.Sprintf("no environment %s holds an address for %s", e.Name, e.From)}
	case existing < 0:
		if p := config.LabelProblem(e.Label); p != "" {
			return nil, "", badRequest("environment label %s", p)
		}
		next, err = config.AddTryItServiceEnvironment(data, e.Name, e.Label, b)
		change = fmt.Sprintf("adds environment %s (label %s) with the address of %s, %s, to graphvein.yaml of %s", e.Name, e.Label, service, base.Text, s.opt.Repository) + authChange(nil, "", base, auth, false, false, service)
	case len(s.envs[existing].addresses) == 0:
		return nil, "", &apiError{http.StatusConflict, "environment_exists", fmt.Sprintf("environment %s has one address for all services (%s); choose another name for an environment with an address per service, or change its base_url to base_urls in graphvein.yaml", e.Name, s.envs[existing].Base.Text)}
	case e.Label != "" && e.Label != s.envs[existing].Label:
		return nil, "", &apiError{http.StatusConflict, "environment_exists", fmt.Sprintf("environment %s exists with label %s; adding an address keeps its label", e.Name, s.envs[existing].Label)}
	default:
		next, err = config.SetTryItServiceBaseURL(data, e.Name, b, e.From, e.KeepAuth)
		change = fmt.Sprintf("sets the address of %s in environment %s (label %s) to %s", service, e.Name, s.envs[existing].Label, base.Text)
		entry := o.ID
		if e.From != "" {
			entry = e.From
			for _, a := range s.envs[existing].addresses {
				if a.Service == e.From && a.BaseURL.Text != base.Text {
					return nil, "", badRequest("the address given for %s is %s; confirm that one, or give %s another without from", e.From, a.BaseURL.Text, service)
				}
			}
			change = fmt.Sprintf("uses the address given for %s, %s, for %s in environment %s (label %s)", routeservice.IdentityName(e.From), base.Text, service, e.Name, s.envs[existing].Label)
		}
		change += authChange(s.envs[existing].addresses, entry, base, auth, e.From != "", e.KeepAuth, service)
		change += pinChange(s.envs[existing], entry, base)
	}
	if err != nil {
		return nil, "", &apiError{http.StatusBadRequest, "edit_refused", err.Error()}
	}
	return next, change, nil
}

// authChange says what an address edit does with the auth header of the
// entry it changes (row TI-56), "" when there is none.
func authChange(addresses []config.ServiceBaseURL, entry string, base config.BaseURL, auth *config.Auth, moved, keep bool, service string) string {
	var old *config.ServiceBaseURL
	for i := range addresses {
		if addresses[i].Service == entry {
			old = &addresses[i]
		}
	}
	name := func(a *config.Auth) string { return fmt.Sprintf("(%s from %s)", a.Header, a.Env) }
	switch {
	case auth != nil && old != nil && old.Auth != nil && *old.Auth != *auth:
		return ", with the login " + name(auth) + " instead of " + name(old.Auth)
	case auth != nil:
		return ", with the login " + name(auth)
	case old == nil || old.Auth == nil:
		return ""
	case keep && moved:
		return ", and moves its login " + name(old.Auth) + " to " + service
	case keep || !moved && old.BaseURL.Text == base.Text:
		return ", and keeps its login " + name(old.Auth)
	}
	return ", and removes its login " + name(old.Auth)
}

// pinChange names the origins whose pinned certificates an address edit
// removes, because no address of e has them any more.
func pinChange(e tryEnv, entry string, base config.BaseURL) string {
	if e.Options.TLS == nil {
		return ""
	}
	has := map[string]bool{base.Origin(): true}
	for _, a := range e.addresses {
		if a.Service != entry {
			has[a.BaseURL.Origin()] = true
		}
	}
	out, seen := "", map[string]bool{}
	for _, p := range e.Options.TLS.Pins {
		if p.Origin != "" && !has[p.Origin] && !seen[p.Origin] {
			seen[p.Origin] = true
			out += ", and removes the pinned certificate of " + p.Origin
		}
	}
	return out
}

// finishEdit answers an edit with the diff and validation of next, and
// with apply writes it atomically when it is the previewed, valid result.
func (t *tryItState) finishEdit(w http.ResponseWriter, s tryScope, f editTarget, req envEditRequest, data, next []byte, verr error, out envEditResponse) error {
	out.ResultHash = editHash(next)
	old := ""
	if data != nil {
		old = string(data)
	}
	out.Diff = unifiedDiff(out.File, old, string(next))
	out.Valid = verr == nil
	if verr != nil {
		out.Problems = append(out.Problems, strings.ReplaceAll(verr.Error(), filepath.Dir(f.path)+string(filepath.Separator), ""))
	}
	if !req.Apply {
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	switch {
	case req.ResultHash != out.ResultHash:
		return &apiError{http.StatusConflict, "preview_changed", "the edit no longer gives the previewed file; preview it again"}
	case !out.Valid:
		return &apiError{http.StatusUnprocessableEntity, "invalid_config", "the edited file does not validate, so nothing was written: " + out.Problems[0]}
	}
	if err := saveConfig(f.path, next); err != nil {
		return err
	}
	out.Applied = true
	t.opt.logger().Info("try-it environment written", "file", out.File, "environment", out.Environment, "repository", s.opt.Repository)
	writeJSON(w, http.StatusOK, out)
	return nil
}

// optionsEdit replaces the options of an existing environment in the
// target file (row TI-48): certificate pins, CA file, system proxy and
// limits, through the same preview, hash precondition and atomic write as
// adding one. The environment's key changes with its TLS or proxy
// options, so it must be selected again (row TI-25).
func (t *tryItState) optionsEdit(w http.ResponseWriter, s tryScope, f editTarget, req envEditRequest) error {
	name := req.Options.Name
	if p := config.EnvironmentNameProblem(name); p != "" {
		return badRequest("environment name %s", p)
	}
	o, err := req.Options.environmentOptions()
	if err != nil {
		return err
	}
	t.editMu.Lock()
	defer t.editMu.Unlock()
	if req.Target == sourceRepository {
		// graphvein.yaml is also written by the path value and Settings
		// edits, which hold explorerEditMu (ADR 0088).
		explorerEditMu.Lock()
		defer explorerEditMu.Unlock()
	}
	if err := editable(f.path); err != nil {
		return err
	}
	data, err := readEditFile(f.path)
	if err != nil {
		return err
	}
	baseHash := editHash(data)
	if req.BaseHash != baseHash {
		return &apiError{http.StatusConflict, "file_changed", filepath.Base(f.path) + " changed on disk since this edit was prepared; reload the environments and edit again"}
	}
	if data == nil {
		return &apiError{http.StatusNotFound, "unknown_environment", fmt.Sprintf("%s does not exist, so it has no environment %s", filepath.Base(f.path), name)}
	}
	next, err := config.SetTryItEnvironmentOptions(data, name, o)
	if err != nil {
		return &apiError{http.StatusBadRequest, "edit_refused", err.Error()}
	}
	out := envEditResponse{Target: req.Target, File: filepath.Base(f.path), BaseHash: baseHash, Problems: []string{},
		Environment: req.Target + ":" + name, Change: fmt.Sprintf("sets the try-it options of environment %s in %s", name, filepath.Base(f.path))}
	var verr error
	switch req.Target {
	case sourceRepository:
		_, verr = config.Parse(f.path, next)
	case sourceProject:
		local, lerr := readEditFile(filepath.Join(s.project.Dir, config.ProjectLocalFile))
		if lerr != nil {
			return lerr
		}
		_, verr = config.ParseProject(s.project.Dir, next, local)
	}
	return t.finishEdit(w, s, f, req, data, next, verr, out)
}
