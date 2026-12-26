package index

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// routeSyntax releases the route syntax of TypeScript and JavaScript files
// (facts.RouteFacts: every call and binding as an expression tree) once the
// last linker that reads it is done, and reads it back if the link passes
// run again (ADR 0094 Revision 3). On a TypeScript server it is most of what
// a run holds.
type routeSyntax struct {
	cache *entryCache
	// servedBy maps a file whose facts the fact cache holds to the
	// repository of the row; the syntax of any other file stays.
	servedBy map[string]string
	// staged marks the files whose row still has the staging version.
	staged map[string]bool
	files  map[string]bool
}

// release empties the route syntax of every file that can be read back.
// Every copy of a file's facts points to the same RouteFacts.
func (r *routeSyntax) release(files map[string]facts.Facts) {
	for file, f := range files {
		if _, ok := r.servedBy[file]; ok && f.Routes != nil && !r.files[file] {
			*f.Routes = facts.RouteFacts{}
			r.files[file] = true
		}
	}
}

// reload reads back what release emptied.
func (r *routeSyntax) reload(files map[string]facts.Facts) error {
	paths := make([]string, 0, len(r.files))
	for file := range r.files {
		// A file dropped since has no facts to restore.
		if _, ok := files[file]; ok {
			paths = append(paths, file)
		}
	}
	clear(r.files)
	failed := make([]error, len(paths))
	inParallel(len(paths), 1, func(i int) {
		file := paths[i]
		version := r.cache.version
		if r.staged[file] {
			version = stagedVersion(version)
		}
		data, err := r.cache.facts(r.servedBy[file], file, version)
		var row struct{ Routes *facts.RouteFacts }
		if err == nil && (len(data) == 0 || json.Unmarshal(data, &row) != nil || row.Routes == nil) {
			err = fmt.Errorf("the cached facts of %s changed during the run", file)
		}
		if err != nil {
			failed[i] = fmt.Errorf("reading the route syntax of %s: %w", file, err)
			return
		}
		*files[file].Routes = *row.Routes
	})
	return errors.Join(failed...)
}
