package clients

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// A function that returns a function, `(base) => (path) => fetch(path)`: a
// call by its name gives the parameters of the outer function only, and the
// path is what the call of the returned function gives (docs/extract/clients.md,
// "Functions that return a function").

// ReturnedFunctionRows are the rows of that contract.
var ReturnedFunctionRows = []string{"RF-1", "RF-2", "RF-3", "RF-U"}

var returnedTagHook func(row string)

// SetReturnedFunctionTagHook installs the hook the contract test counts the
// rows' branches with.
func SetReturnedFunctionTagHook(hook func(row string)) { returnedTagHook = hook }

func returnedTag(row string) {
	if returnedTagHook != nil {
		returnedTagHook(row)
	}
}

// returnedBy is the key, beside the identities of functions, of the function
// that the function identity returns.
func returnedBy(identity string) string { return identity + "()" }

// returnedCall reads the call c as `f(…)(…)` (row RF-2): the call of f that
// gives the function c runs, and f.
func (r *resolver) returnedCall(file string, c facts.ClientCall, targets map[string]string) (inner facts.ClientCall, target string, ok bool) {
	callee := c.Expression.Object
	if c.Expression.Kind != "call_expression" || callee == nil || callee.Kind != "call_expression" {
		return facts.ClientCall{}, "", false
	}
	clients := r.files[file].Routes.Clients
	i := slices.IndexFunc(clients, func(o facts.ClientCall) bool {
		return o.Expression.Kind == "call_expression" && o.Expression.Offset == callee.Offset && o.Expression.Text == callee.Text
	})
	if i < 0 || targets[siteKey(file, clients[i].Span)] == "" {
		return facts.ClientCall{}, "", false
	}
	if spreads(clients[i].Expression.Args) || spreads(c.Expression.Args) {
		returnedTag("RF-U")
		return facts.ClientCall{}, "", false
	}
	return clients[i], targets[siteKey(file, clients[i].Span)], true
}

func spreads(args []expr) bool {
	return slices.ContainsFunc(args, func(a expr) bool { return a.Kind == "spread_element" })
}

// applyReturned is the request of `f(…)(…)`, with the arguments of both calls.
func (r *resolver) applyReturned(file string, c, inner facts.ClientCall, w wrapper, target string) request {
	args := make([]expr, w.around, w.around+len(c.Expression.Args))
	copy(args, inner.Expression.Args)
	both := c
	both.Expression.Args = append(args, c.Expression.Args...)
	q := r.applyWrapper(file, both, w, target)
	q.returned = true
	return q
}

// returnedRead are the requests of returned functions whose calls are all
// read (row RF-3). One that is kept, handed on or not called has a caller
// that is not seen, so its request stays a call that is not read.
func (r *resolver) returnedRead(requests map[string]request, wrappers map[string]wrapper, sites map[string][]callSite, targets map[string]string) map[string]bool {
	read := map[string]int{}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil || len(wrappers) == 0 {
			continue
		}
		for _, c := range d.Clients {
			if q := requests[siteKey(file, c.Span)]; q.returned {
				read[q.wrapper]++
			}
		}
	}
	out := map[string]bool{}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil || len(d.Returned) == 0 {
			continue
		}
		for _, c := range d.Clients {
			w, found := wrappers[returnedBy(c.Owner)]
			if !found || w.site != siteKey(file, c.Span) {
				continue
			}
			if n := read[c.Owner]; n > 0 && n == len(sites[c.Owner]) {
				returnedTag("RF-3")
				out[w.site] = true
			} else {
				returnedTag("RF-U")
			}
		}
	}
	return out
}

// fromReturned reports an address that reads a parameter of the function that
// the function identity returns, before any query: a call by the name does not
// say what stands there (row RF-1).
func (r *resolver) fromReturned(file, identity string, v urlValue) bool {
	f, ok := r.files[file].Routes.Returned[identity]
	if !ok {
		return false
	}
	names := map[string]bool{}
	for _, p := range f.Parameters {
		names[p.Name] = true
		if p.Pattern != nil {
			names[p.Pattern.Rest] = true
			for _, q := range p.Pattern.Properties {
				names[q.Name] = true
			}
		}
	}
	delete(names, "")
	for _, p := range v.pieces {
		if p.literal && strings.ContainsAny(p.text, "?#") {
			return false
		}
		if !p.literal && readsName(p.expression, names) {
			returnedTag("RF-1")
			return true
		}
	}
	return false
}
