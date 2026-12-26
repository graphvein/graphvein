// Package planted writes the fixture testdata/fixtures/secrets-in-code with
// values made at run time in the place of every credential, for the tests
// that look for them in a store, a log or an answer (ADR 0122). No
// committed file holds a text shaped like a credential.
package planted

import (
	"crypto/rand"
	"io/fs"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Values are the planted texts by label. Secret must be nowhere in an
// index; Shown stand in the repository's own route tables and stay.
type Values struct{ Secret, Shown map[string]string }

// mark is a planted value's place: {{P:label}} is a password, a word of
// letters no rule can tell from a word; {{R:label}} a random token;
// {{S:label}} one of 18 characters; {{H:label}} 64 hexadecimal characters;
// {{K:label}} a random token in a route's own path.
var mark = regexp.MustCompile(`\{\{([PRSKH]):([a-z0-9-]+)\}\}`)

// ShownInSource are the literals that stand in no URL and that no form of their own
// line marks as a secret (an unquoted value of a configuration file, an
// argument by position, a short token in an address). Nothing stores them; the source view, which shows
// a file as it is on disk, shows them.
var ShownInSource = map[string]bool{
	"comment-value": true, "multi-line-value": true, "py-multi-line": true, "go-multi-line-dsn": true,
	"clap-default": true, "commander-default": true, "compose-build-arg": true, "compose-command": true, "compose-env-password": true, "compose-postgres": true,
	"docker-arg": true, "docker-cmd": true, "dotenv-token": true, "env-file-token": true, "express-compare": true, "fastapi-query-call": true,
	"gradle-password": true, "k8s-argument": true, "gradle-property": true, "maven-property": true, "k8s-env-token": true, "openapi-broken-text": true, "openapi-example": true, "sequelize-argument": true,
	"compose-mount": true, "folder-host": true, "folder-key": true, "folder-list": true, "folder-word": true, "tools-arg": true, "tools-env-host": true, "tools-env-word": true,
	"compose-short": true, "k8s-short": true, "folder-short": true, "tools-env-short": true,
	"go-key-function": true, "py-guard": true, "py-guard-token": true, "rs-layer": true, "guard-function": true, "guard-cookie": true, "guard-secret-word": true,
	"guard-dot": true, "guard-dot-after": true, "guard-auth-basic": true, "guard-password-word": true, "guard-list": true, "guard-list-second": true, "guard-keys": true, "guard-colon": true,
	"spring-headers": true, "spring-param-default": true, "spring-params": true, "spring-password": true,
}

const letters = "abcdefghijklmnopqrstuvwxyz"

func text(t testing.TB, n int, alphabet string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < n; i++ {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteByte(alphabet[k.Int64()])
	}
	return b.String()
}

// token is a random token: letters of both cases and digits, mixed as a
// generator mixes them, and few enough common pairs that none passes for words.
func token(t testing.TB) string {
	var b strings.Builder
	for i := 0; i < 8; i++ {
		b.WriteString(text(t, 1, letters) + text(t, 1, "0123456789") + text(t, 1, strings.ToUpper(letters)) + text(t, 1, "jqxz0123456789"))
	}
	return b.String()
}

// Write copies the fixture at dir to root. With secrets false every value
// is an ordinary word instead, so the two trees differ in nothing else.
// A file name's leading underscore is dropped ("_env" becomes ".env").
func Write(t testing.TB, dir, root string, secrets bool) Values {
	t.Helper()
	v := Values{Secret: map[string]string{}, Shown: map[string]string{}}
	value := func(kind, label string) string {
		if !secrets {
			if kind == "K" {
				return "open-" + label
			}
			return "word"
		}
		into := v.Secret
		if kind == "K" {
			into = v.Shown
		}
		if into[label] == "" {
			switch kind {
			case "P":
				into[label] = text(t, 14, letters)
			case "S":
				into[label] = token(t)[:18]
			case "H":
				into[label] = text(t, 63, "0123456789abcdef") + "7"
			default:
				into[label] = token(t)
			}
		}
		return into[label]
	}
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == "README.md" {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		out := mark.ReplaceAllStringFunc(string(data), func(m string) string {
			k := mark.FindStringSubmatch(m)
			return value(k[1], k[2])
		})
		base := path.Base(p)
		if strings.HasPrefix(base, "_env") || base == "_gitignore" {
			base = "." + base[1:]
		} else if strings.HasPrefix(base, "_") && !strings.HasPrefix(base, "__") {
			base = base[1:]
		}
		to := filepath.Join(root, filepath.FromSlash(path.Dir(p)), base)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, []byte(out), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Find returns the labels of the secrets text holds, whatever its case.
func (v Values) Find(text []byte) []string {
	lower := strings.ToLower(string(text))
	var out []string
	for label, s := range v.Secret {
		if strings.Contains(lower, strings.ToLower(s)) {
			out = append(out, label)
		}
	}
	return out
}
