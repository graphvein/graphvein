package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/server"
)

// This file holds the compact detail of overview and unresolved (row
// MC-57). An answer of either is at most about 15,000 characters: rows are
// one short object each, a page holds what fits, and what is left out is
// named with how to get it. Freshness, bounds, assumptions and unknowns stay.

// Sizes of the parts of a compact answer, in characters of JSON.
const (
	shortRows       = 9000
	shortComponents = 5000
	shortLinks      = 3000
	shortHosts      = 500
	// shortUnknowns is the default unknowns_limit of a compact overview.
	shortUnknowns = 3
)

const fullHow = "call this tool with detail full"

func jsonSize(v any) int {
	raw, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	return len(raw)
}

// fitting is how many of n items from offset fit in size characters, at
// least one.
func fitting(items []any, offset, n, size int) int {
	fits := 0
	for i := offset; i < len(items) && fits < n; i++ {
		if size -= jsonSize(items[i]) + 1; size < 0 && fits > 0 {
			break
		}
		fits++
	}
	return max(fits, 1)
}

// place is "file:line", which every tool takes as a target.
func place(m map[string]any) string {
	at := str(m["file"])
	if l := str(m["line"]); l != "" && at != "" {
		at += ":" + l
	}
	return at
}

// clip cuts a text of the code at n runes.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// shortCall is one unlinked call: where it is, in which function, what it
// requests, its status and why it has no link.
func shortCall(e *Envelope, raw any) map[string]any {
	m, _ := raw.(map[string]any)
	node, _ := m["node"].(map[string]any)
	attrs, _ := node["attributes"].(map[string]any)
	span, _ := node["span"].(map[string]any)
	status := str(attrs["status"])
	out := map[string]any{"entry": "unlinked_call", "at": place(map[string]any{"file": node["file"], "line": span["start_line"]}), "call": clip(str(node["name"]), 120), "status": status}
	if owner, _ := m["owner"].(map[string]any); owner != nil {
		out["in"] = orDefault(str(owner["qualified_name"]), str(owner["name"]))
	}
	if st := str(node["file_state"]); st != "" && st != "unchanged" {
		out["file_state"] = st
		e.fileState(str(node["file"]), st)
	}
	var paths []any
	reason := str(attrs["unplaced_reason"])
	candidates := 0
	for _, p := range listOf(attrs["paths"]) {
		pm, _ := p.(map[string]any)
		if t := str(pm["template"]); t != "" {
			paths = append(paths, clip(str(pm["origin"])+t, 120))
		}
		if reason == "" {
			reason = str(pm["unplaced_reason"])
		}
		c, _ := asInt(pm["candidate_count"])
		candidates = max(candidates, c, len(listOf(pm["candidates"])))
	}
	if len(paths) > 0 {
		out["paths"] = distinctAny(paths)[:min(len(distinctAny(paths)), 3)]
	}
	if candidates > 0 {
		out["candidates"] = candidates
	}
	switch why := shortReasons(m, attrs, status); {
	case reason != "":
		out["why"] = server.NotPlacedText(reason)
	case why != "":
		out["why"] = why
	}
	assumed := callAssumptions(attrs)
	if ids := sortedKeys(assumed); len(ids) > 0 {
		out["assumes"] = ids
		for _, id := range ids {
			if assumed[id] == "" {
				e.assume(id, "MC-26")
				continue
			}
			e.addAssumption(Assumption{ID: id, Text: assumed[id], Row: "MC-26"})
		}
	}
	if texts := originAssumptions(attrs, ""); len(texts) > 0 {
		e.originAssumed(texts, "MC-26")
	}
	e.omitHow("other facts of a call (identity, library, expressions, candidates, every path)", fullHow+"; at is a target every tool takes")
	return out
}

// callAssumptions are the ids of the assumptions a call's status rests on,
// each with its filled text where the index holds one.
func callAssumptions(attrs map[string]any) map[string]string {
	out := map[string]string{}
	read := func(m map[string]any) {
		for _, id := range listOf(m["assumes"]) {
			if out[str(id)] == "" {
				out[str(id)] = ""
			}
		}
		si, _ := m["service_identity"].(map[string]any)
		texts, _ := si["assumption_texts"].(map[string]any)
		for i, id := range listOf(si["assumes"]) {
			text := str(texts[str(id)])
			if list := listOf(si["assumption_texts"]); text == "" && i < len(list) {
				text = str(list[i])
			}
			if text != "" || out[str(id)] == "" {
				out[str(id)] = text
			}
		}
	}
	read(attrs)
	for _, p := range listOf(attrs["paths"]) {
		pm, _ := p.(map[string]any)
		read(pm)
	}
	return out
}

// shortReasons are the view's reasons in its own words, without those the
// status says already.
func shortReasons(m, attrs map[string]any, status string) string {
	var out []string
	for _, r := range listOf(m["reasons"]) {
		rm, _ := r.(map[string]any)
		text := str(rm["text"])
		if (str(rm["code"]) == "external_host" || str(rm["code"]) == "service_not_known") && legend["call_status"][status] != "" || text == "" || contains(out, text) {
			continue
		}
		out = append(out, text)
	}
	return clip(strings.Join(out, "; "), 250)
}

// shortEndpoint is one endpoint without a stored caller: the name the
// endpoint tool takes, its place, and the verdict or the exception to it.
func shortEndpoint(e *Envelope, row, entry map[string]any) map[string]any {
	name := str(row["name"])
	if p := str(row["path"]); p != "" {
		name = strings.TrimSpace(str(row["method"]) + " " + p)
	} else if p := str(row["prefix_unknown"]); p != "" {
		name = strings.TrimSpace(str(row["method"]) + " " + p)
	}
	out := map[string]any{"entry": entry["entry"], "endpoint": name, "at": place(row), "claim": entry["claim"]}
	if v := uncalledVerdict(row); v != "" {
		out["uncalled"] = v
	}
	if f := listOf(entry["flags"]); len(f) > 0 {
		out["flags"] = f
	}
	if s := entry["service"]; s != nil {
		out["service"] = s
	}
	for k := range e.omitSet {
		if strings.HasPrefix(k, "endpoints_no_caller.") {
			delete(e.omitSet, k)
		}
	}
	e.omitHow("other facts of an endpoint (identity, other served paths, the calls that may reach it)", "call endpoint with it, or "+fullHow)
	return out
}

// shortLabels names the labels of the rows shown, and only those.
func shortLabels(e *Envelope, rows []any, offset, n int) {
	for k := range e.labelSet {
		if strings.HasPrefix(k, "flag:") || strings.HasPrefix(k, "uncalled:") || strings.HasPrefix(k, "call_status:") || k == "claim:no stored caller" {
			delete(e.labelSet, k)
		}
	}
	for _, r := range rows[min(offset, len(rows)):min(offset+n, len(rows))] {
		m, _ := r.(map[string]any)
		e.label("call_status", str(m["status"]))
		e.label("uncalled", str(m["uncalled"]))
		for _, f := range listOf(m["flags"]) {
			e.label("flag", str(f))
		}
		if m["claim"] != nil {
			e.label("claim", "no stored caller")
		}
	}
}

// shortOverview is the overview's summary and components in compact form.
func shortOverview(e *Envelope, full map[string]any, components []any) (map[string]any, []any) {
	tagRow("MC-57")
	out := map[string]any{}
	for _, k := range sortedKeys(full) {
		val := full[k]
		switch k {
		case "links":
			out[k] = shortLinkList(e, val)
		case "databases":
			var dbs []any
			for _, d := range listOf(val) {
				m, _ := d.(map[string]any)
				engine, _ := m["engine"].(map[string]any)
				dbs = append(dbs, map[string]any{"id": m["id"], "tool": m["tool"], "tables": m["tables"], "engine": engine["value"], "engine_state": engine["state"]})
			}
			out[k] = append([]any{}, dbs...)
		case "libraries":
			m, _ := val.(map[string]any)
			lib := map[string]any{}
			for lk, lv := range m {
				lib[lk] = lv
			}
			lib["components"] = len(listOf(m["components"]))
			out[k] = lib
		case "external_systems":
			out[k] = shortHostList(e, listOf(val))
		case "precision":
			out[k] = shortPrecision(val)
		case "schema":
			// Zeros and empty lists say that nothing was missed.
			m, _ := val.(map[string]any)
			out[k] = withoutEmpty(m)
		case "frameworks_not_read":
			// Its lists are unknowns of the answer.
			m, _ := val.(map[string]any)
			out[k] = map[string]any{"known": m["known"], "count": len(listOf(m["frameworks"]))}
		case "manifests", "notice", "documents", "hidden":
			if val != nil {
				out[k] = val
			}
		case "not_drawn":
		case "services":
			var list []any
			for _, x := range listOf(val) {
				m, _ := x.(map[string]any)
				list = append(list, map[string]any{"id": m["id"], "role": m["role"], "image": firstOf(m["images"])})
			}
			out[k] = list
		case "declared_dependencies":
			var list []any
			for _, x := range listOf(val) {
				m, _ := x.(map[string]any)
				list = append(list, str(m["source"])+" -> "+str(m["target"]))
			}
			out[k] = list
		default:
			out[k] = val
		}
	}
	var rows []any
	for _, c := range components {
		rows = append(rows, shortComponent(c))
	}
	shortOverviewUnknowns(e)
	// One line in the place of a line per field.
	for k := range e.omitSet {
		if strings.HasPrefix(k, "links.") || strings.HasPrefix(k, "precision.") || strings.HasPrefix(k, "databases.") || strings.HasPrefix(k, "components.") {
			delete(e.omitSet, k)
		}
	}
	e.omitHow("components' manifests and markers, links' security and protocol cells, databases' users, edges not drawn, the precision rules and counts that are 0", fullHow)
	for k := range e.labelSet {
		if strings.HasPrefix(k, "cell:") && k != "cell:unknown" {
			delete(e.labelSet, k)
		}
	}
	return out, rows
}

// withoutEmpty leaves out null, false, 0, "" and empty lists and objects.
func withoutEmpty(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		switch s := str(v); {
		case v == nil, s == "", s == "0", s == "false":
			continue
		}
		if l, ok := v.([]any); ok && len(l) == 0 {
			continue
		}
		if o, ok := v.(map[string]any); ok && len(o) == 0 {
			continue
		}
		out[k] = v
	}
	return out
}

// shortComponent is one component: what it is and its counts above 0.
func firstOf(v any) any {
	if l := listOf(v); len(l) > 0 {
		return l[0]
	}
	return nil
}

func shortComponent(c any) map[string]any {
	m, _ := c.(map[string]any)
	out := map[string]any{"id": m["id"]}
	if n := str(m["name"]); n != "" && n != str(m["id"]) {
		out["name"] = n
	}
	out["role"] = m["role"]
	if a := listOf(m["role_assumption_texts"]); len(a) > 0 {
		// The text is in the envelope's assumptions.
		out["role_inferred"] = true
	}
	if g, ok := m["gateway"].(map[string]any); ok {
		out["gateway"] = g["program"]
	}
	for _, k := range []string{"kinds", "frameworks", "ingress"} {
		if l := listOf(m[k]); len(l) > 0 {
			out[k] = l
		}
	}
	var inferred []any
	for _, raw := range listOf(m["inferred_kinds"]) {
		// The assumptions' texts are in the envelope.
		k, _ := raw.(map[string]any)
		inferred = append(inferred, map[string]any{"kind": k["kind"], "text": k["text"], "assumes": k["assumes"], "evidence": k["evidence"]})
	}
	if inferred != nil {
		out["inferred_kinds"] = inferred
	}
	if counts, ok := m["counts"].(map[string]any); ok {
		counts = withoutEmpty(counts)
		delete(counts, "manifests")
		out["counts"] = counts
	}
	if st := str(m["state"]); st != "read" {
		out["state"] = st
	}
	if h := str(m["hidden_by"]); h != "" {
		out["hidden_by"] = h
	}
	return out
}

// shortLinkList is the links by family, and the links themselves with the
// most used first: ends, count and weakest tier.
func shortLinkList(e *Envelope, val any) map[string]any {
	m, _ := val.(map[string]any)
	all := append([]any{}, listOf(m["links"])...)
	count := func(i int) int {
		l, _ := all[i].(map[string]any)
		n, _ := asInt(l["count"])
		return n
	}
	sort.SliceStable(all, func(i, j int) bool { return count(i) > count(j) })
	var links []any
	for _, l := range all {
		lm, _ := l.(map[string]any)
		row := map[string]any{"family": lm["family"], "from": lm["source"], "to": lm["target"], "count": lm["count"], "weakest": lm["weakest"]}
		for _, k := range []string{"repository", "assumptions", "assumes", "stale_reasons"} {
			if v := lm[k]; v != nil && (listOf(v) == nil || len(listOf(v)) > 0) {
				row[k] = v
			}
		}
		links = append(links, row)
	}
	out := map[string]any{"count": m["count"], "by_family": m["by_family"], "links": []any{}}
	if len(links) > 0 {
		n := fitting(links, 0, len(links), shortLinks)
		out["links"] = links[:n]
		if more := len(links) - n; more > 0 {
			out["more"] = more
			e.omitHow("summary.links.links past the first "+fmt.Sprint(n), "the links with the lowest counts: "+fullHow)
		}
	}
	return out
}

// shortHostList is the hosts outside the project, most called first; a host
// that is only assumed for some calls says for how many.
func shortHostList(e *Envelope, hosts []any) map[string]any {
	hosts = append([]any{}, hosts...)
	calls := func(i int) int {
		h, _ := hosts[i].(map[string]any)
		n, _ := asInt(h["calls"])
		return n
	}
	sort.SliceStable(hosts, func(i, j int) bool { return calls(i) > calls(j) })
	list := []any{}
	for _, h := range hosts {
		m, _ := h.(map[string]any)
		text := fmt.Sprintf("%s: %s", str(m["host"]), countPhrase(calls(len(list)), "call", "calls"))
		if n, _ := asInt(m["inferred"]); n > 0 {
			text += fmt.Sprintf(", %d inferred", n)
		}
		list = append(list, text)
	}
	out := map[string]any{"count": len(list), "hosts": list}
	if len(list) > 0 {
		n := fitting(list, 0, len(list), shortHosts)
		out["hosts"] = list[:n]
		if len(list) > n {
			e.omitHow("summary.external_systems.hosts past the first "+fmt.Sprint(n), "the hosts with the fewest calls: "+fullHow)
		}
	}
	return out
}

// shortPrecision is the precision view as the families of facts found here
// by label, and the files by label.
func shortPrecision(val any) map[string]any {
	m, _ := val.(map[string]any)
	out := map[string]any{}
	found := func(v map[string]any) bool {
		facts, _ := v["facts"].(map[string]any)
		n, _ := asInt(facts["total"])
		return n > 0
	}
	families := map[string][]string{}
	for _, r := range listOf(m["rules"]) {
		if rm, _ := r.(map[string]any); found(rm) {
			families[str(rm["label"])] = append(families[str(rm["label"])], str(rm["scope"]))
		}
	}
	def, _ := m["default"].(map[string]any)
	for _, f := range listOf(def["families"]) {
		if fm, _ := f.(map[string]any); found(fm) {
			families[str(fm["label"])] = append(families[str(fm["label"])], str(fm["family"]))
		}
	}
	out["facts"] = families
	files, _ := m["files"].(map[string]any)
	byLabel := map[string]int{}
	for _, l := range listOf(files["languages"]) {
		lm, _ := l.(map[string]any)
		counts, _ := lm["by_label"].(map[string]any)
		for label, n := range counts {
			c, _ := asInt(n)
			byLabel[label] += c
		}
	}
	out["files"] = byLabel
	if run, _ := m["run"].(map[string]any); run != nil && run["refusal"] != nil {
		out["refusal"] = run["refusal"]
	}
	return out
}

// shortOverviewUnknowns says once what the views say per component: the
// calls without a link, which the unlinked entries repeat.
func shortOverviewUnknowns(e *Envelope) {
	var kept []Unknown
	calls := map[string]any{}
	total := 0
	at := -1
	for _, u := range e.Unknowns {
		switch u.Kind {
		case "unlinked_calls":
			if at < 0 {
				at = len(kept)
				kept = append(kept, u)
			}
			component, rest, _ := strings.Cut(u.Text, ": ")
			family := ""
			n := 0
			fmt.Sscanf(rest, "%d %s", &n, &family)
			total += n
			calls[component+" ("+family+")"] = u.Data
		case "not_proven_calls_not_linked":
			// The same calls again.
		default:
			if u.Kind == "external_stubs" || strings.HasPrefix(u.Kind, "not_proven_") {
				shortItems(u.Data)
			}
			kept = append(kept, u)
		}
	}
	if at >= 0 {
		kept[at].Text = fmt.Sprintf("%s without a link, by component and status; the unresolved tool lists them", countPhrase(total, "call", "calls"))
		kept[at].Data = calls
	}
	e.Unknowns = kept
}

// shortItems keeps of each item of an unknown's list what it is about and
// its text, which says the rest.
func shortItems(data any) {
	m, _ := data.(map[string]any)
	items := listOf(m["items"])
	for i, raw := range items {
		item, _ := raw.(map[string]any)
		out := map[string]any{"text": item["text"]}
		for _, k := range []string{"component", "service", "database", "file"} {
			if v := str(item[k]); v != "" && !strings.Contains(str(item["text"]), v) {
				out[k] = v
			}
		}
		items[i] = out
	}
}
