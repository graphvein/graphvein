package logincheck

import (
	"maps"
	"slices"
	"sort"
	"strings"
)

// Verdict is what the ends of one step say about a login.
type Verdict int

const (
	// Neutral: it reads no login and refuses nothing for one.
	Neutral Verdict = iota
	// Refuses: no way without a login gets past it (a check).
	Refuses
	// Reading: it reads a login and lets a request without one through.
	Reading
	// Undecided: not known, with the reason.
	Undecided
)

// Judged is a step's verdict with what a check answers.
type Judged struct {
	Verdict Verdict
	Answers []string
	Cause   Cause
	Detail  string
	// When is the answer of another service that makes it refuse
	// (CauseOtherService).
	When string
	// Unread is the code that got the request and was not read, when that
	// is the reason.
	Unread []Reason
	// Refuses: beside code that was not read, a way of the step itself was seen
	// to refuse a request without a login.
	Refuses bool
	// Line is the last line before the refusal, for a call in a handler.
	Line int
	// Stored: the check asks only for what an earlier step stored.
	Stored bool
	// Assumes are the settings a check needs not to be empty (LC-V6).
	Assumes []string
	// State is what the request's store holds after the step.
	State map[string]Value
	// Asks is the question the step hands to another service (LC-29).
	Asks *Ask
	// AnyValue is Check's.
	AnyValue bool
}

// assumeKey marks in the request's store what a step before rests on.
const assumeKey = "\x00assume:"

// Assumptions are what the check rests on.
func (j Judged) Assumptions() []Assumption {
	var out []Assumption
	for _, a := range j.Assumes {
		if name, ok := strings.CutPrefix(a, emptyMark); ok {
			out = append(out, Assume(AssumesEmpty, name))
			continue
		}
		if g, ok := globalObject(a); ok {
			out = append(out, Assume(AssumesGlobal, g.Name+" in "+g.File))
			continue
		}
		out = append(out, Assume(AssumesSetting, a))
	}
	return out
}

// Refusal reports a status or redirect that refuses a request for want of
// a login.
func Refusal(status string) bool {
	return status == "401" || status == "403" || strings.HasPrefix(status, "redirect")
}

func failing(status string) bool {
	return Refusal(status) || len(status) == 3 && (status[0] == '4' || status[0] == '5')
}

// Mode is what a normal return of a step means.
type Mode int

const (
	// ReturnPasses: the request goes on (gin, a FastAPI dependency).
	ReturnPasses Mode = iota
	// ReturnEnds: it ends with what was sent (net/http, Express).
	ReturnEnds
	// Handler: it is the route's work.
	Handler
)

// Firm is a judgement that a step asks for no login, unless that rests on what
// a global variable holds: then it is not known, because another object may
// refuse the request.
func (j Judged) Firm() Judged {
	if j.Verdict != Neutral && j.Verdict != Reading {
		return j
	}
	for _, a := range j.Assumes {
		if g, ok := globalObject(a); ok {
			j.Verdict, j.Cause, j.Unread = Undecided, CauseFunction, []Reason{g}
		}
	}
	return j
}

// RestsOnGlobal is the reason for a way that asks for no login and on which a
// step before stored what the object of a global variable answered.
func RestsOnGlobal(state map[string]Value) (Reason, bool) {
	for _, k := range slices.Sorted(maps.Keys(state)) {
		if a, ok := strings.CutPrefix(k, assumeKey); ok {
			if g, ok := globalObject(a); ok {
				return g, true
			}
		}
	}
	return Reason{}, false
}

// Judge decides what a step does with a request without a login (rows LC-2
// and LC-3).
func Judge(ends []End, ok bool, mode Mode) Judged {
	handler := mode == Handler
	j := Judged{State: map[string]Value{}}
	if !ok || len(ends) == 0 {
		j.Verdict, j.Cause = Undecided, CauseFunction
		if handler {
			j.Cause = CauseHandler
		}
		return j
	}
	answers := map[string]bool{}
	through, sure, cred, read, refuses, refusesCred, unknownStatus := false, false, false, false, false, false, false
	wrote, keeps := "", false
	first, stored, hidden := true, true, false
	for _, e := range ends {
		hidden = hidden || e.Hidden
		cred, read = cred || e.Cred, read || e.Cred && !e.Guessed
		assumes := e.Assumes
		if e.Cred && !e.Direct {
			// What is stored rests on what the step that stored it does.
			for k := range e.State {
				if a, ok := strings.CutPrefix(k, assumeKey); ok {
					assumes = append(assumes[:len(assumes):len(assumes)], a)
				}
			}
		}
		for _, a := range assumes {
			if !has(j.Assumes, func(s string) bool { return s == a }) {
				j.Assumes = append(j.Assumes, a)
			}
		}
		j.Unread = append(j.Unread, e.Unread...)
		// A handler's redirect refuses for want of a login only when a login
		// was read; a page without its parameter sends the visitor on too.
		past := e.past(mode)
		if handler {
			unknownStatus = unknownStatus || e.status() == StatusUnknown
		}
		if past {
			through = true
			sure = sure || !e.Doubt
			// Both ways must agree on what is stored.
			if first {
				for k, v := range e.State {
					j.State[k] = v
				}
				first = false
			} else {
				for k := range j.State {
					if v, ok := e.State[k]; !ok || v.K != j.State[k].K {
						j.State[k] = Value{Cred: j.State[k].Cred}
					}
				}
				for k, v := range e.State {
					if _, ok := j.State[k]; !ok {
						j.State[k] = Value{Cred: v.Cred}
					}
				}
			}
			continue
		}
		s := e.status()
		if s == StatusUnknown || s == "" {
			unknownStatus = true
			// A step in front of the handler that keeps a request and answers
			// with something that is not read may send a visitor to a login.
			keeps = keeps || s == StatusUnknown && !handler
		}
		if Refusal(s) {
			refuses = true
			answers[s] = true
			if e.Cred && !e.Machine {
				refusesCred = true
				stored = stored && !e.Direct
				j.Line = e.Line
				if e.Wrote != "" {
					wrote = e.Wrote
				}
			}
		}
	}
	if refuses || unknownStatus || !through {
		// What is caught may still decide a refusal by its value.
		for _, e := range ends {
			j.Unread = append(j.Unread, e.Guarded...)
		}
	}
	sort.Strings(j.Assumes)
	for _, a := range j.Assumes {
		j.State[assumeKey+a] = Value{K: Present}
	}
	for a := range answers {
		j.Answers = append(j.Answers, a)
	}
	sort.Strings(j.Answers)
	j.Stored = stored
	switch {
	case !through && refusesCred && wrote != "" && handler:
		j.Verdict, j.Cause, j.Detail = Undecided, CauseAfterWrite, wrote
	case !through && refusesCred:
		j.Verdict = Refuses
	case refusesCred && sure:
		// A way without a login gets past for certain, another is refused:
		// an optional check when only a wrong login is refused.
		j.Verdict, j.Cause = Undecided, CauseSomeRequests
		if !doubtless(ends) {
			j.Verdict = Reading
		}
	case refusesCred && len(j.Unread) > 0:
		j.Verdict, j.Cause, j.Refuses = Undecided, CauseFunction, true
	case refusesCred && hidden:
		j.Verdict, j.Cause = Undecided, CauseSomeCases
	case refusesCred:
		j.Verdict, j.Cause = Undecided, CauseSomeRequests
	case unknownStatus && cred || keeps:
		j.Verdict, j.Cause = Undecided, CauseStatus
	case refuses:
		j.Verdict, j.Cause, j.Detail = Undecided, CauseCredential, strings.Join(j.Answers, " or ")
	case len(j.Unread) > 0:
		j.Verdict, j.Cause = Undecided, CauseFunction
	case !through:
		// No request gets past, and what it answers shows no login.
		j.Verdict, j.Cause = Undecided, CauseStatus
	case read:
		j.Verdict = Reading
	}
	if j.Verdict != Refuses {
		j.asked(ends)
	}
	if j.Verdict == Neutral || j.Verdict == Reading {
		for _, a := range j.Assumes {
			if name, ok := strings.CutPrefix(a, emptyMark); ok {
				// What it does with another value was not looked at.
				j.Verdict, j.Cause, j.Detail = Undecided, CauseArgument, name
			}
		}
	}
	return j
}

// asked decides a step that hangs on the answer of another service: whether
// that refuses a request without a login is not read here.
func (j *Judged) asked(ends []End) {
	when, same := "", true
	for _, e := range ends {
		if e.Asks == nil || !e.Answered {
			continue
		}
		if j.Cause != CauseOtherService {
			j.Verdict, j.Cause, j.Detail, j.Unread = Undecided, CauseOtherService, e.Asks.Address, nil
		}
		if e.Kind == EndRefuse || e.Kind == EndReturn && failing(e.status()) {
			same = same && (when == "" || when == e.Answer) && e.Answer != ""
			when = e.Answer
		}
	}
	if same && when != "" {
		j.When = "the answer " + when
	}
}

// StatusUnknown is a status that is only decided while the program runs.
const StatusUnknown = "?"

func (e End) status() string {
	if e.Status != "" {
		return e.Status
	}
	if e.Kind == EndReturn && e.Value.K == Answer {
		if e.Value.S == "" {
			return StatusUnknown
		}
		return e.Value.S
	}
	return ""
}

// doubtless reports a refusal on a way that every condition decided.
func doubtless(ends []End) bool {
	for _, e := range ends {
		if e.Kind == EndRefuse && Refusal(e.status()) && !e.Doubt {
			return true
		}
	}
	return false
}

// AnswerRead is for a language or framework in which the value that a function
// gives back is the answer to the request. Where a login that is not there
// decided the way, a value that is not read may be the refusal: the end then
// names the call that gave it, or has an unknown status. errors says that every
// value but a missing one is an error.
func AnswerRead(ends []End, errors bool) []End {
	for i := range ends {
		e := &ends[i]
		v := e.Value
		if e.Kind != EndReturn || e.Status != "" || !e.Without && !v.Held && !(errors && v.Cred) {
			continue
		}
		if v.K != Unknown && !(errors && v.K == Present) {
			continue
		}
		e.Cred = true
		if v.By != nil {
			e.Doubt, e.Hidden = true, true
			e.Unread = append(e.Unread[:len(e.Unread):len(e.Unread)], *v.By)
			continue
		}
		e.Status = StatusUnknown
	}
	return ends
}
