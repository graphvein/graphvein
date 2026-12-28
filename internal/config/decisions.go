package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// AcceptedFoldersKey is the declaration's key in graphvein.yaml: folders
// whose decision records count as accepted when they state no status (ADR
// 0138). It is an index input, recorded only when set.
const AcceptedFoldersKey = "decisions.accepted_folders"

// AcceptedFolder is one decisions.accepted_folders entry.
type AcceptedFolder struct {
	// Folder is a clean, relative, slash-separated folder ("." for the
	// repository root).
	Folder string
	Line   int
}

// decodeDecisions reads the decisions section.
func decodeDecisions(n *yaml.Node) ([]AcceptedFolder, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("decisions must be a mapping")
	}
	var out []AcceptedFolder
	seenKey := false
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Value != "accepted_folders" {
			return nil, fmt.Errorf("line %d: unknown decisions key %s", k.Line, k.Value)
		}
		if seenKey {
			return nil, fmt.Errorf("line %d: duplicate decisions key accepted_folders", k.Line)
		}
		seenKey = true
		if v.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("line %d: %s must be a list", v.Line, AcceptedFoldersKey)
		}
		if len(v.Content) > maxDeclarations {
			return nil, fmt.Errorf("line %d: %s holds at most %d entries", v.Line, AcceptedFoldersKey, maxDeclarations)
		}
		seen := map[string]int{}
		for _, item := range v.Content {
			if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || item.Value != "." && !scopePathValid(item.Value) {
				return nil, fmt.Errorf("line %d: %s must list folders inside the repository, written with / and without a leading or trailing /, . or .. (the repository root is .)", item.Line, AcceptedFoldersKey)
			}
			if at, dup := seen[item.Value]; dup {
				return nil, fmt.Errorf("line %d: %s names %s again (first at line %d)", item.Line, AcceptedFoldersKey, item.Value, at)
			}
			seen[item.Value] = item.Line
			out = append(out, AcceptedFolder{Folder: item.Value, Line: item.Line})
		}
	}
	return out, nil
}

// acceptedFolderNames are the declared folders without their lines: moving an
// entry changes nothing the index produces.
func acceptedFolderNames(list []AcceptedFolder) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.Folder)
	}
	return out
}
