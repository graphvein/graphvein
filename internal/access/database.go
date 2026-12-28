package access

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/extract/tableaccess"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// databases says, per language, why the tables that code uses are not known as
// a whole (row LC-25). An empty list of tables means "no table" only when this
// says nothing.
type databases struct {
	// tools and clients are the libraries of a language whose use is not read.
	tools, clients map[string]string
	// linked are the languages with code that is linked to a table.
	linked map[string]bool
}

// languageOf is the language of a file as a sentence names it.
func languageOf(file string) string {
	if l := tableaccess.Language(file); l != "" {
		return l
	}
	return map[string]string{".go": "Go", ".java": "Java", ".kt": "Kotlin", ".cs": "C#", ".dart": "Dart", ".php": "PHP", ".rb": "Ruby"}[strings.ToLower(path.Ext(file))]
}

func readDatabases(ctx context.Context, s Reader, repository string) (databases, error) {
	out := databases{tools: map[string]string{}, clients: map[string]string{}, linked: map[string]bool{}}
	list, err := s.Nodes(ctx, repository, store.Query{Kind: "table"})
	if err != nil {
		return out, fmt.Errorf("reading the tables: %w", err)
	}
	var tables []string
	for i := range list {
		t := &list[i]
		tables = append(tables, t.Identity)
		// Migrations say which tables there are, not how code uses them.
		if tool, _ := t.Attributes["tool"].(string); tableaccess.IsModel(t) && !tableaccess.Covered(t) && out.tools[languageOf(t.File)] == "" {
			out.tools[languageOf(t.File)] = models.ToolName(tool)
		}
	}
	if len(tables) > 0 {
		edges, err := s.Edges(ctx, repository, tables, []string{"reads_table", "writes_table"}, store.Incoming)
		if err != nil {
			return out, fmt.Errorf("reading the uses of the tables: %w", err)
		}
		for _, e := range edges {
			if _, file, _, err := contract.ParseIdentity(e.Source); err == nil {
				out.linked[languageOf(file)] = true
			}
		}
	}
	return out, readClients(ctx, s, repository, out.clients)
}

// readClients finds the files outside tests that import a library whose
// queries are not read.
func readClients(ctx context.Context, s Reader, repository string, out map[string]string) error {
	modules, err := s.Nodes(ctx, repository, store.Query{Kind: "external"})
	if err != nil {
		return fmt.Errorf("reading the external modules: %w", err)
	}
	name := map[string]string{}
	var clients []string
	for _, m := range modules {
		name[m.Identity] = m.QualifiedName
		if tableaccess.IsClient(m.QualifiedName) {
			clients = append(clients, m.Identity)
		}
	}
	if len(clients) == 0 {
		return nil
	}
	edges, err := s.Edges(ctx, repository, clients, []string{"imports"}, store.Incoming)
	if err != nil {
		return fmt.Errorf("reading the imports of the database libraries: %w", err)
	}
	importers := map[string]bool{}
	for _, e := range edges {
		importers[e.Source] = true
	}
	ids := make([]string, 0, len(importers))
	for id := range importers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	files, err := s.NodesByIdentity(ctx, repository, ids)
	if err != nil {
		return fmt.Errorf("reading the files with database libraries: %w", err)
	}
	all, err := s.Edges(ctx, repository, ids, []string{"imports"}, store.Outgoing)
	if err != nil {
		return fmt.Errorf("reading the imports of these files: %w", err)
	}
	imported := map[string][]string{}
	for _, e := range all {
		if m := name[e.Target]; m != "" {
			imported[e.Source] = append(imported[e.Source], m)
		}
	}
	for _, f := range files {
		if testscope.Classify(f.File, testscope.Rules{}) == testscope.Test || out[languageOf(f.File)] != "" {
			continue
		}
		mods := imported[f.Identity]
		sort.Strings(mods)
		if c := tableaccess.UnreadClient(mods); c != "" {
			out[languageOf(f.File)] = c
		}
	}
	return nil
}

// unread says why the writes of code in this file are not known, "" when they
// are read.
func (d databases) unread(file string) string {
	l := languageOf(file)
	through := d.tools[l]
	if through == "" {
		through = d.clients[l]
	}
	switch {
	case through != "":
		return "Graphvein doesn't read which tables the code uses through " + through + "."
	case tableaccess.Language(file) == "" && l != "":
		return "Graphvein doesn't read which tables " + l + " code uses."
	case tableaccess.Language(file) == "":
		return "Graphvein doesn't read which tables this code uses."
	case !d.linked[l]:
		return "Graphvein found no table access that it can read in this project's " + l + " code."
	}
	return ""
}
