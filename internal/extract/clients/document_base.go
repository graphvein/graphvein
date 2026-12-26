package clients

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// Document bases (rows BU-1, BU-R1, BU-U of docs/extract/clients.md,
// "Wrapper objects, URL builders and document bases (T125)"). An
// application served below a path reads that path from its page,
//
//	let BASE_URL = '';
//	const baseEl = document.querySelector('base');
//	BASE_URL = baseEl?.getAttribute('href') || '/';
//	if (BASE_URL && BASE_URL.endsWith('/')) { BASE_URL = BASE_URL.slice(0, -1); }
//	export const user = () => `${BASE_URL}/api/user`;
//
// The parse-time proof (typescript.cacheDocumentBases) marks such a
// binding; the evaluator reads it as an unresolved base, carried through
// URL builders like any string piece, and a link through it rests on the
// named assumption BU-V1.

// documentBaseKind marks the leading URL piece that stands for a document
// base. It only arises from evaluation; template reads it as an unresolved
// base whose expression is the binding's name.
const documentBaseKind = "document_base"

// AssumeDocumentBase is the assumption of a link through a document base.
const AssumeDocumentBase = "BU-V1"

// DocumentBaseAssumption is the developer-approved template (2026-12-20)
// of AssumeDocumentBase's shown text; DocumentBaseText fills <file>.
const DocumentBaseAssumption = "the path in <base href> of <file> is the path the server mounts the app's API under"

// DocumentBaseFile is how <file> is filled: the code does not prove which
// HTML page loads the module, so the text names the module that reads the
// base (file:line of its declaration). This reading of <file>
// is approved (2026-12-21).
const DocumentBaseFile = "the page that loads %s"

// DocumentBaseText is the shown text of AssumeDocumentBase for a client
// call's stored attributes: the template with <file> naming the modules
// whose document base the call's linked alternatives read
// (attribute document_base); "" when the call reads none.
func DocumentBaseText(attrs map[string]any) string {
	locations := stringValues(attrs["document_base"])
	if len(locations) == 0 {
		return ""
	}
	return strings.Replace(DocumentBaseAssumption, "<file>", fmt.Sprintf(DocumentBaseFile, strings.Join(locations, " and ")), 1)
}

// DocumentBaseRows lists the rows of the document base claim table, in
// table order (TestDocumentBaseContract keeps it 1:1 with the table).
var DocumentBaseRows = []string{"BU-1", "BU-R1", "BU-U"}

var documentBaseTagHook func(row string)

// SetDocumentBaseTagHook installs (or, with nil, removes) the hook every
// branch of the document base rows reports its row to. Tests only.
func SetDocumentBaseTagHook(hook func(row string)) {
	documentBaseTagHook = hook
	typescript.SetDocumentBaseTagHook(hook)
}

func documentBaseTag(row string) {
	if documentBaseTagHook != nil {
		documentBaseTagHook(row)
	}
}

// documentBase is the value of a document base read: a string whose only
// piece is the base. location is the file:line of the base's declaration,
// kept in the piece (Keys) for memoized helper values.
func (ev *evaluation) documentBase(name, location string) valueSet {
	documentBaseTag("BU-1")
	ev.evaluated = true
	ev.noteDocumentBase(name, location)
	e := expr{Kind: documentBaseKind, Name: name, Text: name}
	e.SetKeys([]string{location})
	return valueSet{{kind: "string", pieces: []piece{{expression: e}}}}
}

func (ev *evaluation) noteDocumentBase(name, location string) {
	if ev.documentBases == nil {
		ev.documentBases = map[string]map[string]bool{}
	}
	if ev.documentBases[name] == nil {
		ev.documentBases[name] = map[string]bool{}
	}
	ev.documentBases[name][location] = true
}

// noteDocumentBases records the document bases of memoized helper values,
// whose evaluation this one did not repeat.
func (ev *evaluation) noteDocumentBases(values valueSet) {
	for _, v := range values {
		for _, p := range v.pieces {
			if !p.literal && p.expression.Kind == documentBaseKind {
				location := ""
				if keys := p.expression.Keys(); len(keys) > 0 {
					location = keys[0]
				}
				ev.noteDocumentBase(p.expression.Name, location)
			}
		}
	}
}

// DocumentBaseBand is the confidence of a link through a document base:
// the evidence band of the inferred row BU-1 under BU-V1, with the number
// of adjudicated links (none yet).
func DocumentBaseBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "BU-1", Set: AssumeDocumentBase, Adjudicated: documentBaseAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// documentBaseAdjudicated counts the adjudicated BU-1 links (all correct);
// it changes only with an adjudication of real links.
const documentBaseAdjudicated = 0

// documentBaseLinks marks the linked alternatives of a call whose
// unresolved base is a document base this evaluation read: each carries
// BU-V1 in its assumes, the call too, and an edge reached only through
// such alternatives takes the evidence band's confidence.
func documentBaseLinks(attrs map[string]any, ev *evaluation, edges []contract.Edge) []contract.Edge {
	if ev == nil || len(ev.documentBases) == 0 {
		return edges
	}
	paths, _ := attrs["paths"].([]map[string]any)
	through, locations := map[string]bool{}, map[string]bool{}
	plain := map[string]bool{}
	marked := false
	for _, p := range paths {
		if p["status"] != "linked" {
			continue
		}
		base, expression := attrs["base"], attrs["base_expression"]
		if b, ok := p["base"]; ok {
			base = b
		}
		if e, ok := p["base_expression"]; ok {
			expression = e
		}
		name, _ := expression.(string)
		targets, _ := p["candidates"].([]string)
		if base != "unresolved" || len(ev.documentBases[name]) == 0 {
			for _, t := range targets {
				plain[t] = true
			}
			continue
		}
		list, _ := p["assumes"].([]string)
		if !slices.Contains(list, AssumeDocumentBase) {
			p["assumes"] = append(append([]string(nil), list...), AssumeDocumentBase)
		}
		for _, t := range targets {
			through[t] = true
		}
		for location := range ev.documentBases[name] {
			locations[location] = true
		}
		marked = true
	}
	if !marked {
		return edges
	}
	list, _ := attrs["assumes"].([]string)
	if !slices.Contains(list, AssumeDocumentBase) {
		attrs["assumes"] = append(append([]string(nil), list...), AssumeDocumentBase)
	}
	// The modules whose base the text names (DocumentBaseText).
	var named []string
	for location := range locations {
		if location != "" {
			named = append(named, location)
		}
	}
	sort.Strings(named)
	attrs["document_base"] = named
	band := DocumentBaseBand()
	for i := range edges {
		if through[edges[i].Target] && !plain[edges[i].Target] && edges[i].Confidence > band {
			edges[i].Confidence = band
		}
	}
	return edges
}

// location is the file:line of a byte offset of a retained source.
func (r *resolver) location(file string, offset int) string {
	src := r.sources[file]
	if offset < 0 || offset > len(src) {
		return file
	}
	return fmt.Sprintf("%s:%d", file, strings.Count(string(src[:offset]), "\n")+1)
}
