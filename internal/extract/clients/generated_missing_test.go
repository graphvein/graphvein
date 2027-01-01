package clients

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// TestGeneratedMissing covers rows GC-1 to GC-D and keeps them equal to the
// table of docs/extract/clients.md.
func TestGeneratedMissing(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range regexp.MustCompile(`(?m)^\| (GC-\w+) \|`).FindAllStringSubmatch(string(data), -1) {
		ids = append(ids, m[1])
	}
	if !slices.Equal(ids, GeneratedMissingRows) {
		t.Errorf("document %v, code %v", ids, GeneratedMissingRows)
	}
	reached := map[string]bool{}
	generatedTagHook = func(row string) { reached[row] = true }
	defer func() { generatedTagHook = nil }()
	const orval = `import { defineConfig } from "orval";
export default defineConfig({
  shop: { input: { target: "./openapi.json" }, output: { workspace: "./src/api", target: "./generated/endpoints", client: "react-query" } },
});`
	for _, tc := range []struct {
		name     string
		sources  map[string]string
		modelled map[string]bool
		want     []GeneratedClient
	}{
		{"orval", map[string]string{"web/orval.config.ts": orval}, nil, []GeneratedClient{{"orval", "web/src/api/generated/endpoints"}}},
		{"orval in the repository", map[string]string{"web/orval.config.ts": orval, "web/src/api/generated/endpoints/a.ts": ""}, nil, nil},
		{"orval read from the specification", map[string]string{"web/orval.config.ts": orval}, map[string]bool{"web/orval.config.ts": true}, nil},
		{"orval put together", map[string]string{"orval.config.ts": "export default { a: { output: { target: `${dir}/x` } } }"}, nil, nil},
		{"Hey API", map[string]string{"openapi-ts.config.ts": `export default defineConfig({ input: "x.json", output: { path: "src/client" } })`}, nil, []GeneratedClient{{"Hey API", "src/client"}}},
		{"Hey API by a script", map[string]string{"a/package.json": `{"scripts":{"gen":"openapi-ts -i x.json -o src/client && prettier -w ."}}`}, nil, []GeneratedClient{{"Hey API", "a/src/client"}}},
		{"OpenAPI Generator", map[string]string{"openapitools.json": `{"generator-cli":{"generators":{"v1":{"generatorName":"typescript-axios","output":"#{cwd}/src/gen"},"s":{"generatorName":"spring","output":"server"}}}}`}, nil, []GeneratedClient{{"OpenAPI Generator", "src/gen"}}},
		{"OpenAPI Generator by a script", map[string]string{"package.json": `{"scripts":{"gen":"openapi-generator-cli generate -i x.yaml -g typescript-fetch -o ./src/gen","server":"openapi-generator generate -g go-server -o ./srv"}}`}, nil, []GeneratedClient{{"OpenAPI Generator", "src/gen"}}},
		{"types alone", map[string]string{"package.json": `{"scripts":{"gen":"openapi-typescript x.yaml -o src/types.ts"}}`}, nil, nil},
		{"outside", map[string]string{"orval.config.ts": `export default { a: { output: { target: "../x" } } }`}, nil, nil},
	} {
		sources := map[string][]byte{}
		for p, s := range tc.sources {
			sources[p] = []byte(s)
		}
		var got []GeneratedClient
		for _, d := range GeneratedMissing(sources, tc.modelled) {
			g, ok := ReadGeneratedMissing(d.Message)
			if !ok {
				t.Errorf("%s: %q is not read back", tc.name, d.Message)
			}
			got = append(got, g)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	for _, row := range GeneratedMissingRows {
		if !reached[row] {
			t.Errorf("no case reaches %s", row)
		}
	}
}
