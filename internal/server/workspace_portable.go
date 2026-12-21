package server

import (
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"github.com/graphvein/graphvein/internal/indexrun"
	"github.com/graphvein/graphvein/internal/portable"
	"github.com/graphvein/graphvein/internal/storeloc"
	"github.com/graphvein/graphvein/internal/workspace"
)

// Portable mode in Settings → Storage (ADR 0093 revision 1, rows WS-82
// to WS-84): GET /api/v0/store says where Graphvein's data folder is and
// whether this copy is portable; POST /api/v0/store/check with portable
// previews a switch and issues a confirm value bound to it; POST
// /api/v0/store/portable switches, under the guards of every store POST.

// storePortablePath switches portable mode.
const storePortablePath = "/api/v0/store/portable"

// opPortable is the confirm value operation of a portable switch.
const opPortable = "portable"

// dataFolderDoc is "Graphvein's data folder" (WS-82).
type dataFolderDoc struct {
	// Path is the data folder in use: the graphvein-data folder beside
	// the program, or Graphvein's folder in the per-user data folder.
	Path *string `json:"path"`
	// Portable is true when the graphvein-data folder exists.
	Portable bool `json:"portable"`
	// PortablePath is the graphvein-data folder beside the program,
	// whether or not it exists.
	PortablePath *string `json:"portable_path"`
	// Volume is the drive (on Windows, for example E:) whose paths are
	// stored relative to a portable data folder; null elsewhere.
	Volume *string `json:"volume"`
	// Switchable says whether the switch can be checked here, and Reason
	// why not.
	Switchable bool    `json:"switchable"`
	Reason     *string `json:"reason"`
	Error      *string `json:"error"`
}

// dataFolder describes the data folder in use (WS-82).
func (s *workspaceServer) dataFolder() dataFolderDoc {
	var d dataFolderDoc
	st, err := portable.Detect()
	if st.Dir != "" {
		d.PortablePath = newPtr(st.Dir)
	}
	r := s.stores()
	switch {
	case err != nil:
		d.Error = newPtr(err.Error())
	case st.On:
		d.Portable, d.Path = true, newPtr(st.Dir)
		if v := filepath.VolumeName(st.Dir); v != "" {
			d.Volume = &v
		}
	case r != nil && r.DataDir != "":
		d.Path = newPtr(filepath.Join(r.DataDir, "graphvein"))
	}
	switch {
	case r == nil:
		d.Reason = newPtr("this server has no store resolver")
	case err != nil:
		d.Reason = newPtr(err.Error())
	case r.Env(storeloc.EnvPostgres) != "":
		d.Reason = newPtr("every index is in the Postgres database from " + storeloc.EnvPostgres + " (team mode)")
	case r.Env(workspace.EnvFile) != "":
		d.Reason = newPtr(workspace.EnvFile + " is set in the environment of graphvein serve; it decides where the workspace list is kept")
	case r.Env(storeloc.EnvStoreDir) != "":
		d.Reason = newPtr(storeloc.EnvStoreDir + " is set in the environment of graphvein serve; it decides where new indexes are kept")
	case s.ws.Current != nil && s.ws.Current.Close == nil:
		d.Reason = newPtr("this server was started on a folder it cannot close; stop it and run " + storeloc.PortableCommand(!st.On))
	default:
		d.Switchable = true
	}
	return d
}

// portablePlanDoc is a ready switch (WS-83).
type portablePlanDoc struct {
	On       bool              `json:"on"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	Entries  int               `json:"entries"`
	Moves    []portableMoveDoc `json:"moves"`
	Stays    []portableStayDoc `json:"stays"`
	Relative int               `json:"relative"`
	Volume   *string           `json:"volume"`
	Bytes    int64             `json:"bytes"`
	// Free is the space left where the indexes go; null when it cannot
	// be read.
	Free *int64 `json:"free"`
}

type portableMoveDoc struct {
	Folder string `json:"folder"`
	From   string `json:"from"`
	To     string `json:"to"`
	Size   int64  `json:"size"`
}

type portableStayDoc struct {
	Folder string `json:"folder"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
}

func portableDoc(p storeloc.PortablePlan) *portablePlanDoc {
	d := &portablePlanDoc{On: p.On, From: p.FromDir, To: p.ToDir, Entries: p.Entries, Relative: p.Relative, Bytes: p.Bytes, Moves: []portableMoveDoc{}, Stays: []portableStayDoc{}}
	if p.Volume != "" {
		d.Volume = newPtr(p.Volume)
	}
	if p.Free >= 0 {
		d.Free = newPtr(p.Free)
	}
	for _, m := range p.Moves {
		d.Moves = append(d.Moves, portableMoveDoc{Folder: m.Folder, From: m.From, To: m.To, Size: m.Size})
	}
	for _, st := range p.Stays {
		d.Stays = append(d.Stays, portableStayDoc{Folder: st.Folder, Path: st.Path, Size: st.Size})
	}
	return d
}

// checkPortable previews a switch of portable mode (WS-83).
func (s *workspaceServer) checkPortable(on bool) (storeCheckResponse, error) {
	out := storeCheckResponse{Outcome: outcomeRefused}
	if df := s.dataFolder(); !df.Switchable {
		code := "not_switchable"
		r := s.stores()
		switch {
		case df.Error != nil:
			code = "portable_unusable"
		case r != nil && r.Env(storeloc.EnvPostgres) != "":
			code = "team_mode"
		case r != nil && (r.Env(workspace.EnvFile) != "" || r.Env(storeloc.EnvStoreDir) != ""):
			code = "set_by_environment"
		case s.ws.Current != nil && s.ws.Current.Close == nil:
			code = "entry_in_use"
		}
		out.Refusal = &refusal{Row: "WS-83", Code: code, Message: *df.Reason}
		return out, nil
	}
	plan, err := s.stores().PlanPortable(on)
	if err != nil {
		var rf *storeloc.RefusalError
		if errors.As(err, &rf) {
			out.Refusal = &refusal{Row: "WS-83", Code: rf.Code, Message: rf.Message}
			return out, nil
		}
		out.Refusal = &refusal{Row: "WS-83", Code: "store_error", Message: err.Error()}
		return out, nil
	}
	out.Outcome, out.Portable = outcomeReady, portableDoc(plan)
	value, expires := s.issueConfirm(confirmRecord{op: opPortable, portable: &plan, from: plan.FromDir, to: plan.ToDir})
	out.Confirm, out.Expires = &value, newPtr(expires.UTC().Format(time.RFC3339))
	out.Command = newPtr(storeloc.PortableCommand(on))
	return out, nil
}

type storePortableRequest struct {
	Portable *bool   `json:"portable"`
	Confirm  *string `json:"confirm"`
}

type storePortableResponse struct {
	APIVersion int  `json:"api_version"`
	Portable   bool `json:"portable"`
	// DataFolder is the data folder in use after the switch.
	DataFolder dataFolderDoc `json:"data_folder"`
	// Moved is how many indexes were copied to the new place.
	Moved int `json:"moved"`
	// Remaining lists old files that could not be deleted after the
	// switch, with Warning.
	Remaining []string `json:"remaining"`
	Warning   *string  `json:"warning"`
}

// storePortable switches portable mode (WS-84): the confirm value of a
// check of the same switch, the plan unchanged since, every entry's index
// closed (requests answer 409 store_moving meanwhile), then
// storeloc.SwitchPortable; on success the server uses the registry and
// stores.yaml at their new place.
func (s *workspaceServer) storePortable(w http.ResponseWriter, r *http.Request, body []byte) error {
	var req storePortableRequest
	if err := decodeWorkspaceBody(body, &req); err != nil {
		return err
	}
	if req.Portable == nil || req.Confirm == nil {
		return badRequest("portable and confirm are required")
	}
	if s.stores() == nil {
		return &apiError{http.StatusServiceUnavailable, "store_unavailable", "this server has no store resolver"}
	}
	c, ok := s.takeConfirm(*req.Confirm, opPortable)
	if !ok || c.portable == nil || c.portable.On != *req.Portable {
		return &apiError{http.StatusConflict, "confirm_required", "switching portable mode needs the confirm value of a check of that switch from the last 10 minutes, used once; check it again"}
	}
	again, err := s.checkPortable(*req.Portable)
	if err != nil {
		return err
	}
	if again.Outcome != outcomeReady {
		return &apiError{http.StatusConflict, "path_changed", again.Refusal.Message}
	}
	plan := *c.portable
	if again.Portable.From != plan.FromDir || again.Portable.To != plan.ToDir || len(again.Portable.Moves) != len(plan.Moves) {
		return &apiError{http.StatusConflict, "path_changed", "the data folders or the indexes changed since the switch was checked; check it again"}
	}
	if !s.switching.CompareAndSwap(false, true) {
		return &apiError{http.StatusConflict, "store_moving", "portable mode is being switched already"}
	}
	defer s.switching.Store(false)
	// Close every index this server has open or may open: their files
	// move, and on Windows an open file cannot be deleted.
	entries, _ := s.entries()
	ids := map[string]bool{}
	for _, e := range entries {
		ids[e.ID] = true
	}
	s.mu.Lock()
	for id := range s.open {
		ids[id] = true
	}
	s.mu.Unlock()
	var releases []func()
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for id := range ids {
		release, err := s.stopServing(id)
		if err != nil {
			return err
		}
		releases = append(releases, release)
	}
	old := s.stores()
	res, err := old.SwitchPortable(r.Context(), plan, storeloc.MoveOptions{Wait: indexrun.LockWait})
	switch {
	case errors.Is(err, storeloc.ErrLocked):
		return &apiError{http.StatusConflict, "index_locked", err.Error()}
	case err != nil:
		logFailure(s.opt.logger(), r, err)
		return &apiError{http.StatusInternalServerError, "switch_failed", err.Error() + "; nothing was changed"}
	}
	next := *old
	next.StoresFile = plan.To.StoresFile
	next.Portable = ""
	if plan.On {
		next.Portable = plan.ToDir
	}
	s.storesRes.Store(&next)
	s.reg.Store(workspace.Open(plan.To.Registry))
	s.mu.Lock()
	clear(s.checks)
	s.mu.Unlock()
	s.poke()
	out := storePortableResponse{APIVersion: 0, Portable: plan.On, DataFolder: s.dataFolder(), Moved: len(res.Moved), Remaining: []string{}}
	if len(res.Remaining) > 0 {
		out.Remaining = res.Remaining
		out.Warning = newPtr("portable mode was switched, but these old files could not be deleted; delete them by hand")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
