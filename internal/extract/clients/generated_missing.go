package clients

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/testcode"
)

// CodeGeneratedMissing is the info diagnostic of a configuration of a client
// generator whose output is not among the files of the index: the calls of that
// client stand nowhere (rows GC-1 to GC-3 of docs/extract/clients.md).
const CodeGeneratedMissing = "generated_client_missing"

// GeneratedMissingRows are the rows of the table, in order.
var GeneratedMissingRows = []string{"GC-1", "GC-2", "GC-3", "GC-D"}

// GeneratedClient is a client that Tool writes to Folder.
type GeneratedClient struct{ Tool, Folder string }

var (
	orvalConfig  = regexp.MustCompile(`^orval\.config\.[cm]?[jt]s$`)
	heyConfig    = regexp.MustCompile(`^openapi-ts(?:\.[\w-]+)?\.config\.[cm]?[jt]s$`)
	heyCommand   = regexp.MustCompile(`\bopenapi-ts\b[^&|;]*?\s(?:-o|--output)[ =]\s*["']?([\w@./-]+)`)
	generatorRun = regexp.MustCompile(`\bopenapi-generator(?:-cli)?\s+generate\b([^&|;]*)`)
	generatorOut = regexp.MustCompile(`\s(?:-o|--output-dir)[ =]\s*["']?([\w@./-]+)`)
	generatorFor = regexp.MustCompile(`\s(?:-g|--generator-name)[ =]\s*["']?(?:typescript|javascript)`)

	generatedMissing = regexp.MustCompile(`^(.+?): (.+?) writes a client to (.+), which isn't in the repository\. The calls of this client are missing\.$`)
)

// ReadGeneratedMissing reads the message of a CodeGeneratedMissing diagnostic.
func ReadGeneratedMissing(message string) (GeneratedClient, bool) {
	m := generatedMissing.FindStringSubmatch(message)
	if m == nil {
		return GeneratedClient{}, false
	}
	return GeneratedClient{Tool: m[2], Folder: m[3]}, true
}

// ModelledClients are the configurations of orval whose calls LinkOrval reads
// from the specification: each entry of the file is proven.
func ModelledClients(diagnostics []contract.Diagnostic) map[string]bool {
	out := map[string]bool{}
	for _, d := range diagnostics {
		if d.Code == "generated_client_absent" {
			out[d.File] = true
		}
	}
	for _, d := range diagnostics {
		if d.Code == "generated_client_model_unproven" {
			delete(out, d.File)
		}
	}
	return out
}

// GeneratedMissing finds the clients that a generator's configuration writes
// and that no file of the index holds. modelled are the configurations whose
// calls are read from the specification instead (LinkOrval).
func GeneratedMissing(sources map[string][]byte, modelled map[string]bool) []contract.Diagnostic {
	var out []contract.Diagnostic
	add := func(file, row, tool, to string) {
		to = strings.TrimPrefix(to, "#{cwd}/")
		folder := path.Join(path.Dir(file), to)
		if to == "" || path.IsAbs(to) || strings.ContainsAny(to, "$`{}*:") || folder == "." || strings.HasPrefix(folder, "..") {
			return
		}
		for p := range sources {
			if p == folder || strings.HasPrefix(p, folder+"/") {
				return
			}
		}
		d := contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: CodeGeneratedMissing,
			Message: fmt.Sprintf("%s: %s writes a client to %s, which isn't in the repository. The calls of this client are missing.", file, tool, folder)}
		if !slices.Contains(out, d) {
			generatedTag(row)
			out = append(out, d)
		}
	}
	for file, source := range sources {
		switch base := path.Base(file); {
		case orvalConfig.MatchString(base) && !modelled[file]:
			texts := testcode.Texts(string(source))
			for _, t := range texts {
				if n := len(t.Path); n >= 2 && t.Path[n-2] == "output" && t.Path[n-1] == "target" {
					workspace := ""
					for _, w := range texts {
						if len(w.Path) == n && slices.Equal(w.Path[:n-1], t.Path[:n-1]) && w.Path[n-1] == "workspace" {
							workspace = w.Text
						}
					}
					add(file, "GC-1", "orval", path.Join(workspace, t.Text))
				} else if n >= 1 && t.Path[n-1] == "output" {
					add(file, "GC-1", "orval", t.Text)
				}
			}
		case heyConfig.MatchString(base):
			for _, t := range testcode.Texts(string(source)) {
				if n := len(t.Path); n >= 1 && t.Path[n-1] == "output" || n >= 2 && t.Path[n-2] == "output" && t.Path[n-1] == "path" {
					add(file, "GC-2", "Hey API", t.Text)
				}
			}
		case base == "openapitools.json":
			var doc struct {
				CLI struct {
					Generators map[string]struct {
						Name   string `json:"generatorName"`
						Output string `json:"output"`
					} `json:"generators"`
				} `json:"generator-cli"`
			}
			if json.Unmarshal(source, &doc) != nil {
				continue
			}
			for _, g := range doc.CLI.Generators {
				if strings.HasPrefix(g.Name, "typescript") || strings.HasPrefix(g.Name, "javascript") {
					add(file, "GC-3", "OpenAPI Generator", g.Output)
				}
			}
		case base == "package.json":
			var doc struct {
				Scripts map[string]string `json:"scripts"`
			}
			if json.Unmarshal(source, &doc) != nil {
				continue
			}
			for _, script := range doc.Scripts {
				for _, m := range heyCommand.FindAllStringSubmatch(script, -1) {
					add(file, "GC-2", "Hey API", m[1])
				}
				for _, m := range generatorRun.FindAllStringSubmatch(script, -1) {
					if o := generatorOut.FindStringSubmatch(m[1]); o != nil && generatorFor.MatchString(m[1]) {
						add(file, "GC-3", "OpenAPI Generator", o[1])
					}
				}
			}
		}
	}
	if len(out) == 0 {
		generatedTag("GC-D")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Message < out[j].Message })
	return out
}

// generatedTagHook is a test-only hook: every branch reports its row.
var generatedTagHook func(row string)

func generatedTag(row string) {
	if generatedTagHook != nil {
		generatedTagHook(row)
	}
}
