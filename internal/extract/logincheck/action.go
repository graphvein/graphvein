package logincheck

import "sort"

// What a server action gives a visitor besides a status or a redirect (row
// LC-28).
const (
	AnswerError  = "an error"
	AnswerResult = "a result without reading or writing data"
)

// JudgeAction decides what a server action does with a request without a
// login (row LC-28). It answers with a value and not with a status, so a way
// that read the login and then throws, redirects or returns before it reads or
// writes data refuses the request. signedIn are its ends for a request that
// carries a login: without data behind it there is nothing the login opens.
func JudgeAction(ends []End, ok bool, signedIn []End) Judged {
	j := Judged{State: map[string]Value{}}
	if !ok || len(ends) == 0 {
		j.Verdict, j.Cause = Undecided, CauseHandler
		return j
	}
	refuses, through, sure, late, hidden, cred := false, false, false, false, false, false
	broke, most := false, 0
	for _, e := range signedIn {
		most = max(most, e.touches())
	}
	answers := map[string]bool{}
	for _, e := range ends {
		cred = cred || e.Cred
		hidden = hidden || e.Hidden
		j.Unread = append(j.Unread, e.Unread...)
		for _, a := range e.Assumes {
			if !has(j.Assumes, func(s string) bool { return s == a }) {
				j.Assumes = append(j.Assumes, a)
			}
		}
		asked := e.Cred && !e.Machine
		stops := e.Kind == EndRefuse || Refusal(e.status())
		switch {
		case e.touches() > 0:
			if asked && (e.Kind == EndRefuse || e.touches() < most) {
				// It ends for want of a login after data was read or written.
				late = true
				if j.Detail == "" {
					j.Detail = e.Wrote
				}
				continue
			}
			through = true
			sure = sure || !e.Doubt
		case asked && e.Broke && e.Kind == EndRefuse && !Refusal(e.status()):
			// It fails for want of a user and nobody wrote that it should.
			broke = true
			j.Line = e.Line
		case asked:
			refuses = true
			j.Line = e.Line
			switch {
			case Refusal(e.status()):
				answers[e.status()] = true
			case stops:
				answers[AnswerError] = true
			default:
				answers[AnswerResult] = true
			}
		}
		// A way that ends before it asks for a login or touches data, such as
		// one that refuses its input, says nothing about a login.
	}
	for a := range answers {
		j.Answers = append(j.Answers, a)
	}
	sort.Strings(j.Answers)
	sort.Strings(j.Assumes)
	guards := most > 0 || has(signedIn, func(e End) bool { return len(e.Unread) > 0 })
	switch {
	case broke && !through && !late:
		j.Verdict, j.Cause, j.Detail = Undecided, CauseStatus, "it reads a value of the user, and there is none"
	case len(j.Unread) > 0 && !(refuses && !through && !late):
		j.Verdict, j.Cause = Undecided, CauseFunction
	case refuses && !through && !late && guards:
		j.Verdict = Refuses
	case refuses && !through && !late:
		j.Verdict, j.Answers = Reading, nil
	case late && !through:
		j.Verdict, j.Cause = Undecided, CauseAfterWrite
	case refuses && !sure && hidden:
		j.Verdict, j.Cause = Undecided, CauseSomeCases
	case refuses && !sure:
		j.Verdict, j.Cause = Undecided, CauseSomeRequests
	case cred:
		j.Verdict = Reading
	}
	if j.Cause != CauseAfterWrite && j.Cause != CauseStatus {
		j.Detail = ""
	} else if j.Detail == "" {
		j.Detail = "the action has read or written data"
	}
	return j.Firm()
}

// touches is how many calls of the way read or write data.
func (e End) touches() int {
	if e.Wrote != "" {
		return max(e.Touched, 1)
	}
	return e.Touched
}
