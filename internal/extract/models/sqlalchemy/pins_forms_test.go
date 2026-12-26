package sqlalchemy

import (
	"slices"
	"testing"
)

// TestPinForms reads each form of a requirement: the versions it pins, and
// the requirement that admits none of the lines a contract was read at.
func TestPinForms(t *testing.T) {
	minors := []string{"1.18", "1.20"}
	for _, tc := range []struct {
		file, text string
		pins       []string
		excluded   string
	}{
		{"requirements.txt", "alembic==1.12.1 \\\n    --hash=sha256:00 \\\n    --hash=sha256:01\n", []string{"1.12.1"}, "alembic ==1.12.1"},
		{"requirements/base.txt", "Alembic [tz] == 1.18.4 ; python_version > \"3\"\n", []string{"1.18.4"}, ""},
		{"requirements.txt", "alembic<1.18\n", nil, "alembic <1.18"},
		{"requirements.txt", "alembic>=1.12,<2\n", nil, ""},
		{"requirements.txt", "alembic>=1.12,!=1.18.*,!=1.20.*,<1.21\n", nil, "alembic >=1.12,!=1.18.*,!=1.20.*,<1.21"},
		{"requirements.txt", "alembic~=1.12.1\n", nil, "alembic ~=1.12.1"},
		{"requirements.txt", "alembic~=1.12\n", nil, ""},
		{"requirements.txt", "alembic==1.13.*\n", nil, "alembic ==1.13.*"},
		{"requirements.txt", "alembic<1.18 ; python_version < \"3.8\"\nalembic>=1.18 ; python_version >= \"3.8\"\n", nil, ""},
		{"requirements.txt", "alembic-utils<1\nalembic\n", nil, ""},
		{"Pipfile.lock", `{"default": {"alembic": {"version": "==1.12.1"}}, "develop": {"other": {"version": "==3"}}}`, []string{"1.12.1"}, ""},
		{"pdm.lock", "[[package]]\nname = \"alembic\"\nversion = \"1.12.1\"\n", []string{"1.12.1"}, ""},
		{"pyproject.toml", "[tool.poetry.dependencies]\nalembic = \"1.12.1\"\n", []string{"1.12.1"}, "alembic ==1.12.1"},
		{"pyproject.toml", "[tool.poetry.group.db.dependencies]\nalembic = {version = \"~1.12\", extras = [\"tz\"]}\n", nil, "alembic ~1.12"},
		{"pyproject.toml", "[tool.poetry.dependencies]\nalembic = \"^1.12\"\n", nil, ""},
		{"pyproject.toml", "[tool.other]\nalembic = \"1.12.1\"\n", nil, ""},
		{"pyproject.toml", "[project]\ndependencies = [\"alembic<1.18\"]\n", nil, "alembic <1.18"},
		{"setup.py", "setup(install_requires=['alembic==1.12.1'])\n", []string{"1.12.1"}, "alembic ==1.12.1"},
	} {
		sources := map[string][]byte{"db/alembic.ini": nil, tc.file: []byte(tc.text)}
		if got := PinnedVersions(sources, "db/alembic.ini", "alembic"); !slices.Equal(got, tc.pins) {
			t.Errorf("%s %q: pins %v, want %v", tc.file, tc.text, got, tc.pins)
		}
		if got := ExcludedBy(sources, "db/alembic.ini", "alembic", minors); got != tc.excluded {
			t.Errorf("%s %q: excluded by %q, want %q", tc.file, tc.text, got, tc.excluded)
		}
	}
	// A requirement that admits no 2.0 or 2.1 release is another major: the
	// group is refused as a pin of 1.4 is (SA-K1).
	l := &linker{in: Input{Sources: map[string][]byte{"requirements.txt": []byte("SQLAlchemy<2\n")}}}
	if pins, major, _ := l.pins("app/models.py"); major != "<2" || pins["sqlalchemy"] != "<2" {
		t.Errorf("SQLAlchemy<2: pins %v, major %q", pins, major)
	}
}
