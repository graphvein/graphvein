package clients

import (
	"testing"

	"github.com/graphvein/graphvein/internal/config"
)

// TestEnvBaseOriginAppliesAsRoot: an environment base answered with an
// origin (http://localhost:7860) applies to links as the path "/": the
// call keeps its whole path, its base becomes configured, and a call
// whose origin the base gives keeps its template too.
func TestEnvBaseOriginAppliesAsRoot(t *testing.T) {
	b := config.EnvBase{Expression: "import.meta.env.VITE_API", Environments: []config.EnvValue{{Name: "development", Value: "http://localhost:7860"}}, Use: "development"}
	if b.LinkPath() != "/" || !envBaseApplicable(b) {
		t.Fatalf("link path %q", b.LinkPath())
	}
	for _, unresolvedOrigin := range []bool{false, true} {
		p := map[string]any{"template": "/api/v1/flows", "status": "dynamic"}
		if unresolvedOrigin {
			p["origin_resolution"] = "unresolved"
		}
		attrs := map[string]any{"base": "unresolved", "base_expression": "import.meta.env.VITE_API", "paths": []map[string]any{p}}
		applyEnvBase(attrs, nil, map[string]config.EnvBase{b.Expression: b})
		if attrs["base"] != "configured" || p["template"] != "/api/v1/flows" || p["origin_resolution"] != nil || attrs["declared_env_base"] == nil {
			t.Errorf("origin answer (unresolved origin %v): %v %v", unresolvedOrigin, attrs, p)
		}
	}
}
