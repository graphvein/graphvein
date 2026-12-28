package main

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/scan"
)

// TestLeftOutLines checks what graphvein index prints about folders left out
// because of their name: one line, then at most three folders.
func TestLeftOutLines(t *testing.T) {
	folder := func(path string, n int) scan.LeftOutFolder {
		return scan.LeftOutFolder{Path: path, Reason: scan.ReasonName, SourceFiles: n}
	}
	agent := scan.LeftOutFolder{Path: ".agents", Reason: scan.ReasonAgentFolder, SourceFiles: 3}
	for _, c := range []struct {
		summary index.Summary
		want    []string
	}{
		{index.Summary{}, nil},
		{index.Summary{LeftOut: []scan.LeftOutFolder{agent}}, nil},
		{index.Summary{LeftOut: []scan.LeftOutFolder{folder("src/vendor", 1), agent}}, []string{
			"1 folder with source code was left out because of its name. Calls and routes in it are not on the map.",
			"  src/vendor (1 source file): to read it, add the line !/src/vendor/ to .graphveinignore"}},
		{index.Summary{LeftOut: []scan.LeftOutFolder{folder("a/dist", 9), folder("b/dist", 8), folder("c/dist", 7), folder("d/dist", 6), agent}}, []string{
			"4 folders with source code were left out because of their names. Calls and routes in them are not on the map.",
			"  a/dist (9 source files): to read it, add the line !/a/dist/ to .graphveinignore",
			"  b/dist (8 source files): to read it, add the line !/b/dist/ to .graphveinignore",
			"  c/dist (7 source files): to read it, add the line !/c/dist/ to .graphveinignore",
			"  and 1 more; GET /api/v0/unread of graphvein serve lists every folder"}},
		{index.Summary{LeftOut: []scan.LeftOutFolder{folder("src/vendor", 1), {Path: ".repos", Reason: scan.ReasonCopies, Repositories: 2, Files: 29504}}}, []string{
			"1 folder with source code was left out because of its name. Calls and routes in it are not on the map.",
			"  src/vendor (1 source file): to read it, add the line !/src/vendor/ to .graphveinignore",
			"Copies of 2 other repositories in .repos were left out (29,504 files)."}},
		{index.Summary{LeftOut: []scan.LeftOutFolder{{Path: ".ref", Reason: scan.ReasonCopies, Repositories: 1}, {Path: ".x", Reason: scan.ReasonCopies, Repositories: 1, Files: 1}}}, []string{
			"A copy of another repository in .ref was left out.",
			"A copy of another repository in .x was left out (1 file)."}},
		{index.Summary{LeftOut: []scan.LeftOutFolder{{Path: "ui/dist", Reason: scan.ReasonNotRead, Detail: "Vue", SourceFiles: 2}}, IncludedEmpty: []string{"gen/build"}}, []string{
			"1 folder with source code was left out because of its name. Calls and routes in it are not on the map.",
			"  ui/dist (2 source files): Vue, which Graphvein doesn't read yet",
			"Git tracks no file in `gen/build`, so its line in .graphveinignore adds nothing."}},
		{index.Summary{NotChecked: []string{"dist"}}, []string{
			"Graphvein could not ask Git which files belong to this project, so it left out every folder named `dist` without checking for source code."}},
	} {
		if got := leftOutLines(c.summary); !reflect.DeepEqual(got, c.want) {
			t.Errorf("lines %q\nwant %q", got, c.want)
		}
	}
}
