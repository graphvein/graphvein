package logincheck

import (
	"encoding/json"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Turned is a call in a handler whose true or false argument turns the login
// check of the called function off (row LC-4).
type Turned struct {
	Name string
	Line int
	// Detail is the argument as written ("skipAuth: true").
	Detail string
}

// TurnedOff looks in a handler that asks for no login for a call with a
// true or false in it, and runs the handler again with the other value: when
// it then asks for a login, the argument is what turned the check off.
func TurnedOff(host Host, fn *Function, args []Value, state map[string]Value) (Turned, bool) {
	flags := 0
	for i := range fn.Fn.Body {
		eachExpr(&fn.Fn.Body[i], func(x *facts.LoginExpr) { flags += len(switches(x)) })
	}
	for n := 0; n < flags && n < 8; n++ {
		data, err := json.Marshal(fn.Fn)
		if err != nil {
			return Turned{}, false
		}
		var changed facts.LoginFunction
		if json.Unmarshal(data, &changed) != nil {
			return Turned{}, false
		}
		at, found := 0, Turned{}
		for i := range changed.Body {
			eachExpr(&changed.Body[i], func(x *facts.LoginExpr) {
				for _, s := range switches(x) {
					if at == n {
						found = Turned{Name: x.O.Dotted(), Line: x.L, Detail: s.text}
						if s.value.K == facts.LoginTrue {
							s.value.K = facts.LoginFalse
						} else {
							s.value.K = facts.LoginTrue
						}
					}
					at++
				}
			})
		}
		other := *fn
		other.Fn = &changed
		ends, ok := Follow(host, &other, args, state, Depth)
		if j := Judge(ends, ok, Handler); j.Verdict == Refuses && found.Name != "" {
			return found, true
		}
	}
	return Turned{}, false
}

type switched struct {
	value *facts.LoginExpr
	text  string
}

// switches are the true and false arguments of a call, those of an object
// literal included.
func switches(x *facts.LoginExpr) []switched {
	if x.K != facts.LoginCall {
		return nil
	}
	word := func(e *facts.LoginExpr) string {
		if e.K == facts.LoginTrue || e.K == facts.LoginFalse {
			return e.K
		}
		return ""
	}
	var out []switched
	for i := range x.A {
		a := &x.A[i]
		if w := word(a); w != "" {
			text := w
			if i < len(x.Keys) && x.Keys[i] != "" {
				text = x.Keys[i] + "=" + w
			}
			out = append(out, switched{a, text})
		}
		if a.K != facts.LoginObject {
			continue
		}
		for j := range a.A {
			if w := word(&a.A[j]); w != "" && j < len(a.Keys) && a.Keys[j] != "..." {
				out = append(out, switched{&a.A[j], a.Keys[j] + ": " + w})
			}
		}
	}
	return out
}
