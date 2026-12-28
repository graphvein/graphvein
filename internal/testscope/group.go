package testscope

import (
	"regexp"
	"strings"
)

// Group is what a file is for. Unlike Classify, which decides whose routes and
// calls are production's and therefore stays narrow, it sorts every file, also
// configuration and keys. It is the one table of the product for that question
// (row SO-8 of docs/contract/claims/security-overview.md).
type Group string

// The groups. A file is in the first that fits, in the order test, example,
// documentation, ci, deployment, code.
const (
	GroupTest          Group = "test"
	GroupExample       Group = "example"
	GroupDocumentation Group = "documentation"
	GroupCI            Group = "ci"
	GroupDeployment    Group = "deployment"
	GroupCode          Group = "code"
)

// ProseFile is a file written to be read.
var ProseFile = regexp.MustCompile(`(?i)\.(?:md|mdx|markdown|rst|adoc|txt)$`)

// SettingsFile is a file whose lines give a name a value.
var SettingsFile = regexp.MustCompile(`(?i)(?:^|/)(?:\.env[^/]*|[^/]*\.env(?:\.[^/]*)?|env\.(?:example|sample|template)|[^/]*\.(?:properties|ini|cfg|conf|cnf|toml|npmrc|pypirc)|\.npmrc|\.pypirc|(?:[^/]*\.)?(?:docker|container)file(?:\.[^/]*)?|procfile)$`)

var (
	// testFolder and testName are folders and files of tests beside those of
	// Classify: helpers, stored data and settings of a test suite.
	testFolder = regexp.MustCompile(`(?i)(?:^|/)(?:e2e|cypress|playwright|\.maestro|[a-z0-9]+[-_]tests?|[a-z0-9-]+[-_]e2e|testing|suites|__test__|fixtures?|__fixtures__|mocks?|__snapshots__|(?:[a-z0-9]+[-_])*tests?[-_]?(?:utils?|helpers?|support|resources?|fixtures?|data|files|suites?)|(?:src/)?(?:test|integration[-_]?tests?|unit[-_]?tests?))/`)
	testName   = regexp.MustCompile(`(?i)(?:^|/)[^/]*(?:_spec\.rb|_tests?\.(?:rb|exs|dart|rs|php|sh|bash|[cm]?[jt]sx?)|test_[^/]*\.(?:rs|sh|bash)|tests?\.(?:java|kt|cs|php|swift|scala))$|(?:^|/)[^/]*[._-]?(?:fixtures?|Fixtures?)\.[cm]?[jt]sx?$|(?:^|/)\.env\.(?:test|testing|e2e|ci)(?:\.[^/]*)?$|(?:^|/)(?:docker-)?compose[.\-_](?:[^/]*[.\-_])?(?:tests?|e2e|testing)(?:[.\-_][^/]*)?\.ya?ml$`)
	// specFolder holds a suite of RSpec, Jasmine or the like. API descriptions
	// lie in folders of that name too.
	specFolder = regexp.MustCompile(`(?:^|/)spec/(?:[^/]+/)*[^/]*\.(?:rb|[cm]?[jt]sx?|ya?ml|json|pem|key|php)$`)
	apiName    = regexp.MustCompile(`(?i)(?:openapi|swagger)[^/]*\.(?:json|ya?ml)$`)
	// testEnv is an env file whose name says test: .env.ce_test, .env.unit-tests.
	testEnv = regexp.MustCompile(`(?i)(?:^|/)\.env\.(?:[a-z0-9]+[-_.])*tests?(?:[-_.][^/]*)?$`)
	// exampleFile is a file to copy and fill in, or one that shows a use.
	exampleFile = regexp.MustCompile(`(?i)(?:^|/)(?:examples?|samples?|demos?)/|(?:^|/)[^/]*[.\-_](?:examples?|samples?|templates?|tmpl|tpl|dist)(?:\.[^/]*)?$|(?:^|/)(?:example|sample)[.\-_][^/]*$|\.stories\.[cm]?[jt]sx?$`)
	// namedExample is an example of one thing, such as docker_example. In a
	// documentation folder it is documentation.
	namedExample = regexp.MustCompile(`(?i)(?:^|/)[a-z0-9]+[-_]examples?/`)
	// shownFile is code or data a documentation page shows: code samples, and
	// the requests and responses of an API's description.
	shownFile = regexp.MustCompile(`(?i)(?:^|/)(?:code[-_]?(?:samples?|examples?|snippets?)|snippets|docs?[-_]?(?:samples?|snippets?))/|(?:^|/)api/(?:requests|responses)/[^/]*\.(?:json|http)$`)
	ciFile    = regexp.MustCompile(`(?i)(?:^|/)(?:\.github|\.gitlab|\.circleci|\.buildkite|\.woodpecker|\.forgejo|\.gitea|\.ci)/|(?:^|/)(?:\.gitlab-ci[^/]*|\.travis|\.drone|\.woodpecker|azure-pipelines[^/]*|bitbucket-pipelines|appveyor|\.appveyor|cloudbuild[^/]*)\.ya?ml$|(?:^|/)jenkinsfile[^/]*$|(?:^|/)(?:docker-)?compose[.\-_](?:[^/]*[.\-_])?ci(?:[.\-_][^/]*)?\.ya?ml$`)
	// configFile configures how something runs.
	configFile = regexp.MustCompile(`(?i)\.ya?ml$|\.tf$|\.tfvars$`)
)

// GroupOf is the group the path of a file says. tests and docs are the user's
// folders of graphvein.yaml.
func GroupOf(file string, tests, docs Rules) Group {
	switch {
	case Classify(file, tests) == Test:
		return GroupTest
	case testFolder.MatchString(file) || testName.MatchString(file) || specFolder.MatchString(file) && !apiName.MatchString(file):
		// tests.exclude names a folder that is no test.
		if _, excluded := tests.Match(file); !excluded {
			return GroupTest
		}
	case namesTest(file) && !documentation(file, docs) && !ciFile.MatchString(file) && !ciFolder(file):
		// A workflow that runs tests is a file of the CI service first.
		if _, excluded := tests.Match(file); !excluded {
			return GroupTest
		}
	}
	switch {
	case exampleFile.MatchString(file):
		return GroupExample
	case documentation(file, docs):
		return GroupDocumentation
	case namedExample.MatchString(file):
		return GroupExample
	case ciFile.MatchString(file) || ciFolder(file):
		return GroupCI
	case configFile.MatchString(file) || SettingsFile.MatchString(file):
		return GroupDeployment
	}
	return GroupCode
}

func documentation(file string, docs Rules) bool {
	return ProseFile.MatchString(file) || docsFolder(file) || shownFile.MatchString(file) || ClassifyDocs(file, docs) == Documentation
}

// Words that make a file one of tests when its name or one of its last two
// folders holds them, and words beside them that give them another sense: an A/B
// test, and e2e for end-to-end encryption.
var (
	testWords  = map[string]bool{"e2e": true, "smoke": true, "testing": true}
	otherSense = map[string]bool{"ab": true, "a": true, "b": true, "split": true, "encryption": true, "encrypt": true, "encrypted": true, "crypto": true, "cipher": true, "key": true, "keys": true}
	nameSign   = regexp.MustCompile(`[-_.]`)
)

// namesTest reports a file outside a test folder whose name says that it serves
// tests: configure-e2e-env.sh, .env.e2e_test, smoke/run.sh.
func namesTest(file string) bool {
	if testEnv.MatchString(file) {
		return true
	}
	parts := strings.Split(file, "/")
	for _, part := range parts[max(0, len(parts)-3):] {
		found, other := false, false
		for _, w := range nameSign.Split(strings.ToLower(part), -1) {
			found, other = found || testWords[w], other || otherSense[w]
		}
		if found && !other {
			return true
		}
	}
	return false
}

// docsFolder reports a file in a folder shown to readers, wherever it lies.
// Below a source folder, docs is the name of a package.
func docsFolder(file string) bool {
	return inFolder(file, "docs", "doc")
}

// ciFolder reports a file in a folder named ci that is no package of a
// program.
func ciFolder(file string) bool {
	return inFolder(file, "ci")
}

// inFolder reports a file below a folder of one of the names, unless a folder
// of source code comes first.
func inFolder(file string, names ...string) bool {
	parts := strings.Split(file, "/")
	for _, p := range parts[:len(parts)-1] {
		if p == "src" || names[0] == "ci" && (p == "internal" || p == "pkg" || p == "app" || p == "lib" || p == "cmd") {
			return false
		}
		for _, n := range names {
			if p == n {
				return true
			}
		}
	}
	return false
}
