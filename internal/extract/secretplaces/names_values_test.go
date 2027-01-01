package secretplaces_test

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/testscope"
)

// TestNamesAreNoSecrets covers the values of T208 that are names or public: the
// debug key of Android, a media type, the name a key is stored under, a word for
// a setting, and one word where a header has a scheme and a login.
func TestNamesAreNoSecrets(t *testing.T) {
	checkForms(t, []formCase{
		{"app/build.gradle.kts", "storePassword = \"android\"\nkeyAlias = \"androiddebugkey\"\nkeyPassword = \"android\"", ""},
		{"app/build.gradle.kts", "storePassword = \"planted42\"", "SO-4 storePassword"},
		{"a.kt", "val storePassword = \"android\"", "SO-4 storePassword"},
		{"a.ts", "const CLOUD_LINK_PRIVATE_KEY = 'cloud-link-ed25519-private-key'", ""},
		{"a.ts", "const CLOUD_LINK_PRIVATE_KEY = 'cloud-link-private-key-9f8a7b6c5d4e'", "SO-4 CLOUD_LINK_PRIVATE_KEY"},
		{"a.ts", "const ACCESS_TOKEN_TYP = 'relay-access+jwt'", ""},
		{"a.ts", "const SECRET = 'T3SECRET'", "SO-4 SECRET"},
		{"a.ts", "const CLIENT_SECRET = 'ACME2024SECRET'", "SO-4 CLIENT_SECRET"},
		{"a.ts", "const CLIENT_SECRET = 'SHOP_CLIENT_SECRET'", ""},
		{"a.ts", "const SECRET = 'planted42secret'", "SO-4 SECRET"},
		{"a.ts", "check({ authorization: 'admin' })", ""},
		{"a.ts", "check({ password: 'admin' })", "SO-4 password"},
		{"a.ts", "const JWT_SECRET = 'my-jwt-secret-2024'", "SO-4 JWT_SECRET"},
	})
}

// TestRustTestModule marks the places inside an item under #[cfg(test)] of a
// file of production code (row SO-8).
func TestRustTestModule(t *testing.T) {
	source := `const API_KEY: &str = "planted-0123456789abcdef";

#[cfg(test)]
mod tests {
    fn one() {
        let api_key = "planted-1123456789abcdef";
    }
}

#[cfg(any(test, feature = "tools"))]
mod tools {
    const API_KEY: &str = "planted-2123456789abcdef";
}

#[cfg(test)]
mod other;

fn last() {
    let token = "planted-3123456789abcdef";
}
`
	files, _ := secretplaces.Link(map[string][]byte{"src/lib.rs": []byte(source)}, testscope.Rules{}, testscope.Rules{})
	got := map[int]bool{}
	for _, p := range files["src/lib.rs"].Places {
		got[p.Line] = p.InTest
	}
	want := map[int]bool{1: false, 6: true, 12: false, 19: false}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("places by line %v, want %v", got, want)
	}
}
