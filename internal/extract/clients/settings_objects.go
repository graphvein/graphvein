package clients

import (
	"regexp"
	"slices"
	"strings"
)

// Settings objects (rows ES-1 to ES-3 and ES-D of docs/extract/clients.md):
// an address in front of a path that the code reads from an object of settings,
// not from the environment itself. The member is read as the variable behind
// it (ES-1), or as a setting whose value is not known (ES-2).

// SettingsObjectRows are the rows in table order; ES-D is the default.
var SettingsObjectRows = []string{"ES-1", "ES-2", "ES-3", "ES-D"}

var settingsObjectHook func(row string)

// SetSettingsObjectHook installs (or, with nil, removes) the hook every branch
// reports its row to. Tests only; linking is single-threaded.
func SetSettingsObjectHook(hook func(row string)) { settingsObjectHook = hook }

func settingsTag(row string) {
	if settingsObjectHook != nil {
		settingsObjectHook(row)
	}
}

// createEnvModules are the packages whose createEnv checks variables and gives
// them back under their names (@t3-oss/env-core 0.13.0 and the two built on it).
var createEnvModules = map[string]bool{"@t3-oss/env-core": true, "@t3-oss/env-nextjs": true, "@t3-oss/env-nuxt": true}

// maxSettingSteps bounds the names between a read and its object.
const maxSettingSteps = 6

// settingForm is what e reads when it is a member of a settings object, or a
// name taken out of one: an environment member (ES-1), or a setting of the page
// (ES-2). at is where the variable is read.
func (ev *evaluation) settingForm(c evaluationContext, e expr, step int) (out expr, at evaluationContext, ok bool) {
	if step > maxSettingSteps {
		return expr{}, c, false
	}
	switch e.Kind {
	case "identifier":
		b, scope, found, _ := ev.binding(c, e.Name)
		if !found || b.Module != "" || b.Evaluation != nil {
			return expr{}, c, false
		}
		// Row ES-3: const { API } = env, or = window.config.
		p, isPattern := patternOf(b)
		if !isPattern || p.Key == "" || p.Rest || p.Default != nil {
			return expr{}, c, false
		}
		source := p.Source
		out, at, ok = ev.settingForm(evaluationContext{file: c.file, scope: scope}, expr{Kind: "member_expression", Name: p.Key, Object: &source, Offset: e.Offset}, step+1)
		if ok {
			settingsTag("ES-3")
		}
		return out, at, ok
	case "member_expression":
		if e.Object == nil || envMember(e) {
			return expr{}, c, false
		}
		if text, ok := ev.pageSetting(c, e); ok {
			settingsTag("ES-2")
			return expr{Kind: pageSettingKind, Name: e.Name, Text: text, Offset: e.Offset}, c, true
		}
		if e.Object.Kind == "identifier" {
			return ev.createdEnv(c, e, false)
		}
	}
	return expr{}, c, false
}

// withSettings is e with the operands of a fallback chain (`env.API ?? ""`)
// that settings objects hold replaced by what they read.
func (ev *evaluation) withSettings(c evaluationContext, e expr) expr {
	if e.Kind != "binary_expression" || e.Operator() != "??" && e.Operator() != "||" || len(e.Parts()) != 2 {
		return e
	}
	parts := slices.Clone(e.Parts())
	text, changed := e.Text, false
	for i, p := range parts {
		next := ev.withSettings(c, p)
		if form, _, ok := ev.settingForm(c, p, 0); ok {
			next = form
		}
		if next.Kind != p.Kind || next.Text != p.Text {
			if p.Text != "" && text != "" {
				text = strings.Replace(text, p.Text, next.Text, 1)
			}
			parts[i], changed = next, true
		}
	}
	if !changed {
		return e
	}
	out := expr{Kind: e.Kind, Name: e.Name, Text: text, Offset: e.Offset}
	out.SetOperator(e.Operator())
	out.SetParts(parts)
	return out
}

func settingWords(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

// pageSettingKind is a member of an object that the page puts into `window`.
const pageSettingKind = "page_setting"

// windowObjects are the properties of `window` that the browser defines and
// that have members a page reads: none of them holds a program's settings.
var windowObjects = settingWords(`location document navigator history parent top opener self window frames screen
	localStorage sessionStorage performance crypto caches indexedDB customElements console external
	visualViewport event name origin status length closed frameElement speechSynthesis chrome
	Intl JSON Math Object Array String Number Date Promise Reflect URL URLSearchParams`)

// settingWord is a setting written straight onto `window`: API_URL, __BASE__.
var settingWord = regexp.MustCompile(`^_{0,2}[A-Z][A-Z0-9]*(?:_+[A-Z0-9]+)*_{0,2}$`)

// pageSetting is row ES-2: window.<object>.<name>, or window.<NAME>.
func (ev *evaluation) pageSetting(c evaluationContext, e expr) (string, bool) {
	names, root := memberPath(e)
	if root.Kind != "identifier" || root.Name != "window" && root.Name != "globalThis" || slices.Contains(names, "") {
		return "", false
	}
	if _, _, bound, _ := ev.binding(c, root.Name); bound || windowObjects[names[0]] || len(names) > 4 {
		return "", false
	}
	if len(names) == 1 && !settingWord.MatchString(names[0]) {
		return "", false
	}
	return root.Name + "." + strings.Join(names, "."), true
}

// createdEnv is row ES-1: a member of the const that createEnv returns. Next.js
// evaluates its configuration by itself, so a write in another module (a test)
// does not reach the value the configuration takes; one of its own does.
func (ev *evaluation) createdEnv(c evaluationContext, e expr, configuration bool) (expr, evaluationContext, bool) {
	none := func() (expr, evaluationContext, bool) { return expr{}, c, false }
	b, scope, ok, _ := ev.binding(c, e.Object.Name)
	at := evaluationContext{file: c.file, scope: scope}
	name := e.Object.Name
	ownWrite := b.MemberWritten
	if ok && b.Module != "" {
		target := ev.r.modules.ImportBinding(c.file, b.Module, b.Export, "")
		at, b, ok = ev.imported(target)
		name = target.Name
	}
	if !ok || b.Evaluation == nil || at.scope != 0 {
		return none()
	}
	v := b.Evaluation
	if !v.Constant || v.Mutated || v.Value.Kind != "call_expression" || v.Value.Object == nil || v.Value.Object.Kind != "identifier" || len(v.Value.Args) != 1 || v.Value.Args[0].Kind != "object" {
		return none()
	}
	made, _, ok, _ := ev.binding(at, v.Value.Object.Name)
	if !ok || !createEnvModules[made.Module] || made.Export != "createEnv" {
		return none()
	}
	options := v.Value.Args[0]
	if options.Spread() || options.Invalid() || configuration && ownWrite || !configuration && ev.r.writtenByImporter(at.file, name) {
		settingsTag("ES-D")
		return none()
	}
	fallback, ok := schemaDefault(ev, at, options, e.Name)
	if !ok {
		settingsTag("ES-D")
		return none()
	}
	variable, ok := runtimeVariable(made.Module, options, e.Name)
	if !ok {
		settingsTag("ES-D")
		return none()
	}
	settingsTag("ES-1")
	if fallback == nil {
		return variable, at, true
	}
	out := expr{Kind: "binary_expression", Text: variable.Text + " ?? " + `"` + fallback.Name + `"`, Offset: e.Offset}
	out.SetOperator("??")
	out.SetParts([]expr{variable, *fallback})
	return out, at, true
}

// runtimeVariable is the environment member behind the variable name of a
// createEnv call.
func runtimeVariable(module string, options expr, name string) (expr, bool) {
	environment := func(root string) expr {
		return expr{Kind: "member_expression", Name: name, Text: root + "." + name, Object: &expr{Kind: "member_expression", Name: "env", Text: root, Object: &expr{Kind: "identifier", Name: "process", Text: "process"}}}
	}
	for _, key := range []string{"runtimeEnv", "runtimeEnvStrict", "experimental__runtimeEnv"} {
		values, ok := options.Properties()[key]
		if !ok {
			continue
		}
		if values.Kind == "object" {
			v, written := values.Properties()[name]
			switch {
			case written && envMember(v):
				root := "process.env"
				if v.Object.Object != nil && v.Object.Object.Kind == "meta_property" {
					root = "import.meta.env"
				}
				out := v
				out.Text = root + "." + v.Name
				return out, true
			case !written && key == "experimental__runtimeEnv" && !values.Spread() && options.Properties()["server"].Properties()[name].Kind != "":
				// The package reads the server's variables itself.
				return environment("process.env"), true
			}
			return expr{}, false
		}
		if values.Kind == "member_expression" && values.Name == "env" && values.Object != nil {
			switch {
			case values.Object.Kind == "identifier" && values.Object.Name == "process":
				return environment("process.env"), true
			case values.Object.Kind == "meta_property":
				return environment("import.meta.env"), true
			}
		}
		return expr{}, false
	}
	if module == "@t3-oss/env-nuxt" {
		return environment("process.env"), true
	}
	return expr{}, false
}

// keepingChecks are the methods of a zod text schema that change nothing of a
// value they accept.
var keepingChecks = settingWords("string url optional nullable nullish min max length nonempty startsWith endsWith includes regex enum literal describe refine")

// schemaDefault reads the schema of a variable: the value is the variable's own
// (nil), or a written text when the variable is not set. ok is false for a
// variable without a schema and for one whose schema may change the value.
func schemaDefault(ev *evaluation, c evaluationContext, options expr, name string) (fallback *expr, ok bool) {
	var schema expr
	for _, part := range []string{"server", "client", "shared"} {
		if s, found := options.Properties()[part].Properties()[name]; found {
			schema = s
		}
	}
	if schema.Kind == "" {
		return nil, false
	}
	for e := schema; ; e = *e.Object.Object {
		if e.Kind == "identifier" {
			b, _, found, _ := ev.binding(c, e.Name)
			return fallback, found && (b.Module == "zod" || strings.HasPrefix(b.Module, "zod/"))
		}
		if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Object == nil {
			return nil, false
		}
		switch method := e.Object.Name; {
		case method == "default" && len(e.Args) == 1 && e.Args[0].Kind == "literal" && fallback == nil:
			text := e.Args[0]
			fallback = &text
		case !keepingChecks[method]:
			return nil, false
		}
	}
}
