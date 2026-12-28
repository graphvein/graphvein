package clients

import (
	"fmt"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/generated"
)

// GeneratedOutputDiagnostic is the code of the per-file diagnostic that
// says why a bundle's client calls are not linked.
const GeneratedOutputDiagnostic = "client_calls_generated_output"

func generatedDiagnostic(file string, m *generated.BundleMarker, calls int) contract.Diagnostic {
	noun := "client calls are"
	if calls == 1 {
		noun = "client call is"
	}
	return contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: GeneratedOutputDiagnostic,
		Message: fmt.Sprintf("committed %s build output (%s: path %s, minified: most bytes in lines of at least %d bytes dense with ; or }): its %d %s not linked to routes; set clients.link_generated_output: true in graphvein.yaml to link them", m.Bundler, m.ID, m.Layout, generated.MinifiedLine, calls, noun)}
}
