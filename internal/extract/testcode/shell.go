package testcode

import (
	"bytes"
	"path"
	"regexp"
)

var (
	// testShell is a shell script whose name says that it tests something:
	// test-publish.sh, test_install.sh, api-test.sh.
	testShell = regexp.MustCompile(`^(?:test[-_][^/]*|[^/]*[-_]test)\.sh$`)
	// shellStarts are commands that start a server, a container or a program of
	// the repository. A line of a comment starts none.
	shellStarts = regexp.MustCompile(`(?m)^[^#\n]*(?:\bdocker(?:-compose|\s+compose)\b[^\n]*\s(?:up|run|start)\b|\b(?:docker|podman)\s+(?:container\s+)?(?:run|start)\b|\b(?:npm|pnpm|yarn|bun)\s+(?:run\s+)?(?:start|dev|serve|preview)\b|\b(?:uvicorn|gunicorn|hypercorn|daphne)\s|\bflask\s+run\b|\brunserver\b|\brails\s+s(?:erver)?\b|\b(?:go|cargo)\s+run\b|\bjava\s+(?:-\S+\s+)*-jar\b|\bnohup\s|\bsystemctl\s+(?:re)?start\b)`)
	// shownFolder holds files that a program hands out.
	shownFolder = regexp.MustCompile(`(?:^|/)templates?/`)
	programFile = regexp.MustCompile(`\.(?:[cm]?[jt]sx?|vue|svelte|astro|py|go|rs|rb|php|java|kt|cs)$`)
)

// shellTest reports a script of TC-3: its name says test, it starts nothing,
// and no program of the repository names it.
func (f *finder) shellTest(p string) bool {
	if !testShell.MatchString(path.Base(p)) || shownFolder.MatchString(p) || f.production(p) || shellStarts.Match(f.in.Sources[p]) {
		return false
	}
	name := []byte(path.Base(p))
	for _, from := range f.files {
		if programFile.MatchString(from) && !f.test(from) && bytes.Contains(f.in.Sources[from], name) {
			return false
		}
	}
	return true
}
