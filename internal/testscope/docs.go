package testscope

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// Documentation is the scope of documentation examples (T124, ADR 0109,
// docs/extract/documentation-scope.md): the request snippets of a docs
// site call the production API, so they are matched as production calls,
// but they are not production callers. Production answers leave them out
// and say how many they left out.
const Documentation Scope = "documentation"

// DocRows are the rows of the documentation scope claim table in table
// order (docs/extract/documentation-scope.md); DS-U is the single default
// branch and comes last. Every branch of ClassifyDocs and of the link-time
// label reports its row through the hook, so TestDocContract keeps the
// code, the table and the fixtures 1:1.
var DocRows = []string{"DS-1", "DS-2", "DS-3", "DS-4", "DS-X", "DS-T", "DS-P", "DS-U", "DS-L1"}

var docTagHook func(row string)

// SetDocTagHook installs (or, with nil, removes) the hook every
// documentation scope branch reports its row to. Tests only.
func SetDocTagHook(hook func(row string)) { docTagHook = hook }

func docTag(row string) {
	if docTagHook != nil {
		docTagHook(row)
	}
}

// ClassifyDocs is the documentation scope rule: Documentation for a path
// the built-ins (DS-1..DS-3) or a docs.include pattern (DS-4) match and
// no docs.exclude pattern matches (DS-X), "" otherwise (DS-U). It does
// not apply test scope: the caller keeps test first (DS-T). Paths are
// repository-relative, case-sensitive, with forward slashes.
func ClassifyDocs(file string, rules Rules) Scope {
	parts := strings.Split(file, "/")
	for _, p := range rules.exclude {
		if p.matches(parts) {
			docTag("DS-X")
			return ""
		}
	}
	if row := builtinDocs(parts); row != "" {
		docTag(row)
		return Documentation
	}
	for _, p := range rules.include {
		if p.matches(parts) {
			docTag("DS-4")
			return Documentation
		}
	}
	docTag("DS-U")
	return ""
}

// builtinDocs returns the built-in row a path's directories match, or "".
// Only directory segments count: the last segment is the file itself.
func builtinDocs(parts []string) string {
	dirs := parts[:len(parts)-1]
	if len(dirs) == 0 {
		return ""
	}
	// DS-1: the repository-root documentation folder, the default docs
	// root of Docusaurus and MkDocs (docs/) and the common Sphinx roots
	// (docs/, doc/).
	if dirs[0] == "docs" || dirs[0] == "doc" {
		return "DS-1"
	}
	// DS-2: Docusaurus's versioned docs copy (row VD-1's path form).
	for i := 0; i+1 < len(dirs); i++ {
		if dirs[i] == "versioned_docs" && strings.HasPrefix(dirs[i+1], "version-") && len(dirs[i+1]) > len("version-") {
			return "DS-2"
		}
	}
	// DS-3: Docusaurus's classic site folder at the root.
	if len(dirs) >= 2 && dirs[0] == "website" && (dirs[1] == "docs" || dirs[1] == "versioned_docs") {
		return "DS-3"
	}
	return ""
}

// DocEvidence is the production evidence of row DS-P: the folders the
// index holds a production service or server for. A documentation folder
// may hold a real service (a docs/server the Compose file builds); its
// calls are production calls, whatever the folder's name.
type DocEvidence struct {
	folders []string
}

// Evidence node kinds and attributes DocEvidenceOf reads (the identity
// pass's Compose service facts, image builds and code listeners, the
// route readers' routes).
const (
	evidenceCompose    = "compose_identity"
	evidenceImageBuild = "image_build"
	evidenceListener   = "service_listener"
	evidenceRoute      = "route"
)

// DocEvidenceOf collects the production evidence of row DS-P from stored
// or linked nodes: the folder of every Compose service (its build
// context's folder; a Kubernetes workload runs the image of one, row
// KS-6), the folder of every read image build (a skaffold.yaml artifact
// or a docker build command, rows KS-19 and KS-20; an unread build has
// no folder), the folder of every file that registers a route outside test
// scope, and the folder of every server entry in code (a code listener,
// such as uvicorn.run). The repository root is never evidence: it holds
// every documentation folder.
func DocEvidenceOf(nodes []contract.Node, tests Rules) DocEvidence {
	seen := map[string]bool{}
	add := func(folder string) {
		folder = strings.TrimSuffix(strings.TrimPrefix(folder, "./"), "/")
		if folder == "" || folder == "." || seen[folder] {
			return
		}
		seen[folder] = true
	}
	for _, n := range nodes {
		switch n.Kind {
		case evidenceCompose, evidenceImageBuild:
			folder, _ := n.Attributes["folder"].(string)
			add(folder)
		case evidenceListener:
			if source, _ := n.Attributes["source"].(string); source == "code" {
				folder, _ := n.Attributes["folder"].(string)
				add(folder)
			}
		case evidenceRoute:
			if _, scoped := n.Attributes["scope"]; scoped || n.File == "" || Classify(n.File, tests) == Test {
				continue
			}
			add(path.Dir(n.File))
		}
	}
	var e DocEvidence
	for f := range seen {
		e.folders = append(e.folders, f)
	}
	sort.Strings(e.folders)
	return e
}

// Folder returns the evidence folder that holds file, "" when none does.
func (e DocEvidence) Folder(file string) string {
	for _, f := range e.folders {
		if strings.HasPrefix(file, f+"/") {
			return f
		}
	}
	return ""
}

// ServerSide reports a call an outbound pass decided runs in a server
// (the attribute server_side, row OB-TS5).
func ServerSide(attrs map[string]any) bool {
	side, _ := attrs["server_side"].(string)
	return side != ""
}

// Documentation reports whether a node in file is a documentation
// example: ClassifyDocs says documentation and no production evidence of
// row DS-P holds (the node's own server_side attribute, or an evidence
// folder holding the file). attrs may be nil.
func (e DocEvidence) Documentation(file string, attrs map[string]any, rules Rules) bool {
	if ClassifyDocs(file, rules) != Documentation {
		return false
	}
	if ServerSide(attrs) || e.Folder(file) != "" {
		docTag("DS-P")
		return false
	}
	return true
}

// LabelDocs applies row DS-L1 to one call node's attributes: a call in a
// documentation file that test scope did not label (DS-T) and that no
// production evidence holds (DS-P) gets the scope attribute
// "documentation". Nothing else about the call changes. It reports
// whether it labelled the call.
func LabelDocs(attrs map[string]any, file string, rules Rules, evidence DocEvidence) bool {
	if _, present := attrs["scope"]; present {
		docTag("DS-T")
		return false
	}
	if !evidence.Documentation(file, attrs, rules) {
		return false
	}
	docTag("DS-L1")
	attrs["scope"] = string(Documentation)
	return true
}
