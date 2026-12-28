package testscope

import "testing"

func TestGroupOf(t *testing.T) {
	for file, want := range map[string]Group{
		"src/a.test.ts": GroupTest, "internal/x/test_resources/a.pem": GroupTest, "src/test-data/a.json": GroupTest, "x/testFixtures/a.kt": GroupTest, "internal/suites/a/configuration.yml": GroupTest,
		"e2e/values.yml": GroupTest, "shop-e2e/src/a.ts": GroupTest, "app/__test__/setup.ts": GroupTest, "docker/testing/compose.yml": GroupTest, "spec/factories/a.rb": GroupTest, "src/a_tests.js": GroupTest,
		"src/test_keys.rs": GroupTest, "tests/openapi.json": GroupTest, "latest/a.yml": GroupDeployment, "src/contest/a.ts": GroupCode, "src/attestation/a.ts": GroupCode,
		"examples/a.py": GroupExample, "docker_example/compose.yml": GroupExample, ".env.example": GroupExample,
		"docs/python-examples/a.py": GroupDocumentation, "www/specs/code_samples/a.js": GroupDocumentation, "dev/api/requests/a.json": GroupDocumentation, "src/api/requests/a.ts": GroupCode, "README.md": GroupDocumentation,
		"spec/openapi.yaml": GroupDeployment, "www/specs/a.js": GroupCode,
		"deploy/ci/a.yaml": GroupCI, "scripts/ci/a.sh": GroupCI, ".github/workflows/a.yml": GroupCI, "docker-compose.ci.yml": GroupCI, "internal/ci/a.go": GroupCode, "src/ci/a.ts": GroupCode,
		"docker/compat-smoke.sh": GroupTest, "scripts/configure-e2e-env.sh": GroupTest, "config/.env.e2e_test": GroupTest, ".env.testing-ci": GroupTest, ".env.unit-tests": GroupTest, "deploy/smoke/values/a.yml": GroupTest, "smoke/a/b/c.yml": GroupDeployment,
		".github/workflows/e2e.yml": GroupCI, "scripts/ci/smoke.sh": GroupCI, "docs/smoke.yml": GroupDocumentation, "guide/e2e.md": GroupDocumentation, "src/ab-testing.ts": GroupCode, "src/e2e-encryption.ts": GroupCode, "src/smokehouse.ts": GroupCode, ".env.latest": GroupDeployment,
		"compose.yml": GroupDeployment, "main.tf": GroupDeployment, "Dockerfile": GroupDeployment, "src/a.ts": GroupCode, "scripts/run.sh": GroupCode,
	} {
		if got := GroupOf(file, Rules{}, Rules{}); got != want {
			t.Errorf("%s: %s, want %s", file, got, want)
		}
	}
	tests, err := Compile([]string{"lab/"}, []string{"suites/", "smoke.sh"})
	if err != nil {
		t.Fatal(err)
	}
	if GroupOf("lab/a.yml", tests, Rules{}) != GroupTest || GroupOf("suites/a.yml", tests, Rules{}) != GroupDeployment || GroupOf("bin/smoke.sh", tests, Rules{}) != GroupCode {
		t.Error("tests.include and tests.exclude do not apply")
	}
}
