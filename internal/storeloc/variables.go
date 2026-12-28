package storeloc

import (
	"slices"

	"github.com/graphvein/graphvein/internal/workspace"
)

// placeVariables can move an index. The more general ones come first, so
// that Variables names the more specific of two that say the same.
var placeVariables = []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", workspace.EnvFile, EnvStoreDir, EnvSQLitePath, EnvPostgres}

// Variables names the environment variables a program needs to find the index
// of folder where this process finds it, as a program started elsewhere (a
// desktop app) may not have them. It asks Resolve with and without each, so a
// variable that is set but changes nothing is not named. It names none when
// the index cannot be resolved here either.
func Variables(folder string, getenv func(string) string) []string {
	place := func(without []string) (origin Origin, path string, err error) {
		r, err := in(func(name string) string {
			if slices.Contains(without, name) {
				return ""
			}
			return getenv(name)
		})
		if err != nil {
			return "", "", err
		}
		loc, err := r.Resolve(folder, Scope{CommandLine: true})
		return loc.Origin, loc.Path, err
	}
	origin, path, err := place(nil)
	if err != nil {
		return nil
	}
	var named, idle []string
	for _, name := range placeVariables {
		if getenv(name) == "" {
			continue
		}
		o, p, err := place(append(slices.Clone(idle), name))
		if err == nil && o == origin && p == path {
			idle = append(idle, name)
		} else {
			named = append(named, name)
		}
	}
	slices.Reverse(named)
	return named
}
