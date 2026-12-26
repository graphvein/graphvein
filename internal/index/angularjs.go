package index

import (
	"github.com/graphvein/graphvein/internal/extract/angularjs"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

// inlineAngularJS reads the `$http` calls of the HTML files' inline scripts
// (row AJ-R9 of docs/extract/angularjs-http.md). A script that does not
// parse has none.
func inlineAngularJS(sources map[string][]byte, run func(jobs []parse.Job, consume func(int, parse.Result)) error) (map[string][]*facts.AngularJSSyntax, error) {
	scripts := angularjs.InlineScripts(sources)
	if len(scripts) == 0 {
		return nil, nil
	}
	jobs := make([]parse.Job, len(scripts))
	for i, s := range scripts {
		jobs[i] = parse.Job{Language: "javascript", Source: []byte(s.Text)}
	}
	read := make([]*facts.AngularJSSyntax, len(scripts))
	err := run(jobs, func(i int, r parse.Result) {
		if r.Err != nil || r.Root == nil {
			return
		}
		if a := typescript.AngularJS(jobs[i].Source, r.Root); a != nil {
			read[i] = scripts[i].Place(a)
		}
	})
	out := map[string][]*facts.AngularJSSyntax{}
	for i, a := range read {
		if a != nil {
			out[scripts[i].File] = append(out[scripts[i].File], a)
		}
	}
	return out, err
}
