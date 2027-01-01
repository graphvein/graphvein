package server

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/angularjs"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/electron"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/frameworkname"
)

// reason explains why a call is not (fully) linked. Reasons are derived
// from stored attributes only: the index stores no reason text, and no text
// here claims more than the attribute it reads (ADR 0042). Detail is the
// stored source spelling the reason refers to, or nil.
type reason struct {
	Code   string  `json:"code"`
	Text   string  `json:"text"`
	Detail *string `json:"detail"`
}

func newReason(code, text string, detail *string) reason {
	return reason{Code: code, Text: text, Detail: detail}
}

func strPtr(s string) *string { return &s }

// pageCallReason explains an unplaced AngularJS call (row SI-P1 of the
// outbound contract): the page's server is not proven, its code can change
// the request, or the server's routing is not read.
func pageCallReason(n contract.Node) (reason, bool) {
	why := stringAttr(n, "unplaced_reason")
	if why == nil || n.Attributes["library"] != angularjs.Library {
		return reason{}, false
	}
	detail := stringAttr(n, "page_note")
	if identity, _ := n.Attributes["service_identity"].(map[string]any); detail == nil {
		if form, ok := identity["gateway_form"].(string); ok {
			detail = &form
		}
	}
	return newReason("page_call_unplaced", "The service this page call reaches is not proven: "+notPlaced(*why), detail), true
}

// callReasons derives the ordered reasons of one call node; the first is
// the primary reason. hasEdges reports whether the call has a stored call
// edge. A call whose status is exactly "linked" has no reasons.
func callReasons(t transport, n contract.Node, hasEdges bool) []reason {
	status := statusOf(n)
	if r, ok := pageCallReason(n); ok {
		return []reason{r}
	}
	if !t.Known[status] {
		return []reason{newReason("status_unknown", fmt.Sprintf("Status %q is not known to this Graphvein version", status), strPtr(status))}
	}
	if status == "linked" {
		return append(append(append(originAssumed(n), prefixAssumed(n)...), wrapperAssumed(n)...), append(versionedDocsAssumed(n), serviceAssumed(n)...)...)
	}
	var out []reason
	if t.Name == httpTransport.Name {
		out = clientReasons(n, status)
	} else if t.Name == rpcTransport.Name {
		out = procedureReasons(n, status)
	} else {
		out = invokeReasons(n, status)
	}
	if hasEdges {
		out = append(out, newReason("alternative_linked", fmt.Sprintf("A stored link exists although the status is %q", status), nil))
		out = append(out, prefixAssumed(n)...)
	}
	if len(out) == 0 {
		out = append(out, newReason("status", fmt.Sprintf("Status is %q", status), strPtr(status)))
	}
	out = append(out, wrapperAssumed(n)...)
	if hasEdges {
		out = append(out, append(versionedDocsAssumed(n), serviceAssumed(n)...)...)
	}
	return out
}

// wrapperAssumed is the reason of a call through a user-declared wrapper
// (ADR 0097, row UD-L1): "Assumption: <text naming the declaration>",
// detail user_declared_wrapper. The call exists only because of the
// declaration, so it says so whatever its status.
func wrapperAssumed(n contract.Node) []reason {
	text := clients.DeclaredWrapperText(n.Attributes)
	if text == "" {
		return nil
	}
	return []reason{newReason("wrapper_assumed", "Assumption: "+text, strPtr(clients.AssumeUserDeclaredWrapper))}
}

// serviceAssumed are the reasons of a call linked by what graphvein.yaml
// says about a service (services.folders, rows SI-D5 and SI-D3): its address
// or the folder of its code.
func serviceAssumed(n contract.Node) []reason {
	var out []reason
	seen := map[string]bool{}
	for _, m := range append([]map[string]any{n.Attributes}, objects(n.Attributes["paths"])...) {
		for _, a := range clients.DeclaredServiceTexts(m) {
			if !seen[a.Text] {
				seen[a.Text] = true
				out = append(out, newReason("service_assumed", "Assumption: "+a.Text, strPtr(a.ID)))
			}
		}
	}
	return out
}

// versionedDocsAssumed is the reason of a linked call in a versioned
// documentation copy (T096 D, row VD-L1): "Assumption: <text naming the
// copy>", detail versioned_docs. It is a link assumption, so it is shown
// only where a stored link exists.
func versionedDocsAssumed(n contract.Node) []reason {
	text := clients.VersionedDocsText(n.Attributes)
	if text == "" {
		return nil
	}
	return []reason{newReason("versioned_docs_assumed", "Assumption: "+text, strPtr(clients.AssumeVersionedDocs))}
}

// originAssumed is the one reason a linked call can carry (T034 follow-up):
// each stored origin assumption of its linked alternatives, "Origin
// <origin> assumed to be this repository's server", detail the stored text.
func originAssumed(n contract.Node) []reason {
	out := []reason{}
	list, _ := n.Attributes["origin_assumptions"].([]any)
	if typed, ok := n.Attributes["origin_assumptions"].([]string); ok {
		for _, s := range typed {
			list = append(list, s)
		}
	}
	for _, v := range list {
		if text, ok := v.(string); ok && text != "" {
			out = append(out, newReason("origin_assumed", "Assumption: "+text, nil))
		}
	}
	return out
}

// linkAssumptions is the assumptions a stored calls_route link from call
// to route rests on, with their places (clients.PlacedLinkAssumptions), nil when there is none, so
// a view's omitempty field stays absent.
func linkAssumptions(call contract.Node, route string) []clients.LinkAssumption {
	list := clients.PlacedLinkAssumptions(call.Attributes, route)
	if len(list) == 0 {
		return nil
	}
	return list
}

// prefixAssumed lists the assumptions a link of the unknown-prefix tier
// rests on (T033, rows UP-19, UP-V1, UP-V2 of
// docs/contract/claims/unknown-prefix-paths.md): one reason per stored
// UP-V id in the call's assumes, "Assumption: <text>", detail the id. A
// path assumption of the matched route path entry (GR-V5, RO-V1,
// RO-V2) is the reason path_assumed, worded the same way. Other ids
// (NX-V1, ...) are not shown here.
func prefixAssumed(n contract.Node) []reason {
	var ids []string
	switch list := n.Attributes["assumes"].(type) {
	case []any:
		for _, v := range list {
			if id, ok := v.(string); ok {
				ids = append(ids, id)
			}
		}
	case []string:
		ids = list
	}
	var out []reason
	for _, id := range ids {
		if text, ok := clients.UnknownPrefixAssumptions[id]; ok {
			if own := clients.SamePrefixText(n.Attributes); id == clients.AssumeSamePrefix && own != "" {
				text = own
			}
			out = append(out, newReason("prefix_assumed", "Assumption: "+text, strPtr(id)))
		} else if clients.PathAssumption(id) {
			out = append(out, newReason("path_assumed", "Assumption: "+clients.AssumptionText(id), strPtr(id)))
		}
	}
	return out
}

// clientReasons applies the client_call table of docs/cli/serve.md.
func clientReasons(n contract.Node, status string) []reason {
	out := []reason{}
	attrs := n.Attributes
	paths := objects(attrs["paths"])
	method := stringAttr(n, "method")
	if status == "wrapper" {
		out = append(out, newReason("wrapper_inner", "This request is inside a helper function; each call of the helper is listed on its own", nil))
	}
	if status == "generated" {
		// Committed bundler output (ADR 0085): the stored marker row.
		out = append(out, newReason("generated_output", "Committed bundler output; its calls are not linked (clients.link_generated_output in graphvein.yaml links them)", stringAttr(n, "generated_output")))
	}
	if status == "external" {
		// Rows SI-E1, SI-E2 of outbound-http.md.
		host := stringAttr(n, "external_host")
		for _, p := range paths {
			if h, ok := p["external_host"].(string); ok && host == nil {
				host = &h
			}
		}
		out = append(out, newReason("external_host", "The call goes to a host outside this repository: there is no endpoint here to link it to", host))
	}
	if status == "unplaced" {
		text, why := "The service the call goes to is not known", unplacedOf(n).reason
		if why == "" {
			out = append(out, newReason("service_not_known", text, nil))
		} else {
			out = append(out, newReason("service_not_known", text+": "+notPlaced(why), &why))
		}
	}
	possible := false
	for _, p := range paths {
		if text := clients.PossibleOf(p).Text(); text != "" && p["status"] == "unmatched" && !possible {
			possible = true
			out = append(out, newReason("possible_route_"+clients.PossibleOf(p).Unread, text, templateOf(p)))
		}
	}
	if p := firstPathWithStatus(paths, "unmatched"); p != nil && !possible {
		var detail *string
		if tmpl, ok := p["template"].(string); ok {
			d := tmpl
			if method != nil {
				d = *method + " " + tmpl
			}
			detail = &d
		}
		out = append(out, newReason("no_matching_route", "No route matches this method and path", detail))
	}
	if p := firstPathWithStatus(paths, "ambiguous"); p != nil {
		count, exact := candidateTie(p)
		text := fmt.Sprintf("%d routes match equally", count)
		if !exact {
			text = fmt.Sprintf("At least %d routes match equally", count)
		}
		out = append(out, newReason("ambiguous", text, templateOf(p)))
	}
	if p := firstPathWithStatus(paths, "test_only"); p != nil {
		out = append(out, newReason("test_only_target", "Only test-scope routes match", templateOf(p)))
	}
	nullTemplates := 0
	for _, p := range paths {
		if _, ok := p["template"].(string); !ok {
			nullTemplates++
		}
	}
	switch {
	case len(paths) > 0 && nullTemplates == len(paths):
		out = append(out, newReason("url_unevaluated", "Graphvein can't read this URL from the code", stringAttr(n, "url_expression")))
	case nullTemplates > 0:
		out = append(out, newReason("some_alternatives_unevaluated", "Graphvein can't read some of the URLs this call can use", stringAttr(n, "url_expression")))
	}
	if method == nil {
		out = append(out, newReason("method_unknown", "Graphvein can't read the HTTP method from the code", stringAttr(n, "method_expression")))
	}
	if attrs["base"] == "unresolved" && status != "external" && !possible {
		if expr := stringAttr(n, "base_expression"); expr != nil && *expr != "" {
			out = append(out, newReason("base_unresolved", "Graphvein can't read the start of this URL", expr))
		}
	}
	if attrs["library"] == "orval" {
		for _, p := range paths {
			if _, ok := p["template"].(string); !ok && p["resolution"] == "generated" {
				out = append(out, newReason("generated_unproven", "Generated client; its transport is not proven", stringAttr(n, "operation")))
				break
			}
		}
	}
	return out
}

// possibleRoutesOf are the routes that the first reason of a call with the
// status possible_route counts, with their names; nil for any other call.
func possibleRoutesOf(n contract.Node) []clients.PossibleRoute {
	if statusOf(n) != clients.StatusPossible {
		return nil
	}
	for _, p := range objects(n.Attributes["paths"]) {
		if list := clients.PossibleOf(p).Routes; p["status"] == "unmatched" && len(list) > 0 {
			return list
		}
	}
	return nil
}

// procedureTexts are one sentence per rpc_call status (ADR 0104); %s is
// the call's framework.
var procedureTexts = map[string]string{
	rpc.StatusUnmatched:      "The server definition this client uses has no procedure with this path",
	rpc.StatusTypeMismatch:   "The procedure with this path has another type than the call",
	rpc.StatusServerUnproven: "Graphvein did not read the part of the server definition this path leads to",
	rpc.StatusClientUnproven: "Graphvein did not find the server definition this %s client uses",
	rpc.StatusDynamic:        "The path of this call is computed when the code runs",
}

// procedureReasons applies the rpc_call statuses; the detail is the call's
// path, and for another type the two types.
func procedureReasons(n contract.Node, status string) []reason {
	text, ok := procedureTexts[status]
	if !ok {
		return []reason{}
	}
	framework, _ := n.Attributes["framework"].(string)
	text = strings.ReplaceAll(text, "%s", frameworkname.Of(framework))
	detail := stringAttr(n, "path")
	if status == rpc.StatusTypeMismatch {
		wants, has := stringAttr(n, "procedure_type"), stringAttr(n, "declared_type")
		if wants != nil && has != nil {
			detail = strPtr(fmt.Sprintf("the call runs a %s, the procedure is a %s", *wants, *has))
		}
	}
	return []reason{newReason("procedure_"+status, text, detail)}
}

// invokeTexts are one sentence per ipc_call status, from
// docs/extract/tauri-commands.md "Matching and statuses".
var invokeTexts = map[string]string{
	"registry_unproven": "A command registry in this repository is not proven; it could be the one that receives this call",
	"acl_possible":      "The app may restrict commands with permissions; whether this call is allowed is not proven",
	"ambiguous":         "More than one Tauri app could receive this call",
	"shadow_possible":   "An unresolved registry entry before the match could take this name",
	"unknown_command":   "No resolved command has this name, but an unresolved registry entry might",
	"test_only":         "Only test-scope or test-only commands have this name",
	"unmatched":         "No registered command has this name",
	"plugin":            "Plugin command; plugin commands are not linked",
	"global_unlinked":   "Calls through the window.__TAURI__ globals are not linked",
}

// channelTexts are one sentence per status of an Electron message, from
// docs/extract/electron-ipc.md "Records".
var channelTexts = map[string]string{
	"wrapper":          "This function takes the channel as a parameter; the calls that give it are listed as calls",
	"dynamic":          "The channel is built when the code runs",
	"ambiguous":        "Several handlers of this app have this channel",
	"unmatched":        "Graphvein found no handler for this channel",
	"test_only":        "Only test code handles this channel",
	"handler_unread":   "A handler may be registered in code that Graphvein can't follow",
	"other_method":     "The channel is handled for the other way to send: ipcMain.handle answers invoke, ipcMain.on answers send",
	"page_handler":     "The handler of this channel answers one page only, and Graphvein did not read which page sends this message",
	"bridge_unread":    "Graphvein did not read which message this function of the preload script sends",
	"several_channels": "This function of the preload script sends to several channels",
	"not_let_through":  "The preload script doesn't let this channel through",
	"app_unknown":      "Graphvein can't tell which Electron app runs this file",
}

// channelReasons applies the statuses of an Electron message; the detail is
// the channel, or the channels a function sends to.
func channelReasons(n contract.Node, status string) []reason {
	text, ok := channelTexts[status]
	if !ok {
		return []reason{}
	}
	if status == "ambiguous" && n.Attributes["method"] != "invoke" && oneFile(stringList(n.Attributes["candidates"])) {
		text = "This app has several listeners for this channel in one file, and only one of them is added"
	} else if status == "ambiguous" && n.Attributes["direction"] == "to_window" {
		text = "Several files of this app listen to this channel"
	} else if (status == "unmatched" || status == "handler_unread") && n.Attributes["direction"] == "to_window" {
		text = strings.NewReplacer("no handler", "no listener", "A handler may be registered", "A listener may be added").Replace(text)
	}
	at, preload := stringAttr(n, "condition_at"), stringAttr(n, "preload")
	inPreload := at != nil && preload != nil && strings.HasPrefix(*at, *preload+":")
	switch {
	case status == "not_let_through" && !inPreload:
		text = "A condition on the way doesn't let this channel through"
	case status == "bridge_unread" && inPreload:
		text = "The preload script has a condition for this channel that Graphvein did not read"
	case status == "bridge_unread" && at != nil:
		text = "A condition on the way may not let this channel through"
	}
	if status == "handler_unread" {
		at = stringAttr(n, "unread_at")
	}
	if at != nil && status == "handler_unread" {
		// "A handler may be registered at src/bus.ts:12, which ..."
		text = strings.Replace(text, "in code that", "at "+*at+", which", 1)
	} else if at != nil && (status == "not_let_through" || status == "bridge_unread") {
		text += " (" + *at + ")"
	}
	detail := stringAttr(n, "command")
	if list := stringList(n.Attributes["channels"]); len(list) > 0 {
		detail = strPtr(strings.Join(list, ", "))
	}
	for _, alt := range objects(n.Attributes["alternatives"]) {
		if s, ok := alt["command"].(string); ok && detail == nil && alt["status"] == status {
			detail = &s
		}
	}
	return []reason{newReason("channel_"+status, text, detail)}
}

// oneFile reports records of one file, by their identities.
func oneFile(identities []string) bool {
	first := ""
	for _, id := range identities {
		file, _, _ := strings.Cut(id, "#")
		if first == "" {
			first = file
		} else if file != first {
			return false
		}
	}
	return len(identities) > 1
}

// invokeReasons applies the ipc_call list of docs/cli/serve.md.
func invokeReasons(n contract.Node, status string) []reason {
	if n.Attributes["framework"] == electron.Framework {
		return channelReasons(n, status)
	}
	out := []reason{}
	attrs := n.Attributes
	if status == "wrapper" {
		out = append(out, newReason("wrapper_inner", "Inner invoke of a wrapper; the wrapper's call sites are listed as calls", nil))
	}
	unevaluated := stringAttr(n, "command") == nil && status == "dynamic"
	for _, alt := range objects(attrs["alternatives"]) {
		if _, ok := alt["command"].(string); !ok {
			unevaluated = true
		}
	}
	if unevaluated {
		detail := strings.TrimPrefix(n.Name, "INVOKE ")
		out = append(out, newReason("command_unevaluated", "Command name is not evaluated statically", &detail))
	}
	if attrs["form"] == "global" {
		out = append(out, newReason("global_form", "Called through a window.__TAURI__ global, not an imported invoke", nil))
	}
	if text, ok := invokeTexts[status]; ok {
		var detail *string
		switch status {
		case "plugin":
			parts := []string{}
			for _, key := range []string{"plugin", "plugin_command"} {
				if s := stringAttr(n, key); s != nil {
					parts = append(parts, *s)
				}
			}
			if len(parts) > 0 {
				detail = strPtr(strings.Join(parts, "|"))
			}
		case "unmatched":
			detail = stringAttr(n, "command")
			// A conditional call keeps command null; name the alternative
			// that matched no command instead.
			for _, alt := range objects(attrs["alternatives"]) {
				if s, ok := alt["command"].(string); ok && detail == nil && alt["status"] == "unmatched" {
					detail = &s
				}
			}
		}
		out = append(out, newReason(status, text, detail))
	}
	return out
}

func firstPathWithStatus(paths []map[string]any, status string) map[string]any {
	for _, p := range paths {
		if p["status"] == status {
			return p
		}
	}
	return nil
}

func templateOf(p map[string]any) *string {
	if s, ok := p["template"].(string); ok {
		return &s
	}
	return nil
}

// maxCandidates is the cap on a recorded candidate list: the HTTP and Tauri
// extractors keep at most ten candidates (internal/extract/clients,
// internal/extract/tauri).
const maxCandidates = 10

// candidateTie is the size of a path entry's tie and whether that size is
// exact. The extractor stores candidate_count for ties of two or more (zero
// for one candidate), and the list may be cut at maxCandidates. Without a
// stored count the listed candidates are all that is known: exact below the
// cap, a lower bound at it, so a capped list is never presented as the tie.
func candidateTie(p map[string]any) (count int, exact bool) {
	listed := len(stringList(p["candidates"]))
	stored, ok := 0, false
	switch v := p["candidate_count"].(type) {
	case json.Number: // the store decodes numbers with UseNumber
		if i, err := v.Int64(); err == nil && i >= 0 {
			stored, ok = int(i), true
		}
	case float64:
		if v >= 0 && v == float64(int(v)) {
			stored, ok = int(v), true
		}
	}
	if ok && (stored >= listed || stored == 0 && listed == 1) {
		return max(stored, listed), true
	}
	return listed, listed < maxCandidates
}
